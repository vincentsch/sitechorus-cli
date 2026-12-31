package fakesite

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// The routes in this file are the theme and plugin texts, the menus, the
// site texts and the switcher placements. The plugin has built all of them
// and the contract test checks them against its OpenAPI document; an older
// plugin lacks them (WorkThemeTexts, WorkMenusAndSiteTexts, WorkMenuTexts).

// siteString is a text from the theme or a plugin.
type siteString struct {
	id                    int
	domain, text, context string
	// plural is the plural original of a text with plural forms; empty for
	// a text without them.
	plural string
	// source is the theme or plugin the text comes from: kind, slug and
	// name, as the plugin lists it.
	source map[string]any
	// hidden marks a text visitors never see, such as a pattern's title.
	hidden bool
	// translations holds each edition's translation: one text, or one per
	// plural form for a text with plural forms.
	translations map[string][]string
}

// pluralForms is the number of plural forms of every fake language, as
// English, German and Spanish have.
const pluralForms = 2

// forms is the number of texts a translation of st has.
func (st *siteString) forms() int {
	if st.plural != "" {
		return pluralForms
	}
	return 1
}

// translated reports whether st has its own translation in an edition.
func (st *siteString) translated(edition string) bool {
	return len(st.translations[edition]) > 0
}

// fixtureTimes are the fixture's scan times: the scan that collected the
// seeded texts.
const (
	fixtureScanStarted  = "2026-11-01T09:00:00Z"
	fixtureScanFinished = "2026-11-01T09:00:40Z"
	scanStartedAt       = "2026-11-16T10:00:00Z"
	scanFinishedAt      = "2026-11-16T10:00:30Z"
)

// seedStrings are the fixture site's theme and plugin texts.
func seedStrings() []*siteString {
	theme := map[string]any{"kind": "theme", "slug": "fixture-theme", "name": "Fixture theme"}
	form := map[string]any{"kind": "plugin", "slug": "contact-form", "name": "Contact Form"}
	return []*siteString{
		{id: 101, domain: "fixture-theme", text: "Read more", context: "button", source: theme, translations: map[string][]string{"de": {"Weiterlesen"}}},
		{id: 102, domain: "fixture-theme", text: "Search", source: theme, translations: map[string][]string{}},
		{id: 103, domain: "contact-form", text: "Send message", context: "Button text", source: form, translations: map[string][]string{}},
		{id: 104, domain: "contact-form", text: "Thank you, %s!", source: form, translations: map[string][]string{}},
		{id: 105, domain: "fixture-theme", text: "%s comment", plural: "%s comments", source: theme, translations: map[string][]string{}},
	}
}

// stringScan is the state of the strings scan, as GET /strings/scan shows
// it: never, or queued, running and done after POST /strings/scan.
type stringScan struct {
	status                string
	found                 int
	startedAt, finishedAt string
	// reads counts the reads of GET /strings/scan since the scan started;
	// it answers queued, then running, then done. A held scan never ends.
	reads int
	held  bool
}

// The scan's states.
const (
	scanNever   = "never"
	scanQueued  = "queued"
	scanRunning = "running"
	scanDone    = "done"
)

// scanSources are the sources a scan reads: the theme, one plugin and the
// texts the site added.
const scanSources = 3

func seedScan(neverScanned bool) stringScan {
	if neverScanned {
		return stringScan{status: scanNever}
	}
	return stringScan{status: scanDone, found: len(seedStrings()), startedAt: fixtureScanStarted, finishedAt: fixtureScanFinished}
}

func (sc stringScan) busy() bool { return sc.status == scanQueued || sc.status == scanRunning }

// view is the scan as GET /strings/scan answers it (StringScan).
func (sc stringScan) view() map[string]any {
	sentence, done := "No texts yet. Scan your theme and plugins to collect the texts they show.", 0
	switch sc.status {
	case scanQueued:
		sentence = "Reading texts from Fixture theme and 1 plugin…"
	case scanRunning:
		sentence, done = "Reading texts from Fixture theme and 1 plugin…", 1
	case scanDone:
		sentence, done = fmt.Sprintf("Found %s.", plural(sc.found, "text")), scanSources
	}
	total := scanSources
	if sc.status == scanNever {
		total = 0
	}
	return map[string]any{
		"status": sc.status, "sentence": sentence,
		"progress": map[string]any{"done": done, "total": total},
		"found":    sc.found, "from_packs": 0,
		"started_at": nullable(sc.startedAt), "finished_at": nullable(sc.finishedAt),
	}
}

// stringFiles is the folder of the compiled translation files, as the
// strings answers report it.
func stringFiles() map[string]any {
	return map[string]any{"writable": true, "pending": false, "directory": "wp-content/languages/sitechorus", "next_step": nil}
}

