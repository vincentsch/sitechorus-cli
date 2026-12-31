package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// translatedBundle turns a {documents: [...]} file of segments get into
// one with every text translated: each language's texts get its ID as a
// prefix, which keeps every marker. stale lists languages whose parts get
// a hash the site no longer has, so the site rejects all of them.
func translatedBundle(t *testing.T, from, to string, stale ...string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	var bundle struct {
		Documents []map[string]any `json:"documents"`
	}
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatalf("not a bundle: %v\n%s", err, data)
	}
	for _, doc := range bundle.Documents {
		edition := doc["target_edition"].(string)
		old := false
		for _, s := range stale {
			old = old || s == edition
		}
		for _, s := range doc["segments"].([]any) {
			part := s.(map[string]any)
			if text, ok := part["text"].(string); ok {
				part["text"] = strings.ToUpper(edition) + ": " + text
			}
			if old {
				part["hash"] = "sha256:old"
			}
		}
	}
	writeJSONFile(t, to, bundle)
}

// TestSegmentsSeveralLanguagesGoldenOutput records segments get and apply
// with a list of languages: the bundle of documents, the dry run, the real
// run with its idempotency keys, a file that does not match --edition, a
// language whose parts are all rejected, and a language stopped by a change
// of the original.
func TestSegmentsSeveralLanguagesGoldenOutput(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	file := func(name string) string { return filepath.Join(dir, name) }
	prepare := func(id, name string, stale ...string) func() {
		return func() {
			run(t, site, "segments", "get", id, "--edition", "de,es", "--out", file(name+"-todo.json"))
			translatedBundle(t, file(name+"-todo.json"), file(name+".json"), stale...)
		}
	}
	steps := []struct {
		golden string
		args   []string
		exit   int
		before func()
	}{
		{"segments-get-languages", []string{"segments", "get", "42", "--edition", "de,es"}, 0, nil},
		{"segments-get-languages-json", []string{"segments", "get", "42", "--edition", "de,es", "--json"}, 0, nil},
		{"segments-get-languages-out", []string{"segments", "get", "42", "--edition", "de,es", "--out", file("roses-todo.json")}, 0, nil},
		{"segments-get-languages-out-json", []string{"segments", "get", "42", "--edition", "de,es", "--out", file("roses-todo.json"), "--json"}, 0, func() {}},
		{"error-segments-apply-languages-mismatch-json", []string{"segments", "apply", "42", "--edition", "de,fr", "--file", file("roses.json"), "--json"}, 1, func() {
			translatedBundle(t, file("roses-todo.json"), file("roses.json"))
		}},
		{"error-segments-apply-one-language-of-two-json", []string{"segments", "apply", "42", "--edition", "de", "--file", file("roses.json"), "--json"}, 1, nil},
		{"segments-apply-languages-dry-run", []string{"segments", "apply", "42", "--edition", "de,es", "--file", file("roses.json"), "--dry-run"}, 0, nil},
		{"segments-apply-languages-dry-run-json", []string{"segments", "apply", "42", "--edition", "de,es", "--file", file("roses.json"), "--dry-run", "--json"}, 0, nil},
		{"segments-apply-languages-json", []string{"segments", "apply", "42", "--edition", "de,es", "--file", file("roses.json"), "--idempotency-key", "roses", "--json"}, 0, nil},
		{"error-segments-apply-languages-rejected", []string{"segments", "apply", "44", "--edition", "de,es", "--file", file("garlic.json")}, 1, prepare("44", "garlic", "es")},
		{"error-segments-apply-languages-rejected-json", []string{"segments", "apply", "44", "--edition", "de,es", "--file", file("garlic.json"), "--json"}, 1, prepare("44", "garlic", "es")},
		{"error-segments-apply-languages-source-changed-json", []string{"segments", "apply", "15", "--edition", "de,es", "--file", file("garden.json"), "--json"}, 1, func() {
			prepare("15", "garden")()
			srv.Site.QueueFaults("PUT", "/content/post/15/translations/es/segments", fakesite.Fault{Status: 409, Code: "sitechorus_source_changed", Message: "The original changed since its parts were fetched. Fetch them again."})
		}},
	}
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		res := run(t, site, step.args...)
		if res.Exit != step.exit {
			t.Fatalf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if strings.HasSuffix(step.golden, "-json") {
			if step.exit == 0 {
				assertOneJSONValue(t, res.Stdout)
			} else {
				assertOneJSONValue(t, res.Stderr)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = hideFolder(out, dir, "/work")
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		golden(t, step.golden+".txt", out)
	}

	keys := func(route string) []string {
		var out []string
		for _, r := range srv.Site.RequestsFor("PUT", route) {
			if r.Query.Get("dry_run") == "" {
				out = append(out, r.Header.Get("Idempotency-Key"))
			}
		}
		return out
	}
	if got := keys("/content/post/42/translations/de/segments"); len(got) != 1 || got[0] != "roses:de:1" {
		t.Fatalf("de keys %v", got)
	}
	if got := keys("/content/post/42/translations/es/segments"); len(got) != 1 || got[0] != "roses:es:1" {
		t.Fatalf("es keys %v", got)
	}
	for _, edition := range []string{"de", "es"} {
		if n := len(srv.Site.RequestsFor("PUT", "/content/post/42/translations/"+edition+"/segments")); n != 3 {
			t.Fatalf("%s: %d PUT requests, want the two dry runs and the real one; a refused file sent nothing", edition, n)
		}
	}
}

// Each language of a large page goes in chunks, and every request of a
// multi-language apply gets <key>:<edition>:<chunk>.
func TestSegmentsSeveralLanguagesInChunks(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	todo, done := filepath.Join(dir, "todo.json"), filepath.Join(dir, "done.json")
	run(t, site, "segments", "get", "50", "--edition", "de,es", "--out", todo)
	translatedBundle(t, todo, done)
	res := run(t, site, "segments", "apply", "50", "--edition", "es,de", "--file", done, "--idempotency-key", "guide", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}
	var out struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil || len(out.Results) != 2 || out.Results[0]["edition"] != "es" || out.Results[1]["chunks"] != float64(2) {
		t.Fatalf("results in --edition order with the joined chunks: %v\n%s", err, res.Stdout)
	}
	var sent []string
	for _, r := range srv.Site.Requests() {
		if r.Method == "PUT" {
			sent = append(sent, r.Header.Get("Idempotency-Key"))
		}
	}
	if strings.Join(sent, " ") != "guide:es:1 guide:es:2 guide:de:1 guide:de:2" {
		t.Fatalf("keys %v", sent)
	}
}

// One language keeps today's request and output, also when the file is the
// wrapper of segments get with that language's one document.
func TestSegmentsOneLanguageInTheWrapper(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	todo, done := filepath.Join(dir, "todo.json"), filepath.Join(dir, "done.json")
	got := run(t, site, "segments", "get", "42", "--edition", "es", "--json")
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.Stdout), &doc); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, todo, map[string]any{"documents": []any{doc}})
	translatedBundle(t, todo, done)
	res := run(t, site, "segments", "apply", "42", "--edition", "es", "--file", done, "--idempotency-key", "one", "--json")
	if res.Exit != 0 || strings.Contains(res.Stdout, `"results"`) || !strings.Contains(res.Stdout, `"applied"`) {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	reqs := srv.Site.RequestsFor("PUT", "/content/post/42/translations/es/segments")
	if len(reqs) != 1 || reqs[0].Header.Get("Idempotency-Key") != "one" {
		t.Fatalf("one language keeps the plain key: %+v", reqs)
	}
}
