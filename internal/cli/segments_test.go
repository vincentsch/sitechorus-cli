package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

const guideRoute = "/content/post/50/translations/de/segments"

// sentParts reads the bodies of the PUT requests for a route.
func sentParts(t *testing.T, site *fakesite.Site, route string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, r := range site.RequestsFor("PUT", route) {
		var body map[string]any
		if err := json.Unmarshal(r.Body, &body); err != nil {
			t.Fatalf("PUT body: %v", err)
		}
		out = append(out, body)
	}
	return out
}

// guideFile writes the parts of post 50 as a file: each text translated,
// and the hash replaced with a stale one where stale says so.
func guideFile(t *testing.T, e env, stale func(i int) bool) string {
	t.Helper()
	res := run(t, e, "segments", "get", "50", "--edition", "de", "--json")
	if res.Exit != 0 {
		t.Fatalf("segments get: %s", res.Stderr)
	}
	var doc map[string]any
	_ = json.Unmarshal([]byte(res.Stdout), &doc)
	for i, s := range doc["segments"].([]any) {
		part := s.(map[string]any)
		part["text"] = "DE: " + part["text"].(string)
		if stale(i) {
			part["hash"] = "sha256:stale"
		}
	}
	path := filepath.Join(t.TempDir(), "guide.json")
	writeJSONFile(t, path, doc)
	return path
}

func decodeObject(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("not a JSON object: %v\n%s", err, s)
	}
	return v
}

func TestSegmentsGetJoinsPages(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	res := run(t, loggedIn(srv.URL), "segments", "get", "50", "--edition", "de", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	doc := decodeObject(t, res.Stdout)
	if n := len(doc["segments"].([]any)); n != 232 {
		t.Fatalf("%d parts, want 232 (231 parts and the slug)", n)
	}
	if doc["next_cursor"] != nil || doc["batch_id"] == "" || doc["source_fingerprint"] == "" {
		t.Fatalf("joined document: batch %v, fingerprint %v, cursor %v", doc["batch_id"], doc["source_fingerprint"], doc["next_cursor"])
	}
	pages := srv.Site.RequestsFor("GET", "/content/post/50/segments")
	if len(pages) != 2 || pages[1].Query.Get("cursor") == "" {
		t.Fatalf("%d page requests", len(pages))
	}
}

// When the original changes between pages, the command stops with the
// plugin's answer and its next step, and fetches nothing more.
func TestSegmentsGetStopsWhenTheOriginalChanges(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	pages := 0
	srv.Site.BeforeAnswer(func(r fakesite.Request) {
		if r.Route == "/content/post/50/segments" {
			if pages++; pages == 2 {
				srv.Site.EditPart(50, "blocks/5/p", "Step 6, rewritten.")
			}
		}
	})
	res := run(t, loggedIn(srv.URL), "segments", "get", "50", "--edition", "de", "--json")
	if res.Exit != 1 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stdout)
	}
	e := decodeObject(t, res.Stderr)
	next, _ := e["next_step"].(map[string]any)
	if e["code"] != "sitechorus_source_changed" || !strings.Contains(fmt.Sprint(next["cli"]), "sitechorus segments get 50 --edition de") {
		t.Fatalf("error: %s", res.Stderr)
	}
	if n := len(srv.Site.RequestsFor("GET", "/content/post/50/segments")); n != 2 {
		t.Fatalf("%d page requests, want 2 and no retry", n)
	}
}

