package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// htmlRemoved is the plugin's note for a new translation whose part lost
// HTML when WordPress saved it.
const htmlRemoved = "WordPress removed <script> from 1 part when it saved the Spanish page, because Lena Hartmann may not publish that HTML, so it stays a draft. Someone who may publish any HTML can retry it."

// TestImagesAndTranslatingAgainGoldenOutput records runs that fill the
// texts of images and runs that translate again, in human and JSON form:
// their estimates, starts and items, the start command a dry run prints,
// a failed item whose HTML WordPress removed, and the site's refusals as
// they come.
func TestImagesAndTranslatingAgainGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	older := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkTranslateAgain}})
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
		before func()
	}{
		{"translate-media-dry-run", site, []string{"translate", "--kind", "media", "--edition", "de", "--status", "missing", "--source", "wordpress-ai", "--dry-run"}, 0, nil},
		{"translate-media-dry-run-json", site, []string{"translate", "70", "71", "--kind", "media", "--edition", "es", "--source", "unspar", "--dry-run", "--json"}, 0, nil},
		{"translate-media-wait", site, []string{"translate", "71", "72", "74", "--kind", "media", "--edition", "es", "--source", "wordpress-ai", "--yes", "--wait"}, 0, nil},
		{"jobs-show-media", site, []string{"jobs", "show", "01JJ0B00000000000000000003"}, 0, nil},
		{"jobs-show-media-json", site, []string{"jobs", "show", "01JJ0B00000000000000000003", "--json"}, 0, nil},
		{"error-translate-media-manual-json", site, []string{"translate", "70", "--kind", "media", "--edition", "de", "--source", "manual", "--json"}, 1, nil},
		{"error-translate-media-all", site, []string{"translate", "--kind", "media", "--all", "--edition", "de", "--source", "wordpress-ai"}, 1, nil},
		{"error-translate-media-again-json", site, []string{"translate", "70", "--kind", "media", "--again", "--edition", "de", "--source", "wordpress-ai", "--json"}, 1, nil},
		{"translate-again-dry-run", site, []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--dry-run"}, 0, nil},
		{"translate-again-dry-run-json", site, []string{"translate", "--edition", "de", "--source", "unspar", "--again", "--include-edited", "--dry-run", "--json"}, 0, nil},
		{"translate-again-confirm", site, []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--confirm-estimate", "01JJ0B00000000000000000004", "--yes", "--wait"}, 0, nil},
		{"error-translate-again-normal-estimate-json", site, []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--confirm-estimate", "01JJ0B00000000000000000006", "--yes", "--json"}, 1, func() {
			if res := run(t, site, "translate", "42", "--edition", "de", "--source", "wordpress-ai", "--dry-run", "--json"); res.Exit != 0 {
				t.Fatalf("normal estimate: %s", res.Stderr)
			}
		}},
		{"error-translate-again-manual-json", site, []string{"translate", "42", "--edition", "de", "--source", "manual", "--again", "--json"}, 1, nil},
		{"error-translate-again-missing", site, []string{"translate", "--edition", "de", "--status", "missing", "--source", "wordpress-ai", "--again"}, 1, nil},
		{"error-translate-include-edited-json", site, []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--include-edited", "--json"}, 1, nil},
		{"error-translate-html-removed", site, []string{"translate", "14", "--edition", "es", "--source", "wordpress-ai", "--yes", "--wait"}, 1, func() {
			srv.Site.FailItemWith(14, "es", "sitechorus_html_removed", htmlRemoved, map[string]any{"tags": []any{"script"}, "filtered": true})
		}},
		{"jobs-show-html-removed-json", site, []string{"jobs", "show", "01JJ0B00000000000000000007", "--json"}, 0, nil},
		{"error-translate-again-older", loggedIn(older.URL), []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--dry-run"}, 5, nil},
		{"error-translate-again-older-json", loggedIn(older.URL), []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--yes", "--json"}, 5, nil},
		{"error-translate-again-older-confirm-json", loggedIn(older.URL), []string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--confirm-estimate", "01JJ0B00000000000000000003", "--yes", "--json"}, 5, func() {
			// The estimate a normal dry run on the older site printed.
			res := run(t, loggedIn(older.URL), "translate", "42", "--edition", "de", "--source", "wordpress-ai", "--dry-run", "--json")
			if res.Exit != 0 {
				t.Fatalf("normal estimate on the older site: %s", res.Stderr)
			}
			if id := decodeObject(t, res.Stdout)["estimate"].(map[string]any)["id"]; id != "01JJ0B00000000000000000003" {
				t.Fatalf("the older site's estimate is %v", id)
			}
		}},
	}
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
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
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		out = strings.ReplaceAll(out, older.URL, fakeHost)
		golden(t, step.golden+".txt", out)
	}
	// An older site ignores again and would start a normal run, so nothing
	// may start there.
	if n := len(older.Site.RequestsFor("POST", "/jobs")); n != 0 {
		t.Fatalf("an older site got %d starts", n)
	}
}

// TestTranslateImagesAndAgainSelection checks what translate sends for
// images and for translating again, and that each broken rule is a usage
// error that sends nothing.
func TestTranslateImagesAndAgainSelection(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"translate", "70", "71", "--kind", "media", "--edition", "de", "--source", "wordpress-ai"},
			`{"editions":["de"],"selection":{"media":{"ids":[70,71]}},"source":"wordpress-ai"}`},
		{[]string{"translate", "--kind", "media", "--status", "missing", "--edition", "de", "--source", "wordpress-ai"},
			`{"editions":["de"],"selection":{"media":{"filter":{"edition":"de","status":"missing"}}},"source":"wordpress-ai"}`},
		{[]string{"translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again"},
			`{"again":true,"editions":["de"],"selection":{"ids":[42]},"source":"wordpress-ai"}`},
		{[]string{"translate", "--edition", "de", "--source", "wordpress-ai", "--again", "--include-edited"},
			`{"again":true,"editions":["de"],"include_edited":true,"selection":{"filter":{"edition":"de","status":"any"}},"source":"wordpress-ai"}`},
		{[]string{"translate", "--edition", "de", "--status", "up_to_date", "--type", "post", "--source", "wordpress-ai", "--again"},
			`{"again":true,"editions":["de"],"selection":{"filter":{"edition":"de","post_type":"post","status":"up_to_date"}},"source":"wordpress-ai"}`},
		{[]string{"translate", "42", "44", "--edition", "de,es", "--source", "wordpress-ai", "--again"},
			`{"again":true,"editions":["de","es"],"selection":{"ids":[42,44]},"source":"wordpress-ai"}`},
	} {
		srv.Site.ResetRequests()
		res := run(t, site, append(tc.args, "--dry-run")...)
		if res.Exit != 0 {
			t.Fatalf("%v: exit %d %s", tc.args, res.Exit, res.Stderr)
		}
		reqs := srv.Site.RequestsFor("POST", "/jobs/estimate")
		if len(reqs) != 1 || string(reqs[0].Body) != tc.want {
			t.Errorf("%v sent %s, want %s", tc.args, reqs[0].Body, tc.want)
		}
		// The printed start command asks for the same run.
		for _, flag := range []string{"--kind media", "--again", "--include-edited"} {
			if strings.Contains(strings.Join(tc.args, " "), flag) && !strings.Contains(res.Stdout, flag) {
				t.Errorf("%v: the start command lost %s:\n%s", tc.args, flag, res.Stdout)
			}
		}
	}
	srv.Site.ResetRequests()
	for _, tc := range []struct {
		args []string
		says string
	}{
		{[]string{"translate", "70", "--kind", "post", "--edition", "de", "--source", "wordpress-ai"}, "--kind takes only media"},
		{[]string{"translate", "--kind", "media", "--all", "--edition", "de", "--source", "wordpress-ai"}, "--all does not go with --kind media"},
		{[]string{"translate", "--kind", "media", "--status", "missing", "--type", "post", "--edition", "de", "--source", "wordpress-ai"}, "--type does not go with --kind media"},
		{[]string{"translate", "--kind", "media", "--status", "missing", "--search", "x", "--edition", "de", "--source", "wordpress-ai"}, "--search does not go with --kind media"},
		{[]string{"translate", "--kind", "media", "--status", "missing", "--modified-after", "2026-10-01", "--edition", "de", "--source", "wordpress-ai"}, "--modified-after does not go with --kind media"},
		{[]string{"translate", "70", "--kind", "media", "--again", "--edition", "de", "--source", "wordpress-ai"}, "--again does not go with --kind media"},
		{[]string{"translate", "--kind", "media", "--edition", "de", "--source", "wordpress-ai"}, "Name the images whose texts to fill."},
		{[]string{"translate", "70", "--kind", "media", "--status", "missing", "--edition", "de", "--source", "wordpress-ai"}, "Image IDs and --status cannot be combined."},
		{[]string{"translate", "--kind", "media", "--status", "outdated", "--edition", "de", "--source", "wordpress-ai"}, "--status takes only missing"},
		{[]string{"translate", "--kind", "media", "--status", "missing", "--edition", "de,es", "--source", "wordpress-ai"}, "--status needs exactly one --edition"},
		{[]string{"translate", "logo", "--kind", "media", "--edition", "de", "--source", "wordpress-ai"}, `"logo" is not an image ID.`},
		{[]string{"translate", "42", "--include-edited", "--edition", "de", "--source", "wordpress-ai"}, "--include-edited works only with --again"},
		{[]string{"translate", "--again", "--all", "--edition", "de", "--source", "wordpress-ai"}, "--again does not go with --all"},
		{[]string{"translate", "--again", "--status", "missing", "--edition", "de", "--source", "wordpress-ai"}, "does not go with --status missing"},
		{[]string{"translate", "--again", "--edition", "de,es", "--source", "wordpress-ai"}, "Without post IDs, --again translates again what one language has, so it needs exactly one --edition."},
		{[]string{"translate", "--again", "--status", "any", "--edition", "de,es", "--source", "wordpress-ai"}, "--status needs exactly one --edition"},
		{[]string{"translate", "--again", "--status", "left_untranslated", "--edition", "de", "--source", "wordpress-ai"}, "With --again, --status must be any, up_to_date, outdated or draft"},
		{[]string{"translate", "--status", "any", "--edition", "de", "--source", "wordpress-ai"}, "--status any works only with --again"},
		{[]string{"translate", "--status", "up_to_date", "--edition", "de", "--source", "wordpress-ai"}, "--status up_to_date works only with --again"},
		{[]string{"translate", "42", "--again", "--type", "post", "--edition", "de", "--source", "wordpress-ai"}, "--type only narrows a status filter"},
	} {
		res := run(t, site, append(tc.args, "--json")...)
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_usage" || !strings.Contains(e["error"].(string), tc.says) {
			t.Errorf("%v: exit %d %s", tc.args, res.Exit, res.Stderr)
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("usage errors sent %d requests", n)
	}
}