// view is the text in one edition, as GET /strings lists it (String).
func (st *siteString) view(edition string) map[string]any {
	texts := st.translations[edition]
	translation, by := any(nil), any(nil)
	if len(texts) > 0 {
		t := map[string]any{"origin": "person", "updated_by": 1, "updated_at": "2026-11-02T08:00:00Z"}
		if st.plural != "" {
			t["plural"] = texts
		} else {
			t["text"] = texts[0]
		}
		translation, by = t, "person"
	}
	placeholders := []string{}
	if strings.Contains(st.text+st.plural, "%s") {
		placeholders = append(placeholders, "%s")
	}
	return map[string]any{
		"id": st.id, "domain": st.domain, "context": nullable(st.context), "text": st.text, "plural": nullable(st.plural),
		"source": st.source, "placeholders": placeholders, "forms": st.forms(), "seen": true, "shown_to_visitors": !st.hidden,
		"edition": edition, "status": map[bool]string{true: "translated", false: "untranslated"}[len(texts) > 0],
		"translated_by": by, "language_pack": nil, "translation": translation,
	}
}

func (s *Site) findString(id string) *siteString {
	n, err := strconv.Atoi(id)
	if err != nil {
		return nil
	}
	for _, st := range s.strings {
		if st.id == n {
			return st
		}
	}
	return nil
}

// HoldScan keeps a strings scan that starts from now on queued and
// running, so following it never ends.
func (s *Site) HoldScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scan.held = true
}

// otherEditions are the edition IDs other than the main one, in order.
func (s *Site) otherEditions() []string {
	var out []string
	for _, e := range s.sortedEditions() {
		if !e.Main {
			out = append(out, e.ID)
		}
	}
	return out
}

// listStrings is GET /strings (StringList): one page of the texts in one
// edition, the first other than the main one unless the request names it,
// with the counts per status, the files and, while the list cannot show
// the texts yet, the next step: scan first, or wait for the running scan.
// search looks in the originals, context in the gettext context, both
// without regard to case, and the counts follow both.
func (s *Site) listStrings(r *http.Request, c *call) (int, any) {
	edition, status := c.query.Get("edition"), c.query.Get("status")
	domain, search := c.query.Get("domain"), strings.ToLower(c.query.Get("search"))
	context := strings.ToLower(c.query.Get("context"))
	if status != "" && status != "untranslated" && status != "translated" && status != "all" {
		return apiError(400, "sitechorus_invalid_parameter", "status must be untranslated, translated or all.", map[string]any{"params": map[string]any{"status": "Use untranslated, translated or all."}})
	}
	if edition == "" {
		if others := s.otherEditions(); len(others) > 0 {
			edition = others[0]
		}
	}
	if s.findEditionLocked(edition) < 0 {
		return editionNotFound(edition)
	}
	s.mu.Lock()
	var ids []string
	var items []any
	counts := map[string]int{"untranslated": 0, "translated": 0, "all": 0}
	for _, st := range s.strings {
		if domain != "" && st.domain != domain || search != "" && !strings.Contains(strings.ToLower(st.text+"\n"+st.plural), search) ||
			context != "" && !strings.Contains(strings.ToLower(st.context), context) {
			continue
		}
		translated := st.translated(edition)
		counts["all"]++
		counts[map[bool]string{true: "translated", false: "untranslated"}[translated]]++
		if status == "translated" && !translated || status == "untranslated" && translated {
			continue
		}
		ids = append(ids, strconv.Itoa(st.id))
		items = append(items, st.view(edition))
	}
	var next any
	switch {
	case s.scan.busy():
		next = map[string]any{
			"text": "A scan is still collecting texts, so this list may be incomplete. Wait until GET /strings/scan says it is done.",
			"api":  map[string]any{"method": "GET", "path": "/strings/scan"},
		}
	case s.scan.status != scanDone && len(s.strings) == 0:
		next = map[string]any{
			"text":   "No texts are collected yet. Scan the theme and plugins first. The scan runs in the background, and GET /strings/scan says when it is done.",
			"cli":    "sitechorus strings scan",
			"wp_cli": "wp sitechorus strings scan",
			"api":    map[string]any{"method": "POST", "path": "/strings/scan"},
		}
	}
	s.mu.Unlock()
	code, answer := page(c, "strings:", ids, items)
	if list, ok := answer.(map[string]any); ok {
		list["edition"], list["counts"], list["files"], list["next_step"] = edition, counts, stringFiles(), next
	}
	return code, answer
}

func (s *Site) findEditionLocked(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.findEdition(id)
}

func stringNotFound(id string) (int, any) {
	return apiError(404, "sitechorus_string_not_found", fmt.Sprintf("There is no text with the ID %q.", id), map[string]any{"string": id})
}