func TestSegmentsApplyFileForms(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()

	// The API's own form, as a plain list: only key, hash, text and
	// target_hash are sent, with the batch of the parts just read; no
	// fingerprint is made up.
	hash := partHash(t, site, "21", "de", "title")
	list := filepath.Join(dir, "list.json")
	writeJSONFile(t, list, []any{map[string]any{"key": "title", "hash": hash, "text": "Pflaumenkuchen", "note": "ignored"}})
	if res := run(t, site, "segments", "apply", "21", "--edition", "de", "--file", list); res.Exit != 0 {
		t.Fatalf("plain list: exit %d: %s", res.Exit, res.Stderr)
	}
	bodies := sentParts(t, srv.Site, "/content/post/21/translations/de/segments")
	current := decodeObject(t, run(t, site, "segments", "get", "21", "--edition", "de", "--json").Stdout)
	if len(bodies) != 1 || bodies[0]["batch_id"] == nil || bodies[0]["batch_id"] != current["batch_id"] || bodies[0]["source_fingerprint"] != nil {
		t.Fatalf("plain list sent %v", bodies)
	}
	entry := bodies[0]["segments"].([]any)[0].(map[string]any)
	if len(entry) != 3 || entry["key"] != "title" || entry["hash"] != hash || entry["text"] != "Pflaumenkuchen" {
		t.Fatalf("entry %v", entry)
	}

	// The segments get document: its batch and fingerprint go along, and a
	// part marked locked is left out with a note.
	res := run(t, site, "segments", "get", "42", "--edition", "de", "--json")
	doc := filepath.Join(dir, "doc.json")
	translatedFile(t, res.Stdout, "DE: ", doc)
	res = run(t, site, "segments", "apply", "42", "--edition", "de", "--file", doc)
	if res.Exit != 0 || !strings.Contains(res.Stderr, "Left out 1 part marked locked: it needs a decision.") {
		t.Fatalf("document form: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	bodies = sentParts(t, srv.Site, "/content/post/42/translations/de/segments")
	if len(bodies) != 1 || bodies[0]["batch_id"] == nil || bodies[0]["source_fingerprint"] == nil {
		t.Fatalf("document form sent %v", bodies)
	}
	for _, s := range bodies[0]["segments"].([]any) {
		part := s.(map[string]any)
		if part["key"] == "blocks/1/p" {
			t.Fatal("the locked part was sent")
		}
		if _, ok := part["target_hash"]; !ok {
			t.Fatalf("the part's target_hash was not sent: %v", part)
		}
	}

	// Standard input works too.
	res = runWith(t, site, `[{"key": "title", "hash": "`+hash+`", "text": "Zwetschgenkuchen"}]`, "segments", "apply", "21", "--edition", "de", "--file", "-", "--json")
	if res.Exit != 0 {
		t.Fatalf("stdin: exit %d: %s", res.Exit, res.Stderr)
	}

	for _, bad := range []string{`{"items": []}`, `not json`} {
		res := runWith(t, site, bad, "segments", "apply", "21", "--edition", "de", "--file", "-", "--json")
		if res.Exit != 1 || decodeObject(t, res.Stderr)["code"] != "cli_invalid_segments" {
			t.Fatalf("%s: exit %d %s", bad, res.Exit, res.Stderr)
		}
	}
}

// The local check lists every problem at once and sends no write; parts
// with an older hash are not checked locally but left to the plugin.
func TestSegmentsApplyChecksLocallyFirst(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	p1 := partHash(t, site, "40", "de", "blocks/1/p")
	seo := partHash(t, site, "40", "de", "meta/seo_title")
	broken := filepath.Join(dir, "broken.json")
	writeJSONFile(t, broken, []any{
		map[string]any{"key": "blocks/1/p", "hash": p1, "text": "Gieße <1>früh</1> und <1>oft</1>."},
		map[string]any{"key": "meta/seo_title", "hash": seo, "text": strings.Repeat("ä", 61)},
		map[string]any{"key": "meta/seo_title", "hash": seo, "text": "Doppelt"},
		map[string]any{"key": "blocks/88/p", "hash": "sha256:x", "text": "Neu"},
		map[string]any{"hash": "sha256:x", "text": "Ohne Schlüssel"},
	})
	res := run(t, site, "segments", "apply", "40", "--edition", "de", "--file", broken, "--json")
	if res.Exit != 1 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	errs := decodeObject(t, res.Stderr)["details"].(map[string]any)["errors"].([]any)
	var codes []string
	for _, e := range errs {
		codes = append(codes, fmt.Sprint(e.(map[string]any)["index"], " ", e.(map[string]any)["code"]))
	}
	want := "1 sitechorus_placeholder_mismatch,2 sitechorus_text_too_long,3 sitechorus_invalid_segments,4 sitechorus_unknown_segment,5 sitechorus_invalid_segments"
	if strings.Join(codes, ",") != want {
		t.Fatalf("errors %v", codes)
	}
	if n := len(srv.Site.RequestsFor("PUT", "/content/post/40/translations/de/segments")); n != 0 {
		t.Fatalf("%d writes sent after a failed check", n)
	}

	// A part with an older hash goes to the plugin, even with broken
	// markers, and the plugin answers with the current hash.
	stale := filepath.Join(dir, "stale.json")
	writeJSONFile(t, stale, []any{
		map[string]any{"key": "blocks/1/p", "hash": "sha256:older", "text": "Gieße </1> früh"},
		map[string]any{"key": "blocks/4/p", "hash": partHash(t, site, "40", "de", "blocks/4/p"), "text": "Mulch hält den Boden feucht."},
	})
	res = run(t, site, "segments", "apply", "40", "--edition", "de", "--file", stale, "--json")
	if res.Exit != 0 {
		t.Fatalf("stale part: exit %d: %s", res.Exit, res.Stderr)
	}
	out := decodeObject(t, res.Stdout)
	rejected := out["rejected"].([]any)[0].(map[string]any)
	if rejected["key"] != "blocks/1/p" || rejected["code"] != "sitechorus_source_changed" || rejected["current_hash"] != p1 {
		t.Fatalf("rejected %v", rejected)
	}
	if fmt.Sprint(out["applied"]) != "[blocks/4/p]" {
		t.Fatalf("applied %v", out["applied"])
	}
}

func TestSegmentsApplyChunks(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file := guideFile(t, site, func(int) bool { return false })
	srv.Site.ResetRequests()
	res := run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--idempotency-key", "guide-de", "--status", "publish", "--json", "--include-meta")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	puts := srv.Site.RequestsFor("PUT", guideRoute)
	if len(puts) != 2 || puts[0].Header.Get("Idempotency-Key") != "guide-de:1" || puts[1].Header.Get("Idempotency-Key") != "guide-de:2" {
		t.Fatalf("%d writes with keys %q", len(puts), []string{puts[0].Header.Get("Idempotency-Key")})
	}
	bodies := sentParts(t, srv.Site, guideRoute)
	for i, b := range bodies {
		if b["batch_id"] == nil || b["source_fingerprint"] == nil || b["status"] != "publish" {
			t.Fatalf("chunk %d body %v", i+1, b)
		}
	}
	if len(bodies[0]["segments"].([]any)) != 200 || len(bodies[1]["segments"].([]any)) != 32 {
		t.Fatal("chunks are not 200 and 32 parts")
	}
	out := decodeObject(t, res.Stdout)
	data, meta := out["data"].(map[string]any), out["meta"].(map[string]any)
	if data["chunks"] != float64(2) || len(data["applied"].([]any)) != 232 || data["status"] != "up_to_date" || data["translation"] == nil {
		t.Fatalf("joined result: %v", data)
	}
	// Every API request is reported; the anonymous discovery probe that
	// finds the API root is not one.
	api := 0
	for _, r := range srv.Site.Requests() {
		if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			api++
		}
	}
	ids, _ := meta["request_ids"].([]any)
	if len(ids) != api || len(ids) != 5 {
		t.Fatalf("request_ids %v for %d API requests", ids, api)
	}
	if res := run(t, site, "content", "show", "50", "--json"); !strings.Contains(res.Stdout, `"status": "up_to_date"`) {
		t.Fatalf("post 50 after the run:\n%s", res.Stdout)
	}
}

func TestSegmentsApplyRejectedChunks(t *testing.T) {
	for _, tc := range []struct {
		name            string
		stale           func(i int) bool
		exit            int
		applied, reject int
	}{
		{"first chunk rejected, second applied", func(i int) bool { return i < 200 }, 0, 32, 200},
		{"first chunk applied, second rejected", func(i int) bool { return i >= 200 }, 0, 200, 32},
		{"every chunk rejected", func(int) bool { return true }, 1, 0, 232},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakesite.Start(t, fakesite.Options{})
			site := loggedIn(srv.URL)
			file := guideFile(t, site, tc.stale)
			res := run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--json")
			if res.Exit != tc.exit {
				t.Fatalf("exit %d: %s %s", res.Exit, res.Stdout, res.Stderr)
			}
			if n := len(srv.Site.RequestsFor("PUT", guideRoute)); n != 2 {
				t.Fatalf("%d writes, want both chunks sent", n)
			}
			result := decodeObject(t, res.Stdout+res.Stderr)
			if tc.exit != 0 {
				if result["code"] != "sitechorus_segments_rejected" {
					t.Fatalf("error %v", result)
				}
				result = result["details"].(map[string]any)
			}
			if len(result["applied"].([]any)) != tc.applied || len(result["rejected"].([]any)) != tc.reject {
				t.Fatalf("applied %d, rejected %d", len(result["applied"].([]any)), len(result["rejected"].([]any)))
			}
		})
	}
}

