package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// typedForms are made-up keys of every form sitechorus knows.
var typedForms = []string{fakesite.DeepLFreeKey, fakesite.DeepLPaidKey, "usk_0123456789abcdef", "sc_pat_" + strings.Repeat("A1b2", 10)}

// TestTypedKeyIsNotRepeated types a key where a command, a flag, a value or
// a name belongs. The errors that repeat what was typed show [REDACTED] in
// its place, for people and in JSON.
func TestTypedKeyIsNotRepeated(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		name string
		// args has the key in place of KEY.
		args []string
		// repeats says that the error repeats what was typed.
		repeats bool
	}{
		{"a command", []string{"KEY"}, true},
		{"below a group", []string{"sources", "KEY"}, true},
		{"below a group of one command", []string{"menus", "texts", "KEY"}, true},
		{"a flag", []string{"sources", "list", "--KEY"}, true},
		{"a flag with a value", []string{"sources", "list", "--KEY=1"}, true},
		{"an extra argument", []string{"sources", "list", "KEY"}, true},
		{"an extra argument after a source", []string{"sources", "set", "deepl", "KEY", "--cap", "none"}, false},
		{"--source", []string{"translate", "21", "--edition", "es", "--source", "KEY"}, true},
		{"--source=", []string{"translate", "21", "--edition", "es", "--source=KEY"}, true},
		{"--source for one page", []string{"translations", "add", "21", "--edition", "es", "--source", "KEY"}, true},
		{"--status", []string{"translate", "--edition", "es", "--source", "manual", "--status", "KEY"}, true},
		{"--status of a list", []string{"content", "list", "--edition", "de", "--status", "KEY"}, false},
		{"a setting to read", []string{"settings", "get", "KEY"}, true},
		{"a setting to change", []string{"settings", "set", "KEY", "1"}, true},
		{"a run", []string{"jobs", "show", "KEY"}, true},
		{"a raw field", []string{"api", "patch", "/sources/deepl", "--field", "api_key:KEY"}, true},
		{"a source's setting", []string{"sources", "set", "deepl", "--set", "KEY=1"}, false},
		{"a source's setting as JSON", []string{"sources", "set", "deepl", "--set", "KEY:=1"}, false},
		{"a source's ID in a raw path", []string{"api", "patch", "/sources/KEY", "--field", "api_key=x"}, true},
	} {
		for _, key := range typedForms {
			for _, form := range [][]string{nil, {"--json"}} {
				var args []string
				for _, arg := range append(append([]string{}, tc.args...), form...) {
					args = append(args, strings.ReplaceAll(arg, "KEY", key))
				}
				res := run(t, site, args...)
				if res.Exit == 0 || res.Stderr == "" {
					t.Fatalf("%s: %v: exit %d\n%s", tc.name, args, res.Exit, res.Stdout)
				}
				testutil.AssertRedacted(t, res, key)
				testutil.AssertRedacted(t, res, strings.TrimSuffix(key, ":fx"))
				if shows := strings.Contains(res.Stderr, "[REDACTED]"); shows != tc.repeats {
					t.Errorf("%s: %v: shows [REDACTED]: %v\n%s", tc.name, args, shows, res.Stderr)
				}
				if form != nil {
					assertOneJSONValue(t, res.Stderr)
				}
			}
		}
	}
	// A key in place of a setting's name never reaches the site.
	if n := len(srv.Site.RequestsFor("PATCH", "/sources/deepl")); n != 0 {
		t.Fatalf("%d changes sent", n)
	}
}

// TestIdempotencyKeyStaysReadable gives an idempotency key with the form of
// DeepL's keys: the command the error prints to run next keeps it, or it
// would start the run a second time.
func TestIdempotencyKeyStaysReadable(t *testing.T) {
	const key = "1b4e28ba-2fa1-41d2-883f-0016d3cca427"
	srv := startRunsFake(t, fakesite.Options{})
	for _, given := range [][]string{{"--idempotency-key", key}, {"--idempotency-key=" + key}} {
		for _, form := range []string{"--no-prompt", "--json"} {
			args := append([]string{"translate", "21", "--edition", "es", "--source", "wordpress-ai", form}, given...)
			res := run(t, loggedIn(srv.URL), args...)
			if res.Exit != 1 || !strings.Contains(res.Stderr, "--idempotency-key "+key+" --confirm-estimate ") {
				t.Errorf("%v: exit %d\n%s", args, res.Exit, res.Stderr)
			}
		}
	}
}

