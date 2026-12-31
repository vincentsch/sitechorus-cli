package fakesite

import (
	"fmt"
	"net/http"
	"sort"
	"time"
)

// The routes in this file are the SEO check, the import from Polylang and
// the export. The plugin has built all of them; an older plugin lacks them
// (WorkSEOCheckAndExport, WorkPolylangImport).

// polylangImport is an import from Polylang that runs over several polls.
type polylangImport struct {
	id       string
	status   string
	done     int
	polls    int
	fail     map[string]any
	problems []any
	at       time.Time
	finished *time.Time
}

// importReport is what the fixture site's Polylang data holds, in the
// shape of the plugin's preview report.
func importReport() map[string]any {
	return map[string]any{
		"source": "polylang", "polylang_active": true, "nothing_to_import": false,
		"languages": []any{
			map[string]any{"code": "en", "name": "English", "locale": "en_US", "address": "/", "main": true, "action": "reuse", "state": "live",
				"edition": map[string]any{"id": "en", "language": "en", "name": "English", "address": map[string]any{"mode": "root"}, "address_text": "/", "state": "live", "content_policy": "hide"}},
			map[string]any{"code": "de", "name": "Deutsch", "locale": "de_DE", "address": "/de/", "main": false, "action": "reuse", "state": "live",
				"edition": map[string]any{"id": "de", "language": "de", "name": "German", "address": map[string]any{"mode": "prefix", "prefix": "de"}, "address_text": "/de/", "state": "live", "content_policy": "hide"}},
		},
		"content": map[string]any{"types": []any{}, "totals": map[string]any{"posts": 96, "terms": 24, "groups": 48}},
		"menus":   []any{}, "strings": map[string]any{"site_texts": 2, "catalogue": 0, "site_texts_kept": 0, "catalogue_kept": 0},
		"media":           map[string]any{"texts": 0, "files": 0, "extra_files": 0},
		"stays_the_same":  []any{"Every page and post keeps its address and ID."},
		"changes":         []any{"Polylang will be switched off first. Its data stays."},
		"outside_changes": []any{}, "not_taken_over": []any{}, "skipped": []any{}, "blocking": []any{},
		"going_back": "To go back, deactivate SiteChorus and activate Polylang again.",
	}
}

const importTotal = 120

func importID(n int) string { return fmt.Sprintf("01JIMP%020d", n) }

// FailNextImport makes the next import from Polylang fail with this error
// once it runs.
func (s *Site) FailNextImport(code, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.importFail = map[string]any{"step": "content", "code": code, "message": message}
}

// ImportProblems makes the next import from Polylang finish with these
// verification problems, each a map with code, message and next_step, so
// it ends done_with_problems.
func (s *Site) ImportProblems(problems ...map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.importProblems = nil
	for _, p := range problems {
		s.importProblems = append(s.importProblems, p)
	}
}

// SetPolylangData says whether the site has Polylang data to import.
// Without it, POST /imports/polylang answers 404
// sitechorus_polylang_not_found.
func (s *Site) SetPolylangData(has bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noPolylang = !has
}

// polylangWaiting is discovery's features.polylang_data: the site has
// Polylang data and no import finished.
func (s *Site) polylangWaiting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.noPolylang && !s.importFinished
}

