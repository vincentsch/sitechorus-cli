package fakesite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// decorate adds what every answer of the agent workflow's plugin carries:
// the request ID and a next step on errors, and the summary on dry runs
// and on the real call of a delete. Legacy sites send none of it.
func (s *Site) decorate(w http.ResponseWriter, r *http.Request, c *call, def *routeDef, status int, out any) any {
	if !s.has(WorkGuide) {
		// Plugins before the guide put no language setting in words.
		out = withoutKey(out, "update_rule_text")
		out = withoutKey(out, "content_policy_text")
	}
	if s.opts.Legacy {
		// The plugin before the agent workflow sent no summaries, facts or
		// next steps on successful answers.
		for _, key := range []string{"summary", "facts", "next_step"} {
			out = withoutKey(out, key)
		}
		return out
	}
	if e, ok := out.(wpError); ok {
		e.Data.RequestID = w.Header().Get(requestIDHeader)
		if e.Data.NextStep == nil {
			e.Data.NextStep = s.nextStep(r, c, e.Code, e.Data.Details)
		}
		if _, ok := e.Data.NextStep["docs"]; !ok {
			e.Data.NextStep["docs"] = errorDocs(e.Code)
		}
		return e
	}
	if def == nil || !def.write || status >= 300 || !c.dryRun && !realCallSummaries[def.method+" "+def.pattern] {
		return out
	}
	report, ok := asMap(out)
	if !ok {
		return out
	}
	if _, own := report["summary"]; !own {
		report["summary"] = s.summary(def, report, !c.dryRun)
	}
	return report
}

// realCallSummaries are the writes whose real call answers a summary too,
// saying in the past tense what was done: the deletes the fake serves, as
// the plugin's deletes do (a language's delete writes its own). Other writes say it on the dry run only, unless
// their handler writes its own summary.
var realCallSummaries = map[string]bool{
	"DELETE /groups/{group}/members/{kind}/{id}": true,
	"DELETE /connections/{id}":                   true,
}

// errorDocs is where the plugin explains an error code: every next step
// names it in docs.
func errorDocs(code string) string { return errorDocsURL + code }

const errorDocsURL = "https://www.sitechorus.com/docs/api/errors/#"

// asMap turns a report into plain JSON values.
func asMap(v any) (map[string]any, bool) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

// stepContext is what a next step fills in: the site and the object and
// edition of the request.
type stepContext struct {
	site, kind, id, edition, key string
}

func (s *Site) contextOf(r *http.Request, c *call) stepContext {
	x := stepContext{site: s.baseURL(r)}
	if c == nil {
		return x
	}
	parts := strings.Split(strings.Trim(c.route, "/"), "/")
	if len(parts) >= 3 && parts[0] == "content" {
		x.kind, x.id = parts[1], parts[2]
	}
	if len(parts) >= 5 && parts[3] == "translations" {
		x.edition = parts[4]
	}
	if x.edition == "" {
		x.edition = c.query.Get("edition")
	}
	if e, ok := c.body["edition"].(string); ok && x.edition == "" {
		x.edition = e
	}
	if k, ok := c.body["key"].(string); ok {
		x.key = k
	}
	if x.edition == "" {
		x.edition = "<edition>"
	}
	return x
}