// setString is PUT /strings/{id}/translations/{edition}
// (StringTranslated): exactly one of text and plural, where plural has one
// text per plural form of the language. Texts with plural forms refuse
// text, texts without them refuse plural, and both name the field to send
// in details.params; a wrong number of forms names the number in
// details.forms. Empty texts remove the translation.
func (s *Site) setString(r *http.Request, c *call) (int, any) {
	id, edition := c.params[0], c.params[1]
	for _, key := range sortedKeys(c.body) {
		if key != "text" && key != "plural" && key != "dry_run" {
			return apiError(400, "sitechorus_invalid_parameter", key+" is not a field of this request. Send text, or plural for a text with plural forms.", map[string]any{"params": map[string]any{key: "Leave this field out."}})
		}
	}
	rawText, hasText := c.body["text"]
	rawPlural, hasPlural := c.body["plural"]
	if hasText == hasPlural {
		return apiError(400, "sitechorus_invalid_parameter", "Send either text or plural, not both and not neither.", map[string]any{"params": map[string]any{"text": "Send the translated text.", "plural": "Or one text per plural form."}})
	}
	var given []string
	if hasText {
		text, ok := rawText.(string)
		if !ok {
			return apiError(400, "sitechorus_invalid_parameter", "text must be text.", map[string]any{"params": map[string]any{"text": "Send the translated text."}})
		}
		given = []string{text}
	} else {
		list, ok := rawPlural.([]any)
		for _, v := range list {
			text, isText := v.(string)
			ok = ok && isText
			given = append(given, text)
		}
		if !ok {
			return apiError(400, "sitechorus_invalid_parameter", "plural must be a list of texts.", map[string]any{"params": map[string]any{"plural": "Send one text per plural form."}})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findEdition(edition) < 0 {
		return editionNotFound(edition)
	}
	st := s.findString(id)
	if st == nil {
		return stringNotFound(id)
	}
	language := s.editionNameLocked(edition)
	switch {
	case hasText && st.plural != "":
		return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("%q has plural forms, so its translation needs plural with %d texts in %s, one for each form, instead of text.", st.text, st.forms(), language),
			map[string]any{"forms": st.forms(), "params": map[string]any{"plural": fmt.Sprintf("Send %d texts, one per plural form.", st.forms())}})
	case hasPlural && st.plural == "":
		return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("%q has no plural forms. Send its translation as text.", st.text),
			map[string]any{"params": map[string]any{"text": "Send the translated text."}})
	case hasPlural && len(given) != st.forms():
		return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("%s has %d plural forms, so plural needs %d texts, not %d.", language, st.forms(), st.forms(), len(given)),
			map[string]any{"forms": st.forms(), "params": map[string]any{"plural": fmt.Sprintf("Send %d texts, one per plural form.", st.forms())}})
	}
	if strings.Join(given, "") == "" {
		given = nil
	}
	before := st.translations[edition]
	changed := strings.Join(before, "\x00") != strings.Join(given, "\x00")
	st.translations[edition] = given
	view := st.view(edition)
	if c.dryRun || !changed {
		st.translations[edition] = before
	} else {
		s.logActivity(c, "string_set", fmt.Sprintf("Saved the %s text of %q.", edition, st.text), nil, edition, map[string]any{"string": id})
	}
	answer := map[string]any{"action": "translate_string", "dry_run": c.dryRun, "changed": changed, "string": view, "files": stringFiles()}
	if !c.dryRun && s.has(WorkIndexNow) {
		answer["summary"] = s.stringSaved(st, edition, changed, given)
	}
	return 200, answer
}

// menuTextsNextStep is the next step of a new menu version whose texts
// are still the main menu's, in the plugin's words: change them under
// Appearance → Menus or with the command, whose placeholders the text
// explains. The real call names the version's first listed item and field;
// the dry run, before the items have IDs, writes <item>.<field>. The
// caller holds s.mu.
func (s *Site) menuTextsNextStep(main, version *menu, edition string, untranslated []any, dryRun bool) map[string]any {
	n, language := len(untranslated), s.editionNameLocked(edition)
	command := fmt.Sprintf("sitechorus menus texts set %d --edition %s --set ", main.id, edition)
	var text string
	switch {
	case dryRun && n == 1:
		text = fmt.Sprintf(`1 text of "%[1]s" would be the same as in "%[2]s". Once the menu is made, change it under Appearance → Menus if it needs a version in %[3]s, or with the command, replacing <item>.<field> with its item and field in "%[1]s" and <text> with the %[3]s text.`, version.name, main.name, language)
	case dryRun:
		text = fmt.Sprintf(`%[1]d texts of "%[2]s" would be the same as in "%[3]s". Once the menu is made, change them under Appearance → Menus if they need a version in %[4]s, or with the command (one --set per text), replacing <item>.<field> with an item and field of "%[2]s" and <text> with the %[4]s text.`, n, version.name, main.name, language)
	case n == 1:
		text = fmt.Sprintf(`1 text of "%[1]s" is still the same as in "%[2]s". Change it under Appearance → Menus if it needs a version in %[3]s, or with the command, replacing <text> with the %[3]s text.`, version.name, main.name, language)
	default:
		text = fmt.Sprintf(`%[1]d texts of "%[2]s" are still the same as in "%[3]s". Change them under Appearance → Menus if they need a version in %[4]s, or with the command (one --set per text), replacing <text> with the %[4]s text.`, n, version.name, main.name, language)
	}
	target := "<item>.<field>"
	if !dryRun {
		first, _ := untranslated[0].(map[string]any)
		target = fmt.Sprintf("%v.%v", first["item"], first["field"])
	}
	return map[string]any{
		"text": text, "cli": command + target + "=<text>",
		"api": map[string]any{"method": "PUT", "path": fmt.Sprintf("/menus/%d/texts/%s", main.id, edition)},
	}
}

