package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestSiteTextOnARealTerminal runs the program with a terminal as its
// stdout and stderr, so that nothing but the terminal itself tells rungrad
// and sitechorus that there is one.
func TestSiteTextOnARealTerminal(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	e := loggedIn(srv.URL)
	at := func(args ...string) (int, string) {
		screen, tty := openTerminal(t)
		shown := make(chan string)
		go func() {
			// Reading fails once the terminal is closed at the other end.
			all, _ := io.ReadAll(screen)
			shown <- strings.ReplaceAll(string(all), "\r\n", "\n")
		}()
		d := testDeps()
		d.transport = hostileText{}
		app := newApp(d)
		dir := t.TempDir()
		f := app.Factory()
		f.LookupEnv = func(k string) (string, bool) { v, ok := e[k]; return v, ok || k == "PAGER" }
		f.UserConfigDir = func() (string, error) { return dir, nil }
		exit := app.RunIO(args, strings.NewReader(""), tty, tty)
		tty.Close()
		return exit, <-shown
	}
	for _, tc := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{"diff", "40", "--edition", "de"}, 0, "\x1b[32m+"},
		{[]string{"seo", "check-again", "--wait"}, 0, "\x1b[K\n"},
		{[]string{"content", "show", "999"}, 5, "Error: "},
		{[]string{"content", "show", "12", "--json"}, 0, `HOSTILE\u009b35m"`},
	} {
		exit, text := at(tc.args...)
		if c := firstControl(ownCodes.Replace(text)); exit != tc.exit || c != "" || !strings.Contains(text, tc.want) || !strings.Contains(text, "HOSTILE") {
			t.Errorf("%v: exit %d, control characters %s\n%q", tc.args, exit, c, text)
		}
	}
}
