package fakesite

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// statusAttentionLimit is the most rows Needs attention holds.
const statusAttentionLimit = 8

// adminURL is an admin screen of the fixture site, as status actions link
// it.
func (s *Site) adminURL(r *http.Request, query string) string {
	return s.baseURL(r) + "/wp-admin/admin.php?" + query
}

// statusAction is one button of a status row: its label, the admin screen
// it lives on and the API route that does the same.
func statusAction(label, url string, api any) map[string]any {
	return map[string]any{"label": label, "url": url, "api": api}
}

// siteStatus is GET /status: the setup checklist until a language besides
// the main one is live, what needs a person, the runs that are running,
// the site's facts and a few numbers.
func (s *Site) siteStatus(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	running := []any{}
	if c.caller.has("translate") {
		var list []*job
		for _, j := range s.jobs {
			if j.owner == c.caller.token && (j.status == "queued" || j.status == "running") {
				list = append(list, j)
			}
		}
		sort.Slice(list, func(a, b int) bool { return list[a].seq > list[b].seq })
		for i, j := range list {
			if i == 5 {
				break
			}
			running = append(running, s.jobView(j, true))
		}
	}
	return 200, map[string]any{
		"setup":        s.setupChecklist(r, c),
		"attention":    s.attention(r, c, now),
		"running_jobs": running,
		"warnings":     []any{},
		"site":         s.statusFacts(),
		"stats":        s.statusStats(now),
	}
}

// attention is Needs attention in the plugin's order: runs that stopped or
// have failed items, runs that are paused, then the languages whose notes
// changed since their pages were translated. The caller holds s.mu.
func (s *Site) attention(r *http.Request, c *call, now time.Time) []any {
	rows := []any{}
	var runs []*job
	for _, j := range s.jobs {
		if s.runRow(j, now) {
			runs = append(runs, j)
		}
	}
	sort.Slice(runs, func(a, b int) bool { return runs[a].seq > runs[b].seq })
	for _, j := range runs {
		editions := j.editionIDs()
		names := s.languageList(editions)
		failed := j.failedItems()
		kind := "run_failed_items"
		sentence := fmt.Sprintf("A run into %s finished, but %s.", names, pick(failed, "1 item failed", plural(failed, "item")+" failed"))
		if j.status == "failed" {
			kind = "run_stopped"
			failed = max(failed, 1)
			sentence = fmt.Sprintf("A run into %s stopped. %s.", names, pick(failed, "1 item was not translated", plural(failed, "item")+" were not translated"))
		}
		var edition any
		if len(editions) == 1 {
			edition = editions[0]
		}
		rows = append(rows, map[string]any{
			"kind": kind, "sentence": sentence, "object": nil, "edition": edition,
			"action":    statusAction("Open the run", s.adminURL(r, "page=sitechorus-jobs&job="+j.id), "GET /jobs/"+j.id),
			"secondary": statusAction("Dismiss", s.adminURL(r, "page=sitechorus"), "POST /jobs/"+j.id+"/dismiss"),
		})
	}
	if c.caller.has("translate") {
		rows = append(rows, s.pausedRows(r)...)
		for _, edition := range s.orderedIDs() {
			if !s.offers[edition] {
				continue
			}
			pages, words := s.againCounts(edition)
			name := s.editionNameLocked(edition)
			rows = append(rows, map[string]any{
				"kind":     "notes_changed",
				"sentence": fmt.Sprintf("How pages are translated into %s changed. %s can be translated again with the new notes: about %s.", name, "Its "+pagesAndPosts(pages), plural(words, "word")),
				"object":   nil, "edition": edition,
				"action":    statusAction("Translate again", s.adminURL(r, "page=sitechorus-translations&edition="+edition+"&status=any&again=1"), "POST /jobs"),
				"secondary": statusAction("Not now", s.adminURL(r, "page=sitechorus"), "POST /editions/"+edition+"/dismiss-offer"),
			})
		}
	}
	if len(rows) > statusAttentionLimit {
		rows = rows[:statusAttentionLimit]
	}
	return rows
}

