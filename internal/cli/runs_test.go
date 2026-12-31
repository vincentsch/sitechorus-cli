package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// runsClock is the fake site's fixed time in the run tests.
var runsClock = func() time.Time { return time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC) }

func startRunsFake(t *testing.T, opts fakesite.Options) *fakesite.Server {
	t.Helper()
	opts.Now = runsClock
	return fakesite.Start(t, opts)
}

func testDeps() deps {
	return deps{
		sleep: func(context.Context, time.Duration) error { return nil },
		build: func() buildInfo {
			return buildInfo{Version: "dev", Commit: "abc1234", Go: "go1.27.2", OS: "linux", Arch: "amd64"}
		},
	}
}

// runDeps runs sitechorus with d; terminal says whether a person at a
// terminal can answer questions on stdin.
func runDeps(t *testing.T, d deps, e env, stdin string, terminal bool, args ...string) testutil.Result {
	t.Helper()
	dir := t.TempDir()
	return runApp(newApp(d), testutil.Options{
		Stdin:         strings.NewReader(stdin),
		LookupEnv:     func(k string) (string, bool) { v, ok := e[k]; return v, ok },
		UserConfigDir: func() (string, error) { return dir, nil },
		TerminalSet:   true,
		Terminal:      terminal,
	}, args...)
}

// bodies decodes the JSON bodies of the requests for one route.
func bodies(t *testing.T, site *fakesite.Site, method, route string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, r := range site.RequestsFor(method, route) {
		var body map[string]any
		if len(r.Body) > 0 {
			if err := json.Unmarshal(r.Body, &body); err != nil {
				t.Fatalf("%s %s body: %v", method, route, err)
			}
		}
		out = append(out, body)
	}
	return out
}

// estimateID makes a fresh estimate with a dry run and returns its ID.
func estimateID(t *testing.T, e env, args ...string) string {
	t.Helper()
	res := run(t, e, append(args, "--dry-run", "--json")...)
	if res.Exit != 0 {
		t.Fatalf("dry run %v: exit %d %s", args, res.Exit, res.Stderr)
	}
	v := decodeObject(t, res.Stdout)
	est, _ := v["estimate"].(map[string]any)
	if est == nil {
		t.Fatalf("dry run without estimate: %s", res.Stdout)
	}
	return est["id"].(string)
}

