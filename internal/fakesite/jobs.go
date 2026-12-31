package fakesite

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
)

// Translation runs follow the plugin's sources-and-runs ticket: an estimate
// is stored as a job in state estimated for one hour, bound to its caller
// and request, and consumed once by the start that confirms it. Runs move
// on each time someone reads them, so a test sees progress over successive
// polls.

// source is one translation source of the fake site.
type source struct {
	id, label string
	paid      bool
	// unit counts the source's work and cost: words, characters for
	// DeepL, or credits for UnSpar.
	unit string
	// ready is nil while the source was never checked.
	ready    *bool
	reason   string
	runnable bool
	cap      *int
	spent    int
	// quality is UnSpar's quality setting; "" for other sources.
	quality string
	// keySet says whether UnSpar's API key was set. The key is never
	// shown.
	keySet bool
	// credits is the balance of a source that sells credits.
	credits int
	// autoUpdate is when automatic updates were turned on, and for whom;
	// nil while they are off.
	autoUpdate *autoUpdate
	// deepl is DeepL's key and plan; nil for every other source, whose
	// readiness is ready and reason.
	deepl *deeplAccount
}

// autoUpdate is a source's automatic updates while they are on.
type autoUpdate struct {
	by    map[string]any
	since time.Time
}

func ready(v bool) *bool { return &v }

// seedSources is the fixture site's sources, as the plugin has them: the
// two free ones, WordPress AI (paid with the site's own key, ready through
// the fake AI client), DeepL (paid with the site's own DeepL key, counted
// in characters, without a key yet) on a plugin with DeepL, and UnSpar
// (paid in credits, connected, with a balance).
func seedSources(withDeepL bool) []*source {
	out := []*source{
		{id: "manual", label: "By hand", unit: "words", ready: ready(true), runnable: true},
		{id: "agent", label: "Coding agent", unit: "words", ready: ready(true)},
		{id: "wordpress-ai", label: "WordPress AI", paid: true, unit: "words", ready: ready(true), runnable: true},
	}
	if withDeepL {
		out = append(out, &source{id: "deepl", label: "DeepL", paid: true, unit: "characters", runnable: true, deepl: &deeplAccount{}})
	}
	return append(out, &source{id: "unspar", label: "UnSpar", paid: true, unit: "credits", ready: ready(true), runnable: true, quality: "economy", credits: 30})
}

// SetAutoUpdate turns a source's automatic updates on for the fixture
// user since at, or off.
func (s *Site) SetAutoUpdate(id string, on bool, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.findSource(id)
	src.autoUpdate = nil
	if on {
		src.autoUpdate = &autoUpdate{by: map[string]any{"id": 1, "name": "Lena Hartmann"}, since: at.UTC()}
	}
}

// translates reports whether a source translates texts itself: not By
// hand, which copies pages, and not the coding agent. Only these sources
// fill the texts of images and translate pages again.
func (src *source) translates() bool { return src.runnable && src.id != "manual" }

// findSource returns a source by ID. The caller holds s.mu.
func (s *Site) findSource(id string) *source {
	for _, src := range s.sources {
		if src.id == id {
			return src
		}
	}
	return nil
}

// job is a translation run, or an estimate waiting to start one.
type job struct {
	id     string
	seq    int
	status string // estimated, queued, running, done, cancelled, failed
	spec   runSpec
	owner  string
	items  []*jobItem
	est    map[string]any
	// itemsPrint identifies the resolved items and their originals, so a
	// start can tell that the pages changed since the estimate.
	itemsPrint string
	reserved   int
	spent      int
	created    time.Time
	started    *time.Time
	finished   *time.Time
	expires    time.Time
	// automatic is the kind of a run SiteChorus started by itself: new or
	// update; empty for a run a person or a tool started.
	automatic string
	// paused is the pause of a running run whose source cannot translate
	// right now (PauseRun); nil while it is not paused.
	paused map[string]any
}

// jobItem is one original and target edition of a run.
type jobItem struct {
	// id is the item's own ULID; the page it translates is postID, or for
	// the texts of an image, the image is mediaID.
	id      string
	postID  int
	mediaID int
	// translation is the ID of the translation the item made or updated;
	// 0 while there is none.
	translation int
	title       string
	edition     string
	status      string // waiting, running, done, kept_for_decision, left_outdated, pending_update, skipped, failed, cancelled
	action      string // create, update, none
	note        string
	err         map[string]any
	words       int
	// chars are the characters of the texts the item sends, which a
	// source that counts characters counts.
	chars   int
	parts   int
	locked  int
	updated int
	kept    int
	print   string
	// adapted marks an item left out because its version is an adapted
	// version, which no run writes.
	adapted bool
}

// runSpec is what a run is bound to: the route that started it, the
// operation, the source, the editions, the selection and the creation
// status.
type runSpec struct {
	route     string
	operation string // run, take or again
	// includeEdited translates the parts edited by hand again too.
	includeEdited bool
	key           string
	source        string
	editions      []string
	selection     map[string]any
	status        string
}

func (a runSpec) matches(b runSpec) bool { return len(a.mismatched(b)) == 0 }

// mismatched names the parts of a request that differ from the one an
// estimate was made for, as the plugin's details.mismatched does.
//
// The selection is not among them: as in the plugin, a start resolves it
// again, and items that differ from the estimate's answer
// sitechorus_estimate_changed with a new estimate.
func (a runSpec) mismatched(b runSpec) []string {
	var out []string
	if a.source != b.source {
		out = append(out, "source")
	}
	if strings.Join(a.editions, ",") != strings.Join(b.editions, ",") {
		out = append(out, "editions")
	}
	if a.route != b.route || a.operation != b.operation || a.includeEdited != b.includeEdited || a.key != b.key {
		out = append(out, "operation")
	}
	if a.status != b.status {
		out = append(out, "creation_status")
	}
	return out
}

func jobID(n int) string { return fmt.Sprintf("01JJ0B%020d", n) }

func itemID(n int) string { return fmt.Sprintf("01JJ1T%020d", n) }

// finalItem reports whether an item has its result.
func finalItem(status string) bool { return status != "waiting" && status != "running" }

// FailItem makes the run item for an original and edition fail with code
// and message when a run reaches it. An empty code lets it succeed again.
func (s *Site) FailItem(postID int, edition, code, message string) {
	s.FailItemWith(postID, edition, code, message, nil)
}

// PauseRun pauses a running run, as the plugin does when its source
// cannot translate right now: the run stays running, nothing moves, and
// paused says when SiteChorus tries again. A zero nextTry lets the run go
// on.
func (s *Site) PauseRun(id string, nextTry time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil {
		return
	}
	if nextTry.IsZero() {
		j.paused = nil
		return
	}
	src := s.findSource(j.spec.source)
	now := s.offsetNow()
	when := "at " + nextTry.UTC().Format("15:04")
	if nextTry.UTC().Format("2006-01-02") != now.UTC().Format("2006-01-02") {
		when = "tomorrow at " + nextTry.UTC().Format("15:04")
	}
	since := now
	if j.paused != nil {
		since, _ = time.Parse(time.RFC3339, j.paused["since"].(string))
	}
	j.paused = map[string]any{
		"since": since.UTC().Format(time.RFC3339), "next_try_at": nextTry.UTC().Format(time.RFC3339), "reason": "source_unavailable", "source": src.id,
		"sentence": fmt.Sprintf("Paused: %[1]s cannot translate right now. SiteChorus tries again %[2]s and goes on by itself when %[1]s works again. Nothing waiting was charged.", src.label, when),
	}
}

// ReuseTexts makes every estimate with work reuse texts an earlier run
// sent and nobody applied: parts and their words, which cost nothing.
// Zero parts stop it.
func (s *Site) ReuseTexts(parts, words int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reusedParts, s.reusedWords = parts, words
}

// FailItemWith is FailItem with the error's details, such as the tags
// WordPress removed for sitechorus_html_removed.
func (s *Site) FailItemWith(postID int, edition, code, message string, details map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%d:%s", postID, edition)
	if code == "" {
		delete(s.failing, key)
		return
	}
	if details == nil {
		details = map[string]any{}
	}
	s.failing[key] = map[string]any{"code": code, "message": message, "details": details}
}

// MarkAutomatic makes run id one that SiteChorus started by itself, as
// the plugin does a few minutes after a page is published into a language
// that translates new pages (kind "new"), or after an original changed
// (kind "update"): its actor's channel is automatic with the kind in
// by.automatic, and its title says so in the plugin's words.
func (s *Site) MarkAutomatic(id, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil {
		return
	}
	j.automatic = kind
	var names []string
	for _, e := range j.editionIDs() {
		names = append(names, s.editionNameLocked(e))
	}
	originals := map[int]bool{}
	for _, it := range j.items {
		if it.mediaID == 0 {
			originals[it.postID] = true
		}
	}
	what := plural(len(originals), "post")
	if kind == "new" {
		what = plural(len(originals), "new post")
	}
	if len(originals) == 1 {
		for id := range originals {
			if o := s.findObject("post", id); o != nil {
				what = fmt.Sprintf("%q", o.Title)
			}
		}
	}
	label := j.spec.source
	if src := s.findSource(j.spec.source); src != nil {
		label = src.label
	}
	if kind == "new" {
		j.est["title"] = fmt.Sprintf("Automatic translation: %s into %s with %s", what, joinNames(names), label)
	} else {
		j.est["title"] = fmt.Sprintf("Automatic update: %s in %s with %s", what, joinNames(names), label)
	}
}

// SetJobStep sets how many items a run finishes per read of the run
// (default 2). Zero stalls every run.
func (s *Site) SetJobStep(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobStep = n
}

// SetJobRetryAfter makes reads of an unfinished run answer with this
// Retry-After header.
func (s *Site) SetJobRetryAfter(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobRetryAfter = v
}

// SetSourceReady sets a source's ready state and reason.
func (s *Site) SetSourceReady(id string, isReady bool, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.findSource(id)
	src.ready, src.reason = ready(isReady), reason
}

// SetCredits sets the credit balance of a source that sells credits.
func (s *Site) SetCredits(id string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.findSource(id).credits = n
}

// SetUpdateRule sets an edition's update rule: publish, draft or
// flag_only.
func (s *Site) SetUpdateRule(edition, rule string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.editions[s.findEdition(edition)].UpdateRule = rule
}

// ProviderCalls counts the calls the site made to a translation provider
// outside runs: source tests, and DeepL's check of a key it saves.
func (s *Site) ProviderCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.providerCalls
}

// readiness is a source's ready state (nil while it was never checked) and
// its reason, as discovery and GET /sources say them. The caller holds
// s.mu.
func (src *source) readiness() (isReady, reason any) {
	if src.deepl != nil {
		if why := src.deepl.reason(); why != "" {
			return false, why
		}
		return true, nil
	}
	if src.ready != nil {
		isReady = *src.ready
	}
	switch {
	case src.reason != "":
		reason = src.reason
	case src.ready == nil:
		reason = "not_checked"
	}
	return isReady, reason
}