// view is the import as POST /imports/polylang and GET /imports/{id}
// answer it: the bare import object.
func (imp *polylangImport) view() map[string]any {
	var finished, report, errObj any
	if imp.finished != nil {
		finished = imp.finished.Format(time.RFC3339)
	}
	step := map[string]string{"queued": "prepare", "running": "content", "verifying": "verify"}[imp.status]
	if step == "" {
		step = "finish"
	}
	verification := map[string]any{"passed": nil, "problems": []any{}, "problem_count": 0}
	next := map[string]any{"text": "Wait until the import is done."}
	switch imp.status {
	case "done", "done_with_problems":
		report = importReport()
		problems := append([]any{}, imp.problems...)
		verification = map[string]any{"passed": len(problems) == 0, "problems": problems, "problem_count": len(problems)}
		next = map[string]any{"text": "Open your site and check a few pages in each language."}
		if len(problems) > 0 {
			next = map[string]any{"text": "Fix each problem the check found, then open your site and check a few pages in each language."}
		}
	case "failed":
		errObj = imp.fail
		step = fmt.Sprint(imp.fail["step"])
		next = map[string]any{"text": "Fix what the error names, then start the import again. Every step is safe to repeat."}
	}
	return map[string]any{
		"id": imp.id, "source": "polylang", "status": imp.status, "step": step,
		"started_at": imp.at.Format(time.RFC3339), "finished_at": finished,
		"started_by": map[string]any{"user_id": 1, "channel": "api"},
		"progress":   map[string]any{"done": imp.done, "total": importTotal},
		"counts":     map[string]any{"editions_created": 0, "groups_linked": imp.done / 2, "objects_assigned": imp.done},
		"report":     report, "skipped": []any{}, "verification": verification, "error": errObj, "next_step": next,
	}
}

func (s *Site) startImport(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	missing := s.noPolylang
	s.mu.Unlock()
	if missing {
		return apiError(404, "sitechorus_polylang_not_found", "This site has no Polylang data.", nil)
	}
	if c.dryRun {
		return 200, map[string]any{"dry_run": true, "report": importReport(), "summary": []string{
			"Polylang will be switched off first. Its data stays.",
			"Import 2 languages, 96 posts and 24 terms, and link 48 translation groups.",
			"Every page and post keeps its address and ID.",
		}}
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.importSeq++
	imp := &polylangImport{id: importID(s.importSeq), status: "queued", at: now, fail: s.importFail, problems: s.importProblems}
	s.importFail, s.importProblems = nil, nil
	s.imports[imp.id] = imp
	s.logActivity(c, "import_started", "Started an import from Polylang.", nil, "", map[string]any{"import": imp.id})
	return 202, imp.view()
}

// getImport answers an import and moves it on by half its work per poll:
// queued, then running, then done (or done_with_problems when
// ImportProblems was set), or failed when FailNextImport was set.
func (s *Site) getImport(r *http.Request, c *call) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	imp := s.imports[c.params[0]]
	if imp == nil {
		return apiError(404, "sitechorus_import_not_found", fmt.Sprintf("There is no import with the ID %q.", c.params[0]), map[string]any{"import": c.params[0]})
	}
	view := imp.view()
	if imp.status == "queued" || imp.status == "running" {
		imp.polls++
		imp.status = "running"
		switch {
		case imp.fail != nil && imp.polls >= 2:
			imp.status, imp.finished = "failed", &now
		default:
			imp.done = min(imp.polls*importTotal/2, importTotal)
			if imp.done == importTotal {
				imp.status, imp.finished = "done", &now
				if len(imp.problems) > 0 {
					imp.status = "done_with_problems"
				}
				s.importFinished = true
			}
		}
	}
	return 200, view
}

