package cli

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestSEOCheckGoldenOutput records the SEO check in one session, in human
// and JSON form: starting a check and asking again while it runs, reading
// it while it runs and when it is done, following a new check to its
// result, a check that stops before it is done, and the site's refusal
// while WordPress's background tasks are not ready.
func TestSEOCheckGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	// Two German titles that two pages each use, which the check names
	// with their pages.
	srv.Site.RetitlePost(41, "Kontakt")
	srv.Site.RetitlePost(45, "Hallo Welt")
	steps := []struct {
		golden string
		args   []string
		exit   int
		before func()
	}{
		{"check-never", []string{"seo", "check"}, 0, nil},
		{"check-again-dry-run", []string{"seo", "check-again", "--dry-run"}, 0, nil},
		{"check-again-dry-run-json", []string{"seo", "check-again", "--dry-run", "--json"}, 0, nil},
		{"check-again", []string{"seo", "check-again"}, 0, nil},
		{"check-again-busy", []string{"seo", "check-again"}, 0, nil},
		{"check-again-busy-json", []string{"seo", "check-again", "--json"}, 0, nil},
		{"check-again-busy-dry-run", []string{"seo", "check-again", "--dry-run"}, 0, nil},
		{"check-running", []string{"seo", "check"}, 0, nil},
		{"check-done", []string{"seo", "check"}, 0, func() { run(t, site, "seo", "check") }},
		{"check-done-json", []string{"seo", "check", "--json"}, 0, nil},
		{"check-again-wait", []string{"seo", "check-again", "--wait"}, 0, nil},
		{"check-again-wait-json", []string{"seo", "check-again", "--wait", "--json"}, 0, nil},
		{"check-again-wait-progress-json", []string{"seo", "check-again", "--wait", "--progress", "--json"}, 0, nil},
		{"error-check-again-wait-failed", []string{"seo", "check-again", "--wait"}, 1, srv.Site.FailNextSEOCheck},
		{"check-failed", []string{"seo", "check"}, 0, nil},
		{"error-check-again-wait-failed-json", []string{"seo", "check-again", "--wait", "--json"}, 1, srv.Site.FailNextSEOCheck},
		{"error-check-again-unavailable", []string{"seo", "check-again"}, 1, func() { srv.Site.SetSEOCheckUnavailable(true) }},
		{"error-check-again-unavailable-dry-run-json", []string{"seo", "check-again", "--dry-run", "--json"}, 1, nil},
		{"error-check-again-wait-unavailable", []string{"seo", "check-again", "--wait"}, 1, nil},
		{"error-check-again-argument", []string{"seo", "check-again", "now"}, 1, func() { srv.Site.SetSEOCheckUnavailable(false) }},
		{"error-check-flag-again", []string{"seo", "check", "--again"}, 1, nil},
		{"error-check-again-timeout-without-wait", []string{"seo", "check-again", "--timeout", "1m"}, 1, nil},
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
		if strings.HasSuffix(step.golden, "-json") && !strings.Contains(step.golden, "progress") {
			if step.exit == 0 {
				assertOneJSONValue(t, res.Stdout)
			} else {
				assertOneJSONValue(t, res.Stderr)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		golden(t, "seo-"+step.golden+".txt", out)
	}
}

// TestSEOCheckAgainWaits checks how check-again follows a check: a read
// every two seconds, an event per change with --progress, the timeout
// and Ctrl-C, after which the check keeps running on the site, and that a dry
// run never waits.
func TestSEOCheckAgainWaits(t *testing.T) {
	t.Run("a read every two seconds until the check is done", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		d, waits := clockedDeps()
		res := runDeps(t, d, loggedIn(srv.URL), "", false, "seo", "check-again", "--wait", "--idempotency-key", "check-1", "--json")
		if res.Exit != 0 {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		if got := decodeObject(t, res.Stdout)["status"]; got != "done" {
			t.Fatalf("last read %v", got)
		}
		if len(*waits) != 2 || (*waits)[0] != 2*time.Second || (*waits)[1] != 2*time.Second {
			t.Fatalf("waits %v", *waits)
		}
		posts := srv.Site.RequestsFor("POST", "/seo/check")
		if len(posts) != 1 || posts[0].Header.Get("Idempotency-Key") != "check-1" {
			t.Fatalf("posts %v", posts)
		}
		if reads := srv.Site.RequestsFor("GET", "/seo/check"); len(reads) != 3 {
			t.Fatalf("%d reads", len(reads))
		}
	})

	t.Run("--progress writes an event per change", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		res := run(t, loggedIn(srv.URL), "seo", "check-again", "--wait", "--progress", "--json")
		if res.Exit != 0 {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		var states []string
		for _, line := range strings.Split(strings.TrimSpace(res.Stderr), "\n") {
			var event map[string]any
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatalf("not an event: %q", line)
			}
			if event["of"] != "seo_check" {
				t.Fatalf("event %v", event)
			}
			states = append(states, event["status"].(string))
		}
		if strings.Join(states, " ") != "running running done" {
			t.Fatalf("states %v\n%s", states, res.Stderr)
		}
	})

	t.Run("the timeout", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		d, waits := clockedDeps()
		res := runDeps(t, d, loggedIn(srv.URL), "", false, "seo", "check-again", "--wait", "--timeout", "1s", "--json")
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		if res.Exit != 1 || e["code"] != "cli_seo_check_incomplete" || e["details"].(map[string]any)["reason"] != "timeout" || next["cli"] != "sitechorus seo check" {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		if len(*waits) != 1 || (*waits)[0] != time.Second {
			t.Fatalf("waits %v", *waits)
		}
		if got := decodeObject(t, res.Stdout)["status"]; got != "running" {
			t.Fatalf("last read %v", got)
		}
		// The check keeps running on the site.
		run(t, loggedIn(srv.URL), "seo", "check")
		if res := run(t, loggedIn(srv.URL), "seo", "check", "--json"); decodeObject(t, res.Stdout)["status"] != "done" {
			t.Fatalf("the check did not go on: %s", res.Stdout)
		}
		human := runDeps(t, d, loggedIn(srv.URL), "", false, "seo", "check-again", "--wait", "--timeout", "1s")
		if human.Exit != 1 || !strings.Contains(human.Stderr, "Error: The SEO check has not finished after 1 second. It keeps running on the site.\nNext: See how the check goes; it moves on each time it is read.\nRun: sitechorus seo check") {
			t.Fatalf("exit %d %s", human.Exit, human.Stderr)
		}
	})

	t.Run("only done is a success", func(t *testing.T) {
		for _, tc := range []struct{ answer, stdout, stderr string }{
			{
				`{"status":"never","sentence":"SiteChorus has not checked this site yet.","findings":null,"next_step":null}`,
				"SiteChorus has not checked this site yet.\n",
				"Error: The SEO check has no result. The site gives its status as \"never\".\nNext: Check again.\nRun: sitechorus seo check-again --wait\n",
			},
			{
				`{"status":"skipped","findings":null}`,
				"Status: skipped.\n",
				"Error: The SEO check has no result. The site gives its status as \"skipped\".\nNext: Check again.\nRun: sitechorus seo check-again --wait\n",
			},
			{
				`{"status":"failed","sentence":"The last check stopped before it was done.","findings":[],"next_step":{"text":"Look in the site's error log.","wp_cli":"wp sitechorus seo check --again"}}`,
				"The last check stopped before it was done.\n",
				"Error: The SEO check did not finish.\nNext: Look in the site's error log.\nOn the server: wp sitechorus seo check --again\n",
			},
		} {
			srv := startRunsFake(t, fakesite.Options{})
			answer := fakesite.Fault{Status: 200, Raw: tc.answer}
			srv.Site.QueueFaults("GET", "/seo/check", answer, answer)
			if res := run(t, loggedIn(srv.URL), "seo", "check-again", "--wait"); res.Exit != 1 || res.Stdout != tc.stdout || res.Stderr != tc.stderr {
				t.Errorf("%s: exit %d\n%s--- stderr\n%s", tc.answer, res.Exit, res.Stdout, res.Stderr)
			}
			res := run(t, loggedIn(srv.URL), "seo", "check-again", "--wait", "--json")
			e := decodeObject(t, res.Stderr)
			if res.Exit != 1 || e["code"] != "cli_seo_check_failed" || e["details"].(map[string]any)["status"] != decodeObject(t, tc.answer)["status"] || e["next_step"] == nil {
				t.Errorf("%s: exit %d %s", tc.answer, res.Exit, res.Stderr)
			}
		}
	})

	t.Run("the site is busy or down in between", func(t *testing.T) {
		busy := fakesite.Fault{Status: 429, RetryAfter: "7", Code: "sitechorus_too_many_requests", Message: "Too many requests."}
		down := fakesite.Fault{Status: 503, Raw: "<h1>Down for maintenance</h1>"}
		for _, tc := range []struct {
			name   string
			faults []fakesite.Fault
			exit   int
			stderr string
		}{
			{"busy once", []fakesite.Fault{busy}, 0, ""},
			{"down once", []fakesite.Fault{down}, 0, ""},
			{"busy for long", []fakesite.Fault{busy, busy, busy, busy, busy, busy}, 6, "Error: Too many requests."},
			{"down for long", []fakesite.Fault{down, down, down, down, down, down}, 2, "Error: The site had a problem and answered with HTTP 503. Try again later."},
		} {
			srv := startRunsFake(t, fakesite.Options{})
			reads := 0
			srv.Site.BeforeAnswer(func(r fakesite.Request) {
				if r.Method != "GET" || r.Route != "/seo/check" {
					return
				}
				// The first read is answered; the trouble starts with the
				// second.
				if reads++; reads == 2 {
					srv.Site.QueueFaults("GET", "/seo/check", tc.faults...)
				}
			})
			d, waits := clockedDeps()
			res := runDeps(t, d, loggedIn(srv.URL), "", false, "seo", "check-again", "--wait")
			if res.Exit != tc.exit || !strings.Contains(res.Stderr, tc.stderr) || strings.Contains(res.Stderr, "Error:") != (tc.exit != 0) {
				t.Errorf("%s: exit %d\n%s%s", tc.name, res.Exit, res.Stdout, res.Stderr)
			}
			if tc.name == "busy once" && !slices.Contains(*waits, 7*time.Second) {
				t.Errorf("%s: Retry-After was not kept: %v", tc.name, *waits)
			}
			if !strings.HasPrefix(res.Stderr, "Checking your pages… 1 of 3.\n") {
				t.Errorf("%s: the first read is missing:\n%s", tc.name, res.Stderr)
			}
			if posts := srv.Site.RequestsFor("POST", "/seo/check"); len(posts) != 1 {
				t.Errorf("%s: %d checks were started", tc.name, len(posts))
			}
		}
	})

	t.Run("Ctrl-C stops only the waiting", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		ctx, cancel := context.WithCancel(context.Background())
		d := testDeps()
		d.interrupt = func(context.Context) (context.Context, context.CancelFunc) { return ctx, cancel }
		d.sleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
		res := runDeps(t, d, loggedIn(srv.URL), "", false, "seo", "check-again", "--wait", "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["code"] != "cli_seo_check_incomplete" || e["details"].(map[string]any)["reason"] != "interrupted" || e["error"] != "Stopped waiting. The SEO check keeps running on the site." {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
	})

	t.Run("a dry run does not wait", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		res := run(t, loggedIn(srv.URL), "seo", "check-again", "--wait", "--dry-run")
		if res.Exit != 0 || !strings.Contains(res.Stderr, "Nothing was changed.") {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		if reads := srv.Site.RequestsFor("GET", "/seo/check"); len(reads) != 0 {
			t.Fatalf("a dry run read the check %d times", len(reads))
		}
		for _, r := range srv.Site.RequestsFor("POST", "/seo/check") {
			if r.Query.Get("dry_run") != "true" {
				t.Fatalf("not a dry run: %s", r.URL)
			}
		}
	})

	t.Run("an older plugin", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkSEOCheckAndExport}})
		for _, args := range [][]string{{"seo", "check-again"}, {"seo", "check-again", "--wait"}, {"seo", "check-again", "--dry-run"}} {
			if res := run(t, loggedIn(srv.URL), args...); res.Exit != 5 || !strings.Contains(res.Stderr, "Update the plugin to use this command.") {
				t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
			}
		}
	})
}

// TestExportFailureLeavesNoFile checks that an export the site cannot make
// in full leaves no file behind, also after the client's retries.
func TestExportFailureLeavesNoFile(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	for range 4 {
		srv.Site.QueueFaults("GET", "/export", fakesite.Fault{Status: 500, Code: "sitechorus_export_failed", Message: "The export could not be made in full, so none was made. Nothing was changed."})
	}
	out := t.TempDir() + "/export.json"
	res := run(t, loggedIn(srv.URL), "export", "--out", out, "--json")
	e := decodeObject(t, res.Stderr)
	if res.Exit != 2 || e["code"] != "sitechorus_export_failed" {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("the failed export left a file: %v", err)
	}
	if reads := srv.Site.RequestsFor("GET", "/export"); len(reads) < 2 {
		t.Fatalf("the export was not retried: %d reads", len(reads))
	}
}