// A failure other than rejected parts stops the run and reports what the
// earlier chunks applied; it is never reported as a success.
func TestSegmentsApplyStopsOnANetworkFailure(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file := guideFile(t, site, func(int) bool { return false })
	puts := 0
	srv.Site.BeforeAnswer(func(r fakesite.Request) {
		if r.Method == "PUT" {
			if puts++; puts == 2 {
				// Go's transport may re-send a PUT once on a dropped
				// connection, so drop more often than the client retries.
				drops := make([]fakesite.Fault, 8)
				for i := range drops {
					drops[i] = fakesite.Fault{Drop: true}
				}
				srv.Site.QueueFaults("PUT", guideRoute, drops...)
			}
		}
	})
	res := run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--json")
	if res.Exit != 2 || res.Stdout != "" {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
	e := decodeObject(t, res.Stderr)
	before := e["details"].(map[string]any)["applied_before_failure"].([]any)
	if e["code"] != "cli_network_error" || len(before) != 200 {
		t.Fatalf("error %v", e)
	}
	sent := srv.Site.RequestsFor("PUT", guideRoute)
	if len(sent) < 4 {
		t.Fatalf("%d writes; the second chunk was not retried", len(sent))
	}
	for _, r := range sent[2:] {
		if r.Header.Get("Idempotency-Key") != sent[1].Header.Get("Idempotency-Key") {
			t.Fatal("a retry of the second chunk used another idempotency key")
		}
	}
	first := sentParts(t, srv.Site, guideRoute)[0]["segments"].([]any)
	if first[1].(map[string]any)["key"] != "slug" {
		t.Fatalf("the first chunk did not carry the slug: %v", first[1])
	}

	// The first chunk created the translation, so the site no longer offers
	// the slug. Running the same command again leaves it out and finishes.
	srv.Site.BeforeAnswer(nil)
	srv.Site.ClearFaults()
	srv.Site.ResetRequests()
	res = run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--status", "publish")
	if res.Exit != 0 || !strings.Contains(res.Stderr, "Left out slug: it is only set when the translation is created, and it exists now.") ||
		res.Stdout != "Applied 199 parts.\nApplied 32 parts.\nStatus: up to date.\n" {
		t.Fatalf("retry: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	for _, body := range sentParts(t, srv.Site, guideRoute) {
		for _, part := range body["segments"].([]any) {
			if part.(map[string]any)["key"] == "slug" {
				t.Fatal("the retry sent the slug again")
			}
		}
	}
}

// --include-meta lists the request ID of every attempt, retries included.
func TestRequestIDsOfRetriesInMeta(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	srv.Site.QueueFaults("GET", "/editions/de", fakesite.Fault{Status: 503, Raw: "busy"})
	res := run(t, loggedIn(srv.URL), "api", "get", "/editions/de", "--json", "--include-meta")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	meta := decodeObject(t, res.Stdout)["meta"].(map[string]any)
	ids, _ := meta["request_ids"].([]any)
	if len(ids) != 2 || ids[0] == ids[1] || meta["retry"].(map[string]any)["attempts"] != float64(2) {
		t.Fatalf("meta %v", meta)
	}
}

// Updates without text parts send exactly one request with an empty list
// and the file's fingerprint.
func TestSegmentsApplyStructureOnly(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	route := "/content/post/42/translations/de/segments"
	fetch := func(name string) string {
		res := run(t, site, "segments", "get", "42", "--edition", "de", "--only", "changed", "--json")
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(res.Stdout), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	apply := func(path string) map[string]any {
		t.Helper()
		srv.Site.ResetRequests()
		res := run(t, site, "segments", "apply", "42", "--edition", "de", "--file", path, "--json")
		if res.Exit != 0 {
			t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
		}
		bodies := sentParts(t, srv.Site, route)
		if len(bodies) != 1 || len(bodies[0]["segments"].([]any)) != 0 || bodies[0]["source_fingerprint"] == nil {
			t.Fatalf("sent %v", bodies)
		}
		return decodeObject(t, res.Stdout)
	}

	if r := apply(fetch("noop.json")); r["structure"] != "none" || r["status"] != "up_to_date" {
		t.Fatalf("no-op: %v", r)
	}
	srv.Site.RemovePart(42, "blocks/0/p")
	if r := apply(fetch("removed.json")); r["structure"] != "applied" || r["status"] != "up_to_date" {
		t.Fatalf("deletion only: %v", r)
	}
	srv.Site.EditPart(42, "blocks/2/p", "Water well afterwards.")
	if res := run(t, site, "mark-up-to-date", "42", "--edition", "de"); res.Exit != 0 {
		t.Fatal(res.Stderr)
	}
	srv.Site.MovePart(42, "blocks/2/p", 1)
	if r := apply(fetch("moved.json")); r["structure"] != "applied" || r["status"] != "up_to_date" {
		t.Fatalf("movement only: %v", r)
	}
	srv.Site.MovePart(42, "title", 2)
	stale := fetch("stale.json")
	srv.Site.MovePart(42, "title", 0)
	res := run(t, site, "segments", "apply", "42", "--edition", "de", "--file", stale)
	if res.Exit != 0 || !strings.Contains(res.Stdout, "What was removed, moved or changed outside the texts was not applied, because the original changed since you fetched its parts.") {
		t.Fatalf("stale fingerprint: exit %d\n%s", res.Exit, res.Stdout)
	}
}

// A real apply prints what the plugin says it did, without the dry run's
// heading, then the status, which the plugin's sentences do not name.
// --json is the plugin's answer as it came. An older plugin sends no
// summary on the real call, and the CLI says what was updated itself.
func TestSegmentsApplySaysWhatTheRealCallDid(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file := filepath.Join(t.TempDir(), "done.json")
	translatedFile(t, run(t, site, "segments", "get", "23", "--edition", "de", "--json").Stdout, "DE: ", file)
	args := []string{"segments", "apply", "23", "--edition", "de", "--file", file, "--status", "publish"}

	dry := run(t, site, append(args, "--dry-run")...)
	if dry.Exit != 0 || !strings.HasPrefix(dry.Stdout, "Dry run. The site would:\nCreate a published German translation of \"Rye bread\".\n") {
		t.Fatalf("dry run: exit %d\n%s", dry.Exit, dry.Stdout)
	}
	res := run(t, site, args...)
	lines := strings.Split(strings.TrimSuffix(res.Stdout, "\n"), "\n")
	if res.Exit != 0 || len(lines) != 3 || lines[0] != "Created a published German translation of \"Rye bread\"." ||
		!regexp.MustCompile(`^Applied \d+ parts\.$`).MatchString(lines[1]) || lines[2] != "Status: up to date." {
		t.Fatalf("real call: exit %d\n%s", res.Exit, res.Stdout)
	}
	if strings.Contains(res.Stdout, "Dry run") || strings.Contains(res.Stdout, "Updated ") {
		t.Fatalf("the real call reads like a dry run or the CLI's own line:\n%s", res.Stdout)
	}

	// The same parts again change nothing, and --json carries the plugin's
	// own summary.
	again := run(t, site, append(args, "--json")...)
	summary, _ := decodeObject(t, again.Stdout)["summary"].([]any)
	if again.Exit != 0 || len(summary) != 1 || !strings.HasPrefix(summary[0].(string), "Applied ") {
		t.Fatalf("--json summary %v\n%s", summary, again.Stdout)
	}

	// An older plugin's real answer without a summary.
	srv.Site.QueueFaults("PUT", "/content/post/23/translations/de/segments", fakesite.Fault{Status: 200, Raw: `{"action":"apply_segments","dry_run":false,"changed":true,` +
		`"created":false,"source_id":23,"edition":"de","applied":["title"],"skipped":[],"rejected":[],"structure":"none",` +
		`"structure_changes":{"removed":0,"moved":0},"status":"up_to_date","needs_update":false,"translation":null,"next_step":null}`})
	older := run(t, site, args...)
	if older.Exit != 0 || older.Stdout != "Updated \"Rye bread\" in German: 1 part changed. Status: up to date.\n" {
		t.Fatalf("without a summary: exit %d\n%s", older.Exit, older.Stdout)
	}
}

func TestSegmentsApplyMultiChunkDryRun(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file := guideFile(t, site, func(int) bool { return false })
	res := run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--dry-run", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
	}
	out := decodeObject(t, res.Stdout)
	for _, gone := range []string{"status", "needs_update", "translation"} {
		if _, ok := out[gone]; ok {
			t.Fatalf("a dry run over chunks reports %s", gone)
		}
	}
	if out["dry_run"] != true || len(out["summary"].([]any)) != 4 || len(out["applied"].([]any)) != 232 {
		t.Fatalf("dry run %v", out)
	}
	res = run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--dry-run")
	if !strings.Contains(res.Stdout, "The final status is known only after the real run.") || !strings.Contains(res.Stderr, "Nothing was changed.") {
		t.Fatalf("human dry run:\n%s\n%s", res.Stdout, res.Stderr)
	}
	if res := run(t, site, "content", "show", "50", "--json"); !strings.Contains(res.Stdout, `"de": {`) || strings.Contains(res.Stdout, `"status": "up_to_date"`) {
		t.Fatalf("the dry run changed the site:\n%s", res.Stdout)
	}
}

// The feature check: a false flag stops before any request, a missing flag
// tries the route, and only "no such route" means the feature is missing.
func TestFeatureCheck(t *testing.T) {
	off := fakesite.Start(t, fakesite.Options{Features: map[string]any{"segments": false}})
	res := run(t, loggedIn(off.URL), "segments", "get", "40", "--edition", "de", "--json")
	if res.Exit != 5 || decodeObject(t, res.Stderr)["code"] != "cli_feature_unavailable" {
		t.Fatalf("false flag: exit %d %s", res.Exit, res.Stderr)
	}
	if n := len(off.Site.RequestsFor("GET", "/content/post/40/segments")); n != 0 {
		t.Fatalf("a request was made despite the false flag")
	}

	unflagged := fakesite.Start(t, fakesite.Options{Features: map[string]any{"segments": nil}})
	if res := run(t, loggedIn(unflagged.URL), "segments", "get", "40", "--edition", "de", "--json"); res.Exit != 0 {
		t.Fatalf("missing flag: exit %d %s", res.Exit, res.Stderr)
	}

	srv := fakesite.Start(t, fakesite.Options{})
	older := loggedIn(srv.MountURL(fakesite.MountOlder))
	dir := t.TempDir()
	file := filepath.Join(dir, "parts.json")
	writeJSONFile(t, file, []any{})
	for _, args := range [][]string{
		{"coverage"},
		{"segments", "get", "40", "--edition", "de"},
		{"segments", "apply", "40", "--edition", "de", "--file", file},
		{"diff", "40"},
		{"sync", "44", "--edition", "de", "--apply-pending"},
		{"mark-up-to-date", "12", "--edition", "de"},
		{"conflicts", "list", "40", "--edition", "de"},
		{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep"},
	} {
		res := run(t, older, append(args, "--json")...)
		if res.Exit != 5 || !strings.Contains(res.Stderr, "This site's SiteChorus (0.1.0) cannot") || !strings.Contains(res.Stderr, "Update the plugin to use this command.") {
			t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
	if res := run(t, older, "status", "--json"); res.Exit != 0 || decodeObject(t, res.Stdout)["coverage_available"] != false {
		t.Fatalf("status on an older site: exit %d %s", res.Exit, res.Stdout)
	}

	// A missing object and a missing permission keep their own answers.
	if res := run(t, loggedIn(srv.URL), "diff", "999", "--json"); res.Exit != 5 || decodeObject(t, res.Stderr)["code"] != "sitechorus_object_not_found" {
		t.Fatalf("missing object: exit %d %s", res.Exit, res.Stderr)
	}
	readOnly := loggedIn(srv.MountURL(fakesite.MountReadOnly))
	if res := run(t, readOnly, "mark-up-to-date", "12", "--edition", "de", "--json"); res.Exit != 4 || decodeObject(t, res.Stderr)["code"] != "sitechorus_insufficient_scope" {
		t.Fatalf("missing permission: exit %d %s", res.Exit, res.Stderr)
	}
}

// status reads discovery with the login, so hidden editions appear.
func TestStatusShowsHiddenEditions(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	anonymous, err := http.Get(srv.URL + "/wp-json/sitechorus/v1/")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Editions []struct{ ID string } `json:"editions"`
	}
	_ = json.NewDecoder(anonymous.Body).Decode(&doc)
	anonymous.Body.Close()
	for _, e := range doc.Editions {
		if e.ID == "es" {
			t.Fatal("the anonymous discovery document lists the hidden edition")
		}
	}
	srv.Site.ResetRequests()
	res := run(t, loggedIn(srv.URL), "status", "--json")
	if res.Exit != 0 || !strings.Contains(res.Stdout, `"id": "es"`) {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
	reads := srv.Site.RequestsFor("GET", "/")
	last := reads[len(reads)-1]
	if !strings.HasPrefix(last.Header.Get("Authorization"), "Bearer ") {
		t.Fatalf("discovery was read without the login: %q", last.Header.Get("Authorization"))
	}
}

// The plugin sends one coverage row per edition and kind (posts, then
// terms). status adds them up per edition instead of keeping the last row,
// so an edition's content is not hidden behind its terms.
func TestStatusAddsUpCoverageRowsPerEdition(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	row := func(edition, kind string, total, upToDate, missing, words int) string {
		return fmt.Sprintf(`{"edition":%q,"kind":%q,"type":null,"total":%d,"up_to_date":%d,"outdated":0,"missing":%d,"draft":0,"unknown_baseline":0,"needs_update":%d,"conflicts":0,"words_to_translate":%d,"words_outdated":0}`,
			edition, kind, total, upToDate, missing, missing, words)
	}
	srv.Site.QueueFaults("GET", "/coverage", fakesite.Fault{Status: 200, Raw: `{"by":"edition","items":[` +
		row("de", "post", 32, 30, 2, 40) + "," + row("de", "term", 6, 5, 1, 1) + "," +
		row("es", "post", 32, 1, 31, 925) + "," + row("es", "term", 6, 0, 6, 6) + `]}`})
	res := run(t, loggedIn(srv.URL), "status", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	var got struct {
		Editions []struct {
			ID       string         `json:"id"`
			Coverage map[string]any `json:"coverage"`
		} `json:"editions"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string][4]float64{"de": {38, 35, 3, 41}, "es": {38, 1, 37, 931}}
	for _, e := range got.Editions {
		w, ok := want[e.ID]
		if !ok {
			continue
		}
		c := e.Coverage
		if c["total"] != w[0] || c["up_to_date"] != w[1] || c["missing"] != w[2] || c["words_to_translate"] != w[3] || c["edition"] != e.ID {
			t.Errorf("%s coverage %v, want total, up to date, missing and words %v", e.ID, c, w)
		}
		if _, has := c["kind"]; has {
			t.Errorf("%s coverage keeps one row's kind: %v", e.ID, c)
		}
		delete(want, e.ID)
	}
	if len(want) > 0 {
		t.Fatalf("editions without coverage: %v\n%s", want, res.Stdout)
	}
}

func TestIdempotencyKeyOnRemoteWrites(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--idempotency-key", "add-french")
	if res.Exit != 0 {
		t.Fatal(res.Stderr)
	}
	if got := srv.Site.RequestsFor("POST", "/editions")[0].Header.Get("Idempotency-Key"); got != "add-french" {
		t.Fatalf("key %q", got)
	}
	again := run(t, site, "editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--idempotency-key", "add-french")
	if again.Exit != 0 || !strings.Contains(again.Stderr, "This was already done") {
		t.Fatalf("replay: exit %d %s", again.Exit, again.Stderr)
	}
	if res := run(t, site, "editions", "launch", "fr", "--idempotency-key", "with space"); res.Exit != 1 {
		t.Fatalf("a bad key was accepted: %s", res.Stderr)
	}
	for _, args := range [][]string{
		{"sites", "use", "x", "--idempotency-key", "k"},
		{"login", srv.URL, "--idempotency-key", "k"},
		{"logout", "--idempotency-key", "k"},
		{"auth", "token", "create", "--name", "x", "--idempotency-key", "k"},
	} {
		if res := run(t, site, args...); res.Exit != 1 || !strings.Contains(res.Stderr, " has no --idempotency-key flag.") {
			t.Errorf("%v accepts --idempotency-key: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
}

func TestContentListNewStatuses(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	res := run(t, loggedIn(srv.URL), "content", "list", "--edition", "de", "--status", "up_to_date")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "Pruning roses") || strings.Contains(res.Stdout, "Watering tomatoes") {
		t.Fatalf("up_to_date: %s %s", res.Stdout, res.Stderr)
	}
	res = run(t, loggedIn(srv.URL), "content", "list", "--edition", "de", "--status", "outdated")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "Watering tomatoes") {
		t.Fatalf("outdated: %s %s", res.Stdout, res.Stderr)
	}
}

// An agent goes from status to an up-to-date page with only segments get
// and segments apply.
func TestTranslateAPageYourself(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	if res := run(t, site, "status", "--json"); res.Exit != 0 {
		t.Fatal(res.Stderr)
	}
	res := run(t, site, "segments", "get", "23", "--edition", "de", "--json")
	translatedFile(t, res.Stdout, "DE: ", filepath.Join(dir, "done.json"))
	res = run(t, site, "segments", "apply", "23", "--edition", "de", "--file", filepath.Join(dir, "done.json"), "--status", "publish")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "Status: up to date.") {
		t.Fatalf("apply: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	srv.Site.EditPart(23, "blocks/0/p", "Rye bread: a new first paragraph.")
	res = run(t, site, "diff", "23", "--edition", "de")
	if !strings.Contains(res.Stdout, "German version of post 23: outdated, 1 part changed.") {
		t.Fatalf("diff:\n%s", res.Stdout)
	}
	res = run(t, site, "segments", "get", "23", "--edition", "de", "--only", "changed", "--json")
	translatedFile(t, res.Stdout, "DE: ", filepath.Join(dir, "update.json"))
	res = run(t, site, "segments", "apply", "23", "--edition", "de", "--file", filepath.Join(dir, "update.json"))
	if res.Exit != 0 || res.Stdout != "Applied 1 part.\nStatus: up to date.\n" {
		t.Fatalf("update: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
}

func TestConflictsResolveForms(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)

	// A hand-edited part the original then dropped: take removes it.
	srv.Site.EditByHand(40, "de", "blocks/9/p", "Entferne gelbe Blätter, von Hand.")
	res := run(t, site, "conflicts", "list", "40", "--edition", "de")
	if !strings.Contains(res.Stdout, "blocks/9/p (removed from the original)") || !strings.Contains(res.Stdout, "Original now:    (removed)") {
		t.Fatalf("list:\n%s", res.Stdout)
	}
	res = run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/9/p", "--take")
	if res.Exit != 0 || !strings.HasPrefix(res.Stdout, `Removed part "blocks/9/p" from post 41, as the original no longer has it.`) {
		t.Fatalf("take a removed part: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}

	// Taking a fresh translation needs a source; an agent's translation
	// names none, so the site asks for one.
	res = run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--take")
	if res.Exit != 1 || !strings.Contains(res.Stderr, "Next: Name the translation source to use with \"source\".\nRun: sitechorus sources list") {
		t.Fatalf("take a changed part: exit %d\n%s", res.Exit, res.Stderr)
	}

	// New text from a file, checked by the site against the markers.
	file := filepath.Join(t.TempDir(), "text.txt")
	if err := os.WriteFile(file, []byte("Gib jeder Pflanze täglich zwei Liter.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res = run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--text-file", file, "--json")
	if res.Exit != 0 {
		t.Fatalf("text file: exit %d %s", res.Exit, res.Stderr)
	}
	var body map[string]any
	reqs := srv.Site.RequestsFor("POST", "/content/post/40/conflicts")
	_ = json.Unmarshal(reqs[len(reqs)-1].Body, &body)
	if body["resolution"] != "text" || body["text"] != "Gib jeder Pflanze täglich zwei Liter." || body["key"] != "blocks/3/p" {
		t.Fatalf("sent %v", body)
	}

	for _, args := range [][]string{
		{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p"},
		{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep", "--take"},
		{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--text", "a", "--text-file", file},
		{"conflicts", "resolve", "40", "--edition", "de", "--keep"},
		{"sync", "44", "--edition", "de"},
		{"segments", "get", "40", "--edition", "de", "--only", "everything"},
		{"segments", "apply", "40", "--edition", "de"},
		{"coverage", "--by", "language"},
		{"translations", "add", "21"},
	} {
		if res := run(t, site, args...); res.Exit != 1 {
			t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
}
