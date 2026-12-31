package cli

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// clockedDeps are test deps whose clock moves on by each wait, and the
// waits they were asked for.
func clockedDeps() (deps, *[]time.Duration) {
	now := runsClock()
	var waits []time.Duration
	d := testDeps()
	d.now = func() time.Time { return now }
	d.sleep = func(_ context.Context, w time.Duration) error {
		waits = append(waits, w)
		now = now.Add(w)
		return nil
	}
	return d, &waits
}

// TestPausedRunsKeepWaiting follows a run whose source cannot translate
// for a while: the waiting goes on, the pause is told once for each next
// try, the run is read once a minute meanwhile, and a timeout during a
// pause names it.
func TestPausedRunsKeepWaiting(t *testing.T) {
	two := []string{"translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--yes"}
	// pauseOnReads pauses the run at the first read, moves its next try at
	// the third and lets it go on at the fifth.
	pauseOnReads := func(srv *fakesite.Server, id string) {
		reads := 0
		srv.Site.BeforeAnswer(func(r fakesite.Request) {
			if r.Method != "GET" || r.Route != "/jobs/"+id {
				return
			}
			reads++
			switch reads {
			case 1:
				srv.Site.PauseRun(id, runsClock().Add(5*time.Minute))
			case 3:
				srv.Site.PauseRun(id, runsClock().Add(30*time.Minute))
			case 5:
				srv.Site.PauseRun(id, time.Time{})
				srv.Site.SetJobStep(2)
			}
		})
	}

	t.Run("for people", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.SetJobStep(0)
		id := startedRun(t, site, two...)
		pauseOnReads(srv, id)
		d, waits := clockedDeps()
		res := runDeps(t, d, site, "", false, "jobs", "wait", id)
		if res.Exit != 0 {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		if !reflect.DeepEqual(*waits, []time.Duration{time.Minute, time.Minute, time.Minute, time.Minute}) {
			t.Fatalf("waits %v", *waits)
		}
		golden(t, "paused-jobs-wait.txt", "$ sitechorus jobs wait "+id+"\n--- stdout\n"+res.Stdout+"--- stderr\n"+res.Stderr)
	})

	t.Run("events for programs", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.SetJobStep(0)
		id := startedRun(t, site, two...)
		pauseOnReads(srv, id)
		d, _ := clockedDeps()
		res := runDeps(t, d, site, "", false, "jobs", "wait", id, "--progress", "--json")
		if res.Exit != 0 || decodeObject(t, res.Stdout)["status"] != "done" {
			t.Fatalf("exit %d %s", res.Exit, res.Stdout)
		}
		var pauses []string
		for _, line := range strings.Split(strings.TrimSpace(res.Stderr), "\n") {
			var event map[string]any
			if err := json.Unmarshal([]byte(line), &event); err != nil || event["job"] != id {
				t.Fatalf("event %q", line)
			}
			if event["event"] == "paused" {
				pauses = append(pauses, event["next_try_at"].(string))
				if !strings.HasPrefix(event["sentence"].(string), "Paused: WordPress AI cannot translate right now.") {
					t.Fatalf("sentence %v", event["sentence"])
				}
			}
		}
		if strings.Join(pauses, " ") != "2026-11-07T09:05:00Z 2026-11-07T09:30:00Z" {
			t.Fatalf("pauses %v\n%s", pauses, res.Stderr)
		}
	})

	t.Run("a timeout during a pause", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		srv.Site.SetJobStep(0)
		id := startedRun(t, site, two...)
		srv.Site.PauseRun(id, runsClock().Add(5*time.Minute))
		d, waits := clockedDeps()
		res := runDeps(t, d, site, "", false, "jobs", "wait", id, "--timeout", "3m", "--json")
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		if res.Exit != 1 || e["code"] != "cli_run_incomplete" || e["details"].(map[string]any)["reason"] != "timeout" || next["cli"] != "sitechorus jobs wait "+id {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		if !strings.HasSuffix(e["error"].(string), " Paused: WordPress AI cannot translate right now. SiteChorus tries again at 09:05 and goes on by itself when WordPress AI works again. Nothing waiting was charged.") {
			t.Fatalf("message %q", e["error"])
		}
		if len(*waits) != 3 {
			t.Fatalf("waits %v", *waits)
		}
		d, _ = clockedDeps()
		human := runDeps(t, d, site, "", false, "jobs", "wait", id, "--timeout", "3m")
		show := run(t, site, "jobs", "show", id)
		golden(t, "paused-jobs-wait-timeout.txt", "$ sitechorus jobs wait "+id+" --timeout 3m\n--- stdout\n"+human.Stdout+"--- stderr\n"+human.Stderr+
			"$ sitechorus jobs show "+id+"\n--- stdout\n"+show.Stdout+"--- stderr\n"+show.Stderr)
		// --wait on the command that starts the run waits the same way.
		srv.Site.SetJobStep(0)
		d, _ = clockedDeps()
		started := runDeps(t, d, site, "", false, with(two, "--wait", "--timeout", "1m", "--json")...)
		if e := decodeObject(t, started.Stderr); started.Exit != 1 || e["code"] != "cli_run_incomplete" {
			t.Fatalf("translate --wait: exit %d %s", started.Exit, started.Stderr)
		}
	})
}

