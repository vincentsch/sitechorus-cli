package fakesite

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// seoCheck is the state of the site's SEO check, as the plugin keeps it:
// the check that is queued or running, and the last finished result.
type seoCheck struct {
	// status is never, queued, running, done or failed.
	status string
	// checkedAt is when the last finished result was finished; nil before
	// the first check.
	checkedAt *time.Time
	startedAt *time.Time
	// steps counts the reads since the check was queued; each moves it on.
	steps    int
	findings []any
	// failNext makes the next check stop before it is done; unavailable
	// makes POST /seo/check answer that WordPress's background tasks are
	// not ready.
	failNext, unavailable bool
}

// seoCheckSteps is how many pages the fake's check looks at.
const seoCheckSteps = 3

// FailNextSEOCheck makes the next SEO check stop before it is done, as a
// check whose background task died does.
func (s *Site) FailNextSEOCheck() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seo.failNext = true
}

// SetSEOCheckUnavailable makes POST /seo/check answer 409
// sitechorus_seo_check_unavailable while WordPress's background tasks are
// not ready, or start checks again.
func (s *Site) SetSEOCheckUnavailable(unavailable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seo.unavailable = unavailable
}

// seoCheckDocs is where the plugin documents each finding.
const seoCheckDocs = "https://www.sitechorus.com/docs/seo-check/#"

// seoFindings are what a check finds on the site now, in the plugin's
// order and words: errors, then warnings, then notices; the whole site
// before its languages in their order. Findings about the whole site or a
// whole language count 0 and list no items. The caller holds s.mu.
func (s *Site) seoFindings(r *http.Request) []any {
	finding := func(code, severity string, edition any, source, message string, step map[string]any) map[string]any {
		step["docs"] = seoCheckDocs + code
		return map[string]any{"code": code, "severity": severity, "edition": edition, "source": source, "message": message, "count": 0, "items": []any{}, "next_step": step}
	}
	settingsAPI := map[string]any{"method": "PATCH", "path": "/settings"}
	xDefaultLink := map[string]any{"label": "Choose a language", "url": s.adminURL(r, "page=sitechorus-settings&tab=addresses")}
	launchStep := func(text string, e edition) map[string]any {
		return map[string]any{
			"text": text, "cli": "sitechorus editions launch " + e.ID, "wp_cli": "wp sitechorus editions launch " + e.ID,
			"api":  map[string]any{"method": "POST", "path": "/editions/" + e.ID + "/launch"},
			"link": map[string]any{"label": "Go live", "url": s.adminURL(r, "page=sitechorus-languages&view=launch&edition="+e.ID)},
		}
	}
	var errors, warnings, notices []any
	if len(s.editions) > 1 {
		switch id, _ := s.settings.Newer["x_default"].(string); {
		case id == "none":
			notices = append(notices, finding("x_default_missing", "notice", nil, "settings",
				"No language is set as the default for search engines (x-default).",
				map[string]any{"text": `Choose a language under Settings → Addresses, "Default version for search engines".`, "api": settingsAPI, "link": xDefaultLink}))
		case id != "":
			if i := s.findEdition(id); i >= 0 && s.editions[i].State == "hidden" {
				e := s.editions[i]
				warnings = append(warnings, finding("x_default_hidden", "warning", e.ID, "settings",
					fmt.Sprintf("%[1]s is hidden. Pages get no x-default link until %[1]s goes live.", e.Name),
					map[string]any{"text": fmt.Sprintf("Make %s live, or choose another language under Settings → Addresses.", e.Name), "api": settingsAPI, "link": xDefaultLink}))
			}
		}
	}
	var marketEditions []string
	for _, id := range s.orderedIDs() {
		e := s.editions[s.findEdition(id)]
		if s.showsMarketPages(e) {
			marketEditions = append(marketEditions, e.ID)
		}
	}
	if len(marketEditions) > 0 && len(s.settings.MarketPagePostTypes) == 0 && len(s.settings.MarketPageTaxonomies) == 0 {
		var edition any
		if len(marketEditions) == 1 {
			edition = marketEditions[0]
		}
		verb := "shows"
		if len(marketEditions) > 1 {
			verb = "show"
		}
		warnings = append(warnings, finding("market_pages_no_kinds", "warning", edition, "settings",
			fmt.Sprintf("%s %s no market pages yet: no kind of page is chosen.", s.languageList(marketEditions), verb),
			map[string]any{"text": `Choose kinds of pages under Settings → Content, "Market pages".`, "api": settingsAPI, "link": map[string]any{"label": "Choose kinds of pages", "url": s.adminURL(r, "page=sitechorus-settings&tab=content")}}))
	}
	// Titles several pages of a language share: the titles report's
	// sentence, counting the titles, with their pages as items.
	for _, id := range s.orderedIDs() {
		keys, groups := s.sharedTitles(id)
		if len(keys) == 0 {
			continue
		}
		var items []any
		pages, differ := 0, 0
		sources := map[string]bool{}
		for _, key := range keys {
			originals := map[string]bool{}
			for _, p := range groups[key] {
				pages++
				items = append(items, map[string]any{"kind": "post", "id": p.page.ID, "type": p.page.Type, "title": p.page.Title, "url": fmt.Sprintf("%s/?p=%d", s.baseURL(r), p.page.ID)})
				if p.original != nil {
					originals[strings.ToLower(strings.TrimSpace(p.original.Title))] = true
				}
			}
			if len(originals) > 1 {
				differ++
				for _, p := range groups[key] {
					if p.original != nil {
						sources[p.original.Edition] = true
					}
				}
			}
		}
		f := finding("titles_shared", "warning", id, "titles", s.titlesSentence(id, id == s.mainID(), len(keys), pages, differ, sources), map[string]any{
			"text": "Give each page its own title.", "cli": "sitechorus seo titles --edition " + id, "wp_cli": "wp sitechorus seo titles --edition=" + id,
			"api": map[string]any{"method": "GET", "path": "/seo/titles?edition=" + id},
		})
		f["count"], f["items"] = len(keys), items
		warnings = append(warnings, f)
	}
	for _, id := range s.orderedIDs() {
		e := s.editions[s.findEdition(id)]
		if e.Main || e.State != "hidden" {
			continue
		}
		notices = append(notices, finding("edition_hidden", "notice", e.ID, "languages",
			fmt.Sprintf("%s is hidden, so search engines see none of its pages yet.", e.Name),
			launchStep(fmt.Sprintf("Go live when %s is ready.", e.Name), e)))
	}
	return append(append(append([]any{}, errors...), warnings...), notices...)
}