// stringSaved is what a real strings set did, in the plugin's words: the
// saved text and whether visitors see it, the removal, or that nothing
// changed. The fake's language files are always writable. The caller
// holds s.mu.
func (s *Site) stringSaved(st *siteString, edition string, changed bool, given []string) []string {
	language := s.editionNameLocked(edition)
	original := htmlExcerpt(st.text, 60)
	switch {
	case !changed:
		return []string{"Nothing changed."}
	case len(given) == 0:
		return []string{fmt.Sprintf(`Removed the %s translation of "%s". The language pack's text or the original shows instead.`, language, original)}
	}
	saved := fmt.Sprintf(`Saved "%s" as the %s text of "%s".`, htmlExcerpt(given[0], 60), language, original)
	visitors := fmt.Sprintf("Visitors of %s see it wherever the theme or plugin shows this text.", language)
	switch i := s.findEdition(edition); {
	case st.hidden:
		visitors = "Visitors do not see this text; it shows only in the admin."
	case s.editions[i].State != "live":
		visitors = fmt.Sprintf("%[1]s is hidden, so visitors see it once %[1]s goes live.", language)
	}
	return []string{saved, visitors}
}

// scanStrings is POST /strings/scan (StringScanStarted): it starts a scan
// in the background (202), or reports the one already queued or running
// with changed false. A dry run (200) reports what would happen.
func (s *Site) scanStrings(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	busy := s.scan.busy()
	if c.dryRun {
		line := "Read the texts of the active theme and plugins, and the texts the site added, in the background."
		if busy {
			line = "A scan is already running; it would keep going."
		}
		return 200, map[string]any{"action": "scan_strings", "dry_run": true, "changed": !busy, "scan": s.scan.view(), "summary": []string{line}}
	}
	if !busy {
		s.scan = stringScan{status: scanQueued, startedAt: scanStartedAt, held: s.scan.held}
	}
	return 202, map[string]any{"action": "scan_strings", "dry_run": false, "changed": !busy, "scan": s.scan.view()}
}

// getStringScan is GET /strings/scan (StringScan). A started scan answers
// queued at the first read, running at the second and done from the
// third, when the fixture's texts are stored.
func (s *Site) getStringScan(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.busy() {
		s.scan.reads++
		switch {
		case s.scan.held && s.scan.reads > 1:
			s.scan.status = scanRunning
		case s.scan.reads == 2:
			s.scan.status = scanRunning
		case s.scan.reads >= 3:
			if len(s.strings) == 0 {
				s.strings = seedStrings()
			}
			s.scan.status, s.scan.found, s.scan.finishedAt = scanDone, len(s.strings), scanFinishedAt
		}
	}
	return 200, s.scan.view()
}

// menuItem is an item of a classic menu: a link to a post or term, or a
// custom link, with its own texts. An item of a post or term without a
// label of its own shows the object's title.
type menuItem struct {
	id int
	// objectKind and objectID name the post or term the item links to;
	// objectKind is empty for a custom link.
	objectKind string
	objectID   int
	// title is the label, description and attrTitle the description and
	// the title attribute, as stored.
	title, description, attrTitle string
}

// menuText is one of an item's texts: its label (title), description or
// title attribute (attr_title).
type menuText struct {
	field string
	text  func(*menuItem) *string
}

var menuTexts = []menuText{
	{"title", func(it *menuItem) *string { return &it.title }},
	{"description", func(it *menuItem) *string { return &it.description }},
	{"attr_title", func(it *menuItem) *string { return &it.attrTitle }},
}

// menu is a classic menu of the fake site: a main menu, or a version of
// one in another language.
type menu struct {
	id        int
	name      string
	edition   string
	locations []string
	items     []*menuItem
	// of is the main menu of a version; 0 for a main menu.
	of int
}

// seedMenus are the fixture's menus: the main menu without versions, and
// the footer with a German version whose label "Privacy" and one
// description are still the footer's.
func seedMenus() []*menu {
	return []*menu{
		{id: 5, name: "Main menu", edition: "en", locations: []string{"primary"}, items: []*menuItem{
			{id: 51, objectKind: "post", objectID: 12},
			{id: 52, objectKind: "post", objectID: 15},
			{id: 53, objectKind: "post", objectID: 21},
			{id: 54, title: "Shop", attrTitle: "Our garden shop"},
			{id: 55, title: "Book a visit", description: "Visit the garden on Saturdays"},
			{id: 56, objectKind: "term", objectID: 5},
		}},
		{id: 6, name: "Footer", edition: "en", locations: []string{"footer"}, items: []*menuItem{
			{id: 61, title: "Imprint"},
			{id: 62, title: "Privacy"},
			{id: 63, objectKind: "post", objectID: 14, description: "Write to us"},
		}},
		{id: 7, name: "Footer (Deutsch)", edition: "de", of: 6, items: []*menuItem{
			{id: 71, title: "Impressum"},
			{id: 72, title: "Privacy"},
			{id: 73, objectKind: "post", objectID: 20, description: "Write to us"},
		}},
	}
}