// sourceView is a source as GET /sources lists it. The caller holds s.mu.
func (s *Site) sourceView(src *source, now time.Time) map[string]any {
	isReady, reason := src.readiness()
	var next, checked any
	switch {
	case src.deepl != nil:
		checked = src.deepl.readinessCheckedAt()
		if why := src.deepl.reason(); why != "" {
			next = deeplNextStep(why)
		}
	case src.reason != "":
		next = s.readinessStep(src)
	}
	reserved := 0
	for _, j := range s.jobs {
		if j.spec.source == src.id && (j.status == "queued" || j.status == "running") {
			reserved += j.reserved
		}
	}
	var cap, remaining any
	if src.cap != nil {
		cap, remaining = *src.cap, max(*src.cap-src.spent-reserved, 0)
	}
	auto := map[string]any{"on": false, "by": nil, "since": nil}
	if src.autoUpdate != nil {
		auto = map[string]any{"on": true, "by": src.autoUpdate.by, "since": src.autoUpdate.since.Format(time.RFC3339)}
	}
	out := map[string]any{
		"id": src.id, "label": src.label, "ready": isReady, "reason": reason, "next_step": next,
		"checked_at": checked, "paid": src.paid, "unit": src.unit, "runnable": src.runnable,
		"capabilities": map[string]any{"runs": src.runnable, "estimates": src.runnable, "strings": src.id == "wordpress-ai" || src.deepl != nil, "media": src.translates()},
		"usage":        map[string]any{"month": now.Format("2006-01"), "spent": src.spent, "reserved": reserved, "cap": cap, "remaining": remaining},
		"auto_update":  auto,
	}
	if !src.paid {
		// Free sources have no month to count.
		out["usage"] = nil
	}
	if src.unit == "credits" {
		out["credits"] = src.credits
		out["quality"] = src.quality
	}
	if a := src.deepl; a != nil {
		// The key's facts, never the key; the plan's use at the last
		// check; the notes DeepL follows per language.
		out["capabilities"].(map[string]any)["languages"] = a.languages()
		out["key"], out["plan_usage"], out["notes"] = a.keyView(), a.planUsage(), s.deeplNotes(a)
	}
	return out
}

func (s *Site) readinessStep(src *source) map[string]any {
	switch src.reason {
	case "not_connected", "connection_ended":
		return map[string]any{"text": "Connect UnSpar in Translation sources, or set a team API key.", "cli": "sitechorus sources set unspar --secret api_key"}
	case "ai_disabled", "no_ai_provider", "needs_wordpress_7":
		return map[string]any{"text": "Set up AI in WordPress, then check the source again.", "cli": "sitechorus sources test " + src.id}
	case "ai_unavailable":
		// No setting of the source can change it: WordPress has no AI
		// client here.
		return map[string]any{"text": "WordPress AI is not available on this site. Choose another source."}
	}
	return map[string]any{"text": "Check the source.", "cli": "sitechorus sources test " + src.id}
}

func (s *Site) listSources(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []any{}
	for _, src := range s.sources {
		items = append(items, s.sourceView(src, now))
	}
	return 200, map[string]any{"items": items, "next_cursor": nil}
}

func sourceNotFound(id string) (int, any) {
	return apiError(404, "sitechorus_source_not_found", fmt.Sprintf("There is no translation source with the ID %q.", id), map[string]any{"source": id})
}

// sourceNotReady refuses a run with a source that is not ready, with the
// step that makes it ready, as the plugin's JobService does.
func sourceNotReady(src *source, reason, step string) (int, any) {
	status, body := apiError(409, "sitechorus_source_unavailable", fmt.Sprintf("%s is not ready, so nothing was started.", src.label), map[string]any{"source": src.id, "reason": reason})
	e := body.(wpError)
	e.Data.NextStep = map[string]any{"text": step, "cli": "sitechorus sources list", "api": map[string]any{"method": "GET", "path": "/sources"}}
	return status, e
}

func invalidSourceField(field, message string) (int, any) {
	return apiError(400, "sitechorus_invalid_parameter", message, map[string]any{"params": map[string]any{field: message}})
}

// sourceSettingRefused refuses one field of a source's settings with
// sitechorus_invalid_setting, as the plugin's validation error.
func sourceSettingRefused(field, message string) (int, any) {
	return apiError(400, "sitechorus_invalid_setting", message, map[string]any{"errors": []any{
		map[string]any{"code": "sitechorus_invalid_setting", "field": field, "message": message},
	}})
}

// updateSource is PATCH /sources/{id}: the monthly cap, automatic updates,
// UnSpar's quality, and the key of a source that takes one, each at the
// top of the body as the plugin takes them. The answer follows the
// plugin's SourceService::update: changed says whether anything differs
// from before (saving a key always does, removing one only when a key is
// saved), and a refused key changes nothing at all.
func (s *Site) updateSource(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.findSource(c.params[0])
	if src == nil {
		return sourceNotFound(c.params[0])
	}
	view := *src
	var key *string
	keyed := false
	names := make([]string, 0, len(c.body))
	for name := range c.body {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v := c.body[name]
		switch name {
		case "dry_run":
			continue
		case "monthly_cap":
			switch n := v.(type) {
			case nil:
				view.cap = nil
			case float64:
				if n < 0 || n != float64(int(n)) {
					return invalidSourceField(name, "monthly_cap must be a whole number from 0, or null for no cap.")
				}
				cap := int(n)
				view.cap = &cap
			default:
				return invalidSourceField(name, "monthly_cap must be a whole number from 0, or null for no cap.")
			}
			if !src.paid {
				return invalidSourceField(name, fmt.Sprintf("%s is free, so it has no cap.", src.label))
			}
		case "auto_update":
			on, ok := v.(bool)
			if !ok {
				return invalidSourceField(name, "auto_update must be true or false.")
			}
			if !src.runnable || src.id == "manual" {
				return apiError(400, "sitechorus_invalid_setting", fmt.Sprintf("%s does not update translations by itself.", src.label), map[string]any{"errors": []any{map[string]any{"field": "auto_update", "message": "Only sources that translate in runs update by themselves."}}})
			}
			view.autoUpdate = nil
			if on {
				view.autoUpdate = &autoUpdate{by: map[string]any{"id": 1, "name": "Lena Hartmann"}, since: now.UTC()}
			}
		case "quality":
			text, ok := v.(string)
			if src.unit != "credits" {
				return invalidSourceField(name, fmt.Sprintf("%s has no setting %s.", src.label, name))
			}
			if !ok || text != "economy" && text != "standard" {
				return invalidSourceField(name, fmt.Sprintf("%s is not valid.", name))
			}
			view.quality = text
		case "api_key":
			text, isText := v.(string)
			switch {
			case src.deepl == nil && src.unit != "credits":
				return sourceSettingRefused(name, fmt.Sprintf("%s does not take a key here.", src.label))
			case v != nil && !isText:
				return sourceSettingRefused(name, fmt.Sprintf("Send the key of %s as text.", src.label))
			case src.deepl == nil && v == nil:
				return sourceSettingRefused(name, "UnSpar's key is not removed this way. Disconnect UnSpar instead.")
			case src.deepl == nil && text == "":
				return invalidSourceField(name, fmt.Sprintf("%s is not valid.", name))
			}
			keyed = true
			if isText {
				key = &text
			}
		default:
			return invalidSourceField("body", fmt.Sprintf("%s is not a valid property of Object.", name))
		}
	}
	changed := !sameCap(src.cap, view.cap) || src.quality != view.quality || (src.autoUpdate == nil) != (view.autoUpdate == nil)
	// Removing a key changes something only when one is saved, which is
	// read before the removal, as the plugin does.
	keyChanged := keyed && (key != nil || src.deepl != nil && src.deepl.key != "")
	if keyed {
		changed = changed || keyChanged
		if src.deepl != nil {
			// DeepL checks a key first: when it refuses it, or does not
			// answer, nothing of the change is saved.
			if status, body := s.changeDeepLKey(c, src.deepl, key, now); status != 0 {
				return status, body
			}
		} else {
			view.keySet = true
		}
	}
	fields := []string{}
	if keyChanged {
		fields = append(fields, "api_key")
	}
	if !sameCap(src.cap, view.cap) {
		fields = append(fields, "monthly_cap")
	}
	if src.quality != view.quality {
		fields = append(fields, "quality")
	}
	if (src.autoUpdate == nil) != (view.autoUpdate == nil) {
		fields = append(fields, "auto_update")
	}
	summary := sourceChangeSummary(&view, fields, key, c.dryRun)
	if !c.dryRun {
		*src = view
		if view.keySet && src.reason == "not_connected" {
			src.ready, src.reason = nil, ""
		}
	}
	answer := map[string]any{"action": "update_source", "dry_run": c.dryRun, "changed": changed, "fields": fields, "source": s.sourceView(&view, now), "summary": summary}
	if !s.has(WorkSiteWords) {
		// The plugin before it said only whether something changed.
		delete(answer, "fields")
		delete(answer, "summary")
	}
	return 200, answer
}

// sourceChangeSummary is what a change of a source did, or for a dry run
// would do, in the plugin's words (SourceService::change_summary): one
// sentence per changed field, the key first, then the monthly cap, the
// quality and the automatic updates.
func sourceChangeSummary(src *source, fields []string, key *string, dryRun bool) []string {
	if len(fields) == 0 {
		if dryRun {
			return []string{"Nothing would change."}
		}
		return []string{"Nothing changed."}
	}
	would := func(now, then string) string {
		if dryRun {
			return now
		}
		return then
	}
	var out []string
	for _, field := range fields {
		switch field {
		case "api_key":
			switch {
			case src.deepl == nil:
				out = append(out, would("Would connect UnSpar with a team key.", "Connected UnSpar with a team key."))
			case key == nil:
				out = append(out, would("Would remove the DeepL key.", "Removed the DeepL key."))
			default:
				end := endsWith(strings.TrimSpace(*key))
				out = append(out, would("Would save the DeepL key ending in "+end+".", "Saved the DeepL key ending in "+end+"."))
			}
		case "monthly_cap":
			if src.cap == nil {
				out = append(out, would("Would remove the monthly cap of "+src.label+".", "Removed the monthly cap of "+src.label+"."))
			} else {
				amount := plural(*src.cap, strings.TrimSuffix(src.unit, "s"))
				out = append(out, would(fmt.Sprintf("Would set the monthly cap of %s to %s.", src.label, amount), fmt.Sprintf("Set the monthly cap of %s to %s.", src.label, amount)))
			}
		case "quality":
			quality := "Economy"
			if src.quality == "standard" {
				quality = "Standard"
			}
			out = append(out, would(fmt.Sprintf("Would set the quality of %s to %s.", src.label, quality), fmt.Sprintf("Set the quality of %s to %s.", src.label, quality)))
		case "auto_update":
			if src.autoUpdate != nil {
				out = append(out, would("Would turn on automatic updates with "+src.label+".", "Turned on automatic updates with "+src.label+"."))
			} else {
				out = append(out, would("Would turn off automatic updates with "+src.label+".", "Turned off automatic updates with "+src.label+"."))
			}
		}
	}
	return out
}