// TestSiteAnswersGoldenOutput records what the CLI shows of the site's
// newer answers: the adapted versions a run leaves to the person, the
// empty estimate's note from the site and from an older plugin, the
// words for a source WordPress cannot offer, the kinds of market pages in
// the settings, and IndexNow's key address for a reader without manage.
func TestSiteAnswersGoldenOutput(t *testing.T) {
	// A second token reads the same site without the manage permission.
	const readerToken = "sc_pat_reader"
	srv := marketSite(t, fakesite.Options{Tokens: map[string][]string{token: {"read", "write", "translate", "manage"}, readerToken: {"read"}}})
	site := loggedIn(srv.URL)
	older := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkSiteWords}})
	readOnly := env{"SITECHORUS_SITE_URL": srv.URL, "SITECHORUS_TOKEN": readerToken}
	// German (Austria) has an adapted version of "Hello world", which
	// translating the language again leaves to the person.
	if res := run(t, site, "translations", "add", "12", "--edition", "de-at", "--role", "adaptation", "--publish"); res.Exit != 0 {
		t.Fatalf("adaptation: exit %d %s", res.Exit, res.Stderr)
	}
	againAdapted := []string{"translate", "12", "--edition", "de-at", "--again", "--source", "wordpress-ai", "--dry-run"}
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
		before func()
	}{
		// The one page of the run is the adapted version: the site's
		// note says why there is nothing to do.
		{"translate-again-only-adapted-dry-run", site, againAdapted, 0, nil},
		{"translate-again-only-adapted-dry-run-json", site, with(againAdapted, "--json"), 0, nil},
		// With a translation next to it, the estimate names the adapted
		// version left to the person.
		{"translate-again-adapted-dry-run", site, []string{"translate", "--edition", "de-at", "--again", "--source", "wordpress-ai", "--dry-run"}, 0, func() {
			if res := run(t, site, "translations", "add", "15", "--edition", "de-at", "--publish"); res.Exit != 0 {
				t.Fatalf("translation: exit %d %s", res.Exit, res.Stderr)
			}
		}},
		{"translate-again-adapted-dry-run-json", site, []string{"translate", "--edition", "de-at", "--again", "--source", "wordpress-ai", "--dry-run", "--json"}, 0, nil},
		{"translate-nothing-note-json", site, []string{"translate", "--edition", "de", "--status", "missing", "--search", "no such title", "--source", "wordpress-ai", "--dry-run", "--json"}, 0, nil},
		{"translate-nothing-note-older-json", loggedIn(older.URL), []string{"translate", "--edition", "de", "--status", "missing", "--search", "no such title", "--source", "wordpress-ai", "--dry-run", "--json"}, 0, nil},
		{"settings-set-market-kinds-dry-run", site, []string{"settings", "set", "market_page_post_types", "page, post", "--dry-run"}, 0, nil},
		{"settings-set-market-kinds", site, []string{"settings", "set", "market_page_taxonomies", "category"}, 0, nil},
		{"settings-get-market-kinds", site, []string{"settings", "get", "market_page_taxonomies"}, 0, nil},
		{"settings-set-market-kinds-default-json", site, []string{"settings", "set", "market_page_taxonomies", "--default", "--json"}, 0, nil},
		{"settings-get-indexnow-reader", readOnly, []string{"settings", "get", "indexnow"}, 0, func() {
			if res := run(t, site, "settings", "set", "indexnow", "true"); res.Exit != 0 {
				t.Fatalf("indexnow: exit %d %s", res.Exit, res.Stderr)
			}
		}},
		{"settings-get-indexnow-reader-json", readOnly, []string{"settings", "get", "indexnow", "--json"}, 0, nil},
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
		out = strings.ReplaceAll(out, older.URL, "http://older-fake-site.test")
		golden(t, "answers-"+step.golden+".txt", out)
	}
	if v := decodeObject(t, run(t, site, "translate", "--edition", "de", "--status", "missing", "--search", "no such title", "--source", "wordpress-ai", "--dry-run", "--json").Stdout); v["note"] != "Nothing matches the selection, so no run was started." {
		t.Fatalf("the site's note was not used: %v", v["note"])
	}
	v := decodeObject(t, run(t, site, "translate", "--edition", "de-at", "--again", "--source", "wordpress-ai", "--dry-run", "--json").Stdout)
	if est, _ := v["estimate"].(map[string]any); est["adapted_left_out"] != 1.0 || v["changed"] != nil {
		t.Fatalf("the estimate did not pass through: %v", v)
	}
}