// TestRunsGoldenOutput records the run and source commands in one session
// against one fake site, in human and JSON form: estimates and dry runs,
// starts, waiting, failed items and their retry, the one-page and one-part
// runs, and the refusals.
func TestRunsGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	older := loggedIn(srv.MountURL(fakesite.MountOlder))
	const first = "01JJ0B00000000000000000001"
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
		before func()
	}{
		{"sources-list", site, []string{"sources", "list"}, 0, func() { srv.Site.SetAutoUpdate("wordpress-ai", true, runsClock()) }},
		{"sources-list-json", site, []string{"sources", "list", "--json"}, 0, nil},
		{"sources-show", site, []string{"sources", "show", "unspar"}, 0, nil},
		{"sources-show-automatic", site, []string{"sources", "show", "wordpress-ai"}, 0, nil},
		{"sources-show-json", site, []string{"sources", "show", "wordpress-ai", "--json"}, 0, nil},
		{"error-sources-show-missing", site, []string{"sources", "show", "nope"}, 5, nil},
		{"sources-set-dry-run", site, []string{"sources", "set", "wordpress-ai", "--cap", "50,000", "--dry-run"}, 0, nil},
		{"sources-set", site, []string{"sources", "set", "wordpress-ai", "--cap", "50000"}, 0, nil},
		{"sources-set-json", site, []string{"sources", "set", "unspar", "--set", "quality=standard", "--cap", "none", "--json"}, 0, nil},
		{"sources-test-dry-run", site, []string{"sources", "test", "wordpress-ai", "--dry-run"}, 0, nil},
		{"sources-test", site, []string{"sources", "test", "wordpress-ai"}, 0, nil},
		{"error-sources-test-not-ready-json", site, []string{"sources", "test", "unspar", "--json"}, 1, func() { srv.Site.SetSourceReady("unspar", false, "not_connected") }},
		{"translate-dry-run", site, []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai", "--dry-run"}, 0, func() { srv.Site.SetSourceReady("unspar", true, "") }},
		{"translate-dry-run-json", site, []string{"translate", "21", "23", "--edition", "es", "--source", "unspar", "--dry-run", "--json"}, 0, nil},
		{"error-translate-no-yes", site, []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai", "--no-prompt"}, 1, nil},
		{"error-translate-no-yes-json", site, []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai", "--json"}, 1, nil},
		{"translate-confirm", site, []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai", "--confirm-estimate", first, "--yes", "--idempotency-key", "translate-de-missing"}, 0, nil},
		{"translate-confirm-replay-json", site, []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai", "--confirm-estimate", first, "--yes", "--idempotency-key", "translate-de-missing", "--json", "--include-meta"}, 0, nil},
		// The run stands still meanwhile: once it has translated every page,
		// the site has nothing to do and looks at no estimate.
		{"error-translate-estimate-used", site, []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai", "--confirm-estimate", first, "--yes"}, 1, func() { srv.Site.SetJobStep(0) }},
		{"jobs-wait", site, []string{"jobs", "wait", first}, 0, func() { srv.Site.SetJobStep(2) }},
		{"jobs-show", site, []string{"jobs", "show", first}, 0, nil},
		{"jobs-show-json", site, []string{"jobs", "show", first, "--json"}, 0, nil},
		{"jobs-show-estimate", site, []string{"jobs", "show", "01JJ0B00000000000000000002"}, 0, nil},
		{"jobs-cancel-finished-dry-run", site, []string{"jobs", "cancel", first, "--dry-run"}, 1, nil},
		{"jobs-retry-none", site, []string{"jobs", "retry", first}, 0, nil},
		{"translations-add-source-dry-run", site, []string{"translations", "add", "14", "--edition", "es", "--source", "wordpress-ai", "--draft", "--dry-run"}, 0, nil},
		{"translations-add-source", site, []string{"translations", "add", "14", "--edition", "es", "--source", "wordpress-ai", "--yes"}, 0, nil},
		{"translate-manual-wait-json", site, []string{"translate", "21", "--edition", "es", "--source", "manual", "--wait", "--json"}, 0, nil},
		{"error-translate-wait-failed", site, []string{"translate", "--all", "--edition", "es", "--source", "wordpress-ai", "--yes", "--wait"}, 1, func() {
			srv.Site.FailItem(23, "es", "sitechorus_placeholder_mismatch", "The translation did not keep the link markers in 1 part.")
		}},
		{"jobs-list", site, []string{"jobs", "list"}, 0, nil},
		{"jobs-list-json", site, []string{"jobs", "list", "--limit", "1", "--json"}, 0, nil},
		{"jobs-retry-dry-run", site, []string{"jobs", "retry", "01JJ0B00000000000000000008", "--source", "unspar", "--draft", "--dry-run"}, 0, nil},
		{"jobs-retry-wait", site, []string{"jobs", "retry", "01JJ0B00000000000000000008", "--yes", "--wait"}, 0, func() { srv.Site.FailItem(23, "es", "", "") }},
		{"sync-update-dry-run", site, []string{"sync", "44", "--edition", "de", "--update", "--dry-run"}, 0, nil},
		{"sync-update-json", site, []string{"sync", "44", "--edition", "de", "--update", "--yes", "--wait", "--json"}, 0, nil},
		{"conflicts-resolve-take-dry-run", site, []string{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--take", "--source", "unspar", "--dry-run"}, 0, nil},
		{"conflicts-resolve-take", site, []string{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--take", "--source", "unspar", "--yes", "--wait"}, 0, nil},
		// A run that UnSpar's credits do not cover starts, and its items
		// fail when their turn comes, as on the plugin.
		{"error-insufficient-credits", site, []string{"translate", "--all", "--edition", "de", "--source", "unspar", "--yes", "--wait"}, 1, func() { srv.Site.SetCredits("unspar", 0) }},
		{"error-api-post-jobs", site, []string{"api", "post", "/jobs", "--field", "source=manual"}, 1, nil},
		{"error-translate-older", older, []string{"translate", "21", "--edition", "de", "--source", "manual"}, 5, nil},
		{"error-jobs-show-missing-json", site, []string{"jobs", "show", "01JJ0B99999999999999999999", "--json"}, 5, nil},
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
		golden(t, step.golden+".txt", out)
	}
}

func TestMoneyFlow(t *testing.T) {
	estimate := []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "wordpress-ai"}

	t.Run("a free source starts without asking", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		res := run(t, loggedIn(srv.URL), "translate", "21", "--edition", "es", "--source", "manual", "--no-prompt")
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Started run ") || !strings.Contains(res.Stderr, "\"Plum cake\" into Spanish by hand: 1 post, about 15 words. Nothing is sent anywhere.\nEstimate ") {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		est, starts := bodies(t, srv.Site, "POST", "/jobs/estimate"), bodies(t, srv.Site, "POST", "/jobs")
		if len(est) != 1 || len(starts) != 1 || starts[0]["confirm_estimate"] == nil {
			t.Fatalf("estimates %v, starts %v", est, starts)
		}
	})

	t.Run("a paid source without --yes starts nothing when sitechorus cannot ask", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		for _, extra := range [][]string{{"--no-prompt"}, {"--json"}, nil} {
			res := run(t, loggedIn(srv.URL), append(estimate, extra...)...)
			if res.Exit != 1 || !strings.Contains(res.Stderr, "Add --yes to confirm the estimate of") {
				t.Fatalf("%v: exit %d\n%s", extra, res.Exit, res.Stderr)
			}
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
			t.Fatalf("%d starts sent", n)
		}
	})

	t.Run("a paid source with --yes sends the fresh estimate", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		// People see the estimate on stderr even when --yes answers for them.
		res := run(t, loggedIn(srv.URL), append(estimate, "--yes")...)
		if res.Exit != 0 || !strings.HasPrefix(res.Stderr, "4 posts into German with WordPress AI: 4 posts, about 1,427 words. Runs with your key; WordPress AI does not report a price.\nEstimate ") {
			t.Fatalf("human: exit %d\n%s", res.Exit, res.Stderr)
		}
		srv = startRunsFake(t, fakesite.Options{})
		res = run(t, loggedIn(srv.URL), append(estimate, "--yes", "--json")...)
		if res.Exit != 0 || res.Stderr != "" {
			t.Fatalf("exit %d stderr %q", res.Exit, res.Stderr)
		}
		reqs := srv.Site.RequestsFor("POST", "/jobs/estimate")
		if len(reqs) != 1 {
			t.Fatalf("%d estimates", len(reqs))
		}
		starts := bodies(t, srv.Site, "POST", "/jobs")
		job := decodeObject(t, res.Stdout)["job"].(map[string]any)
		if len(starts) != 1 || starts[0]["confirm_estimate"] != job["id"] || job["id"] != "01JJ0B00000000000000000001" {
			t.Fatalf("start %v, job %v", starts, job["id"])
		}
		if reqs[0].Header.Get("Idempotency-Key") == srv.Site.RequestsFor("POST", "/jobs")[0].Header.Get("Idempotency-Key") {
			t.Fatal("the estimate and the start share an idempotency key")
		}
	})

	t.Run("--confirm-estimate sends that estimate and still needs a yes", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		id := estimateID(t, site, estimate...)
		srv.Site.ResetRequests()
		args := append(append([]string{}, estimate...), "--confirm-estimate", id)
		res := run(t, site, append(args, "--no-prompt")...)
		if res.Exit != 1 || !strings.Contains(res.Stderr, "Next: sitechorus translate --edition de --status missing --type post --source wordpress-ai --confirm-estimate "+id+" --yes") {
			t.Fatalf("without --yes: exit %d %s", res.Exit, res.Stderr)
		}
		// A free estimate needs the confirmation too.
		free := estimateID(t, site, "translate", "21", "--edition", "es", "--source", "manual")
		if res := run(t, site, "translate", "21", "--edition", "es", "--source", "manual", "--confirm-estimate", free, "--no-prompt"); res.Exit != 1 {
			t.Fatalf("free estimate without --yes: exit %d", res.Exit)
		}
		srv.Site.ResetRequests()
		res = run(t, site, append(args, "--yes")...)
		if res.Exit != 0 {
			t.Fatalf("with --yes: exit %d %s", res.Exit, res.Stderr)
		}
		starts := bodies(t, srv.Site, "POST", "/jobs")
		if len(starts) != 1 || starts[0]["confirm_estimate"] != id || len(srv.Site.RequestsFor("POST", "/jobs/estimate")) != 0 {
			t.Fatalf("starts %v, estimates %d", starts, len(srv.Site.RequestsFor("POST", "/jobs/estimate")))
		}
		if len(srv.Site.RequestsFor("GET", "/jobs/"+id)) != 1 {
			t.Fatal("the estimate was not read")
		}
	})

	t.Run("repeating a confirmed start with the same key reports the same run", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		id := estimateID(t, site, estimate...)
		args := append(append([]string{}, estimate...), "--confirm-estimate", id, "--yes", "--idempotency-key", "fr-missing", "--json", "--include-meta")
		var jobs []any
		for i := 0; i < 2; i++ {
			res := run(t, site, args...)
			if res.Exit != 0 {
				t.Fatalf("start %d: exit %d %s", i, res.Exit, res.Stderr)
			}
			v := decodeObject(t, res.Stdout)
			jobs = append(jobs, v["data"].(map[string]any)["job"].(map[string]any)["id"])
			replayed := v["meta"].(map[string]any)["idempotency"].(map[string]any)["replayed"]
			if replayed != (i == 1) {
				t.Fatalf("start %d replayed %v", i, replayed)
			}
		}
		if jobs[0] != id || jobs[1] != id {
			t.Fatalf("jobs %v", jobs)
		}
		res := run(t, site, "jobs", "list", "--json")
		if n := len(decodeObject(t, res.Stdout)["items"].([]any)); n != 1 {
			t.Fatalf("%d runs on the site", n)
		}
	})

	t.Run("estimate errors stop without a second start", func(t *testing.T) {
		for _, tc := range []struct {
			name, code string
			args       func(id string) []string
			before     func(site *fakesite.Site)
		}{
			{"expired", "sitechorus_estimate_expired", nil, func(site *fakesite.Site) { site.Advance(2 * time.Hour) }},
			{"changed", "sitechorus_estimate_changed", nil, func(site *fakesite.Site) { site.EditPart(21, "title", "Plum cake, revised") }},
			{"mismatch", "sitechorus_estimate_mismatch", func(id string) []string {
				return []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "unspar", "--confirm-estimate", id, "--yes"}
			}, nil},
			{"used", "sitechorus_estimate_used", nil, func(site *fakesite.Site) {}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				srv := startRunsFake(t, fakesite.Options{})
				site := loggedIn(srv.URL)
				id := estimateID(t, site, estimate...)
				args := append(append([]string{}, estimate...), "--confirm-estimate", id, "--yes", "--json")
				if tc.args != nil {
					args = append(tc.args(id), "--json")
				}
				if tc.name == "used" {
					if res := run(t, site, args...); res.Exit != 0 {
						t.Fatalf("first start: %s", res.Stderr)
					}
				}
				if tc.before != nil {
					tc.before(srv.Site)
				}
				srv.Site.ResetRequests()
				res := run(t, site, args...)
				e := decodeObject(t, res.Stderr)
				if res.Exit != 1 || e["code"] != tc.code || e["next_step"] == nil {
					t.Fatalf("exit %d %s", res.Exit, res.Stderr)
				}
				if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 1 {
					t.Fatalf("%d starts", n)
				}
				if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 0 {
					t.Fatalf("%d new estimates", n)
				}
			})
		}
	})

	t.Run("the question accepts only an explicit yes", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		for _, answer := range []string{"", "\n", "maybe\n", "n\n", "yes please\n"} {
			res := runAnswering(t, site, answer, estimate...)
			if !strings.Contains(res.Stderr, "Translate 4 pages (") {
				t.Fatalf("answer %q: exit %d\n%s", answer, res.Exit, res.Stderr)
			}
			assertCancelled(t, res, "Cancelled. Nothing was started.")
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
			t.Fatalf("%d starts after no", n)
		}
		res := runAnswering(t, site, "y\n", estimate...)
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Started run ") || !strings.Contains(res.Stderr, "4 posts into German with WordPress AI: 4 posts, about 1,427 words") {
			t.Fatalf("yes: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		// Credits are named in the question.
		res = runAnswering(t, site, "\n", "translate", "21", "--edition", "es", "--source", "unspar")
		if !strings.Contains(res.Stderr, "Translate 1 page for 1 credit?") {
			t.Fatalf("credits question:\n%s", res.Stderr)
		}
	})

	t.Run("the one-part estimate of a take confirms the real call", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		take := []string{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--take", "--source", "wordpress-ai"}
		res := run(t, site, append(take, "--dry-run", "--json")...)
		v := decodeObject(t, res.Stdout)
		est := v["estimate"].(map[string]any)
		// The plugin's dry run answers the estimate without a run.
		if est["segments"] != 1.0 || v["job"] != nil || est["title"] != "A new translation of one part into German with WordPress AI" {
			t.Fatalf("dry run: %s", res.Stdout)
		}
		res = run(t, site, append(take, "--confirm-estimate", est["id"].(string), "--yes", "--wait")...)
		if res.Exit != 0 || res.Stdout != "A new translation of one part into German with WordPress AI: 1 of 1 done. 7 words.\n" {
			t.Fatalf("take: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		sent := bodies(t, srv.Site, "POST", "/content/post/40/conflicts")
		last := sent[len(sent)-1]
		if last["confirm_estimate"] != est["id"] || last["resolution"] != "take" || last["key"] != "blocks/3/p" {
			t.Fatalf("sent %v", last)
		}
		res = run(t, site, "conflicts", "list", "40", "--edition", "de", "--json")
		if strings.Contains(res.Stdout, `"blocks/3/p"`) {
			t.Fatalf("the decision is still open:\n%s", res.Stdout)
		}
	})

	t.Run("removing a part the original dropped needs no run support", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{Features: map[string]any{"jobs": false}})
		site := loggedIn(srv.URL)
		srv.Site.EditByHand(40, "de", "blocks/9/p", "Entferne gelbe Blätter, von Hand.")
		res := run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/9/p", "--take", "--dry-run")
		if res.Exit != 0 || !strings.Contains(res.Stdout, `Remove part "blocks/9/p" from post 41`) {
			t.Fatalf("dry run: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		res = run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/9/p", "--take")
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, `Removed part "blocks/9/p" from post 41, as the original no longer has it.`) {
			t.Fatalf("take a removed part: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		// A fresh translation of a changed part is a run, which this site
		// cannot start.
		res = run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--take", "--source", "wordpress-ai", "--yes", "--json")
		if res.Exit != 5 || decodeObject(t, res.Stderr)["code"] != "cli_feature_unavailable" {
			t.Fatalf("take a changed part: exit %d %s", res.Exit, res.Stderr)
		}
		if n := len(bodies(t, srv.Site, "POST", "/content/post/40/conflicts")); n != 4 {
			t.Fatalf("%d conflicts requests, want three for the removal (two dry runs and the real one) and the dry run of the take", n)
		}
	})

	t.Run("too few credits start the run, and its failed items say to buy credits first", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		srv.Site.SetCredits("unspar", 0)
		site := loggedIn(srv.URL)
		dry := run(t, site, "translate", "21", "--edition", "es", "--source", "unspar", "--dry-run")
		if dry.Exit != 0 || !strings.Contains(dry.Stdout, "UnSpar counts 15 words: 1 credit of your 0.") {
			t.Fatalf("dry run: exit %d\n%s%s", dry.Exit, dry.Stdout, dry.Stderr)
		}
		res := run(t, site, "translate", "21", "--edition", "es", "--source", "unspar", "--yes", "--wait", "--json")
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		text, _ := next["text"].(string)
		if res.Exit != 1 || e["code"] != "cli_run_incomplete" || next["cli"] != nil ||
			!strings.HasPrefix(text, "Not enough credits when this item's turn came. Buy UnSpar credits, then retry the failed items. Then run: sitechorus jobs retry ") {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		id := decodeObject(t, res.Stdout)["id"].(string)
		show := run(t, site, "jobs", "show", id)
		if show.Exit != 0 || !strings.Contains(show.Stdout, "\nNot enough credits when this item's turn came. Buy UnSpar credits, then retry the failed items. Then run: sitechorus jobs retry "+id+"\n") {
			t.Fatalf("jobs show: exit %d\n%s%s", show.Exit, show.Stdout, show.Stderr)
		}
	})

	t.Run("a start refused for missing credits names them with where to buy them", func(t *testing.T) {
		// Older plugins refused the start itself.
		srv := startRunsFake(t, fakesite.Options{})
		srv.Site.QueueFaults("POST", "/jobs", fakesite.Fault{Status: 402, Code: "sitechorus_insufficient_credits", Message: "UnSpar has not enough credits for this run.",
			Details: map[string]any{"needed": 1, "available": 0, "missing": 1, "purchase_url": "https://unspar.example/credits"}})
		res := run(t, loggedIn(srv.URL), "translate", "21", "--edition", "es", "--source", "unspar", "--yes")
		if res.Exit != 1 || !strings.Contains(res.Stderr, "1 credit missing (the run needs 1 credit, 0 credits left). Buy credits at https://unspar.example/credits.") {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
	})
}

// TestNothingToDoGoldenOutput records every command that can ask for a run
// without any work, as a dry run and for real, for people and as JSON: a
// status that matches nothing, a retry whose items a later run has done,
// and an update of one page that is up to date or only updated by hand. It
// also records the dry run of a free source for one page, whose estimate
// the site does not keep.
func TestNothingToDoGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	// Every page gets its German version, one of them only at the retry.
	srv.Site.FailItem(23, "de", "sitechorus_source_failed", "The provider did not answer.")
	missing := []string{"translate", "--edition", "de", "--status", "missing", "--source", "wordpress-ai"}
	if res := run(t, site, append(missing, "--yes", "--wait")...); res.Exit != 1 {
		t.Fatalf("run with a failed item: exit %d\n%s", res.Exit, res.Stderr)
	}
	const failed = "01JJ0B00000000000000000001"
	srv.Site.FailItem(23, "de", "", "")
	if res := run(t, site, "jobs", "retry", failed, "--yes", "--wait"); res.Exit != 0 {
		t.Fatalf("first retry: exit %d\n%s", res.Exit, res.Stderr)
	}
	runs := runCount(t, site)
	for _, step := range []struct {
		golden string
		args   []string
	}{
		{"nothing-translate-dry-run", append(missing, "--dry-run")},
		{"nothing-translate-dry-run-json", append(missing, "--dry-run", "--json")},
		{"nothing-translate", missing},
		{"nothing-translate-json", append(missing, "--json")},
		{"nothing-translate-wait", append(missing, "--yes", "--wait")},
		{"nothing-translate-free", []string{"translate", "--edition", "de", "--status", "missing", "--source", "manual", "--wait"}},
		{"nothing-jobs-retry-dry-run", []string{"jobs", "retry", failed, "--dry-run"}},
		{"nothing-jobs-retry-dry-run-json", []string{"jobs", "retry", failed, "--dry-run", "--json"}},
		{"nothing-jobs-retry", []string{"jobs", "retry", failed}},
		{"nothing-jobs-retry-json", []string{"jobs", "retry", failed, "--wait", "--json"}},
		{"nothing-sync-update-dry-run", []string{"sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai", "--dry-run"}},
		{"nothing-sync-update-dry-run-json", []string{"sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai", "--dry-run", "--json"}},
		{"nothing-sync-update", []string{"sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai"}},
		{"nothing-sync-update-json", []string{"sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai", "--wait", "--json"}},
		{"nothing-sync-update-by-hand-dry-run", []string{"sync", "40", "--edition", "de", "--update", "--source", "manual", "--dry-run"}},
		{"nothing-sync-update-by-hand", []string{"sync", "40", "--edition", "de", "--update", "--source", "manual"}},
		{"translations-add-by-hand-dry-run", []string{"translations", "add", "21", "--edition", "es", "--source", "manual", "--dry-run"}},
		{"translations-add-by-hand-dry-run-json", []string{"translations", "add", "21", "--edition", "es", "--source", "manual", "--dry-run", "--json"}},
	} {
		res := run(t, site, step.args...)
		if res.Exit != 0 || strings.Contains(res.Stdout+res.Stderr, "--confirm-estimate") || strings.Contains(res.Stdout+res.Stderr, "is valid for one hour") {
			t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if strings.HasSuffix(step.golden, "-json") {
			assertOneJSONValue(t, res.Stdout)
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		golden(t, step.golden+".txt", strings.ReplaceAll(out, srv.URL, fakeHost))
	}
	if n := runCount(t, site); n != runs {
		t.Fatalf("%d runs on the site, want the %d from before", n, runs)
	}
}

// runCount is how many runs the site has.
func runCount(t *testing.T, e env) int {
	t.Helper()
	res := run(t, e, "jobs", "list", "--all", "--json")
	if res.Exit != 0 {
		t.Fatalf("jobs list: exit %d %s", res.Exit, res.Stderr)
	}
	return len(decodeObject(t, res.Stdout)["items"].([]any))
}

func TestNothingToDo(t *testing.T) {
	unmatched := []string{"translate", "--edition", "de", "--status", "missing", "--search", "no such title"}

	t.Run("the reason is true for what was asked", func(t *testing.T) {
		const unspecific = "Nothing to translate: nothing matches the selection."
		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"translate", "--edition", "de", "--status", "missing"}, "Nothing to translate: no published page, post, category or tag is missing in German."},
			{[]string{"translate", "--edition", "es", "--status", "outdated"}, "Nothing to translate: no published page, post, category or tag is outdated in Spanish."},
			{[]string{"translate", "--edition", "es", "--status", "draft", "--publish"}, "Nothing to translate: no published page, post, category or tag is only a draft in Spanish."},
			{[]string{"translate", "--edition", "es", "--status", "outdated", "--type", "page"}, unspecific},
			{[]string{"translate", "--edition", "es", "--status", "missing", "--search", "no such title"}, unspecific},
			{[]string{"translate", "--edition", "es", "--status", "draft", "--modified-after", "2026-10-01"}, unspecific},
			{[]string{"translate", "--edition", "es", "--status", "outdated", "--again"}, unspecific},
			{[]string{"translate", "--edition", "es", "--again"}, unspecific},
			{[]string{"translate", "--edition", "de", "--kind", "media", "--status", "missing"}, unspecific},
		} {
			srv := startRunsFake(t, fakesite.Options{})
			site := loggedIn(srv.URL)
			// Every page and image gets its German version first.
			for _, args := range [][]string{{"--status", "missing"}, {"--kind", "media", "--status", "missing"}} {
				res := run(t, site, append([]string{"translate", "--edition", "de", "--source", "wordpress-ai", "--yes", "--wait"}, args...)...)
				if res.Exit != 0 {
					t.Fatalf("%v: exit %d %s", args, res.Exit, res.Stderr)
				}
			}
			runs := runCount(t, site)
			for _, source := range []string{"wordpress-ai", "manual"} {
				if text := strings.Join(tc.args, " "); source == "manual" && (strings.Contains(text, "--again") || strings.Contains(text, "media")) {
					continue // By hand neither translates again nor fills image texts.
				}
				args := append(append([]string{}, tc.args...), "--source", source)
				res := run(t, site, append(args, "--dry-run")...)
				if res.Exit != 0 || res.Stdout != tc.want+"\nNothing was changed.\n" || res.Stderr != "" {
					t.Errorf("%v --dry-run: exit %d\n%s%s", args, res.Exit, res.Stdout, res.Stderr)
				}
				res = run(t, site, append(args, "--no-prompt")...)
				if res.Exit != 0 || res.Stdout != tc.want+"\nNo run was started.\n" || res.Stderr != "" {
					t.Errorf("%v: exit %d\n%s%s", args, res.Exit, res.Stdout, res.Stderr)
				}
			}
			if n := runCount(t, site); n != runs {
				t.Errorf("%v: %d runs, want %d", tc.args, n, runs)
			}
		}
	})

	t.Run("nobody is asked, and the start still goes out with the site's estimate", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		res := runAnswering(t, site, "", append(unmatched, "--source", "wordpress-ai")...)
		if res.Exit != 0 || res.Stderr != "" || !strings.HasSuffix(res.Stdout, "\nNo run was started.\n") {
			t.Fatalf("translate: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		starts := bodies(t, srv.Site, "POST", "/jobs")
		if len(starts) != 1 || starts[0]["confirm_estimate"] != "01JJ0B00000000000000000001" {
			t.Fatalf("starts %v", starts)
		}
		// The site keeps no estimate for one page that needs nothing, so
		// the start names none.
		res = runAnswering(t, site, "", "sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai")
		if want := "\"Pruning roses\" into German with WordPress AI: Already up to date.\nNo run was started.\n"; res.Exit != 0 || res.Stderr != "" || res.Stdout != want {
			t.Fatalf("sync: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		updates := bodies(t, srv.Site, "POST", "/content/post/42/sync")
		if _, named := updates[len(updates)-1]["confirm_estimate"]; len(updates) != 2 || named {
			t.Fatalf("updates %v", updates)
		}
		if n := runCount(t, site); n != 0 {
			t.Fatalf("%d runs on the site", n)
		}
	})

	t.Run("an empty estimate named with --confirm-estimate needs no yes", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		args := append(append([]string{}, unmatched...), "--source", "wordpress-ai")
		id := estimateID(t, site, args...)
		args = append(args, "--confirm-estimate", id)
		for flag, outcome := range map[string]string{"--dry-run": "Nothing was changed.", "--no-prompt": "No run was started."} {
			res := run(t, site, append(args, flag)...)
			if res.Exit != 0 || res.Stdout != "Nothing to translate: nothing matches the selection.\n"+outcome+"\n" || res.Stderr != "" {
				t.Fatalf("%s: exit %d\n%s%s", flag, res.Exit, res.Stdout, res.Stderr)
			}
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 1 {
			t.Fatalf("%d estimates", n)
		}
	})

	t.Run("an approved estimate whose pages were translated meanwhile", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		missing := []string{"translate", "--edition", "de", "--status", "missing", "--source", "wordpress-ai"}
		id := estimateID(t, site, missing...)
		if res := run(t, site, append(missing, "--yes", "--wait")...); res.Exit != 0 {
			t.Fatalf("the other run: exit %d %s", res.Exit, res.Stderr)
		}
		runs := runCount(t, site)
		confirm := append(missing, "--confirm-estimate", id, "--yes", "--wait")
		res := run(t, site, confirm...)
		want := "Nothing the estimate covered is left to translate, so nothing was started.\nNo run was started.\n"
		if res.Exit != 0 || res.Stdout != want {
			t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		res = run(t, site, append(confirm, "--json")...)
		v := decodeObject(t, res.Stdout)
		if res.Exit != 0 || v["action"] != "start_run" || v["dry_run"] != false || v["changed"] != false || v["job"] != nil || v["reserved"] != float64(0) || v["cost"] != nil ||
			v["note"] != "Nothing the estimate covered is left to translate, so nothing was started." || fmt.Sprint(v["summary"]) != "[Nothing the estimate covered is left to translate, so nothing was started.]" {
			t.Fatalf("--json: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		if items, _ := v["estimate"].(map[string]any)["items"].(map[string]any); items["create"] != float64(0) || items["update"] != float64(0) || items["total"] != float64(0) {
			t.Fatalf("the new estimate: %v", v["estimate"])
		}
		if n := runCount(t, site); n != runs {
			t.Fatalf("%d runs, want %d", n, runs)
		}
	})

	t.Run("a confirmed estimate whose work was done since starts nothing", func(t *testing.T) {
		// Named pages and the update of one page count the items they
		// leave out as skipped, so the new estimate's total is above 0
		// while nothing is left to create or update.
		for _, tc := range []struct {
			name   string
			args   []string
			finish []string
			starts string
			total  float64
		}{
			{"named pages", []string{"translate", "12", "14", "--edition", "de", "--source", "wordpress-ai"},
				[]string{"translate", "14", "--edition", "de", "--source", "wordpress-ai", "--yes", "--wait"}, "/jobs", 2},
			{"the update of one page", []string{"sync", "44", "--edition", "de", "--update", "--source", "wordpress-ai"},
				[]string{"sync", "44", "--edition", "de", "--update", "--source", "wordpress-ai", "--yes", "--wait"}, "/content/post/44/sync", 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				srv := startRunsFake(t, fakesite.Options{})
				site := loggedIn(srv.URL)
				dry := run(t, site, append(tc.args, "--dry-run", "--json")...)
				var answer struct {
					Estimate struct {
						ID string `json:"id"`
					} `json:"estimate"`
				}
				if dry.Exit != 0 || json.Unmarshal([]byte(dry.Stdout), &answer) != nil || answer.Estimate.ID == "" {
					t.Fatalf("dry run: exit %d\n%s%s", dry.Exit, dry.Stdout, dry.Stderr)
				}
				if res := run(t, site, tc.finish...); res.Exit != 0 {
					t.Fatalf("the other run: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
				}
				runs := runCount(t, site)
				before := len(srv.Site.Requests())
				res := run(t, site, append(tc.args, "--confirm-estimate", answer.Estimate.ID, "--yes", "--wait", "--json")...)
				v := decodeObject(t, res.Stdout)
				items, _ := v["estimate"].(map[string]any)["items"].(map[string]any)
				if res.Exit != 0 || v["dry_run"] != false || v["changed"] != false || v["job"] != nil || items["total"] != tc.total || items["create"] != float64(0) || items["update"] != float64(0) ||
					v["note"] != "Nothing the estimate covered is left to translate, so nothing was started." {
					t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
				}
				// The run's estimate, then the refused start; nothing more.
				var after []string
				for _, r := range srv.Site.Requests()[before:] {
					if r.Route != "/" {
						after = append(after, r.Method+" "+r.Route)
					}
				}
				if fmt.Sprint(after) != "[GET /jobs/"+answer.Estimate.ID+" POST "+tc.starts+"]" {
					t.Fatalf("requests after the other run: %v", after)
				}
				if n := runCount(t, site); n != runs {
					t.Fatalf("%d runs, want %d", n, runs)
				}
			})
		}
	})

	t.Run("work that appears before the start", func(t *testing.T) {
		// A paid source never starts what nobody has seen: the site
		// refuses, and its words come through.
		appears := func(srv *fakesite.Server, route string, change func()) {
			srv.Site.BeforeAnswer(func(r fakesite.Request) {
				if r.Method == "POST" && r.Route == route && r.Query.Get("dry_run") != "true" {
					change()
				}
			})
		}
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		appears(srv, "/content/post/42/sync", func() { srv.Site.EditPart(42, "blocks/0/p", "Prune before the first leaves.") })
		res := run(t, site, "sync", "42", "--edition", "de", "--update", "--source", "wordpress-ai", "--json")
		if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "sitechorus_estimate_required" {
			t.Fatalf("a page outdated by now: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		appears(srv, "/jobs", func() { srv.Site.AddPosts("en", "No such title", 1) })
		res = run(t, site, append(unmatched, "--source", "wordpress-ai", "--json")...)
		if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "sitechorus_estimate_changed" {
			t.Fatalf("a page to translate by now: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		if n := runCount(t, site); n != 0 {
			t.Fatalf("%d runs on the site", n)
		}

		// The estimate binds a free source as well: the site refuses the
		// start, and nothing runs.
		for _, wait := range []bool{false, true} {
			srv := startRunsFake(t, fakesite.Options{})
			site := loggedIn(srv.URL)
			appears(srv, "/jobs", func() { srv.Site.AddPosts("en", "No such title", 1) })
			args := append(append([]string{}, unmatched...), "--source", "manual", "--json")
			if wait {
				args = append(args, "--wait")
			}
			res := run(t, site, args...)
			if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "sitechorus_estimate_changed" || res.Stdout != "" {
				t.Fatalf("free source, wait %v: exit %d\n%s%s", wait, res.Exit, res.Stdout, res.Stderr)
			}
			if n := runCount(t, site); n != 0 {
				t.Fatalf("free source, wait %v: %d runs on the site", wait, n)
			}
		}
	})

	t.Run("the command a free source's dry run prints starts exactly that run", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		dry := run(t, site, "translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "manual", "--dry-run")
		_, command, found := strings.Cut(dry.Stdout, "\nNothing was changed. To start exactly this run:\n  sitechorus ")
		if dry.Exit != 0 || !found || !strings.Contains(command, " --confirm-estimate ") {
			t.Fatalf("dry run: exit %d\n%s%s", dry.Exit, dry.Stdout, dry.Stderr)
		}
		// The selection changes before the person runs the command: the
		// site refuses it, so the run that starts is never another one.
		srv.Site.AddPosts("en", "A new post", 1)
		res := run(t, site, append(strings.Fields(command), "--json")...)
		if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "sitechorus_estimate_changed" {
			t.Fatalf("as printed: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		if n := runCount(t, site); n != 0 {
			t.Fatalf("%d runs on the site", n)
		}
	})

	t.Run("a dry run by hand prints a command that works", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		res := run(t, site, "translations", "add", "21", "--edition", "es", "--source", "manual", "--dry-run")
		_, command, found := strings.Cut(res.Stdout, "\nNothing was changed. To start this run:\n  sitechorus ")
		if res.Exit != 0 || !found || command != "translations add 21 --edition es --source manual\n" {
			t.Fatalf("dry run: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		res = run(t, site, strings.Fields(command)...)
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Started run ") || strings.Contains(res.Stderr, "Estimate ") {
			t.Fatalf("as printed: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		sent := bodies(t, srv.Site, "POST", "/content/post/21/translations")
		if _, named := sent[len(sent)-1]["confirm_estimate"]; named {
			t.Fatalf("the start names an estimate: %v", sent[len(sent)-1])
		}
	})

	t.Run("the plugin's own answer, unchanged with --json", func(t *testing.T) {
		// A lab's answer to the update of a page that is up to date,
		// shortened to the fields that say so and a few that pass through.
		const answer = `{"action":"start_run","changed":false,"cost":null,"dry_run":%v,"estimate":{"id":null,"expires_at":null,` +
			`"title":"\"Home\" into French with DeepL","words":0,"characters":0,"paid":true,"unit":"characters","segments":0,"kept":0,` +
			`"items":{"total":1,"create":0,"update":0,"skipped":1,"failed":0,"left_outdated":0,"kept_for_decision":0},` +
			`"left_out":[{"edition":"fr","error":null,"note":"Already up to date.","object":{"id":6,"kind":"post"},"status":"skipped","title":"Home"}],` +
			`"sentence":"1 page, 0 words, about 0 characters. DeepL counts characters against your plan."},` +
			`"job":null,"note":"Already up to date.","reserved":0,"summary":["Already up to date."]}`
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		queue := func(dryRuns ...bool) {
			for _, dryRun := range dryRuns {
				srv.Site.QueueFaults("POST", "/content/post/6/sync", fakesite.Fault{Status: 200, Raw: fmt.Sprintf(answer, dryRun)})
			}
		}
		args := []string{"sync", "6", "--edition", "fr", "--update", "--source", "deepl", "--wait"}
		queue(true, false)
		res := run(t, site, args...)
		if res.Exit != 0 || res.Stdout != "\"Home\" into French with DeepL: Already up to date.\nNo run was started.\n" || res.Stderr != "" {
			t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		queue(true, false)
		res = run(t, site, append(args, "--json")...)
		if want := decodeObject(t, fmt.Sprintf(answer, false)); res.Exit != 0 || !reflect.DeepEqual(decodeObject(t, res.Stdout), want) {
			t.Fatalf("--json: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
	})

	t.Run("an answer that neither has a run nor says that nothing changed is a broken one", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		for _, args := range [][]string{
			{"translate", "21", "--edition", "es", "--source", "manual"},
			append(append([]string{}, unmatched...), "--source", "manual"),
		} {
			for _, answer := range []string{`{"action":"start_run","dry_run":false,"job":null}`, `{"action":"start_run","dry_run":false,"changed":true,"job":null}`} {
				srv.Site.QueueFaults("POST", "/jobs", fakesite.Fault{Status: 200, Raw: answer})
				res := run(t, site, append(args, "--json")...)
				if e := decodeObject(t, res.Stderr); res.Exit != 2 || e["code"] != "cli_invalid_response" || res.Stdout != "" {
					t.Fatalf("%v with %s: exit %d\n%s%s", args, answer, res.Exit, res.Stdout, res.Stderr)
				}
			}
		}
	})

	t.Run("pages that are all up to date still start a run", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		res := run(t, site, "translate", "42", "--edition", "de", "--source", "wordpress-ai", "--yes", "--wait")
		if res.Exit != 0 || res.Stdout != "\"Pruning roses\" into German with WordPress AI: 1 of 1 done.\n" || !strings.Contains(res.Stderr, "Started run ") {
			t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
	})
}

// TestRunCommandsWithoutRuns checks every run, job and source command on
// plugins that cannot run translations yet. Where the route itself is
// missing, the command says the site cannot do this yet. The copy, sync and
// decision routes exist before runs do, so their source forms get the
// plugin's own refusal, and no run starts.
func TestRunCommandsWithoutRuns(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	older := loggedIn(srv.MountURL(fakesite.MountOlder))
	for _, args := range [][]string{
		{"translate", "21", "--edition", "de", "--source", "wordpress-ai", "--yes"},
		{"sync", "44", "--edition", "de", "--update", "--source", "manual"},
		{"jobs", "list"},
		{"jobs", "show", "01JJ0B00000000000000000001"},
		{"jobs", "wait", "01JJ0B00000000000000000001"},
		{"jobs", "cancel", "01JJ0B00000000000000000001"},
		{"jobs", "retry", "01JJ0B00000000000000000001"},
		{"sources", "list"},
		{"sources", "show", "manual"},
		{"sources", "set", "deepl", "--cap", "10"},
		{"sources", "test", "manual"},
	} {
		res := run(t, older, append(args, "--json")...)
		if res.Exit != 5 || decodeObject(t, res.Stderr)["code"] != "cli_feature_unavailable" {
			t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}

	noRuns := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkRunsAndSources}})
	for _, s := range []struct {
		name string
		site env
		args []string
	}{
		{"older translations add", older, []string{"translations", "add", "21", "--edition", "es", "--source", "manual"}},
		{"translations add", loggedIn(noRuns.URL), []string{"translations", "add", "21", "--edition", "es", "--source", "wordpress-ai", "--yes"}},
		{"sync --update", loggedIn(noRuns.URL), []string{"sync", "44", "--edition", "de", "--update", "--source", "wordpress-ai", "--yes"}},
	} {
		res := run(t, s.site, append(s.args, "--json")...)
		if res.Exit != 1 || decodeObject(t, res.Stderr)["code"] != "sitechorus_source_unavailable" {
			t.Errorf("%s: exit %d %s", s.name, res.Exit, res.Stderr)
		}
	}
	for _, site := range []*fakesite.Site{srv.Mount(fakesite.MountOlder), noRuns.Site} {
		for _, r := range site.Requests() {
			if r.Method == "POST" && strings.Contains(r.URL, "/content/") && r.Query.Get("dry_run") != "true" {
				t.Errorf("%s %s was not a dry run", r.Method, r.URL)
			}
		}
	}
}

func TestRawAPIRefusesRuns(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{RunPaidWithoutConfirmation: true})
	site := loggedIn(srv.URL)
	for _, args := range [][]string{
		{"api", "post", "/jobs", "--body", `{"selection":{"all":true},"editions":["de"],"source":"wordpress-ai"}`},
		{"api", "post", "/content/post/14/translations", "--field", "edition=es", "--field", "method=translate", "--field", "source=wordpress-ai"},
		{"api", "post", "/content/post/44/sync", "--field", "edition=de", "--field", "source=wordpress-ai"},
		{"api", "post", "/content/post/40/conflicts", "--field", "edition=de", "--field", "key=blocks/3/p", "--field", "resolution=take"},
		{"api", "post", "/Jobs/", "--field", "source=manual"},
		// The body's dry_run wins over the query's, as in WordPress.
		{"api", "post", "/jobs?dry_run=true", "--body", `{"selection":{"ids":[21]},"editions":["es"],"source":"wordpress-ai","dry_run":false}`},
		{"api", "post", "/jobs?dry_run=1", "--body", `{"selection":{"ids":[21]},"editions":["es"],"source":"wordpress-ai","dry_run":"no"}`},
		{"api", "post", "/jobs?dry_run=true&dry_run=false", "--field", "source=wordpress-ai"},
		{"api", "post", "/content/post/44/sync?dry_run=true", "--field", "edition=de", "--field", "dry_run:=false"},
	} {
		srv.Site.ResetRequests()
		res := run(t, site, append(args, "--json")...)
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_refused_route" {
			t.Fatalf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
		if n := len(srv.Site.Requests()); n != 0 {
			t.Fatalf("%v sent %d requests", args, n)
		}
	}
	for _, args := range [][]string{
		{"api", "post", "/jobs", "--body", `{"selection":{"ids":[21]},"editions":["es"],"source":"wordpress-ai"}`, "--dry-run"},
		{"api", "post", "/jobs", "--body", `{"selection":{"ids":[21]},"editions":["es"],"source":"wordpress-ai","dry_run":true}`},
		{"api", "post", "/jobs?dry_run=true", "--body", `{"selection":{"ids":[21]},"editions":["es"],"source":"wordpress-ai"}`},
		{"api", "post", "/jobs/estimate", "--body", `{"selection":{"ids":[21]},"editions":["es"],"source":"wordpress-ai"}`},
		{"api", "post", "/content/post/14/translations", "--field", "edition=es", "--field", "method=translate", "--field", "source=wordpress-ai", "--dry-run"},
		{"api", "post", "/content/post/23/translations", "--field", "edition=es", "--field", "method=copy"},
		{"api", "post", "/content/post/44/sync", "--field", "edition=de", "--field", "pending=apply"},
		{"api", "post", "/content/post/40/conflicts", "--field", "edition=de", "--field", "key=blocks/3/p", "--field", "resolution=keep"},
	} {
		if res := run(t, site, args...); res.Exit != 0 {
			t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
	// The refused start would have run without an estimate on this site.
	if res := run(t, site, "jobs", "list", "--json"); strings.Contains(res.Stdout, `"status": "queued"`) {
		t.Fatalf("a run started:\n%s", res.Stdout)
	}
}

func TestTranslateSelection(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"translate", "21", "23", "--edition", "de", "--source", "wordpress-ai"},
			`{"editions":["de"],"selection":{"ids":[21,23]},"source":"wordpress-ai"}`},
		{[]string{"translate", "--edition", "de", "--status", "missing", "--type", "page", "--source", "wordpress-ai"},
			`{"editions":["de"],"selection":{"filter":{"edition":"de","post_type":"page","status":"missing"}},"source":"wordpress-ai"}`},
		{[]string{"translate", "--edition", "de", "--status", "outdated", "--search", "tomato", "--modified-after", "2026-10-01", "--source", "wordpress-ai", "--publish"},
			`{"editions":["de"],"selection":{"filter":{"edition":"de","modified_after":"2026-10-01","search":"tomato","status":"outdated"}},"source":"wordpress-ai","status":"publish"}`},
		{[]string{"translate", "--all", "--edition", "de,es", "--source", "wordpress-ai", "--draft"},
			`{"editions":["de","es"],"selection":{"all":true},"source":"wordpress-ai","status":"draft"}`},
	} {
		srv.Site.ResetRequests()
		if res := run(t, site, append(tc.args, "--dry-run")...); res.Exit != 0 {
			t.Fatalf("%v: exit %d %s", tc.args, res.Exit, res.Stderr)
		}
		reqs := srv.Site.RequestsFor("POST", "/jobs/estimate")
		if len(reqs) != 1 || string(reqs[0].Body) != tc.want {
			t.Errorf("%v sent %s, want %s", tc.args, reqs[0].Body, tc.want)
		}
	}
	srv.Site.ResetRequests()
	for _, args := range [][]string{
		{"translate", "--edition", "de", "--type", "page", "--source", "wordpress-ai"},
		{"translate", "--edition", "de", "--source", "wordpress-ai"},
		{"translate", "21", "--all", "--edition", "de", "--source", "wordpress-ai"},
		{"translate", "21", "--status", "missing", "--edition", "de", "--source", "wordpress-ai"},
		{"translate", "--all", "--search", "x", "--edition", "de", "--source", "wordpress-ai"},
		{"translate", "--status", "missing", "--edition", "de,es", "--source", "wordpress-ai"},
		{"translate", "--status", "up_to_date", "--edition", "de", "--source", "wordpress-ai"},
		{"translate", "21", "--edition", "de"},
		{"translate", "21", "--source", "wordpress-ai"},
		{"translate", "x", "--edition", "de", "--source", "wordpress-ai"},
		{"translate", "21", "--edition", "de", "--source", "wordpress-ai", "--draft", "--publish"},
		{"translate", "21", "--edition", "de", "--source", "wordpress-ai", "--timeout", "1m"},
		{"translate", "21", "--edition", "de", "--source", "wordpress-ai", "--confirm-estimate", "not/an/id"},
		{"translations", "add", "21", "--edition", "de", "--yes"},
		{"sync", "44", "--edition", "de", "--apply-pending", "--source", "wordpress-ai"},
		{"sync", "44", "--edition", "de", "--update", "--apply-pending"},
		{"conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep", "--wait"},
		{"jobs", "wait", "01JJ0B00000000000000000001", "--timeout", "0s"},
	} {
		res := run(t, site, args...)
		if res.Exit != 1 {
			t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
	res := run(t, site, "translate", "--edition", "de", "--type", "page", "--source", "wordpress-ai")
	if !strings.Contains(res.Stderr, "--type only narrows a status filter, so it needs --status.") || !strings.Contains(res.Stderr, "--status missing") || !strings.Contains(res.Stderr, "--all") {
		t.Fatalf("filter without status: %s", res.Stderr)
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("usage errors sent %d requests", n)
	}
}

func TestJobsShowEstimate(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	id := estimateID(t, site, "translate", "21", "23", "--edition", "es", "--source", "unspar")
	res := run(t, site, "jobs", "show", id)
	want := id + " is an estimate that was not started.\n" +
		"2 posts into Spanish with UnSpar: 2 posts, about 30 words. UnSpar counts 30 words: 1 credit of your 30.\n" +
		"Estimate " + id + " is valid until 2026-11-07 10:00 UTC.\n" +
		"Start it with the command that made the estimate, adding --confirm-estimate " + id + " --yes.\n"
	if res.Exit != 0 || res.Stdout != want {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
	// Without the plugin's sentence, the CLI says it in its own words.
	srv.Site.DropEstimateWords(true)
	res = run(t, site, "jobs", "show", id)
	if res.Exit != 0 || !strings.Contains(res.Stdout, "2 pages into Spanish with UnSpar (1 credit). 30 words, 8 parts.") {
		t.Fatalf("fallback: exit %d\n%s", res.Exit, res.Stdout)
	}
}

func TestJobsRetryKeepsOrOverrides(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.FailItem(23, "es", "sitechorus_placeholder_mismatch", "The translation did not keep the link markers in 1 part.")
	res := run(t, site, "translate", "21", "23", "--edition", "es", "--source", "wordpress-ai", "--draft", "--yes", "--wait", "--json")
	if res.Exit != 1 {
		t.Fatalf("run with a failed item: exit %d %s", res.Exit, res.Stderr)
	}
	e := decodeObject(t, res.Stderr)
	id := e["details"].(map[string]any)["job"].(string)
	if e["code"] != "cli_run_incomplete" || e["next_step"].(map[string]any)["cli"] != "sitechorus jobs retry "+id {
		t.Fatalf("error %s", res.Stderr)
	}
	// The run is done with a failed item; the person sees the page by its
	// title, never the item's own ID.
	if job := decodeObject(t, res.Stdout); job["status"] != "done" || job["progress"].(map[string]any)["failed"] != 1.0 {
		t.Fatalf("run %s", res.Stdout)
	}
	shown := run(t, site, "jobs", "show", id)
	if !strings.Contains(shown.Stdout, `post "Rye bread"`) || !strings.Contains(shown.Stdout, "Retry the failed items with: sitechorus jobs retry "+id) || strings.Contains(shown.Stdout, "01JJ1T") {
		t.Fatalf("jobs show:\n%s", shown.Stdout)
	}
	listed := run(t, site, "jobs", "list", "--status", "failed", "--json")
	if items := decodeObject(t, listed.Stdout)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != id {
		t.Fatalf("jobs list --status failed: %s", listed.Stdout)
	}
	for _, tc := range []struct {
		extra []string
		want  string
	}{
		{nil, fmt.Sprintf(`{"selection":{"job_items_failed_of":%q},"source":"wordpress-ai","status":"draft"}`, id)},
		{[]string{"--source", "unspar", "--publish"}, fmt.Sprintf(`{"selection":{"job_items_failed_of":%q},"source":"unspar","status":"publish"}`, id)},
	} {
		srv.Site.ResetRequests()
		res := run(t, site, append([]string{"jobs", "retry", id, "--dry-run"}, tc.extra...)...)
		if res.Exit != 0 || !strings.Contains(res.Stdout, `"Rye bread" into Spanish with `) {
			t.Fatalf("retry %v: exit %d\n%s\n%s", tc.extra, res.Exit, res.Stdout, res.Stderr)
		}
		reqs := srv.Site.RequestsFor("POST", "/jobs/estimate")
		if len(reqs) != 1 || string(reqs[0].Body) != tc.want {
			t.Fatalf("retry %v sent %s, want %s", tc.extra, reqs[0].Body, tc.want)
		}
	}
}

// startedRun starts a run and returns its ID, without waiting.
func startedRun(t *testing.T, e env, args ...string) string {
	t.Helper()
	res := run(t, e, append(args, "--json")...)
	if res.Exit != 0 {
		t.Fatalf("start: exit %d %s", res.Exit, res.Stderr)
	}
	return decodeObject(t, res.Stdout)["job"].(map[string]any)["id"].(string)
}

func TestJobsWait(t *testing.T) {
	everything := []string{"translate", "--all", "--edition", "es", "--source", "manual"}

	t.Run("progress lines for people", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		id := startedRun(t, site, everything...)
		res := run(t, site, "jobs", "wait", id)
		var want string
		for _, done := range []int{2, 4, 6, 8, 10, 11} {
			want += fmt.Sprintf("11 posts into Spanish by hand… %d of 11 done\n", done)
		}
		if res.Exit != 0 || res.Stderr != want || res.Stdout != "11 posts into Spanish by hand: 11 of 11 done.\n" {
			t.Fatalf("exit %d\nstdout %q\nstderr %q", res.Exit, res.Stdout, res.Stderr)
		}

		// On a terminal the line rewrites itself.
		id = startedRun(t, site, "translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--yes")
		srv.Site.SetJobStep(1)
		d := testDeps()
		d.terminal = func(io.Writer) bool { return true }
		res = runDeps(t, d, site, "", false, "jobs", "wait", id)
		want = "\r2 posts into German with WordPress AI… 1 of 2 done\x1b[K\r2 posts into German with WordPress AI… 2 of 2 done\x1b[K\n"
		if res.Exit != 0 || res.Stderr != want {
			t.Fatalf("terminal: exit %d stderr %q", res.Exit, res.Stderr)
		}
	})

	t.Run("NDJSON events for programs", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.SetJobStep(4)
		res := run(t, site, append(everything, "--wait", "--progress", "--json")...)
		lines := strings.Split(strings.TrimSpace(res.Stderr), "\n")
		if res.Exit != 0 || len(lines) != 3 {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		var event map[string]any
		_ = json.Unmarshal([]byte(lines[0]), &event)
		if event["event"] != "progress" || event["done"] != 4.0 || event["total"] != 11.0 || event["job"] == nil {
			t.Fatalf("event %v", event)
		}
		job := decodeObject(t, res.Stdout)
		if job["status"] != "done" || len(job["items"].([]any)) != 11 {
			t.Fatalf("final job %s", res.Stdout)
		}
	})

	t.Run("an estimate is not waited for", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		id := estimateID(t, site, "translate", "21", "--edition", "de", "--source", "wordpress-ai")
		res := run(t, site, "jobs", "wait", id, "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["details"].(map[string]any)["reason"] != "not_started" || len(srv.Site.RequestsFor("GET", "/jobs/"+id)) != 1 {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
	})

	t.Run("a stopped run exits 1", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		id := startedRun(t, site, everything...)
		if res := run(t, site, "jobs", "cancel", id); res.Exit != 0 || !strings.Contains(res.Stdout, "11 items stopped") {
			t.Fatalf("cancel: exit %d %s %s", res.Exit, res.Stdout, res.Stderr)
		}
		res := run(t, site, "jobs", "wait", id, "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_run_incomplete" || e["details"].(map[string]any)["reason"] != "cancelled" {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
	})

	t.Run("the timeout", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		id := startedRun(t, site, everything...)
		srv.Site.SetJobStep(0)
		srv.Site.SetJobRetryAfter("5")
		var mu sync.Mutex
		now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
		var waits []time.Duration
		d := testDeps()
		d.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
		d.sleep = func(_ context.Context, w time.Duration) error {
			mu.Lock()
			defer mu.Unlock()
			waits = append(waits, w)
			now = now.Add(w)
			return nil
		}
		res := runDeps(t, d, site, "", false, "jobs", "wait", id, "--timeout", "12s", "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_run_incomplete" || e["details"].(map[string]any)["reason"] != "timeout" ||
			e["next_step"].(map[string]any)["cli"] != "sitechorus jobs wait "+id {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		if !reflect.DeepEqual(waits, []time.Duration{5 * time.Second, 5 * time.Second, 2 * time.Second}) {
			t.Fatalf("waits %v", waits)
		}
		if decodeObject(t, res.Stdout)["status"] != "running" {
			t.Fatalf("last job %s", res.Stdout)
		}
	})

	t.Run("Ctrl-C stops only the waiting", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.SetJobStep(1)
		id := startedRun(t, site, everything...)
		ctx, cancel := context.WithCancel(context.Background())
		reads := 0
		srv.Site.BeforeAnswer(func(r fakesite.Request) {
			if r.Route == "/jobs/"+id {
				if reads++; reads == 3 {
					cancel()
				}
			}
		})
		d := testDeps()
		d.interrupt = func(parent context.Context) (context.Context, context.CancelFunc) {
			return ctx, func() {}
		}
		res := runDeps(t, d, site, "", false, "jobs", "wait", id)
		if res.Exit != 1 || !strings.Contains(res.Stderr, "Error: Stopped waiting. Run "+id+" goes on; nothing was cancelled.\nNext: Follow the run again.\nRun: sitechorus jobs wait "+id) {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs/"+id+"/cancel")); n != 0 {
			t.Fatalf("%d cancels sent", n)
		}
	})
}

func TestSourcesTestAndSecrets(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	if res := run(t, site, "sources", "test", "wordpress-ai", "--dry-run"); res.Exit != 0 || srv.Site.ProviderCalls() != 0 {
		t.Fatalf("dry run: exit %d, %d provider calls", res.Exit, srv.Site.ProviderCalls())
	}
	res := run(t, site, "sources", "test", "wordpress-ai")
	if res.Exit != 0 || srv.Site.ProviderCalls() != 1 || !strings.Contains(res.Stderr, "this makes a real call to its provider with a tiny prompt") {
		t.Fatalf("test: exit %d, %d provider calls\n%s", res.Exit, srv.Site.ProviderCalls(), res.Stderr)
	}

	const secret = "usk_0123456789abcdef"
	for _, args := range [][]string{
		{"sources", "set", "unspar", "--secret", "api_key", "--dry-run"},
		{"sources", "set", "unspar", "--secret", "api_key", "--dry-run", "--json"},
		{"sources", "set", "unspar", "--secret", "api_key", "--json", "--include-meta"},
		{"sources", "set", "unspar", "--secret", "api_key"},
		{"sources", "set", "unspar", "--secret", "api_key", "--set", "nope=1"},
		{"sources", "set", "unspar", "--secret", "api_key", "--set", "nope=1", "--json"},
		{"sources", "show", "unspar", "--json"},
	} {
		res := runWith(t, site, secret+"\n", args...)
		testutil.AssertRedacted(t, res, secret)
		testutil.AssertRedacted(t, res, token)
	}
	// The plugin takes each setting at the top of the body.
	sent := bodies(t, srv.Site, "PATCH", "/sources/unspar")
	if sent[0]["api_key"] != secret || sent[0]["settings"] != nil {
		t.Fatalf("the secret did not reach the site: %v", sent[0])
	}
	if res := runWith(t, site, "", "sources", "set", "unspar", "--secret", "api_key"); res.Exit != 1 {
		t.Fatalf("empty secret: exit %d", res.Exit)
	}
	entries, _ := os.ReadDir("testdata/golden")
	for _, entry := range entries {
		data, _ := os.ReadFile("testdata/golden/" + entry.Name())
		if strings.Contains(string(data), secret) {
			t.Fatalf("%s holds the secret", entry.Name())
		}
	}
}

// The plugin's answers as it sends them at 5f58fde: a source's next_step
// is a sentence, POST /jobs/estimate answers with the estimate itself
// (items as counts, kept parts as kept), and a source test sends ok with
// the source as an object. Since 031e4f6 an estimate says what it counts
// that coverage leaves out (outside_coverage); pluginEstimate is eval task
// 16's estimate of the whole site, whose 1,003 words hold 647 in site parts
// and an unpublished original.
const (
	pluginSourceNotChecked = `{"id":"wordpress-ai","label":"WordPress AI","ready":null,"reason":"not_checked",` +
		`"next_step":"Test the source, or ask for an estimate, to check that WordPress has an AI provider for text.",` +
		`"checked_at":null,"paid":true,"unit":"words","runnable":true,"capabilities":{"paid":true,"strings":true,"unit":"words"},` +
		`"usage":{"month":"2026-11","spent":0,"reserved":0,"cap":null,"remaining":null}}`
	pluginEstimate = `{"id":"01M75QFACFN6YCF43THJ6FFNZT","words":1003,"segments":147,"cost":null,"unit":"words","paid":true,"kept":2,` +
		`"posts":37,"terms":6,"strings":0,"items":{"total":43,"create":42,"update":0,"skipped":1,"failed":0,"left_outdated":0,"kept_for_decision":0},` +
		`"skipped_unsupported":0,"outside_coverage":{"site_parts":5,"unpublished":1,"words":647,"sentence":"` + outsideCoverage + `"},` +
		`"sentence":"37 posts and 6 categories and tags, about 1,000 words in 147 parts.","expires_at":"2026-11-11T17:36:19Z"}`
	outsideCoverage = "Of these, about 650 words are in 5 site parts and 1 unpublished original, which the coverage counts leave out."
)

// TestUnSparsReasonsInWords reads why UnSpar's connection does not work:
// no output shows the site's code for it.
func TestUnSparsReasonsInWords(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for reason, words := range map[string]string{
		"connection_ended": "the connection to UnSpar ended",
		"other_site":       "the connection belongs to another site address",
	} {
		srv.Site.SetSourceReady("unspar", false, reason)
		for _, args := range [][]string{{"sources", "list"}, {"sources", "show", "unspar"}} {
			if res := run(t, site, args...); res.Exit != 0 || !strings.Contains(res.Stdout, "no: "+words) {
				t.Errorf("%s, %v: exit %d\n%s%s", reason, args, res.Exit, res.Stdout, res.Stderr)
			}
		}
		if res := run(t, site, "sources", "test", "unspar"); res.Exit != 1 || !strings.Contains(res.Stderr, "Error: UnSpar is not ready: "+words+".\n") {
			t.Errorf("%s, test: exit %d\n%s%s", reason, res.Exit, res.Stdout, res.Stderr)
		}
	}
}

func TestSourcesReadThePluginsSentenceNextStep(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.QueueFaults("GET", "/sources", fakesite.Fault{Status: 200, Raw: `{"items":[` + pluginSourceNotChecked + `]}`})
	res := run(t, site, "sources", "show", "wordpress-ai", "--json")
	if res.Exit != 0 || decodeObject(t, res.Stdout)["next_step"] != "Test the source, or ask for an estimate, to check that WordPress has an AI provider for text." {
		t.Fatalf("show: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	srv.Site.QueueFaults("GET", "/sources", fakesite.Fault{Status: 200, Raw: `{"items":[` + pluginSourceNotChecked + `]}`})
	res = run(t, site, "sources", "show", "wordpress-ai")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "Next:              Test the source, or ask for an estimate") {
		t.Fatalf("show: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	srv.Site.QueueFaults("POST", "/sources/wordpress-ai/test", fakesite.Fault{Status: 200, Raw: `{"action":"test_source","dry_run":false,"changed":true,"ok":true,` +
		`"message":"WordPress AI is ready: a short test prompt was answered.","source":` + strings.Replace(pluginSourceNotChecked, `"ready":null`, `"ready":true`, 1) + `}`})
	res = run(t, site, "sources", "test", "wordpress-ai")
	if res.Exit != 0 || res.Stdout != "WordPress AI is ready: a short test prompt was answered.\n" {
		t.Fatalf("test that worked: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	srv.Site.QueueFaults("POST", "/sources/wordpress-ai/test", fakesite.Fault{Status: 200, Raw: `{"action":"test_source","dry_run":false,"changed":true,"ok":false,` +
		`"message":"WordPress has no AI provider for text.","source":` + strings.Replace(strings.Replace(pluginSourceNotChecked, `"ready":null`, `"ready":false`, 1), `"not_checked"`, `"no_ai_provider"`, 1) + `}`})
	res = run(t, site, "sources", "test", "wordpress-ai", "--json")
	if res.Exit != 1 || decodeObject(t, res.Stderr)["code"] != "cli_source_not_ready" || !strings.Contains(res.Stderr, "Test the source, or ask for an estimate") {
		t.Fatalf("test that failed: exit %d\n%s", res.Exit, res.Stderr)
	}
}

func TestTranslateDryRunReadsThePluginsEstimate(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	args := []string{"translate", "--edition", "de", "--all", "--source", "wordpress-ai", "--dry-run"}
	srv.Site.QueueFaults("POST", "/jobs/estimate", fakesite.Fault{Status: 201, Raw: pluginEstimate})
	res := run(t, site, append(args, "--json")...)
	if res.Exit != 0 {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	v := decodeObject(t, res.Stdout)
	est, _ := v["estimate"].(map[string]any)
	if v["dry_run"] != true || v["job"] != nil || est == nil || est["id"] != "01M75QFACFN6YCF43THJ6FFNZT" || est["words"] != float64(1003) {
		t.Fatalf("the estimate is not under estimate:\n%s", res.Stdout)
	}
	outside, _ := est["outside_coverage"].(map[string]any)
	if outside["words"] != float64(647) || outside["sentence"] != outsideCoverage {
		t.Fatalf("outside_coverage did not pass through unchanged:\n%s", res.Stdout)
	}
	srv.Site.QueueFaults("POST", "/jobs/estimate", fakesite.Fault{Status: 201, Raw: pluginEstimate})
	res = run(t, site, args...)
	for _, want := range []string{
		// Without a title, the CLI names the run itself, then prints the
		// plugin's sentence as it is, and right after it what the estimate
		// counts that coverage leaves out.
		"42 pages into German with WordPress AI: 37 posts and 6 categories and tags, about 1,000 words in 147 parts.\n" + outsideCoverage + "\n",
		"--confirm-estimate 01M75QFACFN6YCF43THJ6FFNZT --yes",
	} {
		if res.Exit != 0 || !strings.Contains(res.Stdout, want) {
			t.Fatalf("exit %d, no %q in\n%s%s", res.Exit, want, res.Stdout, res.Stderr)
		}
	}

	// An estimate that takes no site part and no unpublished original has
	// zero counts and a null sentence, as the plugin answers such as
	// --status missing; an estimate stored before the plugin counted them
	// has null; an older plugin sends nothing. People get no sentence for
	// any of them.
	taken := `"outside_coverage":{"site_parts":5,"unpublished":1,"words":647,"sentence":"` + outsideCoverage + `"}`
	for name, answer := range map[string]string{
		"nothing outside coverage": strings.Replace(pluginEstimate, taken, `"outside_coverage":{"site_parts":0,"unpublished":0,"words":0,"sentence":null}`, 1),
		"stored before the field":  strings.Replace(pluginEstimate, taken, `"outside_coverage":null`, 1),
		"an older plugin":          strings.Replace(pluginEstimate, taken+",", "", 1),
	} {
		if answer == pluginEstimate {
			t.Fatalf("%s: the plugin's answer was not changed", name)
		}
		srv.Site.QueueFaults("POST", "/jobs/estimate", fakesite.Fault{Status: 201, Raw: answer})
		res = run(t, site, args...)
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "42 pages into German with WordPress AI: 37 posts and 6 categories and tags, about 1,000 words in 147 parts.\nEstimate 01M75QFACFN6YCF43THJ6FFNZT is valid") {
			t.Fatalf("%s: exit %d\n%s%s", name, res.Exit, res.Stdout, res.Stderr)
		}
	}
}

// The dry run of a one-post run puts what the estimate counts beyond
// coverage into its summary, right after the estimate's own sentence, so
// people read it once. The answer is the plugin's dry run of translating
// its unpublished Privacy Policy into French.
func TestOnePostDryRunSaysWhatCoverageLeavesOutOnce(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	const unpublished = "Of these, about 610 words are in 1 unpublished original, which the coverage counts leave out."
	const sentence = "1 page, about 610 words in 26 parts. Runs with your key; WordPress AI does not report a price."
	srv.Site.QueueFaults("POST", "/content/post/23/translations", fakesite.Fault{Status: 200, Raw: `{"action":"start_run","changed":true,"cost":null,"dry_run":true,` +
		`"estimate":{"id":"01M7M4P56CV5JXSFP1PHAK18Q7","title":"\"Privacy Policy\" into French with WordPress AI","words":612,"segments":26,"cost":null,"unit":"words","paid":true,"kept":0,` +
		`"posts":1,"terms":0,"strings":0,"items":{"total":1,"create":1,"update":0,"skipped":0,"failed":0,"left_outdated":0,"kept_for_decision":0},` +
		`"skipped_unsupported":0,"unpublished_left_out":0,"left_out":[],"left_out_more":0,` +
		`"outside_coverage":{"site_parts":0,"unpublished":1,"words":612,"sentence":"` + unpublished + `"},` +
		`"sentence":"` + sentence + `","expires_at":"2026-11-17T07:56:37Z","work_objects":1,"work_editions":1},` +
		`"job":null,"reserved":612,"summary":["` + sentence + `","` + unpublished + `","Create and publish 1 translation.","Confirm the estimate with confirm_estimate to start the run."]}`})
	res := run(t, site, "translations", "add", "23", "--edition", "fr", "--source", "wordpress-ai", "--dry-run")
	want := "\"Privacy Policy\" into French with WordPress AI: " + sentence + "\n" + unpublished + "\nCreate and publish 1 translation.\n"
	if res.Exit != 0 || !strings.HasPrefix(res.Stdout, want) || strings.Count(res.Stdout, unpublished) != 1 {
		t.Fatalf("exit %d\n%s%s\nwant prefix\n%s", res.Exit, res.Stdout, res.Stderr, want)
	}
}

// An estimate gets more time than other requests and one attempt: one
// slower than a request may take is still read, and one slower than an
// estimate may take ends in cli_estimate_timeout with exit 2, sent once,
// saying that nothing was started and asking for a smaller selection. The
// limits are short here; the real ones are 30 seconds and 5 minutes.
func TestEstimateThatTakesTooLong(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	d := testDeps()
	d.timeout, d.estimateTimeout = 200*time.Millisecond, 600*time.Millisecond
	slow := func(delay time.Duration) {
		srv.Site.BeforeAnswer(func(r fakesite.Request) {
			if r.Route == "/jobs/estimate" {
				time.Sleep(delay)
			}
		})
	}
	args := []string{"translate", "--edition", "de", "--status", "missing", "--source", "wordpress-ai", "--dry-run"}
	slow(400 * time.Millisecond)
	if res := runDeps(t, d, loggedIn(srv.URL), "", false, args...); res.Exit != 0 || !strings.Contains(res.Stdout, "Estimate 01JJ") {
		t.Fatalf("an estimate slower than a request may take: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	slow(1200 * time.Millisecond)
	for _, name := range []string{"runs-error-estimate-timeout", "runs-error-estimate-timeout-json"} {
		args := args
		if strings.HasSuffix(name, "-json") {
			args = append(append([]string{}, args...), "--json")
		}
		srv.Site.ResetRequests()
		res := runDeps(t, d, loggedIn(srv.URL), "", false, args...)
		if res.Exit != 2 || res.Stdout != "" {
			t.Fatalf("%s: exit %d\n%s%s", name, res.Exit, res.Stdout, res.Stderr)
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 1 {
			t.Fatalf("%s: the estimate was sent %d times", name, n)
		}
		out := "$ sitechorus " + strings.Join(args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		golden(t, name+".txt", strings.ReplaceAll(out, "600ms", "<limit>"))
	}
}