// sameCap reports whether two monthly caps are the same, nil being none.
func sameCap(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// testSource is POST /sources/{id}/test, as the plugin's
// SourceService::test answers it: a dry run says what the check does and
// contacts nobody; a real check answers whether the source works, with the
// source's own sentence, or the next step of its readiness when it does
// not work.
func (s *Site) testSource(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.findSource(c.params[0])
	if src == nil {
		return sourceNotFound(c.params[0])
	}
	if c.dryRun {
		return 200, map[string]any{"action": "test_source", "dry_run": true, "changed": false, "ok": nil, "message": nil, "source": s.sourceView(src, now)}
	}
	var ok bool
	var message string
	switch {
	case src.deepl != nil:
		found, status, body := s.testDeepL(src.deepl, now)
		if status != 0 {
			return status, body
		}
		why := src.deepl.reason()
		ok, message = why == "", found
		if !ok {
			message = deeplNextStep(why)
		}
	case src.ready != nil && !*src.ready || src.reason != "":
		if src.paid {
			s.providerCalls++
		}
		message = fmt.Sprint(s.readinessStep(src)["text"])
	case src.id == "wordpress-ai":
		s.providerCalls++
		src.ready, src.reason = ready(true), ""
		ok, message = true, "WordPress AI is ready: a short test prompt was answered."
	default:
		if src.paid {
			// UnSpar reads its account.
			s.providerCalls++
		}
		src.ready, src.reason = ready(true), ""
		ok, message = true, fmt.Sprintf("%s is ready.", src.label)
	}
	return 200, map[string]any{"action": "test_source", "dry_run": false, "changed": true, "ok": ok, "message": message, "source": s.sourceView(src, now)}
}

// runnableSource checks that a run can use a source. The caller holds s.mu.
func (s *Site) runnableSource(id string) (*source, int, any) {
	if id == "" {
		status, body := apiError(400, "sitechorus_invalid_parameter", "Name the translation source with source.", map[string]any{"params": map[string]any{"source": "source is required."}})
		return nil, status, body
	}
	src := s.findSource(id)
	switch {
	case src == nil:
		status, body := sourceNotFound(id)
		return nil, status, body
	case !src.runnable:
		status, body := apiError(409, "sitechorus_source_not_runnable", fmt.Sprintf("%s cannot run in the background. The agent translates the parts itself.", src.label), map[string]any{"source": id})
		return nil, status, body
	case src.deepl != nil && src.deepl.reason() != "":
		status, body := sourceNotReady(src, src.deepl.reason(), deeplNextStep(src.deepl.reason()))
		return nil, status, body
	case src.deepl == nil && src.ready != nil && !*src.ready:
		status, body := sourceNotReady(src, src.reason, fmt.Sprint(s.readinessStep(src)["text"]))
		return nil, status, body
	}
	return src, 0, nil
}

func wordsOf(text string) int { return len(strings.Fields(segments.StripMarkers(text))) }

// add counts one part's text into what an item sends.
func (it *jobItem) add(text string) {
	it.parts++
	it.words += wordsOf(text)
	it.chars += charsOf(text)
}

// planItem decides what a run does for one original and edition. The
// caller holds s.mu.
func (s *Site) planItem(src *object, edition string, spec runSpec) *jobItem {
	it := &jobItem{postID: src.ID, title: src.Title, edition: edition, status: "waiting", action: "none", print: fingerprintOf(src)}
	skip := func(note string) *jobItem {
		it.status, it.note = "skipped", note
		return it
	}
	switch {
	case src.Edition == edition:
		return skip("The page is already in this language.")
	case src.Role == "translation":
		return skip(fmt.Sprintf("This is a translation. Select its original, post %d.", src.SourceID))
	}
	member := s.pairOf(src, edition).member
	if member != nil {
		it.translation = member.ID
	}
	if member != nil && member.Role == "adaptation" {
		// No run writes an adapted version: it is left to a person.
		it.adapted = true
		return skip("This is an adapted version, which no run writes. Update it yourself.")
	}
	if spec.operation == "again" {
		return s.planAgain(src, member, it, spec)
	}
	if member == nil {
		it.action = "create"
		for _, p := range offeredParts(src, nil) {
			it.add(p.Text)
		}
		return it
	}
	if member.Track == nil || member.Track.accepted == nil {
		it.status = "failed"
		it.err = map[string]any{
			"code":      "sitechorus_baseline_unknown",
			"message":   "This translation has no record of the original it was made from, so a run cannot update it. Compare it with the original, then mark it as up to date. It then counts as up to date, and later runs update it when the original changes.",
			"next_step": map[string]any{"text": "Check it and mark it up to date, or translate it yourself.", "cli": fmt.Sprintf("sitechorus mark-up-to-date %d --edition %s", src.ID, edition), "docs": errorDocs("sitechorus_baseline_unknown")},
		}
		return it
	}
	st := stateOf(src, member.Track)
	if spec.operation == "take" {
		p, _ := partByKey(src.Parts, spec.key)
		it.action = "update"
		it.add(p.Text)
		return it
	}
	work := append(append([]string{}, st.changed...), st.added...)
	switch {
	case st.empty():
		return skip("Already up to date.")
	case s.editions[s.findEdition(edition)].UpdateRule == "flag_only":
		it.status, it.note = "left_outdated", "This language only marks updates as outdated, so nothing was sent."
		return it
	case spec.source == "manual" && len(work) > 0:
		// What needs no new text is carried over by every source.
		it.status, it.note = "left_outdated", "Update it by hand."
		return it
	}
	it.locked = len(st.decisions)
	if !st.work() {
		it.status, it.note = "kept_for_decision", decisionsOnly(it.locked)
		return it
	}
	it.action = "update"
	for _, key := range work {
		p, _ := partByKey(src.Parts, key)
		it.add(p.Text)
	}
	return it
}

// planAgain decides what a run that translates again does for one
// original and edition: every part anew, except the parts edited by hand
// unless the run includes them. The caller holds s.mu.
func (s *Site) planAgain(src, member *object, it *jobItem, spec runSpec) *jobItem {
	switch {
	case member == nil:
		it.status, it.note = "skipped", "This page has no version in this language, so there is nothing to translate again."
		return it
	case member.Track == nil || member.Track.accepted == nil:
		it.status, it.note = "skipped", "This translation is not checked yet, so it is not translated again. Check it and mark it up to date first."
		return it
	}
	for _, p := range src.Parts {
		if p.Key == "slug" {
			continue
		}
		if member.Track.locked[p.Key] {
			it.locked++
			if !spec.includeEdited {
				continue
			}
		}
		it.add(p.Text)
	}
	if s.editions[s.findEdition(it.edition)].UpdateRule == "flag_only" {
		it.status, it.note = "left_outdated", "This language only marks updates as outdated. Change its automatic updates to translate it again."
		return it
	}
	it.action = "update"
	return it
}

// decisionsOnly is the note of a translation whose only open work is n
// decisions about parts edited by hand.
func decisionsOnly(n int) string {
	if n == 1 {
		return "1 part edited by hand waits for your decision; nothing else needs updating."
	}
	return fmt.Sprintf("%d parts edited by hand wait for your decision; nothing else needs updating.", n)
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// resolveRun turns a selection into run items. The caller holds s.mu.
func (s *Site) resolveRun(spec runSpec, owner string) ([]*jobItem, int, any) {
	sel := spec.selection
	forms := 0
	for _, k := range []string{"ids", "filter", "all", "job_items_failed_of", "media"} {
		if _, ok := sel[k]; ok {
			forms++
		}
	}
	if forms != 1 {
		status, body := apiError(400, "sitechorus_invalid_selection", "Select the pages with exactly one of ids, filter, all, media or job_items_failed_of.", nil)
		return nil, status, body
	}
	if retryOf, ok := sel["job_items_failed_of"].(string); ok {
		if len(spec.editions) > 0 {
			status, body := apiError(400, "sitechorus_invalid_parameter", "A retry takes the languages of the failed items, so it accepts no editions.", map[string]any{"params": map[string]any{"editions": "Leave editions out for a retry."}})
			return nil, status, body
		}
		old := s.jobs[retryOf]
		if old == nil || old.owner != owner || old.status == "estimated" {
			status, body := jobNotFound(retryOf)
			return nil, status, body
		}
		var items []*jobItem
		for _, it := range old.items {
			if it.status != "failed" || s.settled(old, it) {
				continue
			}
			if m := s.findImage(it.mediaID); it.mediaID != 0 && m != nil {
				items = append(items, s.planImage(m, it.edition))
			} else if src := s.findObject("post", it.postID); it.mediaID == 0 && src != nil && !src.Trashed {
				items = append(items, s.planItem(src, it.edition, spec))
			}
		}
		return items, 0, nil
	}
	if len(spec.editions) == 0 {
		status, body := apiError(400, "sitechorus_invalid_parameter", "Name the languages to translate into with editions.", map[string]any{"params": map[string]any{"editions": "editions is required."}})
		return nil, status, body
	}
	for _, e := range spec.editions {
		if s.findEdition(e) < 0 {
			status, body := editionNotFound(e)
			return nil, status, body
		}
	}
	if sel["media"] != nil {
		return s.mediaItems(sel, spec.editions)
	}
	var originals []*object
	switch {
	case sel["ids"] != nil:
		ids, _ := sel["ids"].([]any)
		if len(ids) == 0 {
			status, body := apiError(400, "sitechorus_invalid_selection", "ids must list at least one post ID.", nil)
			return nil, status, body
		}
		seen := map[int]bool{}
		for _, raw := range ids {
			n, ok := raw.(float64)
			o := s.findObject("post", int(n))
			if !ok || o == nil {
				status, body := objectNotFound("post", int(n))
				return nil, status, body
			}
			if !seen[o.ID] {
				seen[o.ID] = true
				originals = append(originals, o)
			}
		}
	case sel["filter"] != nil:
		filter, _ := sel["filter"].(map[string]any)
		str := func(k string) string { v, _ := filter[k].(string); return v }
		edition, status := str("edition"), str("status")
		if status != "" && edition == "" {
			code, body := apiError(400, "sitechorus_invalid_filter", "A status filter needs an edition: the language whose translations you are asking about.", map[string]any{"filter": "status", "needs": "edition"})
			return nil, code, body
		}
		var sourceEditions []string
		if v := str("source_edition"); v != "" {
			for _, id := range strings.Split(v, ",") {
				if s.findEdition(id) < 0 {
					code, body := editionNotFound(id)
					return nil, code, body
				}
				sourceEditions = append(sourceEditions, id)
			}
		}
		for _, o := range s.sortedObjects() {
			switch {
			case o.Kind != "post", o.Role == "market_only", o.Trashed,
				str("post_type") != "" && o.Type != str("post_type"),
				str("search") != "" && !strings.Contains(strings.ToLower(o.Title), strings.ToLower(str("search"))),
				len(sourceEditions) > 0 && !containsText(sourceEditions, s.originOf(o).Edition),
				status == "" && edition != "" && o.Edition != edition,
				status == "any" && (o.Role == "translation" || o.Role == "adaptation" || o.Edition == edition || s.memberIn(o.Kind, o.Group, edition) == nil),
				status != "" && status != "any" && (o.Role == "translation" || o.Role == "adaptation" || o.Edition == edition || s.pairOf(o, edition).status != status):
				continue
			}
			originals = append(originals, o)
		}
	case sel["all"] == true:
		for _, o := range s.sortedObjects() {
			if o.Kind == "post" && o.Role != "translation" && o.Role != "adaptation" && o.Role != "market_only" && !o.Trashed {
				originals = append(originals, o)
			}
		}
	default:
		status, body := apiError(400, "sitechorus_invalid_selection", "all must be true.", nil)
		return nil, status, body
	}
	var items []*jobItem
	for _, o := range originals {
		for _, e := range spec.editions {
			if sel["all"] == true && o.Edition == e {
				continue
			}
			// Translating again takes, from a filter or all, only the pairs
			// that have a version.
			if spec.operation == "again" && sel["ids"] == nil && (o.Edition == e || s.memberIn(o.Kind, o.Group, e) == nil) {
				continue
			}
			items = append(items, s.planItem(o, e, spec))
		}
	}
	if len(originals) == 1 && spec.operation == "run" {
		// A run of one page fills the missing texts of its images in the
		// same run.
		for _, id := range originals[0].Images {
			m := s.findImage(id)
			if m == nil {
				continue
			}
			for _, e := range spec.editions {
				if it := s.planImage(m, e); workItem(it) {
					items = append(items, it)
				}
			}
		}
	}
	return items, 0, nil
}

// ShowImages makes a post show images of the media library, as the
// blocks of its content do. A run of that one post fills their missing
// texts in the same run.
func (s *Site) ShowImages(postID int, ids ...int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.findObject("post", postID); o != nil {
		o.Images = append([]int{}, ids...)
	}
}

// settled reports whether a failed item of a run needs nothing more, so a
// retry leaves it out, as the plugin's FailedItems decides: a later run did
// it, or its translation is in order by now. A page of a run that
// translates again was in order before that run, so only a later run that
// translated it again settles it. The caller holds s.mu.
func (s *Site) settled(old *job, it *jobItem) bool {
	again := old.spec.operation == "again"
	for _, later := range s.jobs {
		if later.seq <= old.seq || later.status == "estimated" {
			continue
		}
		laterAgain := later.spec.operation == "again"
		for _, other := range later.items {
			if other.postID != it.postID || other.mediaID != it.mediaID || other.edition != it.edition {
				continue
			}
			switch other.status {
			case "done", "kept_for_decision", "pending_update":
				if !again || laterAgain {
					return true
				}
			case "skipped":
				if !again && !laterAgain {
					return true
				}
			}
		}
	}
	if it.mediaID != 0 {
		m := s.findImage(it.mediaID)
		return m == nil || len(m.missingFields(it.edition)) == 0
	}
	src := s.findObject("post", it.postID)
	if src == nil || again {
		return src == nil
	}
	member := s.memberIn(src.Kind, src.Group, it.edition)
	return member != nil && member.Track != nil && member.Track.accepted != nil && stateOf(src, member.Track).empty()
}

func itemsPrint(items []*jobItem) string {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%d|%d|%s|%s|%s|%d;", it.postID, it.mediaID, it.edition, it.action, it.print, it.parts)
	}
	return b.String()
}

// workItem reports whether a planned item sends work to the source.
func workItem(it *jobItem) bool { return it.action != "none" && it.status == "waiting" }

// estimateOf sums what a run would send, with its title and sentence in
// people's words, as the plugin's estimate has them. The caller holds s.mu.
func (s *Site) estimateOf(src *source, spec runSpec, items []*jobItem) map[string]any {
	words, chars, parts, kept, editedByHand, existing := 0, 0, 0, 0, 0, 0
	counts := map[string]any{"total": len(items), "create": 0, "update": 0, "skipped": 0, "failed": 0, "left_outdated": 0, "kept_for_decision": 0}
	posts, worked, languages, images := map[int]bool{}, map[int]bool{}, map[string]bool{}, map[int]bool{}
	types := map[string]any{}
	mediaItems, mediaWords := 0, 0
	for _, it := range items {
		switch {
		case it.mediaID != 0:
			images[it.mediaID] = true
			mediaItems++
		case !posts[it.postID]:
			posts[it.postID] = true
			if o := s.findObject("post", it.postID); o != nil {
				n, _ := types[o.Type].(int)
				types[o.Type] = n + 1
			}
		}
		if it.translation != 0 {
			existing++
		}
		if spec.operation == "again" {
			editedByHand += it.locked
		} else {
			kept += it.locked
		}
		if !workItem(it) {
			n, _ := counts[it.status].(int)
			counts[it.status] = n + 1
			continue
		}
		counts[it.action] = counts[it.action].(int) + 1
		if it.mediaID != 0 {
			mediaWords += it.words
		} else {
			worked[it.postID] = true
		}
		languages[it.edition] = true
		words += it.words
		chars += it.chars
		parts += it.parts
	}
	var cost any
	if src.unit == "credits" {
		cost = (words + 99) / 100
	}
	what := s.countPhrase(len(posts), types)
	switch {
	case len(posts) == 0 && len(images) > 0:
		what = plural(len(images), "image")
	case len(images) > 0:
		what += " and " + plural(len(images), "image")
	}
	// A source that counts characters says how many, and what the check
	// of this estimate found left on the plan.
	var characters, allowance any
	if src.unit == "characters" {
		characters = chars
		if src.deepl != nil {
			allowance = src.deepl.allowance(s.offsetNow())
		}
	}
	// The plugin's sentences (JobService::sentence and remote_sentence):
	// what is translated and its words, then what the source counts.
	sentence := fmt.Sprintf("%s, about %s.", what, plural(words, "word"))
	switch {
	case src.unit == "characters":
		sentence = charactersSentence(src.label, what, words, chars, allowance)
	case src.unit == "credits":
		sentence += fmt.Sprintf(" %s counts %s: %s of your %s.", src.label, plural(words, "word"), plural(cost.(int), "credit"), number(src.credits))
	case src.paid:
		sentence = fmt.Sprintf("%s, about %s. Runs with your key; %s does not report a price.", what, plural(words, "word"), src.label)
	case src.id == "manual":
		sentence += " Nothing is sent anywhere."
	}
	if parts == 0 && counts["update"].(int) > 0 && counts["create"].(int) == 0 && spec.operation == "run" {
		sentence = what + ". None of the texts changed, so nothing has to be translated and it costs nothing."
	}
	if kept > 0 {
		sentence += fmt.Sprintf(" %s you edited by hand %s kept and not counted.", capitalizeFirst(plural(kept, "part")), map[bool]string{true: "is", false: "are"}[kept == 1])
	}
	switch {
	case editedByHand > 0 && spec.includeEdited:
		sentence += fmt.Sprintf(" %s you edited by hand %s translated again too.", capitalizeFirst(plural(editedByHand, "part")), map[bool]string{true: "is", false: "are"}[editedByHand == 1])
	case editedByHand > 0:
		sentence += fmt.Sprintf(" %s you edited by hand %s as %s.", capitalizeFirst(plural(editedByHand, "part")), map[bool]string{true: "stays", false: "stay"}[editedByHand == 1], map[bool]string{true: "it is", false: "they are"}[editedByHand == 1])
	}
	// Every fake original is published and the fake has no site parts,
	// so only image texts are counted outside coverage. Without images the
	// fake says so with null, the plugin's value for an estimate stored
	// before the field existed; a new plugin estimate says it with zero
	// counts and a null sentence. The CLI reads both the same way.
	var outside any
	if len(images) > 0 {
		outside = map[string]any{"site_parts": 0, "unpublished": 0, "images": len(images), "words": mediaWords,
			"sentence": fmt.Sprintf("Of these, about %s are in the texts of %s, which coverage does not count.", plural(mediaWords, "word"), plural(len(images), "image"))}
	}
	adapted := 0
	for _, it := range items {
		if it.adapted {
			adapted++
		}
	}
	var reused any
	if s.reusedParts > 0 && words > 0 {
		reused = map[string]any{"parts": s.reusedParts, "words": s.reusedWords, "since": s.offsetNow().Format("2006-01-02"),
			"sentence": pick(s.reusedParts, fmt.Sprintf("1 part uses a text %s sent for an earlier run. It costs nothing.", src.label),
				fmt.Sprintf("%d parts use texts %s sent for earlier runs. They cost nothing.", s.reusedParts, src.label))}
		sentence += " " + reused.(map[string]any)["sentence"].(string)
	}
	// Why the run would translate nothing: the selection gives no item, or
	// the one item it gives is left out.
	var note any
	switch {
	case len(items) == 0:
		note = "Nothing matches the selection, so no run was started."
	case len(items) == 1 && !workItem(items[0]) && items[0].note != "":
		note = items[0].note
	}
	// What was selected: the pages, or for a selection of images the
	// images, not the images that come along with a page.
	workObjects := len(worked)
	if len(posts) == 0 {
		workObjects = len(images)
	}
	leftOut, more := s.leftOut(items)
	out := map[string]any{
		"title": s.runTitle(src, spec, items, types), "sentence": sentence,
		"words": words, "segments": parts, "cost": cost, "unit": src.unit, "paid": src.paid, "kept": kept,
		"posts": len(posts), "terms": 0, "strings": 0, "post_types": types, "taxonomies": map[string]any{},
		"note": note, "reused": reused, "adapted_left_out": adapted, "indirect_left_out": nil,
		"items": counts, "work_objects": workObjects, "work_editions": len(languages),
		"skipped_unsupported": 0, "unpublished_left_out": 0, "left_out": leftOut, "left_out_more": more,
		"edited_by_hand": editedByHand, "existing": existing, "media": len(images), "media_items": mediaItems,
		"outside_coverage": outside,
	}
	if s.has(WorkTranslateAgain) {
		// Sites before translating again sent no operation in estimates.
		out["operation"], out["include_edited"] = spec.operation, spec.includeEdited
	}
	if !s.has(WorkSiteWords) {
		delete(out, "note")
	}
	if s.has(WorkDeepL) {
		// Sites before DeepL sent neither.
		out["characters"], out["allowance"] = characters, allowance
	}
	return out
}

// leftOutLimit is the most items an estimate's left_out lists.
const leftOutLimit = 50

// leftOutOrder puts failed items first, then those kept for a decision,
// left outdated and skipped, as the plugin lists them.
var leftOutOrder = map[string]int{"failed": 0, "kept_for_decision": 1, "left_outdated": 2, "skipped": 3}

// leftOut lists the planned items a run would not work on, with why, and
// counts those beyond the limit. The caller holds s.mu.
func (s *Site) leftOut(items []*jobItem) ([]any, int) {
	var out []*jobItem
	for _, it := range items {
		if _, listed := leftOutOrder[it.status]; listed && !workItem(it) {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := leftOutOrder[out[i].status], leftOutOrder[out[j].status]; a != b {
			return a < b
		}
		if out[i].postID != out[j].postID {
			return out[i].postID < out[j].postID
		}
		return out[i].edition < out[j].edition
	})
	more := 0
	if len(out) > leftOutLimit {
		more, out = len(out)-leftOutLimit, out[:leftOutLimit]
	}
	list := []any{}
	for _, it := range out {
		var title any
		object := map[string]any{"kind": "post", "id": it.postID}
		if o := s.findObject("post", it.postID); it.mediaID == 0 && o != nil {
			title = o.readableTitle()
		}
		if it.mediaID != 0 {
			title, object = it.title, map[string]any{"kind": "media", "id": it.mediaID}
		}
		var failure any
		note := nullable(it.note)
		if it.err != nil {
			failure = map[string]any{"code": it.err["code"], "message": it.err["message"]}
			if note == nil {
				note = it.err["message"]
			}
		}
		list = append(list, map[string]any{
			"object": object, "title": title,
			"edition": it.edition, "status": it.status, "note": note, "error": failure,
		})
	}
	return list, more
}

// countPhrase is "1 page", "3 pages" or "4 posts": pages when every
// original is a page. The caller holds s.mu.
func (s *Site) countPhrase(n int, types map[string]any) string {
	noun := "post"
	if len(types) == 1 && types["page"] != nil {
		noun = "page"
	}
	return plural(n, noun)
}

// runTitle is a run in a few words, as the plugin titles it: "\"Contact\"
// into Dutch with WordPress AI" for one original, "3 posts into German and
// French with UnSpar" for more. The caller holds s.mu.
func (s *Site) runTitle(src *source, spec runSpec, items []*jobItem, types map[string]any) string {
	editions := spec.editions
	if len(editions) == 0 {
		seen := map[string]bool{}
		for _, it := range items {
			if !seen[it.edition] {
				seen[it.edition] = true
				editions = append(editions, it.edition)
			}
		}
	}
	var names []string
	for _, e := range editions {
		names = append(names, s.editionNameLocked(e))
	}
	languages := joinNames(names)
	with := "with " + src.label
	if src.id == "manual" {
		with = "by hand"
	}
	if spec.operation == "take" {
		return fmt.Sprintf("A new translation of one part into %s %s", languages, with)
	}
	if spec.operation == "again" {
		languages += " again"
	}
	originals, images := map[int]bool{}, map[int]bool{}
	creates, updates := 0, 0
	for _, it := range items {
		if it.mediaID != 0 {
			images[it.mediaID] = true
			continue
		}
		originals[it.postID] = true
		switch it.action {
		case "create":
			creates++
		case "update":
			updates++
		}
	}
	// A run that only updates translations is an update of its pages.
	phrase := func(what string) string {
		switch {
		case spec.operation == "again" || creates > 0 || updates == 0:
			return fmt.Sprintf("%s into %s %s", what, languages, with)
		case src.id == "manual":
			return fmt.Sprintf("Update of %s in %s", what, languages)
		}
		return fmt.Sprintf("Update of %s in %s %s", what, languages, with)
	}
	if len(originals) == 0 && len(images) > 0 {
		return fmt.Sprintf("The texts of %s into %s %s", plural(len(images), "image"), languages, with)
	}
	if len(originals) == 1 {
		for id := range originals {
			if o := s.findObject("post", id); o != nil {
				return phrase(fmt.Sprintf("%q", o.Title))
			}
		}
	}
	return phrase(s.countPhrase(len(originals), types))
}

// editionNameLocked is an edition's name, or its ID when the site has no
// such edition. The caller holds s.mu.
func (s *Site) editionNameLocked(id string) string {
	if i := s.findEdition(id); i >= 0 {
		return s.editions[i].Name
	}
	return id
}

// joinNames is "German", "German and French" or "German, French and
// Dutch".
func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// amount is what a run reserves against a source's cap: its cost when the
// source has one, its characters for a source that counts them, else its
// words.
func amount(src *source, est map[string]any) int {
	if n, ok := est["cost"].(int); ok && src.unit != "words" {
		return n
	}
	if n, ok := est["characters"].(int); ok && src.unit == "characters" {
		return n
	}
	return est["words"].(int)
}

// itemAmount is what one item spends of a source's unit.
func itemAmount(src *source, it *jobItem) int {
	switch src.unit {
	case "credits":
		return (it.words + 99) / 100
	case "characters":
		return it.chars
	}
	return it.words
}

// newJob stores a job for items. The caller holds s.mu.
func (s *Site) newJob(spec runSpec, owner string, items []*jobItem, src *source, now time.Time, status string) *job {
	s.jobSeq++
	j := &job{id: jobID(s.jobSeq), seq: s.jobSeq, status: status, spec: spec, owner: owner, items: items,
		itemsPrint: itemsPrint(items), created: now, expires: now.Add(time.Hour)}
	for _, it := range items {
		s.itemSeq++
		it.id = itemID(s.itemSeq)
	}
	j.est = s.estimateOf(src, spec, items)
	j.est["id"], j.est["expires_at"] = j.id, j.expires.Format(time.RFC3339)
	s.jobs[j.id] = j
	return j
}

// DropEstimateWords makes runs and estimates come without their words for
// people (title, sentence, summary and cost sentence), as from a plugin
// that sends none, or with them again.
func (s *Site) DropEstimateWords(drop bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noRunWords = drop
}

// estimateView is an estimate as answers carry it. The caller holds s.mu.
func (s *Site) estimateView(est map[string]any) map[string]any {
	if !s.noRunWords {
		return est
	}
	out := copyMap(est)
	delete(out, "title")
	delete(out, "sentence")
	return out
}

func jobNotFound(id string) (int, any) {
	return apiError(404, "sitechorus_job_not_found", fmt.Sprintf("There is no run with the ID %q.", id), map[string]any{"job": id})
}

// editionIDs are the languages a run translates into: those it asked
// for, or for a retry those of its items.
func (j *job) editionIDs() []string {
	if len(j.spec.editions) > 0 {
		return j.spec.editions
	}
	var editions []string
	seen := map[string]bool{}
	for _, it := range j.items {
		if !seen[it.edition] {
			seen[it.edition] = true
			editions = append(editions, it.edition)
		}
	}
	return editions
}

// failedItems counts a job's failed items.
func (j *job) failedItems() int {
	n := 0
	for _, it := range j.items {
		if it.status == "failed" {
			n++
		}
	}
	return n
}

// confirmation is how a stored estimate starts its run: the request it was
// made for, with confirm_estimate set, as the plugin's confirm field says.
func (j *job) confirmation() map[string]any {
	if j.spec.operation == "take" {
		ids, _ := j.spec.selection["ids"].([]any)
		post := any(0)
		if len(ids) > 0 {
			post = ids[0]
		}
		return map[string]any{"confirm_estimate": j.id, "method": "POST", "path": fmt.Sprintf("/content/post/%v/conflicts", post),
			"body": map[string]any{"edition": j.spec.editions[0], "key": j.spec.key, "resolution": "take", "source": j.spec.source, "confirm_estimate": j.id}}
	}
	body := map[string]any{"selection": j.spec.selection, "source": j.spec.source, "status": j.spec.status, "confirm_estimate": j.id}
	_, retry := j.spec.selection["job_items_failed_of"]
	if !retry {
		body["editions"] = nonNil(j.spec.editions)
	}
	if j.spec.operation == "again" && !retry {
		body["again"], body["include_edited"] = true, j.spec.includeEdited
	}
	return map[string]any{"confirm_estimate": j.id, "method": "POST", "path": "/jobs", "body": body}
}

// actor is who started the run: the CLI's login, or SiteChorus itself for
// the person who turned automatic translation on.
func (j *job) actor() map[string]any {
	if j.automatic != "" {
		return map[string]any{"user": 1, "channel": "automatic", "client": nil, "connection": nil, "automatic": j.automatic}
	}
	return map[string]any{"user": 1, "channel": "api", "client": "sitechorus-cli", "connection": nil, "automatic": nil}
}

// jobView is a job as GET /jobs/{id} returns it; brief leaves out the
// items and the cost sentence, as lists and start answers do. The caller
// holds s.mu.
func (s *Site) jobView(j *job, brief bool) map[string]any {
	src := s.findSource(j.spec.source)
	done, failed := 0, 0
	counts := map[string]any{}
	for _, it := range j.items {
		if finalItem(it.status) {
			done++
		}
		if it.status == "failed" {
			failed++
		}
		if j.status != "estimated" {
			n, _ := counts[it.status].(int)
			counts[it.status] = n + 1
		}
	}
	timeOf := func(t *time.Time) any {
		if t == nil {
			return nil
		}
		return t.Format(time.RFC3339)
	}
	var key, expires, confirm any
	if j.spec.key != "" {
		key = j.spec.key
	}
	summary := fmt.Sprintf("%d of %d done.", done-failed, len(j.items))
	if failed > 0 {
		summary = fmt.Sprintf("%d of %d done, %d failed.", done-failed, len(j.items), failed)
	}
	if j.status == "estimated" {
		expires = j.expires.Format(time.RFC3339)
		confirm = j.confirmation()
		summary = "Not started: this is an estimate. Confirm it to start the run."
		done = 0
	}
	editions := j.editionIDs()
	var cost any
	if j.finished != nil && src.paid && src.unit != "words" {
		cost = j.spent
	}
	out := map[string]any{
		"id": j.id, "kind": "translate", "status": j.status, "operation": j.spec.operation, "include_edited": j.spec.includeEdited, "key": key,
		"title": j.est["title"], "summary": summary, "paused": j.paused,
		"source": j.spec.source, "editions": nonNil(editions), "selection": j.spec.selection,
		"creation_status": j.spec.status, "progress": map[string]any{"done": done, "total": len(j.items), "failed": failed},
		"counts": counts, "estimate": s.estimateView(j.est), "unit": src.unit, "paid": src.paid,
		"reserved": j.reserved, "spent": j.spent, "released": 0, "cost": cost, "cancel_requested": false,
		"by":         j.actor(),
		"error_code": nil,
		"created_at": j.created.Format(time.RFC3339), "started_at": timeOf(j.started), "finished_at": timeOf(j.finished),
		"expires_at": expires, "confirm": confirm,
	}
	if s.noRunWords {
		delete(out, "title")
		delete(out, "summary")
	}
	if !s.has(WorkTranslateAgain) {
		// Jobs named their operation (run or take) before translating
		// again, but not include_edited.
		delete(out, "include_edited")
	}
	if brief {
		return out
	}
	out["cost_sentence"] = j.costSentence(src)
	if s.noRunWords {
		delete(out, "cost_sentence")
	}
	items := []any{}
	if j.status == "estimated" {
		out["items"] = items
		return out
	}
	for _, it := range j.items {
		var errObj, note, translation any
		if it.err != nil {
			errObj = it.err
		}
		if it.note != "" {
			note = it.note
		}
		if it.translation != 0 {
			translation = it.translation
		}
		reserved, spent := it.words, 0
		if src.unit == "characters" {
			reserved = it.chars
		}
		if it.status == "done" || it.status == "kept_for_decision" || it.status == "pending_update" {
			spent = reserved
		}
		object, post := map[string]any{"kind": "post", "id": it.postID}, any(it.postID)
		if it.mediaID != 0 {
			object, post, translation = map[string]any{"kind": "media", "id": it.mediaID}, nil, nil
		}
		items = append(items, map[string]any{
			"id": it.id, "object": object, "post": post, "title": it.title,
			"edition": it.edition, "translation": translation, "action": it.action, "status": it.status,
			"note": note, "error": errObj, "words": it.words, "segments": it.parts, "kept": it.locked,
			"parts_updated": it.updated, "parts_kept": it.kept, "reserved": reserved, "spent": spent,
		})
	}
	out["items"] = items
	return out
}

// costSentence is what a finished run's work came to, as the plugin says
// it: "28 words." or "430 words, 5 credits."; nil while it runs, for By
// hand and when nothing was done.
func (j *job) costSentence(src *source) any {
	if j.finished == nil || j.status == "estimated" || src.id == "manual" {
		return nil
	}
	words, worked := 0, false
	for _, it := range j.items {
		if it.status == "done" || it.status == "kept_for_decision" || it.status == "pending_update" {
			worked = true
			words += it.words
		}
	}
	if !worked {
		return nil
	}
	switch src.unit {
	case "credits":
		return fmt.Sprintf("%s, %s.", plural(words, "word"), plural(j.spent, "credit"))
	case "characters":
		return fmt.Sprintf("%s, %s.", plural(words, "word"), plural(j.spent, "character"))
	}
	return plural(words, "word") + "."
}

// runPlan is a run as the site plans it before it stores or starts
// anything: the request with its defaults filled in, its source and its
// items.
type runPlan struct {
	spec  runSpec
	src   *source
	items []*jobItem
}

// hasWork reports whether an item of the plan sends work to the source.
func (p *runPlan) hasWork() bool {
	for _, it := range p.items {
		if workItem(it) {
			return true
		}
	}
	return false
}

// sendsTexts reports whether the plan sends a text to the source; an
// update that needs no new text sends nothing.
func (p *runPlan) sendsTexts() bool {
	for _, it := range p.items {
		if workItem(it) && it.parts > 0 {
			return true
		}
	}
	return false
}

// planRun checks a request for a run and plans its items. The caller holds
// s.mu.
//
// A plugin without runs still has the copy, sync and decision routes; it
// refuses their source forms, as the plugin did before runs existed.
func (s *Site) planRun(c *call, spec runSpec) (*runPlan, int, any) {
	refuse := func(status int, body any) (*runPlan, int, any) { return nil, status, body }
	if s.unbuilt("POST", "/jobs") {
		return refuse(apiError(409, "sitechorus_source_unavailable", "Translating with a translation source is not available yet. Copy the post and translate the copy instead.", map[string]any{"method": "translate"}))
	}
	if retryOf, ok := spec.selection["job_items_failed_of"].(string); ok {
		// A retry takes the operation of the run it retries; again and
		// include_edited sent with it are ignored.
		if old := s.jobs[retryOf]; old != nil && old.spec.route == "jobs" {
			spec.operation, spec.includeEdited = old.spec.operation, old.spec.includeEdited
		}
	} else if status, body := checkAgain(spec); status != 0 {
		return refuse(status, body)
	}
	src, status, body := s.runnableSource(spec.source)
	if src == nil {
		return refuse(status, body)
	}
	if status, body := s.checkSourceCan(src, spec); status != 0 {
		return refuse(status, body)
	}
	if status, body := s.checkLanguages(src, spec); status != 0 {
		return refuse(status, body)
	}
	if spec.status == "" {
		spec.status = "publish"
		if src.id == "manual" {
			spec.status = "draft"
		}
	} else if spec.status != "draft" && spec.status != "publish" {
		return refuse(apiError(400, "sitechorus_invalid_status", "status must be draft or publish.", nil))
	}
	items, status, body := s.resolveRun(spec, c.caller.token)
	if status != 0 {
		return refuse(status, body)
	}
	return &runPlan{spec: spec, src: src, items: items}, 0, nil
}

// unstoredEstimate is the estimate of a plan the site does not keep: it has
// no ID and confirms no run. The caller holds s.mu.
func (s *Site) unstoredEstimate(plan *runPlan) map[string]any {
	est := s.estimateOf(plan.src, plan.spec, plan.items)
	est["id"], est["expires_at"] = nil, nil
	return est
}

// nothingToDo is the answer to a request for a run without any work, on
// dry runs and real calls alike: no run, no estimate to confirm, and why.
// The caller holds s.mu.
func (s *Site) nothingToDo(c *call, plan *runPlan, note string) (int, any) {
	return 200, map[string]any{"action": "start_run", "dry_run": c.dryRun, "changed": false, "job": nil,
		"estimate": s.estimateView(s.unstoredEstimate(plan)), "reserved": 0, "cost": nil, "note": note, "summary": []string{note}}
}

// itemRefused refuses a run for one page with the error of its only item.
func itemRefused(it *jobItem) (int, any) {
	status, body := apiError(409, fmt.Sprint(it.err["code"]), fmt.Sprint(it.err["message"]), map[string]any{"post": it.translation})
	e := body.(wpError)
	e.Data.NextStep, _ = it.err["next_step"].(map[string]any)
	return status, e
}

// startRun answers a request for a run as the plugin's JobService does.
// Without any work it says so before it looks at confirmations, caps and
// credits, so an estimate named in confirm_estimate stays as it was. A dry
// run keeps its estimate only for a paid source, as a free one needs no
// confirmation. The caller holds s.mu.
func (s *Site) startRun(c *call, spec runSpec, now time.Time) (int, any) {
	plan, status, body := s.planRun(c, spec)
	if plan == nil {
		return status, body
	}
	spec, src, items := plan.spec, plan.src, plan.items
	confirm, _ := c.body["confirm_estimate"].(string)
	var j *job
	if confirm != "" && !c.dryRun {
		// A start is bound to the estimate it confirms, for every source.
		j = s.jobs[confirm]
		switch {
		case j == nil || j.owner != c.caller.token:
			return jobNotFound(confirm)
		case j.status != "estimated":
			return apiError(409, "sitechorus_estimate_used", fmt.Sprintf("Estimate %s already started a run. One estimate starts one run.", confirm), map[string]any{"estimate_id": confirm})
		case !j.spec.matches(spec):
			return apiError(409, "sitechorus_estimate_mismatch", "This estimate was made for a different request, so nothing was started. Make a new estimate with the same request and confirm that one.", map[string]any{"estimate_id": confirm, "mismatched": j.spec.mismatched(spec)})
		case now.After(j.expires):
			return apiError(409, "sitechorus_estimate_expired", "This estimate is more than an hour old, so nothing was started. Make a new estimate and confirm that one.", map[string]any{"estimate_id": confirm})
		case j.itemsPrint != itemsPrint(items) && !plan.hasWork():
			// The work was done since: nothing is left, and the new
			// estimate says so without being kept.
			return apiError(409, "sitechorus_estimate_changed", "Nothing the estimate covered is left to translate, so nothing was started.", map[string]any{"estimate_id": confirm, "new_estimate": s.estimateView(s.unstoredEstimate(plan))})
		case j.itemsPrint != itemsPrint(items):
			fresh := s.newJob(spec, c.caller.token, items, src, now, "estimated")
			return apiError(409, "sitechorus_estimate_changed", fmt.Sprintf("The content or the notes changed since the estimate, so nothing was started. The new estimate is about %s; confirm it to start the run.", plural(fresh.est["words"].(int), "word")), map[string]any{"estimate_id": confirm, "new_estimate": fresh.est})
		}
	}
	if len(items) == 0 {
		return s.nothingToDo(c, plan, "Nothing matches the selection, so no run was started.")
	}
	if page := items[0]; spec.route != "jobs" && !workItem(page) {
		if page.err != nil {
			return itemRefused(page)
		}
		return s.nothingToDo(c, plan, page.note)
	}
	if c.dryRun {
		est, reserved := s.unstoredEstimate(plan), 0
		if src.paid {
			est = s.newJob(spec, c.caller.token, items, src, now, "estimated").est
			reserved = amount(src, est)
		}
		out := map[string]any{"action": "start_run", "dry_run": true, "changed": plan.hasWork(), "job": nil, "estimate": s.estimateView(est),
			"reserved": reserved, "cost": nil, "summary": s.runSummary(plan, est)}
		if s.noRunWords {
			delete(out, "summary")
		}
		return 200, out
	}
	if j == nil && src.paid && plan.sendsTexts() && !s.opts.RunPaidWithoutConfirmation {
		return apiError(409, "sitechorus_estimate_required", fmt.Sprintf("%s costs money, so a run needs a confirmed estimate.", src.label), map[string]any{"source": src.id})
	}
	est := s.estimateOf(src, spec, items)
	need := amount(src, est)
	if src.paid && src.cap != nil {
		reserved := 0
		for _, other := range s.jobs {
			if other.spec.source == src.id && (other.status == "queued" || other.status == "running") {
				reserved += other.reserved
			}
		}
		if src.spent+reserved+need > *src.cap {
			unit := strings.TrimSuffix(src.unit, "s")
			return apiError(409, "sitechorus_spending_cap_reached",
				fmt.Sprintf("This run would pass your monthly cap of %s. Used or reserved this month: %s. This run needs %s. Nothing was started.", plural(*src.cap, unit), plural(src.spent+reserved, unit), plural(need, unit)),
				map[string]any{"source": src.id, "cap": *src.cap, "unit": src.unit, "spent": src.spent, "reserved": reserved, "needed": need})
		}
	}
	if j == nil {
		j = s.newJob(spec, c.caller.token, items, src, now, "queued")
	} else {
		for i, it := range items {
			it.id = j.items[i].id
		}
	}
	j.items, j.itemsPrint = items, itemsPrint(items)
	j.status, j.started, j.reserved = "queued", &now, need
	if !src.paid {
		j.reserved = 0
	}
	if spec.operation == "again" {
		// A run that translates a language again answers its offer.
		for _, it := range items {
			delete(s.offers, it.edition)
		}
	}
	return 202, map[string]any{"action": "start_run", "dry_run": false, "changed": true, "job": s.jobView(j, true), "estimate": s.estimateView(j.est), "reserved": j.reserved, "cost": nil}
}

// checkAgain refuses what translating again does not take: include_edited
// without again, and again with the texts of images or of the theme.
func checkAgain(spec runSpec) (int, any) {
	again := spec.operation == "again"
	_, strings := spec.selection["strings"]
	_, media := spec.selection["media"]
	switch {
	case spec.includeEdited && !again:
		return apiError(400, "sitechorus_invalid_parameter", "include_edited works only with again.", map[string]any{"params": map[string]any{"include_edited": "Send it together with again."}})
	case again && (strings || media):
		return apiError(400, "sitechorus_invalid_parameter", "Translate again works on pages and posts.", map[string]any{"params": map[string]any{"again": "Select pages and posts."}})
	}
	return 0, nil
}

// checkSourceCan refuses a source that cannot do what the run asks:
// translate again, or fill the texts of images. The caller holds s.mu.
func (s *Site) checkSourceCan(src *source, spec runSpec) (int, any) {
	var able []string
	for _, other := range s.sources {
		if other.translates() {
			able = append(able, other.id)
		}
	}
	_, media := spec.selection["media"]
	switch {
	case spec.operation == "again" && !src.translates():
		return apiError(409, "sitechorus_again_unsupported", fmt.Sprintf("%s copies pages, so it cannot translate them again. Choose a source that translates.", src.label), map[string]any{"sources": able})
	case media && !src.translates():
		return apiError(409, "sitechorus_media_unsupported", "This source does not translate the texts of images.", map[string]any{"sources": able})
	}
	return 0, nil
}

// runSummary is a run dry run's summary, as the plugin writes it: the
// estimate's sentence, what the run does, and for a paid source with work
// how to start it. The caller holds s.mu.
func (s *Site) runSummary(plan *runPlan, est map[string]any) []string {
	counts, _ := est["items"].(map[string]any)
	out := []string{fmt.Sprint(est["sentence"])}
	verb := "Create and publish"
	if plan.spec.status == "draft" {
		verb = "Create"
	}
	images := 0
	for _, it := range plan.items {
		if it.mediaID != 0 && workItem(it) {
			images++
		}
	}
	if images > 0 {
		out = append(out, fmt.Sprintf("Fill the empty texts of %s.", plural(images, "image in a language")))
		counts = copyMap(counts)
		counts["create"] = counts["create"].(int) - images
	}
	if n, _ := counts["create"].(int); n > 0 {
		noun := plural(n, "translation")
		if plan.spec.status == "draft" {
			noun = plural(n, "draft translation")
		}
		out = append(out, fmt.Sprintf("%s %s.", verb, noun))
	}
	if n, _ := counts["update"].(int); n > 0 && plan.spec.operation == "again" {
		out = append(out, fmt.Sprintf("Translate %s again.", plural(n, "translation")))
	} else if n > 0 {
		if n == 1 {
			out = append(out, "Update 1 translation; it keeps its publication state.")
		} else {
			out = append(out, fmt.Sprintf("Update %d translations; they keep their publication state.", n))
		}
	}
	if n, _ := counts["skipped"].(int); n > 0 {
		out = append(out, fmt.Sprintf("Skip %s that %s nothing.", plural(n, "item"), map[bool]string{true: "needs", false: "need"}[n == 1]))
	}
	if plan.src.paid && plan.sendsTexts() {
		out = append(out, "Confirm the estimate with confirm_estimate to start the run.")
	}
	return out
}

func selectionOf(c *call) map[string]any {
	sel, _ := c.body["selection"].(map[string]any)
	if sel == nil {
		sel = map[string]any{}
	}
	return sel
}

func editionsOf(c *call) []string {
	var out []string
	list, _ := c.body["editions"].([]any)
	for _, e := range list {
		if id, ok := e.(string); ok {
			out = append(out, id)
		}
	}
	return out
}

func (s *Site) runSpecOf(c *call) runSpec {
	src, _ := c.body["source"].(string)
	status, _ := c.body["status"].(string)
	spec := runSpec{route: "jobs", operation: "run", source: src, editions: editionsOf(c), selection: selectionOf(c), status: status}
	if s.has(WorkTranslateAgain) {
		// Sites before translating again ignore both fields.
		if c.body["again"] == true {
			spec.operation = "again"
		}
		spec.includeEdited = c.body["include_edited"] == true
	}
	return spec
}

// estimateJob is POST /jobs/estimate. Unlike a dry run it keeps every
// estimate, also an empty one and one for a free source, and it has no
// note that says why there is nothing to do.
func (s *Site) estimateJob(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	plan, status, body := s.planRun(c, s.runSpecOf(c))
	if plan == nil {
		return status, body
	}
	return 201, s.estimateView(s.newJob(plan.spec, c.caller.token, plan.items, plan.src, now, "estimated").est)
}

func (s *Site) createJob(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startRun(c, s.runSpecOf(c), now)
}

// translateContent is POST /content/{kind}/{id}/translations with method
// translate: a one-item run.
func (s *Site) translateContent(r *http.Request, c *call) (int, any) {
	if !c.caller.has("translate") {
		return apiError(403, "sitechorus_insufficient_scope", insufficientScopeMessage("translate"), map[string]any{"scope": "translate"})
	}
	edition, _ := c.body["edition"].(string)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	src, status, body := s.pathObject(c.params[0], c.params[1])
	switch {
	case src == nil:
		return status, body
	case src.Kind == "term":
		return apiError(409, "sitechorus_copy_unsupported", "Terms cannot be translated yet.", map[string]any{"kind": "term", "id": src.ID})
	case s.findEdition(edition) < 0:
		return editionNotFound(edition)
	case src.Edition == edition || s.memberIn(src.Kind, src.Group, edition) != nil:
		return apiError(409, "sitechorus_edition_taken", fmt.Sprintf("Post %d already has a version in %s.", src.ID, edition), map[string]any{"edition": edition})
	}
	source, _ := c.body["source"].(string)
	creation, _ := c.body["status"].(string)
	spec := runSpec{route: "translations:" + c.params[1], operation: "run", source: source, editions: []string{edition},
		selection: map[string]any{"ids": []any{float64(src.ID)}}, status: creation}
	return s.startRun(c, spec, now)
}

// lastSource is the source that last updated a translation; a person or an
// agent cannot be repeated by a run.
func lastSource(t *tracking) string {
	if t == nil || t.source == "" {
		return "agent"
	}
	return t.source
}

// sourceRequired refuses an update of a translation a person or an agent
// made last without a source, as the plugin's PostRuns does, with the
// next step of its error catalogue: list the sources.
func sourceRequired(last string, post int) (int, any) {
	var by any
	if last != "" {
		by = last
	}
	status, body := apiError(400, "sitechorus_source_required", `A person or an agent made this translation last, so name the translation source to use with "source".`, map[string]any{"post": post, "last_update_by": by})
	e := body.(wpError)
	e.Data.NextStep = map[string]any{"text": `Name the translation source to use with "source".`, "cli": "sitechorus sources list", "api": map[string]any{"method": "GET", "path": "/sources"}}
	return status, e
}

// syncUpdate is POST /content/{kind}/{id}/sync without pending: an update
// run now.
func (s *Site) syncUpdate(r *http.Request, c *call) (int, any) {
	if !c.caller.has("translate") {
		return apiError(403, "sitechorus_insufficient_scope", insufficientScopeMessage("translate"), map[string]any{"scope": "translate"})
	}
	edition, _ := c.body["edition"].(string)
	source, _ := c.body["source"].(string)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	src, member, status, body := s.trackedMember(c, edition)
	if src == nil {
		return status, body
	}
	if source == "" {
		source = lastSource(member.Track)
		if source == "agent" || source == "manual" {
			// An update that needs no new text needs no source either.
			if st := stateOf(src, member.Track); member.Track == nil || member.Track.accepted == nil || len(st.changed)+len(st.added) > 0 {
				return sourceRequired(source, member.ID)
			}
			source = "manual"
		}
	}
	spec := runSpec{route: "sync:" + c.params[1], operation: "run", source: source, editions: []string{edition},
		selection: map[string]any{"ids": []any{float64(src.ID)}}}
	return s.startRun(c, spec, now)
}

// takeConflict is POST /content/{kind}/{id}/conflicts with take for a part
// whose original changed: a one-part run. The caller holds s.mu.
func (s *Site) takeConflict(c *call, src, member *object, edition, key string, now time.Time) (int, any) {
	source, _ := c.body["source"].(string)
	if source == "" {
		source = lastSource(member.Track)
		if source == "agent" || source == "manual" {
			return sourceRequired(source, member.ID)
		}
	}
	spec := runSpec{route: "conflicts:" + c.params[1], operation: "take", key: key, source: source, editions: []string{edition},
		selection: map[string]any{"ids": []any{float64(src.ID)}}}
	return s.startRun(c, spec, now)
}

const jobsCursorPrefix = "jobs:"

// listStatuses are the statuses GET /jobs filters by. Estimates are never
// listed.
var listStatuses = map[string]bool{"queued": true, "running": true, "done": true, "cancelled": true, "failed": true}

func (s *Site) listJobs(r *http.Request, c *call) (int, any) {
	status := c.query.Get("status")
	if status != "" && !listStatuses[status] {
		return apiError(400, "sitechorus_invalid_parameter", "Some parameters are missing or not valid: status.", map[string]any{"params": map[string]any{"status": "status is not one of queued, running, done, cancelled, and failed."}})
	}
	limit := 50
	if v := c.query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return apiError(400, "sitechorus_invalid_parameter", "limit must be a number from 1 to 200.", map[string]any{"params": map[string]any{"limit": "Use a number from 1 to 200."}})
		}
		limit = n
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []*job
	for _, j := range s.jobs {
		// A done run with failed items is listed as failed too.
		listed := status == "" || j.status == status || (status == "failed" && j.status == "done" && j.failedItems() > 0)
		if j.owner == c.caller.token && j.status != "estimated" && listed {
			list = append(list, j)
		}
	}
	sort.Slice(list, func(a, b int) bool { return list[a].seq > list[b].seq })
	start := 0
	if cur := c.query.Get("cursor"); cur != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cur)
		after, ok := strings.CutPrefix(string(raw), jobsCursorPrefix)
		if err != nil || !ok {
			return apiError(400, "sitechorus_invalid_cursor", "The cursor does not belong to this list. Start again without one.", nil)
		}
		start = len(list)
		for i, j := range list {
			if j.id == after {
				start = i + 1
			}
		}
	}
	end := min(start+limit, len(list))
	items := []any{}
	for _, j := range list[start:end] {
		items = append(items, s.jobView(j, true))
	}
	var next *string
	if end < len(list) {
		cur := base64.RawURLEncoding.EncodeToString([]byte(jobsCursorPrefix + list[end-1].id))
		next = &cur
	}
	return 200, map[string]any{"items": items, "next_cursor": next}
}

