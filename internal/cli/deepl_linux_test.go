package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"
	"golang.org/x/sys/unix"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// openTerminal opens a terminal: what is written to keyboard is typed at
// stdin, the standard input of a command.
func openTerminal(t *testing.T) (keyboard, stdin *os.File) {
	t.Helper()
	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no terminal to type at: %v", err)
	}
	t.Cleanup(func() { keyboard.Close() })
	if err := unix.IoctlSetPointerInt(int(keyboard.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetUint32(int(keyboard.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	stdin, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close() })
	return keyboard, stdin
}

// TestDeepLKeyAtATerminal types DeepL's key at the prompt of --secret: the
// prompt waits until the terminal shows nothing that is typed, and the key
// reaches the site and no output. With --no-prompt nothing is asked and
// nothing is sent.
func TestDeepLKeyAtATerminal(t *testing.T) {
	const key = fakesite.DeepLFreeKey
	at := func(t *testing.T, srv *fakesite.Server, stdin *os.File, more ...string) testutil.Result {
		e, dir := loggedIn(srv.URL), t.TempDir()
		return runApp(testApp(), testutil.Options{
			Stdin:         stdin,
			LookupEnv:     func(k string) (string, bool) { v, ok := e[k]; return v, ok },
			UserConfigDir: func() (string, error) { return dir, nil },
			TerminalSet:   true,
			Terminal:      true,
		}, with([]string{"sources", "set", "deepl", "--secret", "api_key"}, more...)...)
	}

	t.Run("typed", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		keyboard, stdin := openTerminal(t)
		fd := int(stdin.Fd())
		go func() {
			for range 1000 {
				if state, err := unix.IoctlGetTermios(fd, unix.TCGETS); err == nil && state.Lflag&unix.ECHO == 0 {
					fmt.Fprintln(keyboard, key)
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			// Nothing hides the key: end the wait, so the test fails.
			keyboard.Close()
		}()
		res := at(t, srv, stdin)
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Saved the DeepL key ending in 3f9a") || !strings.HasPrefix(res.Stderr, "Value for api_key (not shown): ") {
			t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, key)
		if sent := bodies(t, srv.Site, "PATCH", "/sources/deepl"); len(sent) != 1 || sent[0]["api_key"] != key {
			t.Fatalf("the key did not reach the site: %d requests", len(sent))
		}
	})

	t.Run("with --no-prompt", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		keyboard, stdin := openTerminal(t)
		// Should the command ask after all, it gets an answer instead of
		// waiting forever.
		fmt.Fprintln(keyboard, "typed")
		res := at(t, srv, stdin, "--no-prompt")
		want := "Error: With --no-prompt, api_key is not asked for. Pass it on standard input, such as --secret api_key < key.txt.\nNext: sitechorus sources set --help\n"
		if res.Exit != 1 || res.Stdout != "" || res.Stderr != want {
			t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		if n := len(bodies(t, srv.Site, "PATCH", "/sources/deepl")); n != 0 {
			t.Fatalf("%d requests sent", n)
		}
	})
}