// TestAdaptedSentence checks the plugin's sentence for the adapted versions
// a run leaves to the person.
func TestAdaptedSentence(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: "1 adapted version is left to you.", 2: "2 adapted versions are left to you."} {
		if got := adaptedSentence(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
}

// TestIndirectLeftOut checks that an estimate for people says which
// translations a run leaves out because they were made from another
// translation, once, and nothing when there are none.
func TestIndirectLeftOut(t *testing.T) {
	const sentence = "3 French translations were made from German. Update them from their German pages."
	for name, tc := range map[string]struct {
		field, note string
		want        int
	}{
		"some":          {`{"count":3,"selected":3,"groups":[],"items":[],"more":3,"sentence":"` + sentence + `","link":null}`, "", 1},
		"none":          {`null`, "", 0},
		"in the answer": {`{"count":3,"selected":3,"groups":[],"items":[],"more":3,"sentence":"` + sentence + `","link":null}`, sentence, 1},
	} {
		var est runEstimate
		if err := json.Unmarshal([]byte(`{"id":"01JD5A9Q2B7C4D6E8F0G1H3J5K","sentence":"2 pages, 310 words.","items":{"total":5,"skipped":3},"indirect_left_out":`+tc.field+`}`), &est); err != nil {
			t.Fatal(err)
		}
		var summary []string
		if tc.note != "" {
			summary = []string{tc.note}
		}
		if got := strings.Count(strings.Join(estimateLines(&est, "French", true, summary), "\n"), sentence); got != tc.want {
			t.Errorf("%s: the sentence is there %d times, want %d", name, got, tc.want)
		}
	}
}

// TestReadinessWords checks that every reason a source is not ready has
// words for people.
func TestReadinessWords(t *testing.T) {
	if got := readinessReasons["ai_unavailable"]; got != "WordPress AI is not available on this site" {
		t.Fatalf("ai_unavailable: %q", got)
	}
}

// TestIdempotencyKeyOfAFreshEstimate checks what the CLI says when the
// same key comes again on a start that made its own estimate: each such
// call makes a new estimate, so the key belongs to another request.
func TestIdempotencyKeyOfAFreshEstimate(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	args := []string{"translate", "21", "--edition", "de", "--source", "wordpress-ai", "--yes", "--idempotency-key", "task-1"}
	if res := run(t, site, args...); res.Exit != 0 {
		t.Fatalf("first: exit %d %s", res.Exit, res.Stderr)
	}
	res := run(t, site, with(args, "--json")...)
	e := decodeObject(t, res.Stderr)
	if res.Exit != 1 || e["code"] != "sitechorus_idempotency_conflict" {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	message, _ := e["error"].(string)
	next, _ := e["next_step"].(map[string]any)
	if !strings.Contains(message, "new estimate") || !strings.Contains(next["text"].(string), "--confirm-estimate") {
		t.Fatalf("the error does not explain the key: %s", res.Stderr)
	}
	human := run(t, site, args...)
	golden(t, "answers-error-idempotency-fresh-estimate.txt", "$ sitechorus "+strings.Join(args, " ")+"\n--- stdout\n"+human.Stdout+"--- stderr\n"+human.Stderr)
	// With the estimate's ID the same key reports the run that started.
	srv.Site.ResetRequests()
	id := estimateID(t, site, "translate", "23", "--edition", "de", "--source", "wordpress-ai")
	confirmed := []string{"translate", "23", "--edition", "de", "--source", "wordpress-ai", "--confirm-estimate", id, "--yes", "--idempotency-key", "task-2", "--json"}
	first, again := run(t, site, confirmed...), run(t, site, confirmed...)
	if first.Exit != 0 || again.Exit != 0 || first.Stdout != again.Stdout {
		t.Fatalf("confirmed twice: exit %d, %d\n%s\n%s", first.Exit, again.Exit, first.Stdout, again.Stderr)
	}
}

// TestHelpOfAnUnknownWord checks that `sitechorus help <word>` fails as
// `sitechorus <word> --help` does, and never repeats a key.
func TestHelpOfAnUnknownWord(t *testing.T) {
	for _, args := range [][]string{{"help", "nosuchcommand"}, {"nosuchcommand", "--help"}} {
		res := run(t, nil, append(args, "--json")...)
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_usage" || !strings.Contains(e["error"].(string), "nosuchcommand") {
			t.Fatalf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
	const key = "sc_pat_0123456789abcdefABCDEF0123456789"
	for _, args := range [][]string{{"help", key}, {key, "--help"}} {
		res := run(t, nil, args...)
		if res.Exit != 1 || strings.Contains(res.Stdout+res.Stderr, key) {
			t.Fatalf("%v: exit %d %s", args, res.Exit, res.Stderr)
		}
	}
	if res := run(t, nil, "help", "seo", "check-again"); res.Exit != 0 || !strings.Contains(res.Stdout, "check-again") {
		t.Fatalf("help of a real command: exit %d %s", res.Exit, res.Stderr)
	}
}