// export is GET /export, as docs/export-schema.json and the plugin's
// Export describe it: the languages with their stored fields, the groups,
// where their members came from, what is left out of languages and
// markets, the equivalents, the menu versions, the image texts, the theme
// and plugin texts, the site texts and the settings. The caller needs
// manage.
func (s *Site) export(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	editions := []any{}
	for _, id := range s.orderedIDs() {
		e := s.editions[s.findEdition(id)]
		var m any
		if e.Market != nil {
			m = e.Market
		}
		editions = append(editions, map[string]any{
			"id": e.ID, "main": e.Main, "language": e.Language, "locale": e.Locale, "fallback_locale": e.FallbackLocale,
			"name": e.Name, "native_name": e.NativeName, "direction": e.Direction, "address": e.Address,
			"fallback_edition": e.FallbackEdition, "state": e.State, "flag": e.Flag, "market": m,
			"content_policy": e.ContentPolicy, "update_rule": e.UpdateRule, "order": e.Order, "previous_addresses": []any{},
		})
	}
	member := func(o *object) map[string]any {
		out := map[string]any{"kind": o.Kind, "id": o.ID, "edition": o.Edition, "role": nullable(o.Role), "type": o.Type}
		for k, v := range s.exportFinder(r, o) {
			out[k] = v
		}
		return out
	}
	groups := map[string][]any{}
	provenance, notInMarket, marketOnly, equivalents := []any{}, []any{}, []any{}, []any{}
	for _, o := range s.sortedObjects() {
		if o.Group != "" {
			groups[o.Group] = append(groups[o.Group], member(o))
		}
		if o.SourceID != 0 || o.Origin != "" {
			var source, origin any
			if o.SourceID != 0 {
				source = o.SourceID
			}
			if name, ok := originName(o.Origin).(string); ok {
				origin = name
			}
			provenance = append(provenance, map[string]any{"kind": o.Kind, "id": o.ID, "source_id": source, "origin": origin})
		}
		if len(o.LeftOut) > 0 {
			entry := map[string]any{"kind": o.Kind, "id": o.ID, "type": o.Type}
			for k, v := range s.exportFinder(r, o) {
				entry[k] = v
			}
			var out []string
			for _, id := range s.orderedIDs() {
				if o.LeftOut[id] {
					out = append(out, id)
				}
			}
			entry["editions"] = out
			notInMarket = append(notInMarket, entry)
		}
		if o.Role == "market_only" {
			marketOnly = append(marketOnly, member(o))
		}
		if o.Kind == "post" && len(o.Equivalents) > 0 {
			entry := map[string]any{"kind": o.Kind, "id": o.ID, "type": o.Type}
			for k, v := range s.exportFinder(r, o) {
				entry[k] = v
			}
			byLanguage := &orderedObject{}
			for _, id := range s.orderedIDs() {
				if target := s.findObject("post", o.Equivalents[id]); target != nil {
					found := map[string]any{"id": target.ID, "type": target.Type}
					for k, v := range s.exportFinder(r, target) {
						found[k] = v
					}
					byLanguage.set(id, found)
				}
			}
			entry["equivalents"] = byLanguage
			equivalents = append(equivalents, entry)
		}
	}
	var ids []string
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	list := []any{}
	for _, id := range ids {
		list = append(list, map[string]any{"id": id, "members": groups[id]})
	}
	return 200, map[string]any{
		"format": "sitechorus.export.v1", "exported_at": s.offsetNow().Format(time.RFC3339), "site": s.baseURL(r) + "/",
		"plugin_version": s.pluginVersion(), "editions": editions, "groups": list, "provenance": provenance,
		"left_untranslated": []any{}, "not_in_market": notInMarket, "market_only": marketOnly, "equivalents": equivalents,
		"menus": s.exportMenus(), "media": s.exportMedia(r), "strings": s.exportStrings(), "site_texts": s.exportSiteTexts(),
		"settings": s.exportSettings(),
	}
}

// exportFinder is what finds a post or term on another site: its GUID,
// its path and its status.
func (s *Site) exportFinder(r *http.Request, o *object) map[string]any {
	if o.Kind == "term" {
		return map[string]any{"guid": nil, "path": o.slug(), "status": nil}
	}
	status := o.PostStatus
	if o.Trashed {
		status = "trash"
	}
	return map[string]any{"guid": fmt.Sprintf("%s/?p=%d", s.baseURL(r), o.ID), "path": o.slug(), "status": status}
}

// exportMenus are the menus with a version in another language. The
// caller holds s.mu.
func (s *Site) exportMenus() []any {
	out := []any{}
	for _, m := range s.menus {
		if m.of != 0 {
			continue
		}
		versions := &orderedObject{}
		for _, v := range s.menus {
			if v.of == m.id {
				versions.set(v.edition, map[string]any{"id": v.id, "slug": slugOf(v.name), "name": v.name})
			}
		}
		if len(versions.keys) > 0 {
			out = append(out, map[string]any{"id": m.id, "slug": slugOf(m.name), "name": m.name, "versions": versions})
		}
	}
	return out
}