// TestRunsWithImagesCountItems checks that the CLI's own words count a run
// that includes images in items: the question before a paid run, and the
// progress line of a site that sends no title.
func TestRunsWithImagesCountItems(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := runAnswering(t, site, "\n", "translate", "70", "71", "--kind", "media", "--edition", "es", "--source", "unspar")
	if !strings.Contains(res.Stderr, "Translate 2 items for ") {
		t.Fatalf("question:\n%s", res.Stderr)
	}
	view := runView{language: func(id string) string { return map[string]string{"es": "Spanish"}[id] }}
	job := &runJob{Source: "wordpress-ai", Editions: []string{"es"}, Progress: runProgress{Total: 3}}
	if got := view.progressing(job); got != "translating 3 pages into Spanish" {
		t.Fatalf("pages: %q", got)
	}
	job.Items = []runItem{{}}
	job.Items[0].Object.Kind = "media"
	if got := view.progressing(job); got != "translating 3 items into Spanish" {
		t.Fatalf("items: %q", got)
	}
}

// TestTranslateAgainRunInJobsShowAndItsRetry records a run that translates
// again in jobs show, in human and JSON form, and its retry: the retry asks
// only for the failed items, and the site keeps the run's operation.
func TestTranslateAgainRunInJobsShowAndItsRetry(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.FailItem(42, "de", "sitechorus_placeholder_mismatch", "The translation did not keep the link markers in 1 part.")
	res := run(t, site, "translate", "42", "--edition", "de", "--source", "wordpress-ai", "--again", "--yes", "--wait", "--json")
	if res.Exit != 1 {
		t.Fatalf("again run with a failed item: exit %d %s", res.Exit, res.Stderr)
	}
	id := decodeObject(t, res.Stderr)["details"].(map[string]any)["job"].(string)
	srv.Site.ResetRequests()
	for _, step := range []struct {
		golden string
		args   []string
	}{
		{"jobs-show-again", []string{"jobs", "show", id}},
		{"jobs-show-again-json", []string{"jobs", "show", id, "--json"}},
		{"jobs-retry-again-dry-run", []string{"jobs", "retry", id, "--dry-run"}},
	} {
		res := run(t, site, step.args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if strings.HasSuffix(step.golden, "-json") {
			assertOneJSONValue(t, res.Stdout)
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		golden(t, step.golden+".txt", strings.ReplaceAll(out, srv.URL, fakeHost))
	}
	if job := decodeObject(t, run(t, site, "jobs", "show", id, "--json").Stdout); job["operation"] != "again" {
		t.Fatalf("jobs show: operation %v", job["operation"])
	}
	want := fmt.Sprintf(`{"selection":{"job_items_failed_of":%q},"source":"wordpress-ai","status":"publish"}`, id)
	if reqs := srv.Site.RequestsFor("POST", "/jobs/estimate"); len(reqs) != 1 || string(reqs[0].Body) != want {
		t.Fatalf("the retry's estimate asked for %d requests, want one with %s", len(reqs), want)
	}
	srv.Site.FailItem(42, "de", "", "")
	dry := run(t, site, "jobs", "retry", id, "--dry-run", "--json")
	est, _ := decodeObject(t, dry.Stdout)["estimate"].(map[string]any)
	if dry.Exit != 0 || est["operation"] != "again" {
		t.Fatalf("retry estimate: exit %d, operation %v\n%s", dry.Exit, est["operation"], dry.Stderr)
	}
	started := run(t, site, "jobs", "retry", id, "--confirm-estimate", est["id"].(string), "--yes", "--wait", "--json")
	if started.Exit != 0 {
		t.Fatalf("retry: exit %d %s", started.Exit, started.Stderr)
	}
	if job := decodeObject(t, started.Stdout); job["operation"] != "again" || job["status"] != "done" {
		t.Fatalf("retry run: operation %v, status %v", job["operation"], job["status"])
	}
}

// TestAutomaticRunInJobsShow records a run SiteChorus started by itself
// after a page was published: people see the plugin's title, and
// by.automatic comes through --json as the site sends it.
func TestAutomaticRunInJobsShow(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "translate", "21", "--edition", "de", "--source", "wordpress-ai", "--yes", "--wait", "--json")
	if res.Exit != 0 {
		t.Fatalf("run: exit %d %s", res.Exit, res.Stderr)
	}
	id := decodeObject(t, res.Stdout)["id"].(string)
	srv.Site.MarkAutomatic(id, "new")
	for _, step := range []struct {
		golden string
		args   []string
	}{
		{"jobs-show-automatic", []string{"jobs", "show", id}},
		{"jobs-show-automatic-json", []string{"jobs", "show", id, "--json"}},
		{"jobs-list-automatic", []string{"jobs", "list"}},
	} {
		res := run(t, site, step.args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if !strings.Contains(res.Stdout, `Automatic translation: \"Plum cake\" into German with WordPress AI`) &&
			!strings.Contains(res.Stdout, `Automatic translation: "Plum cake" into German with WordPress AI`) {
			t.Errorf("%s lost the plugin's title:\n%s", step.golden, res.Stdout)
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		golden(t, step.golden+".txt", strings.ReplaceAll(out, srv.URL, fakeHost))
	}
	by, _ := decodeObject(t, run(t, site, "jobs", "show", id, "--json").Stdout)["by"].(map[string]any)
	if by["automatic"] != "new" || by["channel"] != "automatic" {
		t.Fatalf("by: %v", by)
	}
}
