package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const alreadyDone = "This was already done; showing the first result.\n"

// earlierValue is what a change of a setting says about the value before.
var earlierValue = regexp.MustCompile(` \(was [^)]*\)`)

// writesOf are the requests a site got that change something, dry runs
// left out.
func writesOf(srv *fakesite.Server) []fakesite.Request {
	var out []fakesite.Request
	for _, r := range srv.Site.Requests() {
		if r.Method != "GET" && r.Query.Get("dry_run") != "true" {
			out = append(out, r)
		}
	}
	return out
}

// TestARepeatedCallGetsItsFirstAnswer runs commands that read the site
// before they write, or that remove what they name, twice with one
// idempotency key, as a script does that lost the first answer. The first
// call changed what the second one reads, and still the second one sends
// the same request, so the site answers with the first answer.
func TestARepeatedCallGetsItsFirstAnswer(t *testing.T) {
	market := func(t *testing.T) *fakesite.Server { return marketSite(t, fakesite.Options{}) }
	plain := func(t *testing.T) *fakesite.Server { return startRunsFake(t, fakesite.Options{}) }
	for _, tc := range []struct {
		site func(t *testing.T) *fakesite.Server
		args []string
	}{
		{market, []string{"editions", "market", "set", "de-at", "--remove-data", "partner_tag"}},
		{market, []string{"editions", "market", "set", "de-at", "--data", "vat_rate:=20", "--currency", "none", "--remove-data", "partner_tag"}},
		{market, []string{"editions", "market", "clear", "es"}},
		{market, []string{"market-pages", "leave-out", "12", "--edition", "de-at"}},
		{market, []string{"equivalents", "set", "14", "de=20"}},
		{plain, []string{"settings", "set", "delete_data_on_uninstall", "true"}},
		{plain, []string{"settings", "set", "translation_notes", "--edition", "es", "--measurements", "as_written"}},
		{plain, []string{"settings", "set", "translation_notes", "--edition", "es", "--readers", "MX"}},
		{plain, []string{"settings", "set", "translation_notes", "--edition", "de", "--local-facts", "keep"}},
		{plain, []string{"settings", "set", "bases", "--edition", "de", "--front", "artikel"}},
		{plain, []string{"settings", "set", "bases", "--edition", "de", "--front", ""}},
		{plain, []string{"editions", "delete", "empty", "--confirm"}},
		{plain, []string{"editions", "delete", "de", "--reassign-to", "en", "--confirm"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			srv := tc.site(t)
			args := with(tc.args, "--idempotency-key", "task-1")
			first := run(t, loggedIn(srv.URL), args...)
			if first.Exit != 0 || strings.Contains(first.Stderr, alreadyDone) {
				t.Fatalf("first call: exit %d\n%s\n%s", first.Exit, first.Stdout, first.Stderr)
			}
			again := run(t, loggedIn(srv.URL), args...)
			if again.Exit != 0 || !strings.Contains(again.Stderr, alreadyDone) || strings.Contains(again.Stderr, "nothing to remove") {
				t.Fatalf("second call: exit %d\n%s\n%s", again.Exit, again.Stdout, again.Stderr)
			}
			// Only the first call can know a setting's value before it.
			if want := earlierValue.ReplaceAllString(first.Stdout, ""); again.Stdout != want {
				t.Errorf("the second call printed\n%s\nwant\n%s", again.Stdout, want)
			}
			sent := writesOf(srv)
			if len(sent) != 2 || string(sent[0].Body) != string(sent[1].Body) {
				t.Errorf("the two calls sent %+v", sent)
			}
		})
	}
}