// nextStep is the fake's next-step catalogue: one entry per error code,
// with the request's real IDs filled in.
func (s *Site) nextStep(r *http.Request, c *call, code string, details map[string]any) map[string]any {
	x := s.contextOf(r, c)
	if key, ok := details["key"].(string); ok {
		x.key = key
	}
	step := func(text, cli string) map[string]any {
		out := map[string]any{"text": text}
		if cli != "" {
			out["cli"] = cli
		}
		return out
	}
	get := fmt.Sprintf("sitechorus segments get %s --edition %s", x.id, x.edition)
	switch code {
	case "sitechorus_authentication_required", "sitechorus_invalid_token":
		return step("Log in first.", "sitechorus login "+x.site)
	case "sitechorus_insufficient_scope":
		scope, _ := details["scope"].(string)
		return step("Log in again and allow the "+scope+" permission.", "sitechorus login "+x.site+" --scope read,write,translate,manage")
	case "sitechorus_edition_not_found":
		return step("List the languages and use one of their IDs.", "sitechorus editions list")
	case "sitechorus_object_not_found":
		if details["kind"] == "media" || (c != nil && strings.HasPrefix(c.route, "/media/")) {
			return step("Use the ID of a file in the WordPress media library.", "")
		}
		return step("List the content and use one of its IDs.", "sitechorus content list")
	case "sitechorus_edition_has_content":
		return step("Preview what moves, then pass reassign_to or delete_content.", fmt.Sprintf("sitechorus editions delete %s --reassign-to %s --dry-run", details["edition"], s.mainEdition()))
	case "sitechorus_route_not_found":
		return step("Update the SiteChorus plugin to use this route.", "")
	case "sitechorus_source_changed":
		if c != nil && strings.HasSuffix(c.route, "/segments") && c.query.Get("cursor") != "" {
			return step("Fetch the parts again from the first page.", get)
		}
		return step("Fetch the changed parts again and apply them with their new hashes.", get+" --only changed --json")
	case "sitechorus_target_changed":
		return step("The translation changed since you fetched its parts. Fetch them again.", get+" --only changed --json")
	case "sitechorus_unknown_segment":
		return step("Fetch the parts again and use their keys.", get+" --json")
	case "sitechorus_segments_rejected":
		return step("Fix the rejected parts and apply them again.", get+" --only changed --json")
	case "sitechorus_placeholder_mismatch":
		return step("Keep every <n>…</n> marker from the original in the translation.", "")
	case "sitechorus_html_removed":
		return step("Have someone who may publish any HTML retry the failed items, or send the part again as that person.", fmt.Sprintf("sitechorus sync %s --edition %s", x.id, x.edition))
	case "sitechorus_text_too_long":
		return step(fmt.Sprintf("Shorten the text to at most %v characters.", details["max_length"]), "")
	case "sitechorus_segment_locked":
		return step("This part was edited by hand. Resolve it instead of overwriting it.", fmt.Sprintf("sitechorus conflicts resolve %s --edition %s --part %s --keep", x.id, x.edition, x.key))
	case "sitechorus_segments_unsupported":
		return step("Terms cannot be translated part by part yet. Copy the term or translate it in WordPress.", "")
	case "sitechorus_tracks_other_source":
		return step("Use the ID of the original this translation tracks.", fmt.Sprintf("sitechorus segments get %v --edition %s", details["source_id"], x.edition))
	case "sitechorus_source_unavailable":
		if details["method"] == "translate" {
			return step("Translate the parts yourself: fetch them, translate them and send them back.", get+" --json")
		}
		return step("Set up the source or choose another one.", "sitechorus sources list")
	case "sitechorus_translation_missing":
		return step("Copy the page into this language first.", fmt.Sprintf("sitechorus translations add %s --edition %s", x.id, x.edition))
	case "sitechorus_no_pending_update":
		return step("See what changed instead.", fmt.Sprintf("sitechorus diff %s --edition %s", x.id, x.edition))
	case "sitechorus_conflict_not_found":
		return step("List the decisions and use one of their keys.", fmt.Sprintf("sitechorus conflicts list %s --edition %s", x.id, x.edition))
	case "sitechorus_resolution_unsupported":
		return step("Keep the hand-edited text, or remove the part.", fmt.Sprintf("sitechorus conflicts resolve %s --edition %s --part %s --keep", x.id, x.edition, x.key))
	case "sitechorus_slug_taken":
		return step("Change the address of one of them, then try again.", "")
	case "sitechorus_edition_taken":
		if x.id != "" {
			return step("This page already has a version in that language. Look at it instead.", "sitechorus content show "+x.id)
		}
		return step("Each language can hold one member of a group. Unlink the other one first.", "")
	case "sitechorus_invalid_cursor":
		return step("Start the list again without a cursor.", "")
	case "sitechorus_idempotency_conflict":
		return step("Use a new Idempotency-Key for a different request.", "")
	case "sitechorus_idempotency_in_progress":
		return step("Wait a few seconds and send the same request again.", "")
	case "sitechorus_invalid_filter":
		return step("Name the language whose translations you mean with edition.", "")
	case "sitechorus_connection_not_found":
		return map[string]any{"text": "List your connections and use one of their IDs.", "api": map[string]any{"method": "GET", "path": "/connections"}}
	case "sitechorus_job_not_found":
		return step("List the runs and use one of their IDs.", "sitechorus jobs list")
	case "sitechorus_job_finished":
		return step("Retry its failed items as a new run if needed.", fmt.Sprintf("sitechorus jobs retry %v --dry-run", details["job"]))
	case "sitechorus_job_not_started":
		return step("An estimate needs no stopping; it expires after one hour.", "")
	case "sitechorus_source_not_found":
		return step("List the sources and use one of their IDs.", "sitechorus sources list")
	case "sitechorus_source_not_runnable":
		return step("Translate the parts yourself with segments get and segments apply, or choose another source.", "sitechorus sources list")
	case "sitechorus_estimate_required":
		return step("Get an estimate with a dry run, show it, and start the run with that estimate.", "")
	case "sitechorus_estimate_expired":
		return step("Make a new estimate with a dry run and confirm that one.", "")
	case "sitechorus_estimate_mismatch":
		return step("Make a new estimate with a dry run of exactly this run and confirm that one.", "")
	case "sitechorus_estimate_used":
		return step("This estimate already started its run. Follow that run.", fmt.Sprintf("sitechorus jobs show %v", details["estimate_id"]))
	case "sitechorus_estimate_changed":
		return step("Check details.new_estimate and confirm its id to start the run; for failed items, retry them to see the new price.", "")
	case "sitechorus_insufficient_credits":
		return step("Buy more credits, then start the run again.", "")
	case "sitechorus_string_not_found":
		return step("List the texts and use one of their IDs.", "sitechorus strings list")
	case "sitechorus_menu_not_found":
		return step("List the menus and use one of their IDs.", "sitechorus menus list")
	case "sitechorus_menu_version_exists":
		return step("This menu already has a version in that language. See it in the list of menus.", "sitechorus menus list")
	case "sitechorus_menu_is_version":
		return step("Make versions of the main menu. The list of menus names it.", "sitechorus menus list")
	case "sitechorus_main_edition_menu":
		return step("Name a language other than the main one.", "sitechorus editions list")
	case "sitechorus_menu_version_not_found":
		return step("Make the menu's version in that language first, or name a menu that has one.", "sitechorus menus list")
	case "sitechorus_import_not_found":
		return step("Use the ID the import printed when it started.", "")
	case "sitechorus_invalid_setting":
		if c != nil && strings.HasPrefix(c.route, "/sources/") {
			return step("Fix every field listed in details.errors and send the change again.", "")
		}
		return step("Fix the fields named in the error and send the setting again.", "sitechorus settings get")
	case "sitechorus_deepl_key_invalid":
		return map[string]any{"text": "Copy the key again from your DeepL account, under API keys, and send it as api_key.", "api": map[string]any{"method": "PATCH", "path": "/sources/deepl"}}
	case "sitechorus_deepl_unreachable":
		return step("Wait a minute, then try again.", "")
	case "sitechorus_unsupported_language":
		return map[string]any{"text": "Choose another source for these languages, or leave them out.", "cli": "sitechorus sources list", "api": map[string]any{"method": "GET", "path": "/sources"}}
	case "sitechorus_unknown_field":
		return step("See the settings this site has.", "sitechorus settings get")
	case "sitechorus_type_not_translatable":
		return step("Leave these types out of the list.", "")
	case "sitechorus_market_required":
		edition, _ := details["edition"].(string)
		return map[string]any{"text": "Choose another content_policy for the language first, or give it market details.", "api": map[string]any{"method": "PATCH", "path": "/editions/" + edition}}
	case "sitechorus_not_an_original":
		return map[string]any{"text": "Read the object to find its original, and make the change on the original instead.", "api": map[string]any{"method": "GET", "path": fmt.Sprintf("/content/%s/%s", x.kind, x.id)}}
	case "sitechorus_not_a_market":
		return map[string]any{"text": "Name a language with market details other than the post's own.", "cli": "sitechorus editions list", "api": map[string]any{"method": "GET", "path": "/editions"}}
	case "sitechorus_posts_only":
		return step("Name a post instead of a term.", "")
	case "sitechorus_not_a_translation":
		return map[string]any{"text": "Read the post to see its group, and address the translation through the post it was made from.", "api": map[string]any{"method": "GET", "path": fmt.Sprintf("/content/%s/%s", x.kind, x.id)}}
	case "sitechorus_has_versions":
		// The plugin also names its own unlink command here, which is not
		// one of sitechorus's commands; the fake leaves it out.
		return step("Unlink its versions first, or leave the post out of single languages instead.", "")
	case "sitechorus_spending_cap_reached":
		return map[string]any{"text": "Raise the monthly cap, narrow the run, or wait for next month.", "api": map[string]any{"method": "PATCH", "path": fmt.Sprintf("/sources/%v", details["source"])}}
	}
	return step("Correct the request and send it again.", "")
}