func (s *Site) getJob(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[c.params[0]]
	if j == nil || j.owner != c.caller.token {
		return jobNotFound(c.params[0])
	}
	if j.status == "queued" || j.status == "running" {
		s.advance(j, now)
	}
	view := s.jobView(j, false)
	if s.jobRetryAfter != "" && (j.status == "queued" || j.status == "running") {
		return 200, response{header: http.Header{"Retry-After": {s.jobRetryAfter}}, body: view}
	}
	return 200, view
}

// advance runs the next items of a job; a paused run waits. The caller
// holds s.mu.
func (s *Site) advance(j *job, now time.Time) {
	j.status = "running"
	if j.paused != nil {
		return
	}
	step := s.jobStep
	src := s.findSource(j.spec.source)
	for _, it := range j.items {
		if step == 0 {
			break
		}
		if it.status != "waiting" {
			continue
		}
		step--
		s.runItem(j, it, src)
		if it.status != "failed" && src.paid {
			j.spent += itemAmount(src, it)
		}
	}
	for _, it := range j.items {
		if !finalItem(it.status) {
			return
		}
	}
	// A run is failed only when every item failed; one with some failed
	// items is done, and says so in its summary.
	if len(j.items) > 0 && j.failedItems() == len(j.items) {
		s.finish(j, now, "failed")
		return
	}
	s.finish(j, now, "done")
}