// seoCounts are a result's findings by severity.
func seoCounts(findings []any) map[string]any {
	counts := map[string]int{"error": 0, "warning": 0, "notice": 0}
	for _, f := range findings {
		counts[f.(map[string]any)["severity"].(string)]++
	}
	return map[string]any{"error": counts["error"], "warning": counts["warning"], "notice": counts["notice"]}
}

// seoWhen is when a check was finished, as the plugin's sentences say it:
// "today at 09:12", "yesterday at 09:12" or "on 12 December 2026 at
// 09:12".
func seoWhen(at, now time.Time) string {
	at, now = at.UTC(), now.UTC()
	clock := at.Format("15:04")
	switch at.Format("2006-01-02") {
	case now.Format("2006-01-02"):
		return "today at " + clock
	case now.AddDate(0, 0, -1).Format("2006-01-02"):
		return "yesterday at " + clock
	}
	return fmt.Sprintf("on %s at %s", at.Format("2 January 2006"), clock)
}

// seoView is the check as GET /seo/check answers it. The caller holds s.mu.
func (s *Site) seoView(r *http.Request, now time.Time) map[string]any {
	st := &s.seo
	status := st.status
	if status == "" {
		status = "never"
	}
	var checked, started, progress, findings, step any
	if st.checkedAt != nil {
		checked = st.checkedAt.Format(time.RFC3339)
		findings = append([]any{}, st.findings...)
	}
	if st.startedAt != nil {
		started = st.startedAt.Format(time.RFC3339)
	}
	counts := seoCounts(st.findings)
	var sentence string
	switch status {
	case "never":
		sentence = "SiteChorus has not checked this site yet."
	case "queued":
		sentence = "Checking your pages…"
	case "running":
		progress = map[string]any{"done": st.steps, "total": seoCheckSteps}
		sentence = fmt.Sprintf("Checking your pages… %d of %d.", st.steps, seoCheckSteps)
	case "failed":
		sentence = "The last check stopped before it was done."
		if st.checkedAt != nil {
			sentence += fmt.Sprintf(" These findings are from the check before, %s.", seoWhen(*st.checkedAt, now))
		}
		step = map[string]any{
			"text":   "Check again. If it stops again, look in the site's error log.",
			"wp_cli": "wp sitechorus seo check --again", "api": map[string]any{"method": "POST", "path": "/seo/check"},
			"docs": seoCheckDocs + "failed",
			"link": map[string]any{"label": "Open the check", "url": s.adminURL(r, "page=sitechorus&view=seo-check")},
		}
	default:
		sentence = s.seoResultSentence(now)
	}
	return map[string]any{"status": status, "checked_at": checked, "started_at": started, "progress": progress,
		"sentence": sentence, "counts": counts, "findings": findings, "next_step": step}
}