// TestRemovingAMissingExtraDetail removes an extra detail that is not
// there: the site still gets the whole market, and people a note.
func TestRemovingAMissingExtraDetail(t *testing.T) {
	const note = "German (Austria) has no extra detail called fax, so there is nothing to remove."
	srv := marketSite(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "editions", "market", "set", "de-at", "--units", "imperial", "--remove-data", "fax", "--remove-data", "partner_tag")
	if res.Exit != 0 || !strings.Contains(res.Stderr, note) || strings.Contains(res.Stderr, "partner_tag") {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	if got := requestBody(t, writesOf(srv)[0].Body); got != `{"country":"AT","currency":"EUR","data":{"hotline":"+43 1 234 56 78"},"units":"imperial"}` {
		t.Errorf("sent %s", got)
	}
	res = run(t, site, "editions", "market", "set", "de-at", "--remove-data", "fax", "--json")
	if res.Exit != 0 || res.Stderr != "" {
		t.Fatalf("--json: exit %d %s", res.Exit, res.Stderr)
	}
	assertOneJSONValue(t, res.Stdout)
	// A language without market details has none to remove either.
	res = run(t, site, "editions", "market", "set", "es", "--country", "MX", "--remove-data", "fax")
	if res.Exit != 0 || !strings.Contains(res.Stderr, "has no extra detail called fax, so there is nothing to remove.") {
		t.Fatalf("new details: exit %d %s", res.Exit, res.Stderr)
	}
}

// TestDeletingWhatIsGone checks the errors of a deletion whose target is
// not there and never was, or not under this key: the refusal stands, and
// without a key nothing but the dry run is sent.
func TestDeletingWhatIsGone(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, args := range [][]string{
		{"editions", "delete", "pt", "--confirm"},
		{"editions", "delete", "pt", "--confirm", "--idempotency-key", "task-1"},
		{"editions", "delete", "pt", "--dry-run", "--idempotency-key", "task-1"},
	} {
		srv.Site.ResetRequests()
		res := run(t, site, with(args, "--json")...)
		if res.Exit != 5 || decodeObject(t, res.Stderr)["code"] != "sitechorus_edition_not_found" {
			t.Fatalf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
		want := 0
		if slices.Contains(args, "--confirm") && slices.Contains(args, "--idempotency-key") {
			want = 1
		}
		if n := len(writesOf(srv)); n != want {
			t.Errorf("%v sent %d real calls, want %d", args, n, want)
		}
	}
	// A refusal other than "not found" ends the command before any change,
	// with a key too.
	srv.Site.ResetRequests()
	if res := run(t, site, "editions", "delete", "en", "--confirm", "--idempotency-key", "task-2"); res.Exit == 0 || len(writesOf(srv)) != 0 {
		t.Fatalf("exit %d, %d real calls\n%s", res.Exit, len(writesOf(srv)), res.Stderr)
	}
}

// TestRevokingATokenAgain repeats auth token revoke: with its key the site
// answers again, without one the token is not found, and a connection that
// is no token of the caller's is never ended.
func TestRevokingATokenAgain(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL, "--scope", "read,write,translate,manage")
	created := decode(t, s.must("auth", "token", "create", "--name", "CI", "--json").Stdout)
	id := created["connection"].(map[string]any)["id"].(string)
	first := s.must("auth", "token", "revoke", id, "--idempotency-key", "revoke-ci")
	again := s.must("auth", "token", "revoke", id, "--idempotency-key", "revoke-ci")
	if again.Stdout != first.Stdout || !strings.Contains(again.Stderr, alreadyDone) {
		t.Fatalf("again:\n%s\n%s\nfirst:\n%s", again.Stdout, again.Stderr, first.Stdout)
	}
	for _, args := range [][]string{
		{"auth", "token", "revoke", id},
		{"auth", "token", "revoke", id, "--idempotency-key", "another"},
		{"auth", "token", "revoke", id, "--dry-run", "--idempotency-key", "revoke-ci"},
		{"auth", "token", "revoke", "01JC0NNECT10N9999999999999", "--idempotency-key", "third"},
	} {
		if res := s.run(args...); res.Exit != 5 || !strings.Contains(res.Stderr, "sitechorus auth token list") {
			t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
	// A dry run that finds the connection says that it is there, but not a
	// token of the caller's: the real call is not sent.
	const other = "01JC0NNECT10N8888888888888"
	srv.Site.QueueFaults("DELETE", "/connections/"+other, fakesite.Fault{Status: 200, Raw: `{"dry_run":true}`})
	res := s.run("auth", "token", "revoke", other, "--idempotency-key", "fourth")
	if sent := srv.Site.RequestsFor("DELETE", "/connections/"+other); res.Exit != 5 || len(sent) != 1 || sent[0].Query.Get("dry_run") != "true" {
		t.Fatalf("exit %d, sent %+v", res.Exit, sent)
	}
}

// TestImportAgainWhileItRuns repeats import polylang while the import its
// first call started still runs. The site refuses the dry run then; with
// the first call's key the command gets the first answer.
func TestImportAgainWhileItRuns(t *testing.T) {
	running := fakesite.Fault{Status: 409, Code: codeImportRunning, Message: "An import is already running."}
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	args := []string{"import", "polylang", "--confirm", "--idempotency-key", "import-1"}
	first := run(t, site, args...)
	if first.Exit != 0 {
		t.Fatalf("first call: exit %d %s", first.Exit, first.Stderr)
	}
	srv.Site.QueueFaults("POST", "/imports/polylang", running)
	again := run(t, site, args...)
	if again.Exit != 0 || again.Stdout != first.Stdout || !strings.Contains(again.Stderr, alreadyDone) {
		t.Fatalf("second call: exit %d\n%s\n%s", again.Exit, again.Stdout, again.Stderr)
	}
	// Someone else's import: the real call is refused as well.
	srv.Site.QueueFaults("POST", "/imports/polylang", running, running)
	if res := run(t, site, "import", "polylang", "--confirm", "--idempotency-key", "import-2"); res.Exit != 1 || !strings.Contains(res.Stderr, "An import is already running.") {
		t.Fatalf("another key: exit %d %s", res.Exit, res.Stderr)
	}
	// Without a key there is no first answer to ask for.
	srv.Site.QueueFaults("POST", "/imports/polylang", running)
	srv.Site.ResetRequests()
	if res := run(t, site, "import", "polylang", "--confirm"); res.Exit != 1 || len(writesOf(srv)) != 0 {
		t.Fatalf("no key: exit %d, sent %+v", res.Exit, writesOf(srv))
	}
}

// TestSegmentsApplyAgainWithTheSameKey repeats segments apply after a call
// that created the translation. The site no longer takes the slug then,
// and has a new batch, and still the site knows both calls as the same:
// a long page in several requests and a short one in one, from the
// document of segments get and from a bare list of parts.
func TestSegmentsApplyAgainWithTheSameKey(t *testing.T) {
	file := func(t *testing.T, site env, id string, bare bool) string {
		t.Helper()
		res := run(t, site, "segments", "get", id, "--edition", "de", "--json")
		if res.Exit != 0 {
			t.Fatal(res.Stderr)
		}
		doc := decodeObject(t, res.Stdout)
		slug := false
		for _, s := range doc["segments"].([]any) {
			part := s.(map[string]any)
			slug = slug || part["key"] == "slug"
			part["text"] = "DE: " + part["text"].(string)
		}
		if !slug {
			t.Fatalf("post %s has a translation already", id)
		}
		path := filepath.Join(t.TempDir(), "parts.json")
		if bare {
			writeJSONFile(t, path, doc["segments"])
		} else {
			writeJSONFile(t, path, doc)
		}
		return path
	}
	for _, id := range []string{"50", "14"} {
		for _, bare := range []bool{false, true} {
			t.Run(fmt.Sprintf("post %s, bare list %v", id, bare), func(t *testing.T) {
				srv := fakesite.Start(t, fakesite.Options{})
				site := loggedIn(srv.URL)
				args := []string{"segments", "apply", id, "--edition", "de", "--file", file(t, site, id, bare), "--idempotency-key", "apply-1"}
				first := run(t, site, args...)
				if first.Exit != 0 {
					t.Fatalf("first call: exit %d\n%s\n%s", first.Exit, first.Stdout, first.Stderr)
				}
				replayed := 0
				srv.Site.ResetRequests()
				again := run(t, site, args...)
				if again.Exit != 0 || again.Stdout != first.Stdout {
					t.Fatalf("second call: exit %d\n%s\n%s\nfirst:\n%s", again.Exit, again.Stdout, again.Stderr, first.Stdout)
				}
				for _, r := range writesOf(srv) {
					var body struct {
						Segments []struct {
							Key string `json:"key"`
						} `json:"segments"`
					}
					_ = json.Unmarshal(r.Body, &body)
					for _, part := range body.Segments {
						if part.Key == "slug" {
							replayed++
						}
					}
				}
				if replayed != 1 {
					t.Errorf("the slug went out %d times, want once, as the first call sent it", replayed)
				}
			})
		}
	}
	t.Run("a key of another request", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		path := file(t, site, "14", false)
		if res := run(t, site, "segments", "apply", "14", "--edition", "de", "--file", path); res.Exit != 0 {
			t.Fatal(res.Stderr)
		}
		if res := run(t, site, "editions", "update", "de", "--name", "Deutsch", "--idempotency-key", "used"); res.Exit != 0 {
			t.Fatal(res.Stderr)
		}
		res := run(t, site, "segments", "apply", "14", "--edition", "de", "--file", path, "--idempotency-key", "used", "--json")
		if res.Exit == 0 || decodeObject(t, res.Stderr)["code"] != codeIdempotencyConflict {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
	})
	t.Run("nothing but the slug", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		path := file(t, site, "14", false)
		if res := run(t, site, "segments", "apply", "14", "--edition", "de", "--file", path); res.Exit != 0 {
			t.Fatal(res.Stderr)
		}
		doc := decodeObject(t, readFile(t, path))
		doc["segments"] = slices.DeleteFunc(doc["segments"].([]any), func(part any) bool { return part.(map[string]any)["key"] != "slug" })
		writeJSONFile(t, path, doc)
		srv.Site.ResetRequests()
		res := run(t, site, "segments", "apply", "14", "--edition", "de", "--file", path)
		if res.Exit != 0 || !strings.Contains(res.Stdout, "Applied 0 parts.") || !strings.Contains(res.Stderr, "Left out slug:") || len(writesOf(srv)) != 1 {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
	})
}
