package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// partsFor fetches the parts of several originals and languages as one
// file, with every text translated.
func partsFor(t *testing.T, e env, ids, editions string) (path string, docs []any) {
	t.Helper()
	res := run(t, e, "segments", "get", ids, "--edition", editions, "--json")
	if res.Exit != 0 {
		t.Fatalf("segments get %s: %s", ids, res.Stderr)
	}
	bundle := decodeObject(t, res.Stdout)
	var file any = bundle
	docs, _ = bundle["documents"].([]any)
	if docs == nil {
		// One original in one language is a single document.
		docs = []any{bundle}
	}
	for _, d := range docs {
		for _, p := range d.(map[string]any)["segments"].([]any) {
			part := p.(map[string]any)
			if text, ok := part["text"].(string); ok {
				part["text"] = "DE: " + text
			}
		}
	}
	path = filepath.Join(t.TempDir(), "done.json")
	writeJSONFile(t, path, file)
	return path, docs
}

// segments get takes several originals as a comma list or as separate
// arguments, and fetches each original for each language in the order
// given: the originals first, then each original's languages.
func TestSegmentsGetSeveralOriginals(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, args := range [][]string{{"23,21"}, {"23", "21"}} {
		res := run(t, site, append(append([]string{"segments", "get"}, args...), "--edition", "de,es", "--json")...)
		if res.Exit != 0 {
			t.Fatalf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
		var order []string
		for _, d := range decodeObject(t, res.Stdout)["documents"].([]any) {
			doc := d.(map[string]any)
			order = append(order, jsonText(doc["object"].(map[string]any)["id"])+":"+doc["target_edition"].(string))
		}
		if strings.Join(order, " ") != "23:de 23:es 21:de 21:es" {
			t.Fatalf("%v: documents in the order %v", args, order)
		}
	}

	out := filepath.Join(t.TempDir(), "todo.json")
	res := run(t, site, "segments", "get", "23,21", "--edition", "de", "--out", out, "--json")
	if res.Exit != 0 {
		t.Fatalf("--out: %s", res.Stderr)
	}
	summary := decodeObject(t, res.Stdout)
	for i, want := range []float64{23, 21} {
		entry := summary["documents"].([]any)[i].(map[string]any)
		if entry["source_id"] != want || entry["target_edition"] != "de" || entry["batch_id"] == nil {
			t.Fatalf("summary entry %d: %v", i, entry)
		}
	}
	people := run(t, site, "segments", "get", "23,21", "--edition", "de", "--out", out)
	if !strings.Contains(people.Stdout, "Saved 2 documents to "+out+":\n  4 parts of \"Rye bread\" for German\n  4 parts of \"Plum cake\" for German\n") {
		t.Fatalf("for people:\n%s", people.Stdout)
	}
	tables := run(t, site, "segments", "get", "23,21", "--edition", "de")
	if !strings.Contains(tables.Stdout, "Post 23 in German (de)\n4 parts of \"Rye bread\" for German.") || !strings.Contains(tables.Stdout, "Post 21 in German (de)\n") {
		t.Fatalf("tables:\n%s", tables.Stdout)
	}

	// One original that cannot be fetched stops the command with its
	// error, and no file is written.
	for _, tc := range []struct {
		ids  string
		exit int
	}{{"21,999", 5}, {"21,13", 1}} {
		missing := filepath.Join(t.TempDir(), "never.json")
		res := run(t, site, "segments", "get", tc.ids, "--edition", "de", "--out", missing, "--json")
		if res.Exit != tc.exit || res.Stdout != "" {
			t.Fatalf("%s: exit %d, want %d\n%s%s", tc.ids, res.Exit, tc.exit, res.Stdout, res.Stderr)
		}
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("%s: a file was written", tc.ids)
		}
	}
	for _, bad := range [][]string{{"21,21"}, {"21", "x"}, {"21,"}} {
		if res := run(t, site, append(append([]string{"segments", "get"}, bad...), "--edition", "de")...); res.Exit != 1 {
			t.Errorf("%v: exit %d", bad, res.Exit)
		}
	}
}