func (s *Site) mainEdition() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mainID()
}

// summary is the plain sentences a dry run reports, built from its report,
// or with done the real call's, in the past tense (realCallSummaries).
func (s *Site) summary(def *routeDef, r map[string]any, done bool) []string {
	// tense picks the dry run's sentence or the real call's.
	tense := func(would, did string) string {
		if done {
			return did
		}
		return would
	}
	str := func(m map[string]any, k string) string {
		if v, ok := m[k]; ok && v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	obj := func(k string) map[string]any { m, _ := r[k].(map[string]any); return m }
	edition := obj("edition")
	label := str(edition, "name")
	// named is a post or term by its title, "\"Contact\"", as the plugin's
	// summaries name them; language is an edition by its name.
	named := func(kind, id string) string { return s.objectName(kind, id) }
	language := func(id string) string { return s.editionName(id) }
	switch def.method + " " + def.pattern {
	case "POST /editions":
		return []string{fmt.Sprintf("Add %s as a new language. It stays hidden until you launch it.", label)}
	case "PATCH /editions/{id}":
		fields, _ := r["fields"].([]any)
		if len(fields) == 0 {
			return []string{fmt.Sprintf("%s already has these settings.", label)}
		}
		var names []string
		for _, f := range fields {
			names = append(names, fmt.Sprint(f))
		}
		return []string{fmt.Sprintf("Change %s of %s.", strings.Join(names, ", "), label)}
	case "POST /editions/reorder":
		var names []string
		for _, e := range r["editions"].([]any) {
			names = append(names, language(fmt.Sprint(e)))
		}
		return []string{"Show the languages in this order: " + strings.Join(names, ", ") + "."}
	case "DELETE /groups/{group}/members/{kind}/{id}":
		o := obj("object")
		return []string{fmt.Sprintf(tense("Take %s out of its translations.", "Took %s out of its translations."), named(str(o, "kind"), str(o, "id")))}
	case "POST /jobs/{id}/cancel":
		if r["changed"] != true {
			return []string{fmt.Sprintf("Run %s has already finished. Nothing to stop.", str(obj("job"), "id"))}
		}
		return []string{fmt.Sprintf("Stop %s of run %s that have not started. Items already done stay.", plural(intOf(r["cancelled"]), "item"), str(obj("job"), "id"))}
	case "PATCH /sources/{id}":
		// The plugin's generic dry-run summary: it has no sentence of its
		// own for a source's settings, so it says this even when changed is
		// true.
		return []string{"Nothing would change."}
	case "POST /sources/{id}/test":
		return []string{fmt.Sprintf("Check that %s is ready, contacting its provider if it has one, and store the result.", str(obj("source"), "label"))}
	case "POST /content/{kind}/{id}/translations":
		post := named("post", str(r, "source_id"))
		first := fmt.Sprintf("Copy %s into %s as a draft.", post, language(str(r, "edition")))
		if str(r, "status") == "publish" {
			first = fmt.Sprintf("Copy %s into %s and publish the copy.", post, language(str(r, "edition")))
		}
		return []string{first, fmt.Sprintf("Link the copy to %s as its translation.", post)}
	case "PATCH /settings":
		fields, _ := r["fields"].([]any)
		if len(fields) == 0 {
			return []string{"The settings already have these values."}
		}
		var names []string
		for _, f := range fields {
			names = append(names, fmt.Sprint(f))
		}
		return []string{"Change the settings: " + strings.Join(names, ", ") + "."}
	case "PUT /strings/{id}/translations/{edition}":
		st := obj("string")
		return []string{fmt.Sprintf("Save the %s text of %q.", language(str(st, "edition")), str(st, "text"))}
	case "DELETE /connections/{id}":
		return []string{fmt.Sprintf(tense("Disconnect %q. Its tokens stop working at once.", "Disconnected %q. Its tokens stopped working."), str(obj("connection"), "name"))}
	case "POST /strings/scan":
		return []string{"Scan the theme and plugins for texts."}
	case "PUT /site-texts/{edition}":
		fields, _ := r["fields"].([]any)
		if len(fields) == 0 {
			return []string{fmt.Sprintf("The site texts in %s already have these values.", language(str(r, "edition")))}
		}
		var names []string
		for _, f := range fields {
			names = append(names, strings.ToLower(siteTextLabels[fmt.Sprint(f)]))
		}
		return []string{fmt.Sprintf("Change the %s in %s.", strings.Join(names, " and the "), language(str(r, "edition")))}
	case "POST /switcher/placements":
		p := obj("placement")
		if id := str(p, "menu_id"); id != "" {
			return []string{fmt.Sprintf("Place the language switcher in menu %s.", id)}
		}
		return []string{fmt.Sprintf("Place the language switcher in the %s.", str(p, "placement"))}
	case "PUT /content/{kind}/{id}/equivalents":
		set := obj("equivalents")
		var pairs []string
		for edition, id := range set {
			pairs = append(pairs, fmt.Sprintf("%s: %s", language(edition), named("post", fmt.Sprint(id))))
		}
		sort.Strings(pairs)
		return []string{fmt.Sprintf("Set the equivalents of %s: %s.", named(str(obj("object"), "kind"), str(obj("object"), "id")), strings.Join(pairs, ", "))}
	case "POST /content/{kind}/{id}/sync":
		post := named("post", str(r, "source_id"))
		if str(r, "pending") == "discard" {
			return []string{fmt.Sprintf("Drop the pending update of the %s version of %s.", language(str(r, "edition")), post)}
		}
		return []string{fmt.Sprintf("Apply the pending update to the %s version of %s.", language(str(r, "edition")), post)}
	case "POST /content/{kind}/{id}/mark-up-to-date":
		return []string{fmt.Sprintf("Mark the %s version of %s as up to date.", language(str(r, "edition")), named("post", str(r, "source_id")))}
	case "POST /content/{kind}/{id}/conflicts":
		key, edition := str(r, "key"), language(str(r, "edition"))
		switch str(r, "resolution") {
		case "keep":
			return []string{fmt.Sprintf("Keep the hand-edited text of part %s in %s.", key, edition)}
		case "text":
			return []string{fmt.Sprintf("Save the new text of part %s in %s.", key, edition)}
		}
		return []string{fmt.Sprintf("Remove part %s from the %s version.", key, edition)}
	}
	return []string{"Make the change."}
}

// pagesAndPosts is "1 page or post" or "3 pages and posts".
func pagesAndPosts(n int) string {
	if n == 1 {
		return "1 page or post"
	}
	return fmt.Sprintf("%d pages and posts", n)
}

// objectName is a post or term by its title, quoted, as the plugin's
// summaries name them, or "post 41" when the site has no such object.
func (s *Site) objectName(kind, id string) string {
	n, _ := strconv.Atoi(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.findObject(kind, n); o != nil && o.Title != "" {
		return strconv.Quote(o.Title)
	}
	return kind + " " + id
}

// editionName is an edition's name, or its ID when the site has none.
func (s *Site) editionName(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.editionNameLocked(id)
}

func partCount(n int) string { return plural(n, "part") }

// plural is "1 part" or "1,410 parts", with thousands separators as the
// plugin writes numbers.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return number(n) + " " + noun + "s"
}

// number writes a count with thousands separators, as the plugin writes
// numbers: "1,410".
func number(n int) string {
	digits := strconv.Itoa(n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 && digits[0] != '-' {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

func intOf(v any) int {
	n, _ := v.(json.Number)
	i, _ := n.Int64()
	return int(i)
}