// finish ends a job and releases what it did not spend. The caller holds
// s.mu.
func (s *Site) finish(j *job, now time.Time, status string) {
	j.status, j.finished = status, &now
	if src := s.findSource(j.spec.source); src.paid {
		src.spent += j.spent
		if src.unit == "credits" {
			src.credits -= j.spent
		}
	}
	j.reserved = 0
}

// runItem translates one item and applies it to the site's content. The
// caller holds s.mu.
func (s *Site) runItem(j *job, it *jobItem, src *source) {
	if fail, ok := s.failing[fmt.Sprintf("%d:%s", it.postID, it.edition)]; ok && it.mediaID == 0 {
		it.status = "failed"
		it.err = map[string]any{"code": fail["code"], "message": fail["message"], "details": fail["details"],
			"next_step": map[string]any{"text": "Retry the failed items.", "cli": "sitechorus jobs retry " + j.id, "docs": errorDocs(fmt.Sprint(fail["code"]))}}
		return
	}
	if src.unit == "credits" && itemAmount(src, it) > src.credits-j.spent {
		// UnSpar refuses an item once the account's credits do not cover
		// it; the run goes on with the next.
		it.status = "failed"
		it.err = map[string]any{"code": "sitechorus_insufficient_credits", "message": "Not enough credits when this item's turn came.",
			"details":   map[string]any{"unspar_code": "insufficient_credits", "purchase_url": nil, "unspar_url": "https://unspar.com/dashboard"},
			"next_step": map[string]any{"text": "Buy credits, then retry the failed items.", "docs": errorDocs("sitechorus_insufficient_credits")}}
		return
	}
	if src.deepl != nil && src.deepl.usedUp {
		// DeepL refuses to translate on a plan without characters left
		// (its 456); nothing is charged.
		it.status, it.err = "failed", quotaExceeded()
		return
	}
	translate := func(text string) string {
		if src.id == "manual" {
			return text
		}
		return "[" + it.edition + "] " + text
	}
	if it.mediaID != 0 {
		s.runImage(it, translate)
		return
	}
	orig := s.findObject("post", it.postID)
	member := s.pairOf(orig, it.edition).member
	if old := s.memberIn(orig.Kind, orig.Group, it.edition); member == nil && old != nil && old.Trashed && it.action == "create" {
		// A new translation takes the place of one in the trash, which
		// leaves the group and stays in the trash.
		old.Group, old.Role, old.SourceID = "", "", 0
	}
	switch {
	case it.action == "update" && member != nil && member.Track != nil && j.spec.operation == "again":
		s.runAgain(j, it, orig, member, translate)
	case it.action == "create" && member == nil:
		if orig.Group == "" {
			s.groupSeq++
			orig.Group, orig.Role = groupID(100+s.groupSeq), "original"
		}
		track := &tracking{accepted: map[string]string{}, texts: map[string]string{}, locked: map[string]bool{}, moved: map[string]bool{}, markup: len(orig.Markup), source: src.id}
		for _, p := range orig.Parts {
			track.accepted[p.Key], track.texts[p.Key] = p.Text, translate(p.Text)
		}
		status := j.spec.status
		if src.id == "manual" {
			status = "draft"
		}
		created := &object{
			Kind: "post", ID: s.nextObjectID(), Type: orig.Type, Title: translate(orig.Title), Edition: it.edition, Group: orig.Group,
			Role: "translation", SourceID: orig.ID, Origin: "machine", PostStatus: status, Modified: orig.Modified, Words: orig.Words, Track: track,
		}
		s.objects = append(s.objects, created)
		it.translation = created.ID
		it.status, it.updated = "done", len(orig.Parts)
		it.note = fmt.Sprintf("Created post %d.", created.ID)
		if src.id == "manual" {
			it.note = fmt.Sprintf("Copied as draft post %d. Translate it by hand.", created.ID)
		}
	case it.action == "update" && member != nil && member.Track != nil:
		t := member.Track.clone()
		if it.parts > 0 {
			t.source = src.id
		}
		if tags := s.htmlFiltered[pageKey(orig.ID, it.edition)]; len(tags) > 0 {
			it.status = "failed"
			it.err = map[string]any{"code": "sitechorus_html_removed",
				"message":   fmt.Sprintf("WordPress would remove %s from the %s page, because %s may not publish that HTML, so it was not updated. Someone who may publish any HTML can retry it.", tagNames(tags), s.editionNameLocked(it.edition), "Fixture Admin"),
				"details":   map[string]any{"post": member.ID, "tags": tags, "filtered": true, "nothing_written": true},
				"next_step": map[string]any{"text": "Have someone who may publish any HTML do it: retry the failed items, send the parts again, or make the update.", "cli": "sitechorus jobs retry " + j.id, "docs": errorDocs("sitechorus_html_removed")}}
			return
		}
		if j.spec.operation == "take" {
			p, _ := partByKey(orig.Parts, j.spec.key)
			t.texts[p.Key], t.accepted[p.Key] = translate(p.Text), p.Text
			delete(t.locked, p.Key)
			member.Track = t
			it.status, it.updated, it.note = "done", 1, fmt.Sprintf("Part %s translated again.", p.Key)
			return
		}
		st := stateOf(orig, t)
		work := append(append([]string{}, st.changed...), st.added...)
		if s.editions[s.findEdition(it.edition)].UpdateRule == "draft" && member.PostStatus == "publish" {
			t.pending = map[string]string{}
			for _, key := range work {
				p, _ := partByKey(orig.Parts, key)
				t.pending[key] = translate(p.Text)
			}
			member.Track = t
			it.status, it.updated = "pending_update", len(work)
			it.note = fmt.Sprintf("The update is waiting. Apply it with: sitechorus sync %d --edition %s --apply-pending", orig.ID, it.edition)
			return
		}
		for _, key := range work {
			p, _ := partByKey(orig.Parts, key)
			t.texts[key], t.accepted[key] = translate(p.Text), p.Text
		}
		for _, key := range st.removed {
			delete(t.accepted, key)
			delete(t.texts, key)
		}
		t.moved, t.markup = map[string]bool{}, len(orig.Markup)
		member.Track = t
		it.updated, it.kept = len(work), len(st.decisions)
		it.status, it.note = "done", fmt.Sprintf("%s updated.", capitalizeFirst(partCount(len(work))))
		if len(work) == 0 {
			it.note = "Updated. Nothing had to be translated."
		}
		if it.kept > 0 {
			it.status = "kept_for_decision"
			it.note = fmt.Sprintf("%s updated, %d kept for your decision.", capitalizeFirst(partCount(len(work))), it.kept)
		}
	default:
		it.status = "failed"
		it.err = map[string]any{"code": "sitechorus_translation_changed", "message": "The translation changed while the run was waiting.", "details": map[string]any{},
			"next_step": map[string]any{"text": "Retry the failed items.", "cli": "sitechorus jobs retry " + j.id, "docs": errorDocs("sitechorus_translation_changed")}}
	}
}

