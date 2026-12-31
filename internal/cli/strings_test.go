package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// strings scan --wait starts the scan, follows GET /strings/scan through
// queued and running until it is done, and prints the site's sentence;
// --json prints the final status of the scan.
func TestStringsScanWaitsUntilTheScanIsDone(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{NeverScanned: true})
	s.env = loggedIn(srv.URL)
	res := s.must("strings", "scan", "--wait")
	if res.Stdout != "Found 5 texts.\n" {
		t.Fatalf("stdout %q", res.Stdout)
	}
	if !strings.Contains(res.Stderr, "Reading texts from Fixture theme and 1 plugin…") {
		t.Fatalf("progress on stderr:\n%s", res.Stderr)
	}
	if n := len(srv.Site.RequestsFor("POST", "/strings/scan")); n != 1 {
		t.Fatalf("%d scans started", n)
	}
	// queued, running, done: three reads with a pause between them.
	if reads := len(srv.Site.RequestsFor("GET", "/strings/scan")); reads != 3 {
		t.Fatalf("%d reads of the scan's status", reads)
	}

	srv = s.startFake(fakesite.Options{NeverScanned: true})
	s.env = loggedIn(srv.URL)
	res = s.must("strings", "scan", "--wait", "--json")
	scan := decodeObject(t, res.Stdout)
	if scan["status"] != "done" || scan["sentence"] != "Found 5 texts." || scan["found"] != float64(5) || scan["action"] != nil {
		t.Fatalf("final status %v", scan)
	}
	// A dry run does not wait.
	srv = s.startFake(fakesite.Options{NeverScanned: true})
	s.env = loggedIn(srv.URL)
	res = s.must("strings", "scan", "--wait", "--dry-run")
	if len(srv.Site.RequestsFor("GET", "/strings/scan")) != 0 || !strings.HasPrefix(res.Stdout, "Dry run. The site would:\n") {
		t.Fatalf("dry run: %d reads\n%s", len(srv.Site.RequestsFor("GET", "/strings/scan")), res.Stdout)
	}
}

// A scan that does not finish within --timeout ends the waiting with exit
// 1 and details.reason "timeout"; the scan goes on, and the next step is
// the list, not another scan.
func TestStringsScanWaitTimesOut(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{NeverScanned: true})
	srv.Site.HoldScan()
	s.env = loggedIn(srv.URL)
	res := s.run("strings", "scan", "--wait", "--timeout", "10s", "--json")
	if res.Exit != 1 {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}
	e := decodeObject(t, res.Stderr)
	details := e["details"].(map[string]any)
	next := e["next_step"].(map[string]any)
	if e["code"] != "cli_scan_incomplete" || details["reason"] != "timeout" || details["status"] != "running" ||
		e["error"] != "The scan has not finished after 10 seconds. It goes on in the background." || next["cli"] != "sitechorus strings list" {
		t.Fatalf("error %v", e)
	}
	if strings.Contains(res.Stderr, "strings scan") {
		t.Fatalf("the timeout suggests another scan:\n%s", res.Stderr)
	}
	if scan := decodeObject(t, res.Stdout); scan["status"] != "running" {
		t.Fatalf("last status %v", scan)
	}
	if n := len(srv.Site.RequestsFor("POST", "/strings/scan")); n != 1 {
		t.Fatalf("%d scans started", n)
	}
	if res := s.run("strings", "scan", "--timeout", "1m"); res.Exit != 1 || !strings.Contains(res.Stderr, "--timeout works only with --wait.") {
		t.Fatalf("--timeout without --wait: exit %d %s", res.Exit, res.Stderr)
	}
	if res := s.run("strings", "scan", "--wait", "--timeout", "0s"); res.Exit != 1 {
		t.Fatalf("a timeout of zero: exit %d", res.Exit)
	}
	if len(s.clock.Sleeps()) == 0 || s.clock.Sleeps()[0] != 2*time.Second {
		t.Fatalf("waits between reads: %v", s.clock.Sleeps())
	}
}