// segments apply with several originals checks the file first: it must
// hold exactly one document for each original and language.
func TestSegmentsApplySeveralOriginalsChecksTheFile(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file, docs := partsFor(t, site, "21,23", "de")
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		docs []any
	}{
		{"a document missing", docs[:1]},
		{"a document twice", []any{docs[0], docs[0], docs[1]}},
		{"a document too many", append(append([]any{}, docs...), docs[0])},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "-")+".json")
		writeJSONFile(t, path, map[string]any{"documents": tc.docs})
		srv.Site.ResetRequests()
		res := run(t, site, "segments", "apply", "21,23", "--edition", "de", "--file", path, "--json")
		if res.Exit != 1 {
			t.Fatalf("%s: exit %d\n%s", tc.name, res.Exit, res.Stderr)
		}
		e := decodeObject(t, res.Stderr)
		if e["code"] != "cli_invalid_segments" || !strings.HasPrefix(e["error"].(string), "The command names post 21 in de and post 23 in de, but the file has documents for ") {
			t.Fatalf("%s: %v", tc.name, e)
		}
		if held := e["details"].(map[string]any)["documents"].([]any); len(held) != len(tc.docs) {
			t.Fatalf("%s: the error names %d of the file's %d documents", tc.name, len(held), len(tc.docs))
		}
		if n := len(srv.Site.RequestsFor("PUT", "/content/post/21/translations/de/segments")) + len(srv.Site.RequestsFor("PUT", "/content/post/23/translations/de/segments")); n != 0 {
			t.Fatalf("%s: %d parts were sent", tc.name, n)
		}
	}
	if res := run(t, site, "segments", "apply", "23,21", "--edition", "de", "--file", file, "--dry-run"); res.Exit != 0 {
		t.Fatalf("the same documents in another order: exit %d\n%s", res.Exit, res.Stderr)
	}
}

