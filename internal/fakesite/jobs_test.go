package fakesite

import (
	"fmt"
	"strings"
	"testing"
)

// runsOf lists the IDs of the site's runs, newest first.
func runsOf(t *testing.T, site string) []string {
	t.Helper()
	ids := []string{}
	for _, raw := range get(t, site, "/jobs?limit=200")["items"].([]any) {
		ids = append(ids, raw.(map[string]any)["id"].(string))
	}
	return ids
}

// checkNothingToDo checks an answer that started nothing: 200 with no run,
// nothing reserved, an estimate that confirms nothing, and note as its
// reason and its only summary line.
func checkNothingToDo(t *testing.T, name string, status int, v map[string]any, dryRun bool, note string) map[string]any {
	t.Helper()
	est, _ := v["estimate"].(map[string]any)
	if status != 200 || v["action"] != "start_run" || v["dry_run"] != dryRun || v["changed"] != false || v["job"] != nil ||
		v["reserved"] != 0.0 || v["cost"] != nil || v["note"] != note || fmt.Sprint(v["summary"]) != "["+note+"]" || est == nil {
		t.Fatalf("%s: %d %v", name, status, v)
	}
	for _, field := range []string{"id", "expires_at"} {
		if value, ok := est[field]; !ok || value != nil {
			t.Fatalf("%s: estimate.%s is %v (present %v)", name, field, value, ok)
		}
	}
	return est
}

// A request for a run that matches nothing starts nothing and says why, on
// a dry run and for real, for free and paid sources. It says so before it
// looks at caps and credits. A dry run checks no estimate named in
// confirm_estimate; a real start checks it first, for every source.
func TestRunsThatMatchNothing(t *testing.T) {
	const note = "Nothing matches the selection, so no run was started."
	srv := Start(t, Options{})
	srv.Site.SetDeepLKey(DeepLPaidKey)
	srv.Site.SetCredits("unspar", 0)
	approved := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`)["id"].(string)
	sendAs(t, srv.URL, "PATCH", "/sources/wordpress-ai", `{"monthly_cap":0}`)
	for _, tc := range []struct{ source, title string }{
		{"manual", "0 posts into German by hand"},
		{"wordpress-ai", "0 posts into German with WordPress AI"},
		{"deepl", "0 posts into German with DeepL"},
		{"unspar", "0 posts into German with UnSpar"},
	} {
		for _, run := range []struct {
			confirm string
			dryRun  bool
		}{{"", true}, {"", false}, {`,"confirm_estimate":"` + approved + `"`, true}, {`,"confirm_estimate":"01JJ0B99999999999999999999"`, true}} {
			body := fmt.Sprintf(`{"selection":{"filter":{"edition":"de","status":"missing","search":"no such title"}},"editions":["de"],"source":%q,"dry_run":%v%s}`, tc.source, run.dryRun, run.confirm)
			status, v := send(t, srv.URL, "POST", "/jobs", body)
			est := checkNothingToDo(t, body, status, v, run.dryRun, note)
			if est["title"] != tc.title || est["items"].(map[string]any)["total"] != 0.0 || est["note"] != note {
				t.Fatalf("%s: estimate %v", body, est)
			}
		}
	}
	// The estimate was made for WordPress AI and post 21: the source is
	// bound, and the items are resolved again.
	status, v := send(t, srv.URL, "POST", "/jobs", `{"selection":{"filter":{"edition":"de","status":"missing","search":"no such title"}},"editions":["de"],"source":"manual","confirm_estimate":"`+approved+`"}`)
	if status != 409 || v["code"] != "sitechorus_estimate_mismatch" {
		t.Fatalf("another source: %d %v", status, v)
	}
	status, v = send(t, srv.URL, "POST", "/jobs", `{"selection":{"filter":{"edition":"de","status":"missing","search":"no such title"}},"editions":["de"],"source":"wordpress-ai","confirm_estimate":"`+approved+`"}`)
	if status != 409 || v["code"] != "sitechorus_estimate_changed" || v["message"] != "Nothing the estimate covered is left to translate, so nothing was started." {
		t.Fatalf("another selection: %d %v", status, v)
	}
	if runs := runsOf(t, srv.URL); len(runs) != 0 {
		t.Fatalf("runs on the site: %v", runs)
	}
	if job := get(t, srv.URL, "/jobs/"+approved); job["status"] != "estimated" {
		t.Fatalf("the named estimate is %v", job["status"])
	}
}

// When the work a confirmed estimate covered was done since, the start
// says that nothing is left and starts nothing: for named pages its new
// estimate counts them as skipped, for a filter that now matches nothing
// it counts none. A free run is bound as a paid one is: other items than
// the estimate's answer a new estimate.
func TestConfirmedEstimateWhoseWorkWasDone(t *testing.T) {
	srv := Start(t, Options{})
	named := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21]},"editions":["de"],"source":"manual"}`)["id"].(string)
	filtered := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"filter":{"edition":"de","status":"missing","search":"Plum"}},"editions":["de"],"source":"manual"}`)["id"].(string)
	wider := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"filter":{"edition":"de","status":"missing"}},"editions":["de"],"source":"manual"}`)["id"].(string)
	status, v := send(t, srv.URL, "POST", "/jobs", `{"selection":{"ids":[21]},"editions":["de"],"source":"manual"}`)
	if status != 202 {
		t.Fatalf("the run that does the work: %d %v", status, v)
	}
	id := v["job"].(map[string]any)["id"].(string)
	for reads := 0; get(t, srv.URL, "/jobs/"+id)["status"] != "done"; reads++ {
		if reads == 10 {
			t.Fatal("the run that does the work did not finish")
		}
	}
	for _, tc := range []struct {
		name, body, estimate string
		total, skipped       float64
	}{
		{"named pages", `{"selection":{"ids":[21]},"editions":["de"],"source":"manual"`, named, 1, 1},
		{"a filter", `{"selection":{"filter":{"edition":"de","status":"missing","search":"Plum"}},"editions":["de"],"source":"manual"`, filtered, 0, 0},
	} {
		status, v := send(t, srv.URL, "POST", "/jobs", tc.body+`,"confirm_estimate":"`+tc.estimate+`"}`)
		data, _ := v["data"].(map[string]any)
		details, _ := data["details"].(map[string]any)
		fresh, _ := details["new_estimate"].(map[string]any)
		items, _ := fresh["items"].(map[string]any)
		if status != 409 || v["code"] != "sitechorus_estimate_changed" || v["message"] != "Nothing the estimate covered is left to translate, so nothing was started." ||
			items["create"] != 0.0 || items["update"] != 0.0 || items["total"] != tc.total || items["skipped"] != tc.skipped || fresh["id"] != nil {
			t.Fatalf("%s: %d %v", tc.name, status, v)
		}
	}
	status, v = send(t, srv.URL, "POST", "/jobs", `{"selection":{"filter":{"edition":"de","status":"missing"}},"editions":["de"],"source":"manual","confirm_estimate":"`+wider+`"}`)
	if message, _ := v["message"].(string); status != 409 || v["code"] != "sitechorus_estimate_changed" || !strings.HasPrefix(message, "The content or the notes changed since the estimate") {
		t.Fatalf("a free run whose selection changed: %d %v", status, v)
	}
}