// pausedRows are the Needs attention rows of paused runs, one per source,
// the source with the newest paused run first. The caller holds s.mu.
func (s *Site) pausedRows(r *http.Request) []any {
	bySource := map[string][]*job{}
	var order []string
	var paused []*job
	for _, j := range s.jobs {
		if j.paused != nil && (j.status == "queued" || j.status == "running") {
			paused = append(paused, j)
		}
	}
	sort.Slice(paused, func(a, b int) bool { return paused[a].seq > paused[b].seq })
	for _, j := range paused {
		if bySource[j.spec.source] == nil {
			order = append(order, j.spec.source)
		}
		bySource[j.spec.source] = append(bySource[j.spec.source], j)
	}
	rows := []any{}
	for _, id := range order {
		runs := bySource[id]
		label := s.findSource(id).label
		editions := map[string]bool{}
		var names []string
		for _, j := range runs {
			for _, e := range j.editionIDs() {
				if !editions[e] {
					editions[e] = true
					names = append(names, e)
				}
			}
		}
		var edition any
		if len(names) == 1 {
			edition = names[0]
		}
		row := map[string]any{"kind": "run_paused", "object": nil, "edition": edition, "secondary": nil}
		if len(runs) == 1 {
			row["sentence"] = fmt.Sprintf("A run into %s is paused: %s cannot translate right now. It goes on by itself when %s works again.", s.languageList(names), label, label)
			row["action"] = statusAction("Open the run", s.adminURL(r, "page=sitechorus-jobs&job="+runs[0].id), "GET /jobs/"+runs[0].id)
		} else {
			row["sentence"] = fmt.Sprintf("%d runs are paused: %s cannot translate right now. They go on by themselves when %s works again.", len(runs), label, label)
			row["action"] = statusAction("Open Jobs", s.adminURL(r, "page=sitechorus-jobs"), "GET /jobs?status=running")
		}
		rows = append(rows, row)
	}
	return rows
}

// runRow reports whether a run has a row in Needs attention: it finished
// in the last seven days with failed items, or as failed, and nobody
// dismissed it. The caller holds s.mu.
func (s *Site) runRow(j *job, now time.Time) bool {
	if j.finished == nil || now.Sub(*j.finished) > 7*24*time.Hour || s.dismissed[j.id] {
		return false
	}
	return j.status == "failed" || j.status == "done" && j.failedItems() > 0
}

// againCounts are the translations a run that translates a language again
// would take: those with a baseline whose originals are published, with
// the originals' words. The caller holds s.mu.
func (s *Site) againCounts(edition string) (pages, words int) {
	for _, o := range s.sortedObjects() {
		if o.Kind != "post" || o.Role == "translation" || o.Edition == edition || o.PostStatus != "publish" {
			continue
		}
		if m := s.memberIn(o.Kind, o.Group, edition); m != nil && m.Track != nil && m.Track.accepted != nil {
			pages++
			words += o.Words
		}
	}
	return pages, words
}

// tracked reports whether a language has translations with a baseline.
// The caller holds s.mu.
func (s *Site) tracked(edition string) bool {
	pages, _ := s.againCounts(edition)
	return pages > 0
}

// offerAgain records the offer to translate a language again for every
// language whose translator lines or glossary entries a saved settings
// change altered, when it has tracked translations. The caller holds s.mu.
func (s *Site) offerAgain(before, after settings) {
	for _, id := range s.notesChanged(before, after) {
		if s.tracked(id) {
			s.offers[id] = true
		}
	}
}