// exportMedia are the images with texts or versions in other languages.
// The caller holds s.mu.
func (s *Site) exportMedia(r *http.Request) []any {
	out := []any{}
	for _, m := range s.images {
		if len(m.texts) == 0 && len(m.versions) == 0 {
			continue
		}
		texts, versions := map[string]any{}, map[string]any{}
		for edition, fields := range m.texts {
			if len(fields) > 0 {
				texts[edition] = fields
			}
		}
		for edition, id := range m.versions {
			if v := s.findImage(id); v != nil {
				versions[edition] = map[string]any{"id": v.id, "guid": fmt.Sprintf("%s/?attachment_id=%d", s.baseURL(r), v.id), "file": v.file}
			}
		}
		out = append(out, map[string]any{"id": m.id, "guid": fmt.Sprintf("%s/?attachment_id=%d", s.baseURL(r), m.id), "file": m.file, "texts": texts, "versions": versions})
	}
	return out
}

// exportStrings are the theme and plugin texts with a translation. The
// caller holds s.mu.
func (s *Site) exportStrings() []any {
	out := []any{}
	for _, str := range s.strings {
		if len(str.translations) == 0 {
			continue
		}
		translations := map[string]any{}
		for edition, forms := range str.translations {
			var text any = forms[0]
			if str.plural != "" {
				text = forms
			}
			translations[edition] = map[string]any{"text": text, "origin": "person", "updated_at": s.offsetNow().Format(time.RFC3339)}
		}
		kind, _ := str.source["kind"].(string)
		slug, _ := str.source["slug"].(string)
		out = append(out, map[string]any{"domain": str.domain, "context": nullable(str.context), "original": str.text, "plural": nullable(str.plural),
			"source_kind": kind, "source_slug": slug, "translations": translations})
	}
	return out
}

// exportSiteTexts are the site's texts in the languages other than the
// main one. The caller holds s.mu.
func (s *Site) exportSiteTexts() map[string]any {
	out := map[string]any{}
	main := s.mainID()
	for edition, texts := range s.siteTexts {
		if edition != main && len(texts) > 0 {
			out[edition] = texts
		}
	}
	return out
}

// exportSettings are the settings as the export keeps them. The caller
// holds s.mu.
func (s *Site) exportSettings() map[string]any {
	st := s.settings
	data := st.data()
	keep := func(v string) string {
		if v == "" {
			return "1_year"
		}
		return v
	}
	// Every glossary entry has its term, translations and note, an empty
	// note too.
	glossary := []any{}
	for _, entry := range st.Glossary {
		note, _ := entry["note"].(string)
		translations := entry["translations"]
		if translations == nil {
			translations = map[string]any{}
		}
		glossary = append(glossary, map[string]any{"term": entry["term"], "translations": translations, "note": note})
	}
	return map[string]any{
		"translatable_post_types":            data["translatable_post_types"],
		"translatable_taxonomies":            data["translatable_taxonomies"],
		"untranslated_post_types":            data["untranslated_post_types"],
		"untranslated_taxonomies":            data["untranslated_taxonomies"],
		"translatable_meta_keys":             data["translatable_meta_keys"],
		"copied_meta_keys":                   data["copied_meta_keys"],
		"ignored_meta_keys":                  data["ignored_meta_keys"],
		"glossary":                           glossary,
		"translation_notes":                  data["translation_notes"],
		"bases":                              data["bases"],
		"bases_previous":                     data["bases_previous"],
		"x_default":                          data["x_default"],
		"suggestion":                         data["suggestion"],
		"setup":                              data["setup"],
		"roles":                              data["roles"],
		"run_paid_jobs_without_confirmation": data["run_paid_jobs_without_confirmation"] == true,
		"keep_activity":                      keep(st.KeepActivity),
		"keep_old_change_records":            keep(st.KeepOldChangeRecords),
		"delete_data_on_uninstall":           st.DeleteData,
		"indexnow":                           st.IndexNow,
		"market_page_post_types":             data["market_page_post_types"],
		"market_page_taxonomies":             data["market_page_taxonomies"],
	}
}

// offsetNow is the fake's clock for callers that hold s.mu.
func (s *Site) offsetNow() time.Time {
	base := time.Now()
	if s.opts.Now != nil {
		base = s.opts.Now()
	}
	return base.Add(s.offset).UTC()
}