// TestRequestIDStaysReadable hides only what was typed: a site may answer
// with an ID of the same form as a key.
func TestRequestIDStaysReadable(t *testing.T) {
	const theirs = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	srv := startRunsFake(t, fakesite.Options{})
	srv.Site.QueueFaults("GET", "/sources", fakesite.Fault{Status: 400, Code: "sitechorus_invalid_parameter", Message: "Request " + theirs + " was refused."})
	if res := run(t, loggedIn(srv.URL), "sources", "list"); res.Exit != 1 || !strings.Contains(res.Stderr, theirs) {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}
}

// TestRawPatchRefusesATypedKey sends a source's key with the raw API
// command. On the command line it is refused before any request, whatever
// it is, with the words of sources set; in a file or on standard input it
// is sent, and no output shows it.
func TestRawPatchRefusesATypedKey(t *testing.T) {
	const key = fakesite.DeepLPaidKey
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, source := range []string{"deepl", "unspar"} {
		path := "/sources/" + source
		want := fmt.Sprintf("A key never goes on the command line. Pass it on standard input: sitechorus sources set %[1]s --secret api_key < %[1]s-key.txt.", source)
		for _, args := range [][]string{
			{path, "--field", "api_key=" + key},
			{path, "--field", `api_key:="` + key + `"`},
			{path, "--field", "api_key:=" + key},
			{path, "--field", "api_key:=null"},
			{path, "--field", "api_key="},
			{path, "--field", "monthly_cap:=5", "--field", "API_KEY=x"},
			{path, "--body", `{"api_key":"` + key + `"}`},
			{path, "--body", `{"monthly_cap":5,"api_key":null}`},
			{path + "?api_key=" + key},
			{path + "?dry_run=true&api_key=x", "--field", "monthly_cap:=5"},
			{path, "--body", "-", "--field", "api_key=" + key},
			{"sources/" + source + "/", "--field", "api_key=" + key},
			{"/wp-json/sitechorus/v1/Sources/" + source, "--field", "api_key=" + key},
		} {
			for _, form := range []string{"", "--dry-run", "--json"} {
				args := append([]string{"api", "patch"}, args...)
				if form != "" {
					args = append(args, form)
				}
				res := runWith(t, site, `{"monthly_cap":5}`, args...)
				testutil.AssertRedacted(t, res, key)
				if res.Exit != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, want) || !strings.Contains(res.Stderr, "sitechorus sources set "+source+" --secret api_key") {
					t.Errorf("%v: exit %d\n%s%s", args, res.Exit, res.Stdout, res.Stderr)
				}
			}
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}

	file := writeFile(t, t.TempDir(), "body.json", `{"api_key":" `+key+` ","monthly_cap":100000}`)
	// This answer repeats the key, as no plugin does.
	echo := fakesite.Fault{Status: 400, Code: "sitechorus_deepl_key_invalid", Message: "DeepL does not know " + key + "."}
	for _, form := range []string{"--dry-run", "--json", "--no-ansi"} {
		for _, body := range []string{"-", "@" + file} {
			for _, refused := range []bool{false, true} {
				srv.Site.ResetRequests()
				if refused {
					srv.Site.QueueFaults("PATCH", "/sources/deepl", echo)
				}
				res := runWith(t, site, `{"api_key":"`+key+`"}`, "api", "patch", "/sources/deepl", "--body", body, form)
				testutil.AssertRedacted(t, res, key)
				if (res.Exit != 0) != refused {
					t.Errorf("%s %s: exit %d\n%s", body, form, res.Exit, res.Stderr)
				}
				if sent := bodies(t, srv.Site, "PATCH", "/sources/deepl"); len(sent) != 1 || strings.TrimSpace(sent[0]["api_key"].(string)) != key {
					t.Errorf("%s %s: %d requests, want one with the key", body, form, len(sent))
				}
			}
		}
	}

	// Other settings of a source, and fields called api_key elsewhere, are
	// not refused here.
	for _, args := range [][]string{
		{"api", "patch", "/sources/deepl", "--field", "monthly_cap:=5", "--dry-run"},
		{"api", "patch", "/sources/deepl", "--body", `{"monthly_cap":5}`, "--dry-run"},
	} {
		if res := run(t, site, args...); res.Exit != 0 {
			t.Errorf("%v: exit %d\n%s", args, res.Exit, res.Stderr)
		}
	}
	if res := run(t, site, "api", "patch", "/editions/de", "--field", "api_key=x"); strings.Contains(res.Stderr, "command line") {
		t.Errorf("another route: %s", res.Stderr)
	}
}