// notesChanged are the languages whose sources get other lines or other
// glossary entries after a change of the settings, in display order, as
// the answer's notes_changed names them on the dry run and the real call.
// The caller holds s.mu.
func (s *Site) notesChanged(before, after settings) []string {
	out := []string{}
	for _, id := range s.orderedIDs() {
		e := s.editions[s.findEdition(id)]
		if e.Main {
			continue
		}
		linesBefore, linesAfter := translatorLines(before.Notes[e.ID], e.Market), translatorLines(after.Notes[e.ID], e.Market)
		if fmt.Sprint(linesBefore) != fmt.Sprint(linesAfter) || glossaryFor(before.Glossary, e.ID) != glossaryFor(after.Glossary, e.ID) {
			out = append(out, e.ID)
		}
	}
	return out
}

// glossaryFor is the glossary as one language's sources get it from the
// main language: the entries with a translation into it, as the plugin
// gives a pair of languages only those.
func glossaryFor(glossary []map[string]any, edition string) string {
	out := ""
	for _, entry := range glossary {
		texts, _ := entry["translations"].(map[string]any)
		if to, ok := texts[edition]; ok && to != nil {
			out += fmt.Sprintf("%v=%v|%v;", entry["term"], to, entry["note"])
		}
	}
	return out
}

// setupChecklist is the setup checklist: null once a language besides the
// main one is live, as the plugin answers. The caller holds s.mu.
func (s *Site) setupChecklist(r *http.Request, c *call) any {
	var newest *edition
	for i := range s.editions {
		e := &s.editions[i]
		if e.Main {
			continue
		}
		if e.State == "live" {
			return nil
		}
		if newest == nil || e.Order > newest.Order {
			newest = e
		}
	}
	if !c.caller.has("manage") {
		return nil
	}
	step := func(id, title, text string, done bool, action map[string]any) map[string]any {
		return map[string]any{"id": id, "done": done, "current": false, "available": false, "title": title, "text": text, "action": action, "secondary": nil, "link": nil}
	}
	added := newest != nil
	name := ""
	if added {
		name = newest.Name
	}
	steps := []map[string]any{
		step("add_language", "Add a language", fmt.Sprintf("%s, hidden.", name), added, statusAction("Manage", s.adminURL(r, "page=sitechorus-languages"), "GET /editions")),
		step("translate", "Translate your content", "Translate your pages and posts in one run, or page by page in the editor.", false, statusAction("Translate", s.adminURL(r, "page=sitechorus-translations"), "POST /jobs")),
		step("switcher", "Place the language switcher", "Visitors choose their language with the switcher.", false, statusAction("Add to the header", s.adminURL(r, "page=sitechorus"), "POST /switcher/placements")),
		step("go_live", "Go live", "Make the language visible to visitors.", false, statusAction("Go live", s.adminURL(r, "page=sitechorus-languages"), nil)),
	}
	if !added {
		steps[0]["text"] = "Add the first language besides the main one."
	}
	out := []any{}
	current := false
	for _, st := range steps {
		if !current && st["done"] == false {
			st["current"], st["available"], current = true, true, true
		}
		out = append(out, st)
	}
	return map[string]any{"done": false, "steps": out}
}

// statusFacts is the site part of GET /status. The caller holds s.mu.
func (s *Site) statusFacts() map[string]any {
	mainID := s.mainID()
	posts, terms, words := 0, 0, 0
	for _, o := range s.objects {
		if o.Role == "translation" {
			continue
		}
		if o.Kind == "post" {
			posts++
			words += o.Words
		} else {
			terms++
		}
	}
	auto := []any{}
	for _, id := range s.orderedIDs() {
		if id == mainID {
			continue
		}
		view := s.view(s.editions[s.findEdition(id)]).autoTranslateView()
		auto = append(auto, map[string]any{"edition": id, "on": view["on"], "source": view["source"], "sentence": view["sentence"]})
	}
	return map[string]any{
		"main_edition": map[string]any{"id": mainID, "name": s.editionNameLocked(mainID), "language_files": "built_in"},
		"content":      map[string]any{"posts": posts, "terms": terms, "words": words, "sentence": fmt.Sprintf("%s, %d categories and tags.", pagesAndPosts(posts), terms)},
		"addresses":    map[string]any{"readable": true, "sentence": "Readable addresses are on, so languages get addresses like /de/."},
		"counting":     map[string]any{"done": true, "assigned": 0},
		"scheduled_tasks": map[string]any{"wp_cron": true, "stalled": false, "overdue_since": nil,
			"sentence": "WordPress runs scheduled tasks when the site gets visits."},
		"auto_translate_new": auto,
	}
}