// seoResultSentence is the last result in one sentence. Notices are not
// counted there. The caller holds s.mu.
func (s *Site) seoResultSentence(now time.Time) string {
	counts := seoCounts(s.seo.findings)
	var parts []string
	if n := counts["error"].(int); n > 0 {
		parts = append(parts, plural(n, "problem"))
	}
	if n := counts["warning"].(int); n > 0 {
		parts = append(parts, fmt.Sprintf("%d to look at", n))
	}
	when := seoWhen(*s.seo.checkedAt, now)
	if len(parts) == 0 {
		return fmt.Sprintf("No problems found. Checked %s.", when)
	}
	return fmt.Sprintf("Checked %s: %s.", when, joinComma(parts))
}

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}

// advanceSEOCheck moves a queued or running check on by one step, as the
// background task does between two reads. The caller holds s.mu.
func (s *Site) advanceSEOCheck(r *http.Request, now time.Time) {
	st := &s.seo
	if st.status != "queued" && st.status != "running" {
		return
	}
	st.steps++
	if st.steps < seoCheckSteps {
		st.status = "running"
		return
	}
	if st.failNext {
		st.failNext = false
		st.status = "failed"
		return
	}
	at := now
	st.status, st.checkedAt, st.startedAt, st.findings = "done", &at, nil, s.seoFindings(r)
}

// seoCheck is GET /seo/check; every read moves a check at work on.
func (s *Site) seoCheck(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.advanceSEOCheck(r, now)
	return 200, s.seoView(r, now)
}

// startSEOCheck is POST /seo/check: it queues a check (202), or while one
// is queued or running answers 200 with changed false and that one.
func (s *Site) startSEOCheck(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seo.unavailable {
		status, body := apiError(409, "sitechorus_seo_check_unavailable", "SiteChorus cannot check this site in the background right now, because WordPress's background tasks are not ready here. Nothing was started.", nil)
		e := body.(wpError)
		e.Data.NextStep = map[string]any{"text": "Check from the server's command line, which needs no background tasks.", "wp_cli": "wp sitechorus seo check --again"}
		return status, e
	}
	busy := s.seo.status == "queued" || s.seo.status == "running"
	if c.dryRun {
		out := s.seoView(r, now)
		out["action"], out["dry_run"], out["changed"] = "check_seo", true, !busy
		out["summary"] = []string{"SiteChorus would check what search engines see."}
		if busy {
			out["summary"] = []string{"A check is already running."}
		}
		return 200, out
	}
	if !busy {
		at := now
		s.seo.status, s.seo.startedAt, s.seo.steps = "queued", &at, 0
	}
	out := s.seoView(r, now)
	out["action"], out["dry_run"], out["changed"] = "check_seo", false, !busy
	if busy {
		return 200, out
	}
	return 202, out
}