// runAgain translates every part of a translation anew, except the parts
// edited by hand unless the run includes them. The language's update rule
// decides as for every update. The caller holds s.mu.
func (s *Site) runAgain(j *job, it *jobItem, orig, member *object, translate func(string) string) {
	t := member.Track.clone()
	t.source = j.spec.source
	texts := map[string]string{}
	kept := 0
	for _, p := range orig.Parts {
		if p.Key == "slug" {
			continue
		}
		if t.locked[p.Key] && !j.spec.includeEdited {
			kept++
			continue
		}
		texts[p.Key] = translate(p.Text)
	}
	if s.editions[s.findEdition(it.edition)].UpdateRule == "draft" && member.PostStatus == "publish" {
		t.pending = texts
		member.Track = t
		it.status, it.updated = "pending_update", len(texts)
		it.note = fmt.Sprintf("The update is waiting. Apply it with: sitechorus sync %d --edition %s --apply-pending", orig.ID, it.edition)
		return
	}
	for key, text := range texts {
		p, _ := partByKey(orig.Parts, key)
		t.texts[key], t.accepted[key] = text, p.Text
		delete(t.locked, key)
	}
	member.Track = t
	it.status, it.updated, it.kept = "done", len(texts), kept
	it.note = fmt.Sprintf("Translated %s again.", partCount(len(texts)))
	if kept > 0 {
		it.note += fmt.Sprintf(" Kept %s you edited by hand.", partCount(kept))
	}
}

func (s *Site) cancelJob(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[c.params[0]]
	if j == nil || j.owner != c.caller.token {
		return jobNotFound(c.params[0])
	}
	if j.status == "estimated" {
		// An estimate is no run, so there is nothing to cancel.
		return jobNotFound(j.id)
	}
	waiting := 0
	for _, it := range j.items {
		if it.status == "waiting" {
			waiting++
		}
	}
	running := j.status == "queued" || j.status == "running"
	if !running {
		return apiError(409, "sitechorus_job_finished", fmt.Sprintf("This run already ended (%s), so there is nothing to stop.", j.status), map[string]any{"job": j.id, "status": j.status})
	}
	out := map[string]any{"action": "cancel_run", "dry_run": c.dryRun, "changed": true, "cancelled": waiting}
	if !c.dryRun {
		for _, it := range j.items {
			if it.status == "waiting" {
				it.status = "cancelled"
			}
		}
		s.finish(j, now, "cancelled")
	}
	out["job"] = s.jobView(j, true)
	return 200, out
}
