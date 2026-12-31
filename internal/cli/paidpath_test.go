package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// The paid path as the plugin's contract describes it: a dry run, the
// estimate read and confirmed with the command's own request, the run
// followed to its end, and the retry of its failed items.

// --confirm-estimate reads the estimate, then sends the command's own
// request with confirm_estimate, never the estimate's confirm body.
func TestConfirmEstimateSendsTheCommandsOwnRequest(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	args := []string{"translate", "21", "23", "--edition", "de", "--source", "wordpress-ai"}
	id := estimateID(t, site, args...)
	srv.Site.ResetRequests()
	res := run(t, site, append(args, "--confirm-estimate", id, "--yes")...)
	if res.Exit != 0 || res.Stdout != "Started run "+id+": 2 posts into German with WordPress AI.\n" {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	if n := len(srv.Site.RequestsFor("GET", "/jobs/"+id)); n != 1 {
		t.Fatalf("%d estimate reads", n)
	}
	starts := srv.Site.RequestsFor("POST", "/jobs")
	want := `{"confirm_estimate":"` + id + `","editions":["de"],"selection":{"ids":[21,23]},"source":"wordpress-ai"}`
	if len(starts) != 1 || string(starts[0].Body) != want {
		t.Fatalf("starts %d, body %s, want %s", len(starts), starts[0].Body, want)
	}
}

// An estimate the site does not have for this login, an unknown one or one
// another login made, exits 5 with a sentence about estimates and the same
// command with --dry-run as the next step.
func TestConfirmEstimateTheSiteDoesNotHave(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{Tokens: map[string][]string{token: fakesite.AllScopes, "other-token": fakesite.AllScopes}})
	site := loggedIn(srv.URL)
	other := env{"SITECHORUS_SITE_URL": srv.URL, "SITECHORUS_TOKEN": "other-token"}
	args := []string{"translate", "21", "--edition", "de", "--source", "wordpress-ai"}
	theirs := estimateID(t, other, args...)
	for _, id := range []string{"01JJ0B99999999999999999999", theirs} {
		res := run(t, site, append(args, "--confirm-estimate", id, "--yes", "--json")...)
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		if res.Exit != 5 || e["code"] != codeEstimateNotFound || next["cli"] != "sitechorus translate 21 --edition de --source wordpress-ai --dry-run" {
			t.Fatalf("%s: exit %d %s", id, res.Exit, res.Stderr)
		}
		if msg := e["error"].(string); !strings.Contains(msg, "There is no estimate "+id+" for this login.") || strings.Contains(msg, "no run") {
			t.Fatalf("%s: message %q", id, msg)
		}
		res = run(t, site, append(args, "--confirm-estimate", id, "--yes")...)
		if res.Exit != 5 || !strings.Contains(res.Stderr, "Next: sitechorus translate 21 --edition de --source wordpress-ai --dry-run") {
			t.Fatalf("%s human: exit %d %s", id, res.Exit, res.Stderr)
		}
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
		t.Fatalf("%d starts", n)
	}
}

// Refusals of the start come through as the plugin sends them, with its
// next step.
func TestConfirmEstimateRefusalsAsThePluginSendsThem(t *testing.T) {
	for _, tc := range []struct {
		name, code, message, next string
		args                      []string
		before                    func(*fakesite.Site)
	}{
		{"expired", "sitechorus_estimate_expired",
			"This estimate is more than an hour old, so nothing was started. Make a new estimate and confirm that one.",
			"Make a new estimate with a dry run and confirm that one.",
			nil, func(s *fakesite.Site) { s.Advance(2 * time.Hour) }},
		{"mismatch", "sitechorus_estimate_mismatch",
			"This estimate was made for a different request, so nothing was started. Make a new estimate with the same request and confirm that one.",
			"Make a new estimate with a dry run of exactly this run and confirm that one.",
			[]string{"translate", "21", "--edition", "de", "--source", "unspar"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			site := loggedIn(srv.URL)
			id := estimateID(t, site, "translate", "21", "--edition", "de", "--source", "wordpress-ai")
			if tc.before != nil {
				tc.before(srv.Site)
			}
			args := tc.args
			if args == nil {
				args = []string{"translate", "21", "--edition", "de", "--source", "wordpress-ai"}
			}
			res := run(t, site, append(args, "--confirm-estimate", id, "--yes")...)
			want := "Error: " + tc.message + "\nNext: " + tc.next + "\n"
			if res.Exit != 1 || !strings.HasSuffix(res.Stderr, want) {
				t.Fatalf("exit %d\n%s\nwant suffix\n%s", res.Exit, res.Stderr, want)
			}
		})
	}
}

