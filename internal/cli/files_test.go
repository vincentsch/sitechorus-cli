package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// outCommands are the commands with --out and what each prints without it.
var outCommands = []struct {
	name string
	args []string
	mode os.FileMode
}{
	{"export", []string{"export"}, 0o600},
	{"segments get", []string{"segments", "get", "40", "--edition", "de"}, 0o644},
	{"segments get, two pages", []string{"segments", "get", "40,44", "--edition", "de"}, 0o644},
}

// TestOutReplacesTheFile checks --out of every command that has it: an
// existing file is replaced by a new one, with its own permissions; a link
// is replaced and what it leads to stays; nothing else is left in the
// folder; and - is standard output.
func TestOutReplacesTheFile(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range outCommands {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out.json")
			old := strings.Repeat("old\n", 100000)
			if err := os.WriteFile(out, []byte(old), 0o666); err != nil {
				t.Fatal(err)
			}
			if res := run(t, site, with(tc.args, "--out", out)...); res.Exit != 0 {
				t.Fatalf("exit %d %s", res.Exit, res.Stderr)
			}
			data, err := os.ReadFile(out)
			if err != nil || strings.Contains(string(data), "old\n") {
				t.Fatalf("not replaced: %v", err)
			}
			document := assertOneJSONValue(t, string(data))
			if info, err := os.Stat(out); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&^tc.mode != 0 {
				t.Fatalf("permissions %v, %v", info.Mode(), err)
			}
			assertFolder(t, dir, "out.json")

			for _, args := range [][]string{{"--out", "-"}, {"--out", "-", "--json"}} {
				res := run(t, site, with(tc.args, args...)...)
				if got := assertOneJSONValue(t, res.Stdout); res.Exit != 0 || !sameKeys(got, document) {
					t.Fatalf("%v: exit %d\n%s", args, res.Exit, res.Stdout)
				}
			}
			if _, err := os.Stat("-"); err == nil {
				t.Fatal("--out - wrote a file named -")
			}

			link, target := filepath.Join(dir, "link.json"), filepath.Join(dir, "target.json")
			if err := os.WriteFile(target, []byte("target"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("no links here: %v", err)
			}
			if res := run(t, site, with(tc.args, "--out", link)...); res.Exit != 0 {
				t.Fatalf("exit %d %s", res.Exit, res.Stderr)
			}
			info, err := os.Lstat(link)
			kept, _ := os.ReadFile(target)
			if err != nil || !info.Mode().IsRegular() || string(kept) != "target" {
				t.Fatalf("the link was followed: %v, target %q", info.Mode(), kept)
			}
			assertFolder(t, dir, "link.json", "out.json", "target.json")
		})
	}
}

// TestOutThatCannotBeWritten checks that --out refuses what is no file
// before it asks the site, and that a failed write leaves the old file.
func TestOutThatCannotBeWritten(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range outCommands {
		dir := t.TempDir()
		for out, want := range map[string]string{
			"":         "--out needs a file name",
			dir:        " is a folder. Give --out a file name.",
			os.DevNull: " is not a file, so --out cannot replace it. --out - writes to standard output.",
		} {
			srv.Site.ResetRequests()
			res := run(t, site, with(tc.args, "--out", out)...)
			if res.Exit != 1 || !strings.Contains(res.Stderr, want) || len(srv.Site.Requests()) != 0 {
				t.Errorf("%s --out %q: exit %d, %d requests\n%s", tc.name, out, res.Exit, len(srv.Site.Requests()), res.Stderr)
			}
		}
		missing := filepath.Join(dir, "missing", "out.json")
		res := run(t, site, with(tc.args, "--out", missing, "--json")...)
		e := decodeObject(t, res.Stderr)
		if message, _ := e["error"].(string); res.Exit != 1 || e["code"] != "cli_file_error" || !strings.Contains(message, "could not be written to "+missing) || strings.Contains(message, ".tmp") {
			t.Errorf("%s: exit %d %s", tc.name, res.Exit, res.Stderr)
		}

		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			continue
		}
		out := filepath.Join(dir, "out.json")
		if err := os.WriteFile(out, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		res = run(t, site, with(tc.args, "--out", out)...)
		kept, _ := os.ReadFile(out)
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if res.Exit != 1 || string(kept) != "old" {
			t.Errorf("%s: exit %d, the file holds %q", tc.name, res.Exit, kept)
		}
		assertFolder(t, dir, "out.json")
	}
}

// assertFolder checks that dir holds exactly the files of these names.
func assertFolder(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if strings.Join(got, " ") != strings.Join(names, " ") {
		t.Fatalf("the folder holds %v, want %v", got, names)
	}
}

// sameKeys reports whether two JSON objects have the same fields. Their
// values may differ: every read of parts is a batch of its own.
func sameKeys(a, b any) bool {
	x, okX := a.(map[string]any)
	y, okY := b.(map[string]any)
	if !okX || !okY || len(x) != len(y) || len(x) == 0 {
		return false
	}
	for k := range x {
		if _, ok := y[k]; !ok {
			return false
		}
	}
	return true
}