// A route for one page whose translation needs nothing starts nothing and
// answers why, in the plugin's words for each state. Its estimate counts
// the page and names it among those left out.
func TestUpdatesOfOnePageWithNothingToDo(t *testing.T) {
	for _, tc := range []struct {
		name, source, state, note string
		post                      int
		before                    func(*Site)
	}{
		{"up to date", "wordpress-ai", "skipped", "Already up to date.", 42, nil},
		{"up to date, by hand", "manual", "skipped", "Already up to date.", 42, nil},
		{"outdated, but the language only marks updates", "wordpress-ai", "left_outdated", "This language only marks updates as outdated, so nothing was sent.", 40,
			func(s *Site) { s.SetUpdateRule("de", "flag_only") }},
		{"outdated, by hand", "manual", "left_outdated", "Update it by hand.", 40, nil},
		{"one decision", "wordpress-ai", "kept_for_decision", "1 part edited by hand waits for your decision; nothing else needs updating.", 42,
			func(s *Site) { s.EditPart(42, "blocks/1/p", "Cut above a bud that points outward.") }},
		{"two decisions", "wordpress-ai", "kept_for_decision", "2 parts edited by hand wait for your decision; nothing else needs updating.", 42,
			func(s *Site) {
				s.EditByHand(42, "de", "blocks/0/p", "Schneide früh im Jahr.")
				s.EditPart(42, "blocks/0/p", "Prune before the first leaves.")
				s.EditPart(42, "blocks/1/p", "Cut above a bud that points outward.")
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := Start(t, Options{})
			if tc.before != nil {
				tc.before(srv.Site)
			}
			for _, dryRun := range []bool{true, false} {
				status, v := send(t, srv.URL, "POST", fmt.Sprintf("/content/post/%d/sync", tc.post), fmt.Sprintf(`{"edition":"de","source":%q,"dry_run":%v}`, tc.source, dryRun))
				est := checkNothingToDo(t, tc.name, status, v, dryRun, tc.note)
				left := est["left_out"].([]any)
				items := est["items"].(map[string]any)
				if items["total"] != 1.0 || items[tc.state] != 1.0 || len(left) != 1 || left[0].(map[string]any)["note"] != tc.note || left[0].(map[string]any)["status"] != tc.state {
					t.Fatalf("estimate %v", est)
				}
			}
			if runs := runsOf(t, srv.URL); len(runs) != 0 {
				t.Fatalf("runs on the site: %v", runs)
			}
		})
	}

	// A translation without a baseline is refused, as no run can update it.
	srv := Start(t, Options{})
	status, v := send(t, srv.URL, "POST", "/content/post/12/sync", `{"edition":"de","source":"wordpress-ai"}`)
	if status != 409 || v["code"] != "sitechorus_baseline_unknown" {
		t.Fatalf("no baseline: %d %v", status, v)
	}
}