// jobs list has no estimated status: the site never lists estimates.
func TestJobsListRefusesEstimated(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	res := run(t, loggedIn(srv.URL), "jobs", "list", "--status", "estimated")
	if res.Exit != 1 || !strings.Contains(res.Stderr, "--status must be queued, running, done, cancelled or failed") {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests", n)
	}
}

// jobs wait stops on each final status and reads the documented run: a
// done run, a done run with failed items (exit 1, the plugin's summary,
// the retry), and a run where every item failed.
func TestJobsWaitStopsOnEachFinalStatus(t *testing.T) {
	t.Run("a done run with a failed item exits 1 and names the retry", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.FailItem(23, "de", "sitechorus_source_failed", "WordPress AI's provider refused the request, so nothing was translated.")
		id := startedRun(t, site, "translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--yes")
		res := run(t, site, "jobs", "wait", id)
		wantOut := "2 posts into German with WordPress AI: 1 of 2 done, 1 failed. 15 words.\n" +
			"  post \"Rye bread\" into German: WordPress AI's provider refused the request, so nothing was translated.\n"
		if res.Exit != 1 || res.Stdout != wantOut {
			t.Fatalf("exit %d\nstdout %q", res.Exit, res.Stdout)
		}
		if !strings.Contains(res.Stderr, "Error: Run "+id+" ended with failed items: 1 of 2 done, 1 failed.\nNext: Start a new run for exactly the failed items.\nRun: sitechorus jobs retry "+id+"\n") {
			t.Fatalf("stderr %q", res.Stderr)
		}
		res = run(t, site, "jobs", "wait", id, "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_run_incomplete" || e["details"].(map[string]any)["reason"] != "failed_items" {
			t.Fatalf("json: exit %d %s", res.Exit, res.Stderr)
		}
		// The item IDs are the plugin's strings; the page is in object.
		var job struct {
			Status string `json:"status"`
			Items  []struct {
				ID     string `json:"id"`
				Object struct {
					ID int `json:"id"`
				} `json:"object"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &job); err != nil || job.Status != "done" || len(job.Items) != 2 || job.Items[1].Object.ID != 23 || !strings.HasPrefix(job.Items[1].ID, "01JJ1T") {
			t.Fatalf("job %s (%v)", res.Stdout, err)
		}
	})

	t.Run("a run where every item failed exits 1 and names the retry", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.FailItem(21, "de", "sitechorus_source_failed", "The provider did not answer.")
		id := startedRun(t, site, "translate", "21", "--edition", "de", "--source", "wordpress-ai", "--yes")
		res := run(t, site, "jobs", "wait", id, "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || decodeObject(t, res.Stdout)["status"] != "failed" || e["next_step"].(map[string]any)["cli"] != "sitechorus jobs retry "+id {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
	})
}

// jobs retry with a paid source makes its own estimate and needs a
// confirmation, like translate; it names pages by title.
func TestJobsRetryOfAPaidRun(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.FailItem(23, "de", "sitechorus_source_failed", "The provider did not answer.")
	id := startedRun(t, site, "translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--yes")
	if res := run(t, site, "jobs", "wait", id); res.Exit != 1 {
		t.Fatalf("wait: exit %d", res.Exit)
	}
	srv.Site.FailItem(23, "de", "", "")
	if res := run(t, site, "jobs", "retry", id, "--no-prompt"); res.Exit != 1 || !strings.Contains(res.Stderr, "Add --yes to confirm the estimate") {
		t.Fatalf("retry without --yes: exit %d %s", res.Exit, res.Stderr)
	}
	res := run(t, site, "jobs", "retry", id, "--dry-run")
	if res.Exit != 0 || !strings.HasPrefix(res.Stdout, `"Rye bread" into German with WordPress AI: 1 post, about 15 words`) {
		t.Fatalf("dry run: exit %d\n%s", res.Exit, res.Stdout)
	}
	start := strings.TrimSpace(res.Stdout[strings.LastIndex(res.Stdout, "\n  ")+3:])
	retry := strings.Fields(start)[1:]
	res = run(t, site, append(retry, "--wait")...)
	if res.Exit != 0 || !strings.HasSuffix(res.Stdout, `"Rye bread" into German with WordPress AI: 1 of 1 done. 15 words.`+"\n") {
		t.Fatalf("%s: exit %d\n%s\n%s", start, res.Exit, res.Stdout, res.Stderr)
	}
}

// An item without a title, which the plugin sends for pages the login may
// not read, is named by its kind and the page's ID from object, never by
// the item's own ID.
func TestItemLabelReadsThePage(t *testing.T) {
	var it runItem
	if err := json.Unmarshal([]byte(`{"id":"01JD5A9Q2B7C4D6E8F0G1H3J5K","object":{"kind":"term","id":7},"post":null,"title":null}`), &it); err != nil {
		t.Fatal(err)
	}
	if got := itemLabel(it); got != "term 7" {
		t.Fatalf("label %q", got)
	}
	title := "Contact"
	it.Title = &title
	if got := itemLabel(it); got != `term "Contact"` {
		t.Fatalf("label %q", got)
	}
}

// A page the login may not read has no ID and no title in a run: it is
// called that, never "post 0".
func TestItemLabelOfAPageTheLoginMayNotRead(t *testing.T) {
	for kind, want := range map[string]string{"post": "a post you may not see", "media": "an image you may not see"} {
		var it runItem
		if err := json.Unmarshal([]byte(`{"id":"01JD5A9Q2B7C4D6E8F0G1H3J5K","object":{"kind":"`+kind+`","id":null},"post":null,"title":null,"note":null}`), &it); err != nil {
			t.Fatal(err)
		}
		if got := itemLabel(it); got != want {
			t.Errorf("%s: label %q, want %q", kind, got, want)
		}
	}
}

// A run's human views print the plugin's words, and the CLI's own when the
// plugin sends none.
func TestRunViewsFallBackWithoutThePluginsWords(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.DropEstimateWords(true)
	res := run(t, site, "translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--dry-run")
	if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "2 pages into German with WordPress AI (your own AI key). 30 words, 8 parts.\n") {
		t.Fatalf("dry run: exit %d\n%s", res.Exit, res.Stdout)
	}
	res = run(t, site, "translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--yes", "--wait")
	if res.Exit != 0 || res.Stdout != "Done: 2 pages translated.\nSent 30 words to WordPress AI.\n" {
		t.Fatalf("run: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
}

// coverage, and the coverage part of status, follow discovery's
// features.coverage.
func TestCoverageFollowsItsDiscoveryFlag(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{Features: map[string]any{"coverage": false}})
	site := loggedIn(srv.URL)
	res := run(t, site, "coverage", "--json")
	e := decodeObject(t, res.Stderr)
	if res.Exit != 5 || e["code"] != "cli_feature_unavailable" || e["details"].(map[string]any)["feature"] != "coverage" {
		t.Fatalf("coverage: exit %d %s", res.Exit, res.Stderr)
	}
	res = run(t, site, "status", "--json")
	if res.Exit != 0 || decodeObject(t, res.Stdout)["coverage_available"] != false {
		t.Fatalf("status: exit %d %s", res.Exit, res.Stdout)
	}
	if n := len(srv.Site.RequestsFor("GET", "/coverage")); n != 0 {
		t.Fatalf("%d coverage requests with the flag off", n)
	}
}

// When the site refuses the site texts, its message is printed as it is.
func TestSiteTextsRefusalReadsAsThePluginSendsIt(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	res := run(t, loggedIn(srv.URL), "site-texts", "set", "de", "--set", "nope=Text")
	if res.Exit != 1 || !strings.Contains(res.Stderr, "Error: Some site texts are not valid. Nothing was saved.") {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
}

// The site's guide says per source whether it updates translations by
// itself, never that SiteChorus never changes a translation by itself.
func TestGuideSaysWhichSourcesUpdateByThemselves(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	srv.Site.SetAutoUpdate("unspar", true, runsClock())
	res := run(t, loggedIn(srv.URL), "guide")
	if res.Exit != 0 || strings.Contains(res.Stdout, "never changes a translation by itself") ||
		!strings.Contains(res.Stdout, "WordPress AI (`wordpress-ai`) does not update translations by itself.") ||
		!strings.Contains(res.Stdout, "UnSpar (`unspar`) updates the translations it made by itself a few minutes after an original changes") {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
}
