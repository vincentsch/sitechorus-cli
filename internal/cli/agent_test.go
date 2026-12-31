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

// translatedFile turns a segments document into a file of translated
// parts: each text gets prefix, which keeps every marker.
func translatedFile(t *testing.T, doc, prefix, path string) {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatalf("not a document: %v\n%s", err, doc)
	}
	for _, s := range v["segments"].([]any) {
		part := s.(map[string]any)
		if text, ok := part["text"].(string); ok {
			part["text"] = prefix + text
		}
	}
	writeJSONFile(t, path, v)
}

func writeJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// partHash reads a part's current hash from the site.
func partHash(t *testing.T, e env, id, edition, key string) string {
	t.Helper()
	res := run(t, e, "segments", "get", id, "--edition", edition, "--json")
	var doc struct {
		Segments []struct {
			Key  string `json:"key"`
			Hash string `json:"hash"`
		} `json:"segments"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("segments get: %v\n%s", err, res.Stderr)
	}
	for _, s := range doc.Segments {
		if s.Key == key {
			return s.Hash
		}
	}
	t.Fatalf("no part %s", key)
	return ""
}

// TestAgentWorkflowGoldenOutput records the translate-it-yourself commands
// in one session against one fake site, in human and JSON form, with their
// dry runs and errors. Each step sees the changes of the steps before it.
func TestAgentWorkflowGoldenOutput(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	older := loggedIn(srv.MountURL(fakesite.MountOlder))
	readOnly := loggedIn(srv.MountURL(fakesite.MountReadOnly))
	olderReadOnly := fakesite.Start(t, fakesite.Options{Legacy: true, Tokens: map[string][]string{token: {"read"}}})
	dir := t.TempDir()
	file := func(name string) string { return filepath.Join(dir, name) }

	// Files the apply steps send: the changed parts of post 40 translated,
	// and files with problems.
	changed := run(t, site, "segments", "get", "40", "--edition", "de", "--only", "changed", "--json")
	translatedFile(t, changed.Stdout, "DE: ", file("done.json"))
	seo := partHash(t, site, "40", "de", "meta/seo_title")
	p1 := partHash(t, site, "40", "de", "blocks/1/p")
	writeJSONFile(t, file("broken.json"), map[string]any{"segments": []any{
		map[string]any{"key": "blocks/1/p", "hash": p1, "text": "Gieße morgens, bevor die Sonne hoch steht."},
		map[string]any{"key": "meta/seo_title", "hash": seo, "text": strings.Repeat("Tomaten gießen ", 5)},
		map[string]any{"key": "blocks/77/p", "hash": "sha256:00", "text": "Gibt es nicht."},
		map[string]any{"key": "blocks/1/p", "hash": p1, "text": "Doppelt."},
		map[string]any{"key": "title", "hash": "sha256:00"},
	}})
	writeJSONFile(t, file("stale.json"), []any{
		map[string]any{"key": "title", "hash": "sha256:old", "text": "Tomaten gießen"},
	})
	var partial map[string]any
	_ = json.Unmarshal([]byte(changed.Stdout), &partial)
	translatedFile(t, changed.Stdout, "DE: ", file("partial.json"))
	data, _ := os.ReadFile(file("partial.json"))
	_ = json.Unmarshal(data, &partial)
	partial["segments"] = append(partial["segments"].([]any), map[string]any{"key": "title", "hash": "sha256:old", "text": "Tomaten richtig gießen"})
	writeJSONFile(t, file("partial.json"), partial)

	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
	}{
		{"status", site, []string{"status"}, 0},
		{"status-json", site, []string{"status", "--json"}, 0},
		{"coverage", site, []string{"coverage"}, 0},
		{"coverage-json", site, []string{"coverage", "--edition", "de", "--json"}, 0},
		{"coverage-by-type", site, []string{"coverage", "--by", "type", "--edition", "de"}, 0},
		{"segments-get", site, []string{"segments", "get", "40", "--edition", "de", "--only", "changed"}, 0},
		{"segments-get-json", site, []string{"segments", "get", "40", "--edition", "de", "--only", "changed", "--json"}, 0},
		{"segments-get-out", site, []string{"segments", "get", "50", "--edition", "de", "--out", file("guide.json")}, 0},
		{"segments-get-out-json", site, []string{"segments", "get", "50", "--edition", "de", "--out", file("guide.json"), "--json"}, 0},
		{"error-segments-get-missing-json", site, []string{"segments", "get", "999", "--edition", "de", "--json"}, 5},
		{"conflicts-list", site, []string{"conflicts", "list", "40", "--edition", "de"}, 0},
		{"conflicts-list-json", site, []string{"conflicts", "list", "40", "--edition", "de", "--json"}, 0},
		{"diff", site, []string{"diff", "40", "--edition", "de"}, 0},
		{"diff-json", site, []string{"diff", "40", "--edition", "de", "--json"}, 0},
		{"diff-all", site, []string{"diff", "44"}, 0},
		{"error-segments-apply-invalid", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("broken.json")}, 1},
		{"error-segments-apply-invalid-json", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("broken.json"), "--json"}, 1},
		{"error-segments-apply-rejected", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("stale.json")}, 1},
		{"error-segments-apply-rejected-json", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("stale.json"), "--json"}, 1},
		{"error-segments-apply-scope", readOnly, []string{"segments", "apply", "40", "--edition", "de", "--file", file("stale.json")}, 4},
		{"segments-apply-dry-run", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("done.json"), "--dry-run"}, 0},
		{"segments-apply-dry-run-json", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("done.json"), "--dry-run", "--json"}, 0},
		{"segments-apply", site, []string{"segments", "apply", "40", "--edition", "de", "--file", file("partial.json"), "--status", "publish"}, 0},
		{"conflicts-resolve-dry-run-json", site, []string{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep", "--dry-run", "--json"}, 0},
		{"conflicts-resolve", site, []string{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep"}, 0},
		{"error-conflicts-resolve-none-json", site, []string{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep", "--json"}, 5},
		{"diff-up-to-date", site, []string{"diff", "40", "--edition", "de"}, 0},
		{"mark-up-to-date-dry-run", site, []string{"mark-up-to-date", "12", "--edition", "de", "--dry-run"}, 0},
		{"mark-up-to-date", site, []string{"mark-up-to-date", "12", "--edition", "de"}, 0},
		{"mark-up-to-date-json", site, []string{"mark-up-to-date", "12", "--edition", "de", "--json"}, 0},
		{"error-mark-up-to-date-missing", site, []string{"mark-up-to-date", "21", "--edition", "es"}, 1},
		{"sync-dry-run", site, []string{"sync", "44", "--edition", "de", "--apply-pending", "--dry-run"}, 0},
		{"sync", site, []string{"sync", "44", "--edition", "de", "--apply-pending"}, 0},
		{"error-sync-no-pending-json", site, []string{"sync", "44", "--edition", "de", "--discard-pending", "--json"}, 1},
		{"translations-add-dry-run", site, []string{"translations", "add", "21", "--edition", "de", "--dry-run"}, 0},
		{"translations-add", site, []string{"translations", "add", "21", "--edition", "de"}, 0},
		{"translations-add-json", site, []string{"translations", "add", "22", "--edition", "es", "--publish", "--json"}, 0},
		{"error-translations-add-taken", site, []string{"translations", "add", "21", "--edition", "de"}, 1},
		{"status-after", site, []string{"status"}, 0},
		{"status-older", older, []string{"status"}, 0},
		{"status-older-json", older, []string{"status", "--json"}, 0},
		{"error-coverage-older", older, []string{"coverage"}, 5},
		{"error-segments-get-older-json", older, []string{"segments", "get", "40", "--edition", "de", "--json"}, 5},
		{"editions-create-dry-run-older", older, []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--dry-run"}, 0},
		{"error-scope-older", loggedIn(olderReadOnly.URL), []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--json"}, 4},
	}
	for _, step := range steps {
		res := run(t, step.env, step.args...)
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
		out = strings.ReplaceAll(out, olderReadOnly.URL, "http://older-fake-site.test")
		golden(t, step.golden+".txt", out)
	}
	if data, err := os.ReadFile(file("guide.json")); err != nil || !strings.Contains(string(data), `"format": "sitechorus.segments.v1"`) {
		t.Fatalf("--out wrote no document: %v", err)
	}
}

// TestMarkUpToDateListsPartsStillInTheOriginal records what a mark says
// about the parts that still have the original's text: a few, one of them
// long, and more than the site lists, on the dry run and the real call, and
// nothing extra from a plugin that does not count them.
func TestMarkUpToDateListsPartsStillInTheOriginal(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.EditPart(21, "blocks/1/p", "Read <1>the whole story</1> on the blog, with every step of the dough and the oven explained in detail.")
	older := fakesite.Start(t, fakesite.Options{Unbuilt: []string{fakesite.WorkIndexNow}})
	olderSite := loggedIn(older.URL)
	for _, setup := range []struct {
		env  env
		args []string
	}{
		{site, []string{"translations", "add", "21", "--edition", "de"}},
		{site, []string{"translations", "add", "50", "--edition", "de"}},
		{olderSite, []string{"translations", "add", "50", "--edition", "de"}},
	} {
		if res := run(t, setup.env, setup.args...); res.Exit != 0 {
			t.Fatalf("%v: exit %d\n%s", setup.args, res.Exit, res.Stderr)
		}
	}
	steps := []struct {
		golden string
		env    env
		args   []string
	}{
		{"mark-up-to-date-few-dry-run", site, []string{"mark-up-to-date", "21", "--edition", "de", "--dry-run"}},
		{"mark-up-to-date-few", site, []string{"mark-up-to-date", "21", "--edition", "de"}},
		{"mark-up-to-date-many-dry-run", site, []string{"mark-up-to-date", "50", "--edition", "de", "--dry-run"}},
		{"mark-up-to-date-many-dry-run-json", site, []string{"mark-up-to-date", "50", "--edition", "de", "--dry-run", "--json"}},
		{"mark-up-to-date-many", site, []string{"mark-up-to-date", "50", "--edition", "de"}},
		{"mark-up-to-date-older", olderSite, []string{"mark-up-to-date", "50", "--edition", "de"}},
	}
	for _, step := range steps {
		res := run(t, step.env, step.args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if strings.HasSuffix(step.golden, "-json") {
			answer := decodeObject(t, res.Stdout)
			same, _ := answer["same_as_original"].(map[string]any)
			if parts, _ := same["parts"].([]any); same["count"] != float64(231) || len(parts) != 20 {
				t.Fatalf("--json does not pass the site's same_as_original on: %v", same)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		out = strings.ReplaceAll(out, older.URL, "http://older-fake-site.test")
		golden(t, step.golden+".txt", out)
	}
}