// A dry run keeps its estimate only for a paid source, which needs it to
// start. POST /jobs/estimate keeps every estimate, also an empty one and
// one for a free source; its note says why one has nothing to do.
func TestWhichEstimatesAreKept(t *testing.T) {
	srv := Start(t, Options{})
	const confirm = "Confirm the estimate with confirm_estimate to start the run."
	for _, tc := range []struct {
		name, route, body string
		kept, work        bool
	}{
		{"a free run", "/jobs", `{"selection":{"ids":[21]},"editions":["de"],"source":"manual"}`, false, true},
		{"a paid run", "/jobs", `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`, true, true},
		{"a paid run of pages that are up to date", "/jobs", `{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai"}`, true, false},
		{"a free run of pages that are up to date", "/jobs", `{"selection":{"ids":[42]},"editions":["de"],"source":"manual"}`, false, false},
		{"one page by hand", "/content/post/21/translations", `{"edition":"de","method":"translate","source":"manual"}`, false, true},
		{"one page with a paid source", "/content/post/21/translations", `{"edition":"de","method":"translate","source":"wordpress-ai"}`, true, true},
	} {
		status, v := send(t, srv.URL, "POST", tc.route+"?dry_run=true", tc.body)
		est, _ := v["estimate"].(map[string]any)
		if status != 200 || est == nil {
			t.Fatalf("%s: %d %v", tc.name, status, v)
		}
		if id, kept := est["id"].(string); kept != tc.kept || kept && get(t, srv.URL, "/jobs/"+id)["status"] != "estimated" || !kept && (est["id"] != nil || est["expires_at"] != nil) {
			t.Errorf("%s: estimate %v until %v", tc.name, est["id"], est["expires_at"])
		}
		summary := fmt.Sprint(v["summary"])
		if v["changed"] != tc.work || strings.Contains(summary, confirm) != (tc.kept && tc.work) || v["note"] != nil {
			t.Errorf("%s: changed %v, summary %s, note %v", tc.name, v["changed"], summary, v["note"])
		}
	}
	for _, body := range []string{
		`{"selection":{"ids":[21]},"editions":["de"],"source":"manual"}`,
		`{"selection":{"filter":{"edition":"de","status":"missing","search":"no such title"}},"editions":["de"],"source":"manual"}`,
		`{"selection":{"filter":{"edition":"de","status":"missing","search":"no such title"}},"editions":["de"],"source":"wordpress-ai"}`,
	} {
		status, est := send(t, srv.URL, "POST", "/jobs/estimate", body)
		id, _ := est["id"].(string)
		note := any(nil)
		if strings.Contains(body, "no such title") {
			note = "Nothing matches the selection, so no run was started."
		}
		if status != 201 || id == "" || est["expires_at"] == nil || est["note"] != note || get(t, srv.URL, "/jobs/"+id)["status"] != "estimated" {
			t.Errorf("estimate of %s: %d %v", body, status, est)
		}
	}
}

