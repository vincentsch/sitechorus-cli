package cli

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
	"github.com/vincentsch/sitechorus-cli/internal/segments"
)

const rosesParts = "/content/post/42/translations/de/segments"

// changeRoses changes post 42, whose German translation a person made last
// and is up to date, outside its texts: two links, an image and the layout.
func changeRoses(srv *fakesite.Server) {
	srv.Site.ChangeMarkup(42, "changed", "link", "our pruning guide")
	srv.Site.ChangeMarkup(42, "changed", "link", "Order roses")
	srv.Site.ChangeMarkup(42, "added", "image", "roses.jpg")
	srv.Site.ChangeMarkup(42, "moved", "layout", "Prune in early spring.")
}

// TestUpdateWithoutTextsGoldenOutput records, against one fake site, what
// the commands show for an update that has nothing to translate: where it
// is seen, each way to carry it out, and the refusal of one that would take
// HTML from the page.
func TestUpdateWithoutTextsGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file := filepath.Join(t.TempDir(), "roses.json")
	changeRoses(srv)
	for _, step := range []struct {
		golden string
		args   []string
		exit   int
		before func()
	}{
		{"carried-diff", []string{"diff", "42", "--edition", "de"}, 0, nil},
		{"carried-diff-json", []string{"diff", "42", "--edition", "de", "--json"}, 0, nil},
		{"carried-diff-all", []string{"diff", "42"}, 0, nil},
		{"carried-segments-get", []string{"segments", "get", "42", "--edition", "de", "--only", "changed"}, 0, nil},
		{"carried-segments-get-out", []string{"segments", "get", "42", "--edition", "de", "--only", "changed", "--out", file}, 0, nil},
		{"carried-segments-get-out-json", []string{"segments", "get", "42", "--edition", "de", "--only", "changed", "--out", file, "--json"}, 0, nil},
		{"carried-segments-apply-dry-run", []string{"segments", "apply", "42", "--edition", "de", "--file", file, "--dry-run"}, 0, nil},
		{"carried-sync-dry-run", []string{"sync", "42", "--edition", "de", "--update", "--dry-run"}, 0, nil},
		{"carried-sync-source-dry-run", []string{"sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai", "--dry-run"}, 0, nil},
		{"error-carried-sync-html-removed", []string{"sync", "42", "--edition", "de", "--update", "--wait"}, 1, func() { srv.Site.FilterPageHTML(42, "de", "iframe") }},
		{"error-carried-segments-apply-html-removed-json", []string{"segments", "apply", "42", "--edition", "de", "--file", file, "--json"}, 1, nil},
		{"carried-segments-apply", []string{"segments", "apply", "42", "--edition", "de", "--file", file}, 0, func() { srv.Site.FilterPageHTML(42, "de") }},
		{"carried-sync", []string{"sync", "42", "--edition", "de", "--update", "--wait"}, 0, func() {
			srv.Site.ChangeMarkup(42, "changed", "code", "prune --roses")
			srv.Site.ChangeMarkup(42, "removed", "other", "")
			srv.Site.ChangeMarkup(42, "removed", "other", "")
		}},
		{"carried-sync-nothing", []string{"sync", "42", "--edition", "de", "--update"}, 0, nil},
		{"carried-translate", []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--wait"}, 0, func() { srv.Site.ChangeMarkup(42, "changed", "image", "roses.jpg") }},
		// Next to a text, the changes outside the texts come along.
		{"carried-diff-with-text", []string{"diff", "42", "--edition", "de"}, 0, func() {
			srv.Site.ChangeMarkup(42, "changed", "image", "roses.jpg")
			srv.Site.EditPart(42, "blocks/0/p", "Prune in late winter.")
			srv.Site.RemovePart(42, "title")
		}},
		{"carried-segments-get-with-text", []string{"segments", "get", "42", "--edition", "de", "--only", "changed"}, 0, nil},
		{"carried-segments-get-languages-out", []string{"segments", "get", "42", "--edition", "de,es", "--only", "changed", "--out", file}, 0, nil},
	} {
		if step.before != nil {
			step.before()
		}
		res := run(t, site, step.args...)
		if res.Exit != step.exit {
			t.Errorf("%s: exit %d, want %d\n%s\n%s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout
		if res.Stderr != "" {
			out += "--- stderr\n" + res.Stderr
		}
		// On Windows a printed command quotes the path, and JSON doubles
		// its backslashes.
		out = strings.NewReplacer("'"+file+"'", "roses.json", strings.ReplaceAll(file, `\`, `\\`), "roses.json", file, "roses.json", srv.URL, "http://fake-site.test").Replace(out)
		golden(t, step.golden+".txt", out)
	}
}

// Without --source, an update that has a text to translate, or of a
// translation nobody checked yet, still needs the name of a source: the
// site's refusal stands and nothing is sent.
func TestSyncUpdateKeepsAskingForASource(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		change   func(*fakesite.Server)
	}{
		{"a changed text", "40", func(srv *fakesite.Server) { srv.Site.ChangeMarkup(40, "changed", "image", "roses.jpg") }},
		{"not checked yet", "12", func(srv *fakesite.Server) { srv.Site.ChangeMarkup(12, "changed", "image", "roses.jpg") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			tc.change(srv)
			for _, args := range [][]string{{"--dry-run"}, {"--yes"}} {
				res := run(t, loggedIn(srv.URL), append([]string{"sync", tc.id, "--edition", "de", "--update"}, args...)...)
				if res.Exit != 1 || !strings.Contains(res.Stderr, "name the translation source") {
					t.Errorf("%v: exit %d\n%s\n%s", args, res.Exit, res.Stdout, res.Stderr)
				}
			}
			if sent := writesOf(srv); len(sent) != 0 {
				t.Errorf("sent %d changes", len(sent))
			}
		})
	}
}

// An update without texts is one run without a source or a yes: the site
// chooses By hand, and no provider is asked.
func TestSyncUpdateWithoutTextsNeedsNoSource(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	changeRoses(srv)
	// A decision about a part edited by hand waits on; it needs no text.
	srv.Site.EditPart(42, "blocks/1/p", "Cut just above an outward bud.")
	res := run(t, loggedIn(srv.URL), "sync", "42", "--edition", "de", "--update", "--wait", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}
	job := decodeObject(t, res.Stdout)
	if job["source"] != "manual" || job["status"] != "done" {
		t.Errorf("run: %s", res.Stdout)
	}
	if sent := bodies(t, srv.Site, "POST", "/content/post/42/sync"); len(writesOf(srv)) != 1 || sent[len(sent)-1]["source"] != nil || sent[len(sent)-1]["confirm_estimate"] != nil {
		t.Errorf("sent: %v", sent)
	}
	if n := srv.Site.ProviderCalls(); n != 0 {
		t.Errorf("%d calls to a provider", n)
	}
}

// Only an estimate that costs nothing starts without a yes: a text to
// translate, a new translation or a cost still needs one.
func TestAPaidRunWithTextsStillAsks(t *testing.T) {
	number := func(n int) *int { return &n }
	cost := func(n float64) *float64 { return &n }
	for _, tc := range []struct {
		est  runEstimate
		want bool
	}{
		{runEstimate{Updates: 2}, true},
		{runEstimate{Updates: 2, Cost: cost(0), Characters: number(0)}, true},
		{runEstimate{}, false},
		{runEstimate{Updates: 1, Creates: 1}, false},
		{runEstimate{Updates: 1, MediaItems: 1}, false},
		{runEstimate{Updates: 1, Segments: 1}, false},
		{runEstimate{Updates: 1, Words: 3}, false},
		{runEstimate{Updates: 1, Cost: cost(1)}, false},
		{runEstimate{Updates: 1, Characters: number(9)}, false},
	} {
		if got := tc.est.noTexts(); got != tc.want {
			t.Errorf("%+v: %v", tc.est, got)
		}
	}
	srv := startRunsFake(t, fakesite.Options{})
	changeRoses(srv)
	res := run(t, loggedIn(srv.URL), "translate", "42", "44", "--edition", "de", "--source", "wordpress-ai")
	if res.Exit != 1 || !strings.Contains(res.Stderr, "Add --yes to confirm the estimate") || len(srv.Site.RequestsFor("POST", "/jobs")) != 0 {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
}

// A page sent in chunks counts what it carried over once: the chunks of a
// real call add up, while each chunk of a dry run counts the same.
func TestJoinedChunksCountWhatWasCarriedOver(t *testing.T) {
	chunk := func(changes string) applyResult {
		return applyResult{Structure: "applied", StructureChanges: json.RawMessage(changes)}
	}
	for _, tc := range []struct {
		name    string
		dryRun  bool
		results []applyResult
		want    string
	}{
		{"real", false, []applyResult{chunk(`{"removed":0,"moved":0,"markup":2}`), chunk(`{"removed":1,"moved":2,"markup":3}`)}, `{"removed":1,"moved":2,"markup":5}`},
		{"dry run", true, []applyResult{chunk(`{"removed":1,"moved":2,"markup":2}`), chunk(`{"removed":1,"moved":2,"markup":2}`)}, `{"removed":1,"moved":2,"markup":2}`},
		{"older site", false, []applyResult{chunk(`{"removed":1,"moved":0}`), chunk(`{"removed":0,"moved":0}`)}, `{"removed":1,"moved":0}`},
		{"nothing said", false, []applyResult{{Structure: "none"}, {Structure: "none"}}, ``},
	} {
		if got := string(joinResults(tc.results, tc.dryRun).StructureChanges); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// A long page sent in several chunks carries the changes outside its texts
// over with the last new text.
func TestChunkedApplyCarriesOver(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	file := filepath.Join(t.TempDir(), "guide.json")
	translate := func(only string) {
		translatedFile(t, run(t, site, "segments", "get", "50", "--edition", "de", "--only", only, "--json").Stdout, "DE: ", file)
	}
	apply := func() map[string]any {
		t.Helper()
		res := run(t, site, "segments", "apply", "50", "--edition", "de", "--file", file, "--json")
		if res.Exit != 0 {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		return decodeObject(t, res.Stdout)
	}
	translate("missing")
	apply()
	for i := range 210 {
		srv.Site.EditPart(50, "blocks/"+strconv.Itoa(i)+"/p", "A new step "+strconv.Itoa(i)+".")
	}
	srv.Site.ChangeMarkup(50, "changed", "image", "roses.jpg")
	translate("changed")
	r := apply()
	changes, _ := r["structure_changes"].(map[string]any)
	if r["chunks"] != float64(2) || r["structure"] != "applied" || changes["markup"] != float64(1) || r["status"] != "up_to_date" && r["status"] != "draft" {
		t.Fatalf("chunks %v, structure %v, changes %v, status %v", r["chunks"], r["structure"], changes, r["status"])
	}
}

// While a changed text is missing, the changes outside the texts wait, so
// an apply whose only part is rejected changed nothing and says so.
func TestRejectedPartsLeaveTheChangesOutsideTheTexts(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.EditPart(42, "blocks/0/p", "Prune in late winter.")
	srv.Site.ChangeMarkup(42, "changed", "image", "roses.jpg")
	doc := decodeObject(t, run(t, site, "segments", "get", "42", "--edition", "de", "--only", "changed", "--json").Stdout)
	doc["segments"].([]any)[0].(map[string]any)["hash"] = "sha256:" + strings.Repeat("0", 64)
	file := filepath.Join(t.TempDir(), "roses.json")
	writeJSONFile(t, file, doc)
	res := run(t, site, "segments", "apply", "42", "--edition", "de", "--file", file, "--json")
	if res.Exit != 1 || !strings.Contains(res.Stderr, `"code": "sitechorus_segments_rejected"`) || !strings.Contains(res.Stderr, `"structure": "none"`) {
		t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	if left := run(t, site, "diff", "42", "--edition", "de").Stdout; !strings.Contains(left, "1 part changed, 1 change outside the texts.") {
		t.Fatalf("what is left:\n%s", left)
	}
}

// A site from before the plugin carried over changes outside the texts
// sends none of them, and the commands read as they did.
func TestOlderSiteWithoutChangesOutsideTheTexts(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkMarkup}})
	site := loggedIn(srv.URL)
	changeRoses(srv)
	srv.Site.MovePart(42, "title", 2)
	dir := t.TempDir()
	file := filepath.Join(dir, "roses.json")
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"diff", "42", "--edition", "de"}, []string{"German version of post 42: outdated, 1 moved.\n"}},
		{[]string{"diff", "42"}, []string{"outdated        -      -        -      1                 -\n"}},
		{[]string{"segments", "get", "42", "--edition", "de", "--only", "changed"}, []string{"0 parts of \"Pruning roses\" for German, plus 1 part moved.\n"}},
		{[]string{"segments", "get", "42", "--edition", "de", "--only", "changed", "--out", file, "--json"}, []string{"\"structure_changes\": {\n    \"removed\": 0,\n    \"moved\": 1\n  }"}},
		{[]string{"segments", "apply", "42", "--edition", "de", "--file", file}, []string{"Applied 0 parts.\nMoved 1 part to where the original now has it.\nStatus: up to date.\n"}},
	} {
		res := run(t, site, tc.args...)
		if res.Exit != 0 || strings.Contains(strings.ToLower(res.Stdout), "outside the texts") {
			t.Errorf("%v: exit %d\n%s\n%s", tc.args, res.Exit, res.Stdout, res.Stderr)
		}
		for _, want := range tc.want {
			if !strings.Contains(res.Stdout, want) {
				t.Errorf("%v: no %q in\n%s", tc.args, want, res.Stdout)
			}
		}
	}
}

// A kind of change the CLI does not know is shown as the site names it.
func TestUnknownChangesOutsideTheTexts(t *testing.T) {
	var b strings.Builder
	writeOutside(&b, []segments.MarkupChange{{Change: "replaced", What: "video"}, {Change: "added", What: "code"}, {Change: "replaced", What: "video"}})
	if want := "Outside the texts:\n  Video replaced (2 times)\n  Code new\n"; b.String() != want {
		t.Errorf("got\n%s", b.String())
	}
}

// Applying a waiting update that would take HTML from the page is refused
// with the site's words, and the update keeps waiting.
func TestApplyPendingHTMLRemoved(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	srv.Site.FilterPageHTML(44, "de", "iframe")
	res := run(t, loggedIn(srv.URL), "sync", "44", "--edition", "de", "--apply-pending")
	if res.Exit != 1 || !strings.Contains(res.Stderr, "WordPress would remove <iframe> from the German page") || !strings.Contains(res.Stderr, "so nothing was changed") {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	if res := run(t, loggedIn(srv.URL), "diff", "44", "--edition", "de"); !strings.Contains(res.Stdout, "A pending update is waiting.") {
		t.Fatalf("the update no longer waits:\n%s", res.Stdout)
	}
}

// The joined answer of several chunks says what WordPress took out of the
// new translation as the last chunk that says it does, and leaves the
// field out for a site that never sends it.
func TestJoinedChunksSayWhatWordPressTookOut(t *testing.T) {
	const lost = `{"code":"sitechorus_html_removed","message":"WordPress removed HTML.","tags":["iframe"]}`
	for name, tc := range map[string]struct {
		answers []string
		want    string
	}{
		"still missing": {[]string{lost, lost}, lost},
		"put back":      {[]string{lost, "null"}, "null"},
		"older site":    {[]string{"", ""}, ""},
	} {
		var results []applyResult
		for _, a := range tc.answers {
			results = append(results, applyResult{HTMLRemoved: json.RawMessage(a)})
		}
		if got := string(joinResults(results, false).HTMLRemoved); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
