package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

var update = flag.Bool("update", false, "rewrite golden files")

const token = fakesite.FixtureToken

// fakeHost replaces the fake's changing address in golden files.
const fakeHost = "http://fake-site.test"

// testZone is the time zone of every test app, so times printed in the
// person's zone read the same on every machine.
var testZone = time.FixedZone("CET", 60*60)

func testApp() *rungrad.App {
	return newApp(deps{
		zone:  testZone,
		sleep: func(context.Context, time.Duration) error { return nil },
		build: func() buildInfo {
			return buildInfo{Version: "dev", Commit: "abc1234", Go: "go1.27.2", OS: "linux", Arch: "amd64"}
		},
	})
}

type env map[string]string

// run runs sitechorus in process with only the given environment and an
// empty config directory.
func run(t *testing.T, e env, args ...string) testutil.Result {
	t.Helper()
	return runWith(t, e, "", args...)
}

func runWith(t *testing.T, e env, stdin string, args ...string) testutil.Result {
	t.Helper()
	dir := t.TempDir()
	return runApp(testApp(), testutil.Options{
		Stdin:         strings.NewReader(stdin),
		LookupEnv:     func(k string) (string, bool) { v, ok := e[k]; return v, ok },
		UserConfigDir: func() (string, error) { return dir, nil },
		TerminalSet:   true,
	}, args...)
}

// runApp runs one command line on app as the program's main does: through
// commandLine, which sends a stray word of a group with --help to the
// same usage error as without it.
func runApp(app *rungrad.App, opts testutil.Options, args ...string) testutil.Result {
	return testutil.RunWith(app, opts, commandLine(app.Root(), args)...)
}

func loggedIn(siteURL string) env {
	return env{"SITECHORUS_SITE_URL": siteURL, "SITECHORUS_TOKEN": token}
}

// assertOneJSONValue checks that s holds exactly one JSON value.
func assertOneJSONValue(t *testing.T, s string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	if _, err := dec.Token(); err != io.EOF {
		t.Fatalf("more than one JSON value:\n%s", s)
	}
	return v
}

// fakeAddress is a fake site's address without its scheme, as the
// plugin's sentences write addresses: "127.0.0.1:41234/fr/".
var fakeAddress = regexp.MustCompile(`127\.0\.0\.1:\d+`)