// statusStats are the numbers of GET /status. The caller holds s.mu.
func (s *Site) statusStats(now time.Time) map[string]any {
	words, runs := 0, 0
	for _, j := range s.jobs {
		if j.status == "estimated" {
			continue
		}
		if j.started != nil && now.Sub(*j.started) <= 7*24*time.Hour {
			runs++
		}
		for _, it := range j.items {
			if it.status == "done" && j.finished != nil && j.finished.Month() == now.Month() && j.finished.Year() == now.Year() {
				words += it.words
			}
		}
	}
	live := 0
	for _, e := range s.editions {
		if e.State == "live" {
			live++
		}
	}
	return map[string]any{"words_this_month": words, "runs_this_week": runs, "editions_live": live, "editions_total": len(s.editions)}
}

// pick is one for a count of 1 and many otherwise.
func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// languageList names languages by their names: "German" or "German and
// Spanish". The caller holds s.mu.
func (s *Site) languageList(ids []string) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = s.editionNameLocked(id)
	}
	return joinNames(names)
}

// dismissRun is POST /jobs/{id}/dismiss: the run's row leaves Needs
// attention for everyone, while the run and its retry stay.
func (s *Site) dismissRun(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[c.params[0]]
	if j == nil || j.status == "estimated" {
		return jobNotFound(c.params[0])
	}
	changed := s.runRow(j, now)
	summary := "Nothing to dismiss."
	if changed {
		names := s.languageList(j.editionIDs())
		summary = fmt.Sprintf("Removed the row about this run into %s from Needs attention, for everyone. The run and its failed items stay, and they can still be retried.", names)
		if c.dryRun {
			summary = fmt.Sprintf("Remove the row about this run into %s from Needs attention, for everyone. The run and its failed items stay, and they can still be retried.", names)
		} else {
			s.dismissed[j.id] = true
			s.logActivity(c, "run_dismissed", fmt.Sprintf("Dismissed the failed items of a run into %s.", names), nil, strings.Join(j.editionIDs(), ","), map[string]any{"job": j.id, "failed": j.failedItems()})
		}
	}
	return 200, map[string]any{"action": "dismiss_run", "dry_run": c.dryRun, "changed": changed, "job": s.jobView(j, true), "summary": []string{summary}}
}

// dismissOffer is POST /editions/{id}/dismiss-offer: "Not now" on the
// offer to translate a language again, for everyone.
func (s *Site) dismissOffer(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := c.params[0]
	if s.findEdition(id) < 0 {
		return editionNotFound(id)
	}
	name := s.editionNameLocked(id)
	changed := s.offers[id]
	summary := "Nothing to dismiss."
	if changed {
		summary = fmt.Sprintf("Removed the offer to translate %s again from Needs attention, for everyone. Its pages can still be translated again from Translations.", name)
		if c.dryRun {
			summary = fmt.Sprintf("Remove the offer to translate %s again from Needs attention, for everyone. Its pages can still be translated again from Translations.", name)
		} else {
			delete(s.offers, id)
			s.logActivity(c, "translate_again_offer_dismissed", fmt.Sprintf("Dismissed the offer to translate %s again.", name), nil, id, map[string]any{})
		}
	}
	return 200, map[string]any{"action": "dismiss_offer", "dry_run": c.dryRun, "changed": changed, "edition": id, "summary": []string{summary}}
}