// untranslated lists a version's texts that are still the same as in its
// main menu, in the order of its items: each text that, trimmed, is not
// empty and equals the same field of an item of the main menu. A main
// menu lists none. The caller holds s.mu.
func (s *Site) untranslated(m *menu) []any {
	main := s.findMenu(m.of)
	if m.of == 0 || main == nil {
		return nil
	}
	out := []any{}
	for _, it := range m.items {
		for _, t := range menuTexts {
			text := strings.TrimSpace(*t.text(it))
			if text == "" {
				continue
			}
			for _, from := range main.items {
				if strings.TrimSpace(*t.text(from)) == text {
					out = append(out, map[string]any{"item": it.id, "field": t.field, "text": text})
					break
				}
			}
		}
	}
	return out
}

// menuView is the menu as GET /menus lists it (Menu): a main menu with
// its version in every other language, a version with its main menu and
// its texts still the same as there. The caller holds s.mu.
func (s *Site) menuView(m *menu) map[string]any {
	view := map[string]any{
		"id": m.id, "name": m.name, "items": len(m.items), "locations": nonNil(m.locations),
		"edition": m.edition, "of": nil, "versions": nil, "untranslated": nil,
	}
	if m.of != 0 {
		view["of"], view["untranslated"] = m.of, s.untranslated(m)
		return view
	}
	versions := map[string]any{}
	main := s.mainID()
	for _, e := range s.editions {
		if e.ID == main {
			continue
		}
		versions[e.ID] = nil
		if v := s.versionOf(m, e.ID); v != nil {
			versions[e.ID] = v.id
		}
	}
	view["versions"] = versions
	return view
}

// RemoveMenus deletes every menu, as on a site without classic menus.
func (s *Site) RemoveMenus() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.menus = nil
}

func (s *Site) findMenu(id int) *menu {
	for _, m := range s.menus {
		if m.id == id {
			return m
		}
	}
	return nil
}

// versionOf is a main menu's version in an edition, or nil.
func (s *Site) versionOf(m *menu, edition string) *menu {
	for _, v := range s.menus {
		if v.of == m.id && v.edition == edition {
			return v
		}
	}
	return nil
}

func menuNotFound(id string) (int, any) {
	return apiError(404, "sitechorus_menu_not_found", fmt.Sprintf("There is no menu with the ID %s.", id), map[string]any{"menu": id})
}

// listMenus is GET /menus (MenuList): every menu by ID, not paged.
func (s *Site) listMenus(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	menus := []any{}
	for _, m := range s.menus {
		menus = append(menus, s.menuView(m))
	}
	return 200, map[string]any{"menus": menus}
}