// hideFolder puts name in place of a test's folder in a command's output.
// On Windows the folder's paths have backslashes, which JSON doubles; they
// become slashes, so that the golden files are the same everywhere.
func hideFolder(out, dir, name string) string {
	for _, slash := range []string{`\\`, `\`} {
		folder := strings.ReplaceAll(dir, `\`, slash)
		out = strings.ReplaceAll(out, folder+slash, name+"/")
		out = strings.ReplaceAll(out, folder, name)
	}
	return out
}

func TestHideFolder(t *testing.T) {
	const windows = `C:\Temp\Test 1\001`
	for _, tc := range []struct{ out, dir, want string }{
		{"Saved to /tmp/x/001/a.json.", "/tmp/x/001", "Saved to /work/a.json."},
		{`{"file": "/tmp/x/001/a.json", "text": "a\nb"}`, "/tmp/x/001", `{"file": "/work/a.json", "text": "a\nb"}`},
		{"Saved to " + windows + `\a.json.`, windows, "Saved to /work/a.json."},
		{`{"file": "C:\\Temp\\Test 1\\001\\a.json", "text": "a\nb"}`, windows, `{"file": "/work/a.json", "text": "a\nb"}`},
		{windows + " is a folder.", windows, "/work is a folder."},
	} {
		if got := hideFolder(tc.out, tc.dir, "/work"); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.out, got, tc.want)
		}
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	got = fakeAddress.ReplaceAllString(got, strings.TrimPrefix(fakeHost, "http://"))
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/cli -update)", err)
	}
	if string(want) != got {
		t.Fatalf("%s differs (run go test ./internal/cli -update):\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestGoldenOutput(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		name string
		env  env
		args []string
		exit int
	}{
		{"api-get-editions", site, []string{"api", "get", "/editions", "--limit", "2"}, 0},
		{"api-get-editions-json", site, []string{"api", "get", "/editions", "--limit", "2", "--json"}, 0},
		{"api-get-all-json", site, []string{"api", "get", "/editions", "--limit", "1", "--all", "--json"}, 0},
		{"api-get-include-meta", site, []string{"api", "get", "/editions/de", "--json", "--include-meta"}, 0},
		{"api-post-dry-run", site, []string{"api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--dry-run"}, 0},
		{"api-post-dry-run-json", site, []string{"api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--dry-run", "--json"}, 0},
		{"version", nil, []string{"version"}, 0},
		{"version-json", nil, []string{"version", "--json"}, 0},
		{"error-not-logged-in", nil, []string{"api", "get", "/editions"}, 3},
		{"error-not-logged-in-json", nil, []string{"api", "get", "/editions", "--json"}, 3},
		{"error-not-found-json", site, []string{"api", "get", "/editions/missing", "--json"}, 5},
		{"error-scope", loggedIn(srv.MountURL(fakesite.MountReadOnly)), []string{"api", "post", "/editions", "--field", "id=fr"}, 4},
		{"error-scope-json", loggedIn(srv.MountURL(fakesite.MountReadOnly)), []string{"api", "post", "/editions", "--field", "id=fr", "--json"}, 4},
		{"error-refused-route-json", site, []string{"api", "post", "/tokens", "--field", "name=x", "--json"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := run(t, tc.env, tc.args...)
			if res.Exit != tc.exit {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", res.Exit, tc.exit, res.Stdout, res.Stderr)
			}
			out := "$ sitechorus " + strings.Join(tc.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
			out = strings.ReplaceAll(out, srv.URL, fakeHost)
			golden(t, tc.name+".txt", out)
		})
	}
}

func TestAcceptance(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	plainSite := srv.MountURL(fakesite.MountPlain)

	t.Run("editions from both permalink styles", func(t *testing.T) {
		for _, site := range []string{srv.URL, plainSite} {
			res := run(t, loggedIn(site), "api", "get", "/editions", "--json")
			if res.Exit != 0 {
				t.Fatalf("%s: exit %d: %s", site, res.Exit, res.Stderr)
			}
			v := assertOneJSONValue(t, res.Stdout).(map[string]any)
			if items := v["items"].([]any); len(items) != 4 {
				t.Fatalf("%s: %d editions", site, len(items))
			}
		}
		if len(srv.Mount(fakesite.MountPlain).RequestsFor("GET", "/editions")) != 1 {
			t.Fatal("the plain-permalink site was not asked")
		}
	})

	t.Run("no token exits 3 with the login hint", func(t *testing.T) {
		res := run(t, env{"SITECHORUS_SITE_URL": srv.URL}, "api", "get", "/editions", "--json")
		if res.Exit != 3 || !strings.Contains(res.Stderr, "sitechorus login "+srv.URL) || res.Stdout != "" {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		res = run(t, env{"SITECHORUS_TOKEN": token}, "api", "get", "/editions")
		if res.Exit != 3 || !strings.Contains(res.Stderr, "--site-url") {
			t.Fatalf("token without a site: exit %d\n%s", res.Exit, res.Stderr)
		}
	})

	t.Run("refused requests send nothing", func(t *testing.T) {
		srv.Site.ResetRequests()
		for _, args := range [][]string{
			{"api", "get", "https://other.example/x"},
			{"api", "post", "/tokens", "--field", "name=x"},
			{"api", "post", "/oauth/token", "--field", "grant_type=refresh_token"},
			{"api", "post", "/oauth/revoke"},
			{"api", "get", "/wp/v2/users"},
			{"api", "get", "/editions/../me"},
			{"api", "get", "/editions", "--field", "rest_route=/wp/v2/users"},
		} {
			res := run(t, loggedIn(srv.URL), args...)
			if res.Exit != 1 {
				t.Fatalf("%v: exit %d: %s", args, res.Exit, res.Stderr)
			}
		}
		res := run(t, nil, "api", "post", "/tokens", "--field", "name=x")
		if res.Exit != 1 {
			t.Fatalf("refusal must come before the login check: exit %d", res.Exit)
		}
		if n := len(srv.Site.Requests()); n != 0 {
			t.Fatalf("%d requests were sent", n)
		}
		if res := run(t, loggedIn(srv.URL), "api", "get", "/oauth/metadata"); strings.Contains(res.Stderr, "handles logins") {
			t.Fatal("a read of an OAuth route was refused")
		}
	})

	t.Run("a 503 followed by a 200 succeeds", func(t *testing.T) {
		srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 503, Raw: "busy"})
		res := run(t, loggedIn(srv.URL), "api", "get", "/editions", "--json")
		if res.Exit != 0 {
			t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
		}
	})

	t.Run("three 503s exit 2 with a plain message", func(t *testing.T) {
		busy := fakesite.Fault{Status: 503, Raw: "<html>busy</html>"}
		srv.Site.QueueFaults("GET", "/editions", busy, busy, busy)
		res := run(t, loggedIn(srv.URL), "api", "get", "/editions")
		if res.Exit != 2 || res.Stderr != "Error: The site had a problem and answered with HTTP 503. Try again later.\n" {
			t.Fatalf("exit %d: %q", res.Exit, res.Stderr)
		}
	})

	t.Run("dry run prints the report and changes nothing", func(t *testing.T) {
		res := run(t, loggedIn(srv.URL), "api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--dry-run")
		if res.Exit != 0 || res.Stdout != "Dry run. The site would:\nAdd French as a new language. It stays hidden until you launch it.\n" || !strings.Contains(res.Stderr, "Nothing was changed.") {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		res = run(t, loggedIn(srv.URL), "api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--dry-run", "--json")
		if res.Exit != 0 || !strings.Contains(res.Stdout, `"dry_run": true`) {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		if res := run(t, loggedIn(srv.URL), "api", "get", "/editions/fr"); res.Exit != 5 {
			t.Fatalf("the dry run created the edition: exit %d", res.Exit)
		}
	})

	t.Run("dry run wins over dry_run false in the body", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "edition.json")
		os.WriteFile(file, []byte(`{"id":"sv","language":"sv","locale":"sv_SE","name":"Swedish","dry_run":false}`), 0o644)
		for _, args := range [][]string{
			{"api", "post", "/editions", "--body", "@" + file, "--dry-run", "--json"},
			{"api", "post", "/editions", "--field", "id=sv", "--field", "language=sv", "--field", "locale=sv_SE", "--field", "name=Swedish", "--field", "dry_run:=false", "--dry-run", "--json"},
		} {
			res := run(t, loggedIn(srv.URL), args...)
			if res.Exit != 0 || !strings.Contains(res.Stdout, `"dry_run": true`) {
				t.Fatalf("%v: exit %d\n%s\n%s", args, res.Exit, res.Stdout, res.Stderr)
			}
			if res := run(t, loggedIn(srv.URL), "api", "get", "/editions/sv"); res.Exit != 5 {
				t.Fatalf("%v: the dry run created the edition: exit %d", args, res.Exit)
			}
		}
	})
}

func TestRequestsTheCommandsBuild(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	last := func(method, route string) fakesite.Request {
		t.Helper()
		reqs := srv.Site.RequestsFor(method, route)
		if len(reqs) == 0 {
			t.Fatalf("no %s %s was sent", method, route)
		}
		return reqs[len(reqs)-1]
	}

	res := run(t, site, "api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--field", "order:=4", "--field", "address:={\"mode\":\"prefix\",\"prefix\":\"fr\"}", "--dry-run", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	r := last("POST", "/editions")
	if string(r.Body) != `{"address":{"mode":"prefix","prefix":"fr"},"dry_run":true,"id":"fr","language":"fr","locale":"fr_FR","name":"French","order":4}` {
		t.Fatalf("body %s", r.Body)
	}
	if r.Query.Get("dry_run") != "true" || r.Header.Get("Content-Type") != "application/json" || !strings.HasPrefix(r.Header.Get("Idempotency-Key"), "sitechorus-") {
		t.Fatalf("query %v headers %v", r.Query, r.Header)
	}

	file := filepath.Join(t.TempDir(), "edition.json")
	os.WriteFile(file, []byte(`{"id":"nl","language":"nl","locale":"nl_NL","name":"Dutch"}`), 0o644)
	res = run(t, site, "api", "post", "/editions", "--body", "@"+file, "--field", "name=Nederlands", "--idempotency-key", "my-key", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	r = last("POST", "/editions")
	if string(r.Body) != `{"id":"nl","language":"nl","locale":"nl_NL","name":"Nederlands"}` || r.Header.Get("Idempotency-Key") != "my-key" || r.Query.Has("dry_run") {
		t.Fatalf("body %s key %q query %v", r.Body, r.Header.Get("Idempotency-Key"), r.Query)
	}

	res = runWith(t, site, `{"id":"pl","language":"pl","locale":"pl_PL","name":"Polish"}`, "api", "post", "/editions", "--body", "-", "--json")
	if res.Exit != 0 || string(last("POST", "/editions").Body) != `{"id":"pl","language":"pl","locale":"pl_PL","name":"Polish"}` {
		t.Fatalf("stdin body: exit %d %s", res.Exit, res.Stderr)
	}

	run(t, site, "api", "delete", "/editions/fr", "--field", "reassign_to=en", "--dry-run")
	r = last("DELETE", "/editions/fr")
	if r.URL != "/wp-json/sitechorus/v1/editions/fr?reassign_to=en&_locale=user&dry_run=true" || len(r.Body) != 0 || r.Header.Get("Idempotency-Key") == "" {
		t.Fatalf("delete sent %s body %q", r.URL, r.Body)
	}

	run(t, site, "api", "get", "/editions?limit=2", "--field", "cursor=abc")
	if r = last("GET", "/editions"); r.URL != "/wp-json/sitechorus/v1/editions?limit=2&cursor=abc&_locale=user" || r.Header.Get("Idempotency-Key") != "" {
		t.Fatalf("get sent %s", r.URL)
	}

	for _, args := range [][]string{
		{"api", "post", "/editions", "--body", "{not json"},
		{"api", "post", "/editions", "--body", "[1]", "--field", "a=b"},
		{"api", "post", "/editions", "--field", "noequals"},
		{"api", "post", "/editions", "--field", "a=1", "--field", "a=2"},
		{"api", "post", "/editions", "--field", "n:=nope"},
		{"api", "post", "/editions", "--idempotency-key", "has space"},
		{"api", "get", "/editions", "--limit", "201"},
	} {
		if res := run(t, site, args...); res.Exit != 1 {
			t.Fatalf("%v: exit %d", args, res.Exit)
		}
	}

	auth := env{"SITECHORUS_SITE_URL": srv.URL, "SITECHORUS_TOKEN": token, "SITECHORUS_AUTH_HEADER": "x-sitechorus"}
	if res := run(t, auth, "api", "get", "/me"); res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	if r = last("GET", "/me"); r.Header.Get("X-SiteChorus-Authorization") != "Bearer "+token || r.Header.Get("Authorization") != "" {
		t.Fatalf("headers %v", r.Header)
	}
	auth["SITECHORUS_AUTH_HEADER"] = "cookie"
	if res := run(t, auth, "api", "get", "/me"); res.Exit != 1 {
		t.Fatalf("unknown SITECHORUS_AUTH_HEADER: exit %d", res.Exit)
	}
}

func TestMachineModeWritesOneJSONValue(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	post := []string{"api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--idempotency-key", "k1"}
	if res := run(t, site, post...); res.Exit != 0 || strings.Contains(res.Stderr, "already done") {
		t.Fatalf("first write: exit %d %s", res.Exit, res.Stderr)
	}

	human := run(t, site, post...)
	if human.Exit != 0 || human.Stderr != "This was already done; showing the first result.\n" {
		t.Fatalf("replay note: %q", human.Stderr)
	}
	machine := run(t, site, append(post, "--json", "--include-meta")...)
	v := assertOneJSONValue(t, machine.Stdout).(map[string]any)
	idem := v["meta"].(map[string]any)["idempotency"].(map[string]any)
	if idem["key"] != "k1" || idem["replayed"] != true || machine.Stderr != "" {
		t.Fatalf("meta %v stderr %q", v["meta"], machine.Stderr)
	}

	for _, args := range [][]string{
		{"api", "get", "/editions", "--limit", "1", "--json"},
		{"api", "get", "/editions", "--limit", "1", "--jq", ".items[0].id"},
		{"api", "get", "/editions", "--limit", "1", "--template", "{{.next_cursor}}"},
		{"api", "post", "/editions", "--field", "id=it", "--field", "language=it", "--field", "locale=it_IT", "--field", "name=Italian", "--dry-run", "--json"},
		{"api", "schema", "--json"},
	} {
		res := run(t, site, args...)
		if res.Exit != 0 || res.Stderr != "" {
			t.Fatalf("%v: exit %d stderr %q", args, res.Exit, res.Stderr)
		}
		if args[len(args)-2] == "--template" {
			continue
		}
		assertOneJSONValue(t, res.Stdout)
	}

	human = run(t, site, "api", "get", "/editions", "--limit", "1")
	if !strings.HasPrefix(human.Stderr, "More results: run again with --cursor ") {
		t.Fatalf("closing hint: %q", human.Stderr)
	}
	if quiet := run(t, site, "api", "get", "/editions", "--limit", "1", "--quiet"); quiet.Stderr != "" {
		t.Fatalf("--quiet printed %q", quiet.Stderr)
	}

	res := run(t, site, "api", "get", "/editions/missing", "--json")
	assertOneJSONValue(t, res.Stderr)
	if res.Stdout != "" {
		t.Fatalf("an error wrote to stdout: %q", res.Stdout)
	}
}

func TestTokenIsRedacted(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 400, Code: "sitechorus_invalid_parameter", Message: "Your token " + token + " is odd.", Details: map[string]any{"token": token}})
	for _, args := range [][]string{
		{"api", "post", "/editions", "--field", "id=xx", "--field", "language=xx", "--field", "locale=xx", "--field", "name=" + token, "--dry-run"},
		{"api", "post", "/editions", "--field", "id=xx", "--field", "language=xx", "--field", "locale=xx", "--field", "name=" + token, "--dry-run", "--json"},
		{"api", "get", "/editions", "--json"},
		{"api", "get", "/me", "--site-url", srv.MountURL(fakesite.MountSignedOut)},
		{"api", "get", "/me", "--site-url", srv.MountURL(fakesite.MountSignedOut), "--json"},
	} {
		res := run(t, site, args...)
		testutil.AssertRedacted(t, res, token)
	}
	res := run(t, site, "api", "get", "/editions", "--site-url", "http://127.0.0.1:1", "--json")
	if res.Exit != 2 {
		t.Fatalf("unreachable site: exit %d", res.Exit)
	}
	testutil.AssertRedacted(t, res, token)
	if bytes.Contains([]byte(res.Stderr), []byte("Bearer")) {
		t.Fatalf("an error mentions the header: %s", res.Stderr)
	}
}

func TestHelpGoldens(t *testing.T) {
	testutil.AssertHelpGoldens(t, New, *update, filepath.Join("..", "..", "testdata", "help"))
}

func TestCatalogIsConsistent(t *testing.T) {
	testutil.AssertConsistent(t, New)
}

// Every request the CLI sends through its client asks for the person's
// language once (_locale=user): commands, every page of --all, raw api
// calls, the ?rest_route= form, and a retried attempt alike. Discovery's
// probes and the login routes are left as they are.
func TestEveryRequestAsksForThePersonsLanguage(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site, plain := loggedIn(srv.URL), loggedIn(srv.MountURL(fakesite.MountPlain))
	srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 503, Raw: "busy"})
	for _, tc := range []struct {
		env  env
		args []string
	}{
		{site, []string{"editions", "list"}},
		{site, []string{"content", "list", "--limit", "3", "--all"}},
		{site, []string{"api", "get", "/editions/de", "--field", "_locale=de_DE"}},
		{site, []string{"api", "post", "/editions", "--field", "id=fr", "--field", "language=fr", "--field", "locale=fr_FR", "--field", "name=French", "--dry-run"}},
		{site, []string{"strings", "set", "102", "--edition", "de", "--text", "Suche"}},
		{plain, []string{"editions", "list"}},
	} {
		if res := run(t, tc.env, tc.args...); res.Exit != 0 {
			t.Fatalf("%v: exit %d\n%s", tc.args, res.Exit, res.Stderr)
		}
	}
	if n := len(srv.Site.RequestsFor("GET", "/editions")); n != 2 {
		t.Fatalf("GET /editions was sent %d times; the retry is missing", n)
	}
	if n := len(srv.Site.RequestsFor("GET", "/content")); n < 2 {
		t.Fatalf("--all read %d pages", n)
	}
	checked := 0
	for _, s := range []*fakesite.Site{srv.Site, srv.Mount(fakesite.MountPlain)} {
		for _, r := range s.Requests() {
			if r.Route == "" || r.Route == "/" || strings.HasPrefix(r.Route, "/oauth/") {
				continue
			}
			checked++
			if got := r.Query["_locale"]; len(got) != 1 || got[0] != "user" {
				t.Errorf("%s %s carried _locale %v", r.Method, r.URL, got)
			}
			if s != srv.Site && !strings.Contains(r.URL, "rest_route=") {
				t.Errorf("the plain site got %s", r.URL)
			}
		}
	}
	if checked < 8 {
		t.Fatalf("only %d requests checked", checked)
	}
}