// Only a scan that is done is a success: any other end, also a status
// this version does not know, exits 1 with cli_scan_failed.
func TestStringsScanWithoutAResult(t *testing.T) {
	for _, answer := range []string{
		`{"status":"never","sentence":"No scan has run yet.","progress":{"done":0,"total":0}}`,
		`{"status":"failed","progress":{"done":2,"total":9}}`,
	} {
		srv := startRunsFake(t, fakesite.Options{})
		srv.Site.QueueFaults("GET", "/strings/scan", fakesite.Fault{Status: 200, Raw: answer}, fakesite.Fault{Status: 200, Raw: answer})
		scan := decodeObject(t, answer)
		status := scan["status"].(string)
		said, _ := scan["sentence"].(string)
		if said == "" {
			said = "Status: " + status + "."
		}
		res := run(t, loggedIn(srv.URL), "strings", "scan", "--wait")
		if res.Exit != 1 || res.Stdout != said+"\n" || !strings.Contains(res.Stderr, "Error: The scan has no result. The site gives its status as \""+status+"\".\nNext: Scan again.\nRun: sitechorus strings scan --wait\n") {
			t.Errorf("%s: exit %d\n%s%s", status, res.Exit, res.Stdout, res.Stderr)
		}
		res = run(t, loggedIn(srv.URL), "strings", "scan", "--wait", "--json")
		if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "cli_scan_failed" || e["details"].(map[string]any)["status"] != status {
			t.Errorf("%s: exit %d %s", status, res.Exit, res.Stderr)
		}
	}
}

// Before the first scan the list is empty and prints the site's next step
// in place of "No texts match."; while a scan runs, the list says that it
// may be incomplete.
func TestStringsListBeforeTheFirstScan(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{NeverScanned: true})
	site := loggedIn(srv.URL)
	res := run(t, site, "strings", "list", "--edition", "de")
	want := "Next: No texts are collected yet. Scan the theme and plugins first. The scan runs in the background, and GET /strings/scan says when it is done.\nRun: sitechorus strings scan\n"
	if res.Exit != 0 || res.Stdout != want {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
	if json := decodeObject(t, run(t, site, "strings", "list", "--json").Stdout); json["next_step"].(map[string]any)["cli"] != "sitechorus strings scan" {
		t.Fatalf("--json next step: %v", json["next_step"])
	}
	srv.Site.HoldScan()
	if res := run(t, site, "strings", "scan"); res.Exit != 0 {
		t.Fatalf("scan: %s", res.Stderr)
	}
	res = run(t, site, "strings", "list", "--edition", "de")
	if again := run(t, site, "strings", "scan"); again.Exit != 0 || !strings.HasPrefix(again.Stdout, "A scan of the theme and plugin texts is already under way, so no new one was started.\n") {
		t.Fatalf("a second scan: exit %d\n%s", again.Exit, again.Stdout)
	}
	if res.Stdout != "Next: A scan is still collecting texts, so this list may be incomplete. Wait until GET /strings/scan says it is done.\n" {
		t.Fatalf("while a scan runs:\n%s", res.Stdout)
	}
	// A list its filters leave empty has no next step.
	done := fakesite.Start(t, fakesite.Options{})
	if res := run(t, loggedIn(done.URL), "strings", "list", "--search", "nothing like this"); res.Stdout != "No texts match.\n" {
		t.Fatalf("an empty list:\n%s", res.Stdout)
	}
}

// --all keeps the shape of one page: edition, counts, files and next_step
// stay next to the joined items.
func TestStringsListAllKeepsTheShapeOfAPage(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	page := decodeObject(t, run(t, site, "strings", "list", "--edition", "de", "--limit", "1", "--json").Stdout)
	all := decodeObject(t, run(t, site, "strings", "list", "--edition", "de", "--limit", "1", "--all", "--json").Stdout)
	for _, key := range []string{"edition", "counts", "files", "next_step", "items", "next_cursor"} {
		if _, ok := all[key]; !ok {
			t.Errorf("--all lost %s", key)
		}
		if _, ok := page[key]; !ok {
			t.Errorf("one page has no %s", key)
		}
	}
	if len(all) != len(page) || len(all["items"].([]any)) != 5 || all["next_cursor"] != nil || all["edition"] != "de" {
		t.Fatalf("--all: %v", all)
	}
	if counts := all["counts"].(map[string]any); counts["all"] != float64(5) || counts["translated"] != float64(1) {
		t.Fatalf("counts %v", counts)
	}
}