// translateMenu is POST /menus/{id}/translations (MenuTranslated): it
// makes a main menu's version in another language. Items of posts and
// terms point to their versions there, items without one are left off,
// and every text is copied as it is, so items.untranslated lists them all:
// with the version's item IDs on the real call, with the main menu's on a
// dry run. next_step points to the route that sets them while texts are
// listed.
func (s *Site) translateMenu(r *http.Request, c *call) (int, any) {
	edition, ok := c.body["edition"].(string)
	if !ok || edition == "" {
		return apiError(400, "sitechorus_invalid_parameter", "edition is required.", map[string]any{"params": map[string]any{"edition": "Name the language to translate the menu into."}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, _ := strconv.Atoi(c.params[0])
	m := s.findMenu(id)
	if m == nil {
		return menuNotFound(c.params[0])
	}
	i := s.findEdition(edition)
	switch {
	case i < 0:
		return editionNotFound(edition)
	case s.editions[i].Main:
		return apiError(409, "sitechorus_main_edition_menu", fmt.Sprintf("%q is already in %s, the main language.", m.name, s.editions[i].Name), map[string]any{"menu": m.id, "edition": edition})
	case m.of != 0:
		return apiError(409, "sitechorus_menu_is_version", fmt.Sprintf("%q is a version of menu %d. Make versions of the main menu.", m.name, m.of), map[string]any{"menu": m.id, "of": m.of})
	}
	if v := s.versionOf(m, edition); v != nil {
		return apiError(409, "sitechorus_menu_version_exists", fmt.Sprintf("%q already has a version in %s: %q.", m.name, s.editions[i].Name, v.name), map[string]any{"menu": v.id, "edition": edition})
	}
	version := &menu{name: m.name + " (" + s.editions[i].NativeName + ")", edition: edition, of: m.id}
	leftOff, untranslated := []any{}, []any{}
	mapped, custom := 0, 0
	for _, from := range m.items {
		copied := *from
		if from.objectKind != "" {
			o := s.findObject(from.objectKind, from.objectID)
			target := (*object)(nil)
			if o != nil {
				target = s.versionIn(o, edition)
			}
			if target == nil {
				title := ""
				if o != nil {
					title = o.Title
				}
				leftOff = append(leftOff, map[string]any{"item": from.id, "object": map[string]any{"kind": from.objectKind, "id": from.objectID}, "title": title, "children_moved": 0})
				continue
			}
			copied.objectID = target.ID
			mapped++
		} else {
			custom++
		}
		if !c.dryRun {
			s.menuItemSeq++
			copied.id = 800 + s.menuItemSeq
		}
		version.items = append(version.items, &copied)
		for _, t := range menuTexts {
			if text := strings.TrimSpace(*t.text(&copied)); text != "" {
				untranslated = append(untranslated, map[string]any{"item": copied.id, "field": t.field, "text": text})
			}
		}
	}
	language := s.editions[i].Name
	var next any
	report := map[string]any{"action": "translate_menu", "dry_run": c.dryRun, "changed": true}
	if c.dryRun {
		report["menu"] = map[string]any{"id": nil, "name": version.name, "edition": edition, "of": m.id}
		report["summary"] = []string{
			fmt.Sprintf("Make %q, the %s version of %q, with %s.", version.name, language, m.name, plural(len(version.items), "item")),
			fmt.Sprintf("%s would be copied as %s from %q: %s.", capitalizeFirst(plural(len(untranslated), "text")), map[bool]string{true: "it is", false: "they are"}[len(untranslated) == 1], m.name, quotedTexts(untranslated)),
		}
		if len(untranslated) == 0 {
			report["summary"] = report["summary"].([]string)[:1]
		}
	} else {
		version.id = s.menus[len(s.menus)-1].id + 1
		s.menus = append(s.menus, version)
		report["menu"] = map[string]any{"id": version.id, "name": version.name, "edition": edition, "of": m.id}
		s.logActivity(c, "menu_translated", fmt.Sprintf("Made the %s version of the menu %q.", edition, m.name), nil, edition, map[string]any{"menu": m.id, "translation": version.id})
	}
	if n := len(untranslated); n > 0 {
		text := fmt.Sprintf("%s of %q %s the same as in %q. Change them under Appearance → Menus where they need a %s version.", plural(n, "text"), version.name, map[bool]string{true: "is still", false: "are still"}[n == 1], m.name, language)
		if c.dryRun {
			text = fmt.Sprintf("%s of %q would be the same as in %q. Once the menu is made, change them under Appearance → Menus where they need a %s version.", plural(n, "text"), version.name, m.name, language)
		}
		next = map[string]any{"text": text, "api": map[string]any{"method": "PUT", "path": fmt.Sprintf("/menus/%d/texts/%s", m.id, edition)}}
		if s.has(WorkIndexNow) {
			next = s.menuTextsNextStep(m, version, edition, untranslated, c.dryRun)
		}
	}
	report["items"] = map[string]any{"copied": len(version.items), "mapped": mapped, "custom": custom, "left_off": leftOff, "untranslated": untranslated}
	report["next_step"] = next
	if c.dryRun {
		return 200, report
	}
	return 201, report
}

// quotedTexts names menu texts in a summary: "Shop", "Our garden shop" and
// "Book a visit".
func quotedTexts(texts []any) string {
	var names []string
	for _, raw := range texts {
		t, _ := raw.(map[string]any)
		names = append(names, strconv.Quote(fmt.Sprint(t["text"])))
	}
	return listWords(names)
}

// menuTextsRefused refuses a body of PUT /menus/{id}/texts/{edition} with
// every problem in details.errors; the message is the first problem's, as
// the plugin's is.
func menuTextsRefused(problems []any) (int, any) {
	first, _ := problems[0].(map[string]any)
	return apiError(400, "sitechorus_invalid_parameter", fmt.Sprint(first["message"]), map[string]any{"errors": problems})
}

// menuTextFields are the fields one entry of PUT /menus/{id}/texts/{edition}
// may carry besides item.
var menuTextFields = map[string]bool{"title": true, "description": true, "attr_title": true}

// setMenuTexts is PUT /menus/{id}/texts/{edition} (MenuTextsChanged): it
// sets labels, descriptions and title attributes of the edition's version
// of a menu, named by the main menu or the version itself. Every problem
// of the body is refused together in details.errors before anything
// changes; a missing menu, language or version answers 404.
func (s *Site) setMenuTexts(r *http.Request, c *call) (int, any) {
	menuID, edition := c.params[0], c.params[1]
	var problems []any
	problem := func(field, message string) {
		problems = append(problems, map[string]any{"code": "sitechorus_invalid_parameter", "field": field, "message": message})
	}
	for _, key := range sortedKeys(c.body) {
		if key != "items" && key != "dry_run" {
			problem(key, key+" is not a field of this request. Send the texts in items.")
		}
	}
	entries, isList := c.body["items"].([]any)
	switch {
	case !isList:
		problem("items", "Send the texts as a list in items, such as {\"items\": [{\"item\": 72, \"title\": \"Datenschutz\"}]}.")
	case len(entries) > 200:
		problem("items", fmt.Sprintf("Send at most 200 items at a time, not %d.", len(entries)))
	}
	if len(problems) > 0 {
		return menuTextsRefused(problems)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, _ := strconv.Atoi(menuID)
	m := s.findMenu(id)
	if m == nil {
		return menuNotFound(menuID)
	}
	i := s.findEdition(edition)
	if i < 0 {
		return editionNotFound(edition)
	}
	main, version := m, (*menu)(nil)
	if m.of != 0 {
		main = s.findMenu(m.of)
		if m.edition == edition {
			version = m
		}
	} else {
		version = s.versionOf(m, edition)
	}
	if version == nil {
		return apiError(404, "sitechorus_menu_version_not_found", fmt.Sprintf("%q has no version in %s.", main.name, s.editions[i].Name), map[string]any{"menu": main.id, "edition": edition})
	}
	items := map[int]*menuItem{}
	for _, it := range version.items {
		items[it.id] = it
	}
	type change struct {
		item  *menuItem
		texts map[string]string
	}
	var changes []change
	seen := map[int]bool{}
	for n, raw := range entries {
		at := fmt.Sprintf("items[%d]", n)
		entry, ok := raw.(map[string]any)
		if !ok {
			problem(at, "Send each item as an object with item and the texts to change.")
			continue
		}
		number, _ := entry["item"].(float64)
		it := items[int(number)]
		switch {
		case number < 1 || number != float64(int(number)):
			problem(at+".item", "Name the item by its ID, as untranslated lists it.")
			continue
		case it == nil:
			problem(at+".item", fmt.Sprintf("Item %d is not an item of %q.", int(number), version.name))
			continue
		case seen[it.id]:
			problem(at+".item", fmt.Sprintf("Item %d is sent more than once.", it.id))
			continue
		}
		seen[it.id] = true
		texts := map[string]string{}
		for _, key := range sortedKeys(entry) {
			if key == "item" {
				continue
			}
			text, isText := entry[key].(string)
			switch {
			case !menuTextFields[key]:
				problem(at+"."+key, fmt.Sprintf("Item %d: %s is not a text of a menu item. Use title, description or attr_title.", it.id, key))
			case !isText:
				problem(at+"."+key, fmt.Sprintf("Item %d: send %s as text.", it.id, key))
			case key == "title" && strings.TrimSpace(text) == "" && it.objectKind == "":
				problem(at+".title", fmt.Sprintf("Item %d is a custom link, so it needs a label.", it.id))
			default:
				texts[key] = strings.TrimSpace(text)
			}
		}
		changes = append(changes, change{it, texts})
	}
	if len(problems) > 0 {
		return menuTextsRefused(problems)
	}
	type undo struct {
		text   *string
		before string
	}
	var undos []undo
	changed := 0
	for _, ch := range changes {
		for _, t := range menuTexts {
			text, given := ch.texts[t.field]
			if field := t.text(ch.item); given && *field != text {
				undos = append(undos, undo{field, *field})
				*field = text
				changed++
			}
		}
	}
	view := s.menuView(version)
	what := fmt.Sprintf("%s of the %s version of %q", plural(changed, "text"), s.editions[i].Name, main.name)
	summary := []string{"Change " + what + "."}
	if c.dryRun {
		for _, u := range undos {
			*u.text = u.before
		}
	} else {
		summary = []string{"Changed " + what + "."}
		if changed > 0 {
			s.logActivity(c, "menu_texts_updated", fmt.Sprintf("Changed %s.", what), nil, edition, map[string]any{"menu": version.id})
		}
	}
	if changed == 0 {
		summary = []string{map[bool]string{true: "Nothing would change.", false: "Nothing changed."}[c.dryRun]}
	}
	return 200, map[string]any{"action": "update_menu_texts", "dry_run": c.dryRun, "changed": changed > 0, "menu": view, "summary": summary}
}

// siteTextOptions are the options GET /site-texts covers.
var siteTextOptions = []string{"blogname", "blogdescription"}

func seedSiteTexts() map[string]map[string]string {
	return map[string]map[string]string{
		"en": {"blogname": "Fixture Site", "blogdescription": "Notes from a small garden"},
		"de": {"blogname": "Fixture Seite"},
	}
}

// siteTextLabels are the labels of the site texts, as the plugin shows
// them.
var siteTextLabels = map[string]string{"blogname": "Site title", "blogdescription": "Tagline"}

// siteTextsList is the site texts as the plugin lists them: each key with
// its label, the main language's text and every other language's own
// text. The caller holds s.mu.
func (s *Site) siteTextsList() []any {
	main := s.mainID()
	texts := []any{}
	for _, option := range siteTextOptions {
		editions := map[string]any{}
		for _, e := range s.editions {
			if e.ID != main {
				editions[e.ID] = nullable(s.siteTexts[e.ID][option])
			}
		}
		texts = append(texts, map[string]any{"key": option, "label": siteTextLabels[option], "main": nullable(s.siteTexts[main][option]), "editions": editions})
	}
	return texts
}

func (s *Site) getSiteTexts(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return 200, map[string]any{"main_edition": s.mainID(), "texts": s.siteTextsList()}
}

// setSiteTexts is PUT /site-texts/{edition} with {"texts": {key: text}}.
// A bare object of keys is refused with a message that names the shape, as
// the plugin does; null or an empty text removes the language's own text.
func (s *Site) setSiteTexts(r *http.Request, c *call) (int, any) {
	edition := c.params[0]
	given, ok := c.body["texts"].(map[string]any)
	if !ok {
		message := `Send the texts inside "texts", as an object of keys and texts, such as {"texts": {"blogname": "Birkengarten"}}. Nothing was saved.`
		return apiError(400, "sitechorus_invalid_setting", message, map[string]any{
			"errors":   []any{map[string]any{"code": "sitechorus_invalid_setting", "field": "texts", "message": message}},
			"expected": map[string]any{"texts": map[string]any{"blogname": "Birkengarten"}},
		})
	}
	var problems []any
	texts := map[string]string{}
	for _, key := range sortedKeys(given) {
		value := given[key]
		text, isText := value.(string)
		switch {
		case siteTextLabels[key] == "":
			problems = append(problems, map[string]any{"code": "sitechorus_invalid_setting", "field": "texts." + key, "message": "This is not a site text. Use " + strings.Join(siteTextOptions, " or ") + "."})
		case value != nil && !isText:
			problems = append(problems, map[string]any{"code": "sitechorus_invalid_setting", "field": "texts." + key, "message": "Send the text as a string, or null to remove it."})
		default:
			texts[key] = text
		}
	}
	if len(problems) > 0 {
		return apiError(400, "sitechorus_invalid_setting", "Some site texts are not valid. Nothing was saved.", map[string]any{"errors": problems})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findEdition(edition) < 0 {
		return editionNotFound(edition)
	}
	if edition == s.mainID() {
		return apiError(409, "sitechorus_main_edition_site_texts", "The main language's site texts are the site's own. Change them under Settings, General.", map[string]any{"edition": edition})
	}
	var fields []string
	for _, option := range siteTextOptions {
		if text, ok := texts[option]; ok && s.siteTexts[edition][option] != text {
			fields = append(fields, option)
		}
	}
	before := s.siteTexts[edition]
	after := map[string]string{}
	for k, v := range before {
		after[k] = v
	}
	for _, option := range fields {
		if texts[option] == "" {
			delete(after, option)
		} else {
			after[option] = texts[option]
		}
	}
	s.siteTexts[edition] = after
	list := s.siteTextsList()
	if c.dryRun || len(fields) == 0 {
		s.siteTexts[edition] = before
	} else {
		s.logActivity(c, "site_texts_changed", fmt.Sprintf("Changed the site texts in %s: %s.", s.editionNameLocked(edition), strings.Join(fields, ", ")), nil, edition, map[string]any{"fields": fields})
	}
	return 200, map[string]any{"action": "update_site_texts", "dry_run": c.dryRun, "changed": len(fields) > 0, "texts": list, "fields": nonNil(fields), "edition": edition}
}

func (s *Site) placeSwitcher(r *http.Request, c *call) (int, any) {
	placement, _ := c.body["placement"].(string)
	if placement != "header" && placement != "menu" {
		return apiError(400, "sitechorus_invalid_parameter", `placement must be "header" or "menu".`, map[string]any{"params": map[string]any{"placement": "Use header or menu."}})
	}
	var menuID any
	if raw, ok := c.body["menu_id"]; ok && raw != nil {
		n, isNumber := raw.(float64)
		if placement != "menu" || !isNumber || n < 1 || n != float64(int(n)) {
			return apiError(400, "sitechorus_invalid_parameter", "menu_id is a menu ID and goes only with the placement menu.", map[string]any{"params": map[string]any{"menu_id": "Use a menu ID with placement menu."}})
		}
		menuID = int(n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := menuID.(int); ok && s.findMenu(id) == nil {
		return menuNotFound(strconv.Itoa(id))
	}
	report := map[string]any{"action": "place_switcher", "dry_run": c.dryRun, "changed": true, "placement": map[string]any{"placement": placement, "menu_id": menuID}}
	if c.dryRun {
		return 200, report
	}
	s.switcher = append(s.switcher, report["placement"].(map[string]any))
	s.logActivity(c, "switcher_placed", "Placed the language switcher in the "+placement+".", nil, "", map[string]any{"placement": placement, "menu_id": menuID})
	return 201, report
}

// sortedKeys is the keys of m in order.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