// A retry takes only the failed items that still need something: not one
// that a later run has done, and not one whose translation is in order by
// now. A page of a run that translates again was in order before, so only
// a later run that translates it again settles it.
func TestRetriesLeaveOutSettledItems(t *testing.T) {
	const note = "Nothing matches the selection, so no run was started."
	failedRun := func(t *testing.T, srv *Server, post int, edition, body string) string {
		t.Helper()
		srv.Site.FailItem(post, edition, "sitechorus_source_failed", "The provider did not answer.")
		status, v := send(t, srv.URL, "POST", "/jobs", body)
		if status != 202 {
			t.Fatalf("start: %d %v", status, v)
		}
		id := v["job"].(map[string]any)["id"].(string)
		if job := get(t, srv.URL, "/jobs/"+id); job["status"] != "failed" {
			t.Fatalf("run: %v", job["status"])
		}
		srv.Site.FailItem(post, edition, "", "")
		return id
	}
	retry := func(t *testing.T, srv *Server, id string, dryRun bool) (int, map[string]any) {
		t.Helper()
		return send(t, srv.URL, "POST", "/jobs", fmt.Sprintf(`{"selection":{"job_items_failed_of":%q},"source":"wordpress-ai","dry_run":%v}`, id, dryRun))
	}
	start := func(t *testing.T) *Server { return Start(t, Options{RunPaidWithoutConfirmation: true}) }

	t.Run("a later run did it", func(t *testing.T) {
		srv := start(t)
		id := failedRun(t, srv, 21, "de", `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`)
		status, v := retry(t, srv, id, true)
		if status != 200 || v["changed"] != true || v["estimate"].(map[string]any)["title"] != `"Plum cake" into German with WordPress AI` {
			t.Fatalf("first retry: %d %v", status, v)
		}
		status, v = retry(t, srv, id, false)
		if status != 202 {
			t.Fatalf("first retry: %d %v", status, v)
		}
		get(t, srv.URL, "/jobs/"+v["job"].(map[string]any)["id"].(string))
		for _, dryRun := range []bool{true, false} {
			status, v = retry(t, srv, id, dryRun)
			checkNothingToDo(t, "second retry", status, v, dryRun, note)
		}
	})

	t.Run("its translation is in order by now", func(t *testing.T) {
		srv := start(t)
		id := failedRun(t, srv, 44, "de", `{"selection":{"ids":[44]},"editions":["de"],"source":"wordpress-ai"}`)
		sendAs(t, srv.URL, "POST", "/content/post/44/mark-up-to-date", `{"edition":"de"}`)
		status, v := retry(t, srv, id, true)
		checkNothingToDo(t, "retry", status, v, true, note)
	})

	t.Run("an image with all its texts", func(t *testing.T) {
		srv := start(t)
		// The provider of a run that fills image texts fails as a whole.
		srv.Site.SetDeepLKey(DeepLFreeKey)
		srv.Site.SetDeepLUsedUp(true)
		status, v := send(t, srv.URL, "POST", "/jobs", `{"selection":{"media":{"ids":[74]}},"editions":["de"],"source":"deepl"}`)
		if status != 202 {
			t.Fatalf("start: %d %v", status, v)
		}
		id := v["job"].(map[string]any)["id"].(string)
		if job := get(t, srv.URL, "/jobs/"+id); job["status"] != "failed" {
			t.Fatalf("run: %v", job["status"])
		}
		status, v = retry(t, srv, id, false)
		if status != 202 {
			t.Fatalf("first retry: %d %v", status, v)
		}
		get(t, srv.URL, "/jobs/"+v["job"].(map[string]any)["id"].(string))
		status, v = retry(t, srv, id, true)
		checkNothingToDo(t, "second retry", status, v, true, note)
	})

	t.Run("a page of a run that translates again", func(t *testing.T) {
		srv := start(t)
		id := failedRun(t, srv, 42, "de", `{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai","again":true}`)
		// A normal run finds the page up to date, which settles nothing.
		_, v := send(t, srv.URL, "POST", "/jobs", `{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai"}`)
		get(t, srv.URL, "/jobs/"+v["job"].(map[string]any)["id"].(string))
		status, v := retry(t, srv, id, false)
		if status != 202 {
			t.Fatalf("first retry: %d %v", status, v)
		}
		get(t, srv.URL, "/jobs/"+v["job"].(map[string]any)["id"].(string))
		status, v = retry(t, srv, id, true)
		checkNothingToDo(t, "second retry", status, v, true, note)
	})
}