// Each original and language is applied on its own, under its own keys,
// and every result names its original and language, also the joined
// answer of a page sent in chunks, which keeps the site's next step.
func TestSegmentsApplySeveralOriginals(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file, _ := partsFor(t, site, "50,21", "de")
	srv.Site.ResetRequests()
	res := run(t, site, "segments", "apply", "50,21", "--edition", "de", "--file", file, "--idempotency-key", "batch", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	var keys []string
	for _, route := range []string{guideRoute, "/content/post/21/translations/de/segments"} {
		for _, r := range srv.Site.RequestsFor("PUT", route) {
			keys = append(keys, r.Header.Get("Idempotency-Key"))
		}
	}
	if strings.Join(keys, " ") != "batch:50:de:1 batch:50:de:2 batch:21:de:1" {
		t.Fatalf("keys %v", keys)
	}
	results := decodeObject(t, res.Stdout)["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("results %v", results)
	}
	chunked, single := results[0].(map[string]any), results[1].(map[string]any)
	if chunked["source_id"] != float64(50) || chunked["edition"] != "de" || chunked["chunks"] != float64(2) || single["source_id"] != float64(21) || single["edition"] != "de" {
		t.Fatalf("results name %v:%v and %v:%v", chunked["source_id"], chunked["edition"], single["source_id"], single["edition"])
	}
	// The first chunk created the German draft, so its next step says how
	// to publish it; the second chunk has none, and the joined answer keeps
	// the first.
	next, _ := chunked["next_step"].(map[string]any)
	if next == nil || !strings.HasPrefix(next["text"].(string), "Visitors do not see drafts.") || next["api"] == nil {
		t.Fatalf("joined next step %v", chunked["next_step"])
	}
	if single["next_step"] == nil {
		t.Fatalf("the single answer lost its next step: %v", single)
	}

	// People get each original and language with the plugin's summary of
	// what was done (a page sent in chunks chunk by chunk), its status and
	// its next step.
	srv2 := fakesite.Start(t, fakesite.Options{})
	site2 := loggedIn(srv2.URL)
	file2, _ := partsFor(t, site2, "50,21", "de")
	people := run(t, site2, "segments", "apply", "50,21", "--edition", "de", "--file", file2)
	want := "\"Complete garden guide\" in German (de):\n" +
		"Created a German draft of \"Complete garden guide\" and linked it as its translation.\nApplied 200 parts.\nApplied 32 parts.\nStatus: draft.\n" +
		"Next: Visitors do not see drafts. To publish it, send the same parts again with the status \"publish\" (on the command line: the same command with --status publish).\n\n" +
		"\"Plum cake\" in German (de):\nCreated a German draft of \"Plum cake\" and linked it as its translation.\nApplied 4 parts.\nStatus: draft.\nNext: "
	if people.Exit != 0 || !strings.HasPrefix(people.Stdout, want) {
		t.Fatalf("for people:\n%s\nwant prefix:\n%s", people.Stdout, want)
	}
}

// A chunked apply of one original keeps the first next step of its chunks,
// in --json and for people, and its joined answer names the original and
// the language.
func TestSegmentsApplyChunksKeepTheNextStep(t *testing.T) {
	for _, mode := range []string{"json", "people"} {
		srv := fakesite.Start(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		file := guideFile(t, site, func(int) bool { return false })
		args := []string{"segments", "apply", "50", "--edition", "de", "--file", file}
		if mode == "json" {
			args = append(args, "--json")
		}
		res := run(t, site, args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d %s", mode, res.Exit, res.Stderr)
		}
		if mode == "people" {
			if !strings.HasSuffix(res.Stdout, "Status: draft.\nNext: Visitors do not see drafts. To publish it, send the same parts again with the status \"publish\" (on the command line: the same command with --status publish).\n") {
				t.Fatalf("for people:\n%s", res.Stdout)
			}
			continue
		}
		joined := decodeObject(t, res.Stdout)
		next, _ := joined["next_step"].(map[string]any)
		if joined["chunks"] != float64(2) || joined["source_id"] != float64(50) || joined["edition"] != "de" || next == nil || next["text"] == nil {
			t.Fatalf("joined answer: %v", joined)
		}
	}
}

// With several originals, rejected parts stay in their entry's result and
// the next entry follows; the command exits 1 with every entry in
// details.results.
func TestSegmentsApplySeveralOriginalsRecordsRejectedParts(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	_, docs := partsFor(t, site, "21,23", "de")
	for _, p := range docs[0].(map[string]any)["segments"].([]any) {
		p.(map[string]any)["hash"] = "sha256:stale"
	}
	path := filepath.Join(t.TempDir(), "stale.json")
	writeJSONFile(t, path, map[string]any{"documents": docs})
	res := run(t, site, "segments", "apply", "21,23", "--edition", "de", "--file", path, "--json")
	if res.Exit != 1 || res.Stdout != "" {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
	e := decodeObject(t, res.Stderr)
	details := e["details"].(map[string]any)
	results := details["results"].([]any)
	first, second := results[0].(map[string]any), results[1].(map[string]any)
	if e["code"] != "sitechorus_segments_rejected" || len(results) != 2 || first["source_id"] != float64(21) || len(first["rejected"].([]any)) != 4 ||
		second["source_id"] != float64(23) || len(second["applied"].([]any)) != 4 {
		t.Fatalf("error %v", e)
	}
	if entries := details["rejected_entries"].([]any); len(entries) != 1 || entries[0].(map[string]any)["source_id"] != float64(21) {
		t.Fatalf("rejected entries %v", details["rejected_entries"])
	}
}

// Any other failure stops at once and lists what was applied by original
// and language; one original keeps today's list by language.
func TestSegmentsApplySeveralOriginalsStopsOnAFailure(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file, _ := partsFor(t, site, "21,23", "de")
	srv.Site.QueueFaults("PUT", "/content/post/23/translations/de/segments", fakesite.Fault{Status: 403, Code: "sitechorus_forbidden", Message: "You may not change this post."})
	res := run(t, site, "segments", "apply", "21,23", "--edition", "de", "--file", file, "--json")
	if res.Exit != 4 {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}
	before := decodeObject(t, res.Stderr)["details"].(map[string]any)["applied_before_failure"].(map[string]any)
	if applied := before["21"].(map[string]any)["de"].([]any); len(applied) != 4 {
		t.Fatalf("applied before the failure: %v", before)
	}
	if applied := before["23"].(map[string]any)["de"].([]any); len(applied) != 0 {
		t.Fatalf("the failed original: %v", before)
	}

	// One original in several languages keeps its keys and its list by
	// language.
	srv = fakesite.Start(t, fakesite.Options{})
	site = loggedIn(srv.URL)
	file, _ = partsFor(t, site, "21", "de,es")
	srv.Site.QueueFaults("PUT", "/content/post/21/translations/es/segments", fakesite.Fault{Status: 403, Code: "sitechorus_forbidden", Message: "You may not change this post."})
	res = run(t, site, "segments", "apply", "21", "--edition", "de,es", "--file", file, "--idempotency-key", "plum", "--json")
	if res.Exit != 4 {
		t.Fatalf("one original: exit %d\n%s", res.Exit, res.Stderr)
	}
	before = decodeObject(t, res.Stderr)["details"].(map[string]any)["applied_before_failure"].(map[string]any)
	if applied, ok := before["de"].([]any); !ok || len(applied) != 4 {
		t.Fatalf("one original's list: %v", before)
	}
	if key := srv.Site.RequestsFor("PUT", "/content/post/21/translations/de/segments")[0].Header.Get("Idempotency-Key"); key != "plum:de:1" {
		t.Fatalf("one original's key %q", key)
	}
}

// jsonText writes a JSON number as text: 23.
func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
