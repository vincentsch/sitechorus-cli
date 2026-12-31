package fakesite

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// settings is the plugin's settings document as the fake keeps it. A nil
// type list means the default: every public type.
type settings struct {
	DeleteData bool
	PostTypes  []string
	Taxonomies []string
	Glossary   []map[string]any
	Notes      map[string]map[string]any
	MetaKeys   []string
	// Bases holds each language's address words, by edition; Previous the
	// words they replaced, newest first.
	Bases    map[string]map[string]any
	Previous map[string]map[string]any
	// MainFront is the fixed words at the start of the permalink
	// structure, which bases_main.front lists; empty for a structure that
	// starts with a tag, such as Post name.
	MainFront string
	// IndexNow is whether search engines are told about new and changed
	// pages through IndexNow (indexnow.enabled); off by default.
	IndexNow bool
	// KeepActivity and KeepOldChangeRecords are how long activity entries
	// and the change records of older versions are kept; both 1_year by
	// default, and "" on a plugin before these settings.
	KeepActivity, KeepOldChangeRecords string
	// MarketPagePostTypes and MarketPageTaxonomies are the kinds of pages
	// and archives market languages show as market pages; empty by
	// default, so no page is a market page until a kind is chosen.
	MarketPagePostTypes, MarketPageTaxonomies []string
	// Newer holds settings of a newer plugin, added with AddSetting.
	Newer map[string]any
}

// AddSetting makes the site know a setting the vendored plugin version does
// not have yet, like a newer plugin, with its current value.
func (s *Site) AddSetting(name string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	newer := map[string]any{name: value}
	for k, v := range s.settings.Newer {
		newer[k] = v
	}
	s.settings.Newer = newer
}

// SetPermalinkFront sets the fixed words at the start of the site's
// permalink structure; "" is a structure that starts with a tag, such as
// Post name, where the plugin ignores every language's front.
func (s *Site) SetPermalinkFront(front string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.MainFront = front
}

// seedSettings is the fixture site's settings: the default types, one
// glossary term and German translation notes. The settings the CLI has no
// command of its own for keep their defaults; settings set changes them
// like any other. keep says whether the plugin keeps records for a chosen
// time (keep_activity and keep_old_change_records).
func seedSettings(runPaid, keep bool) settings {
	st := settings{
		Glossary:  []map[string]any{{"term": "raised bed", "translations": map[string]any{"de": "Hochbeet"}, "note": "Garden term."}},
		Notes:     map[string]map[string]any{"de": {"form_of_address": "informal", "instructions": "Keep product names in English.", "measurements": "original_first", "local_facts": "explain"}},
		MetaKeys:  []string{},
		Bases:     map[string]map[string]any{},
		Previous:  map[string]map[string]any{},
		MainFront: "blog",
		Newer: map[string]any{
			"copied_meta_keys":        []any{},
			"ignored_meta_keys":       []any{},
			"untranslated_post_types": []any{},
			"untranslated_taxonomies": []any{},
			"roles": map[string]any{
				"administrator": map[string]any{"translate": true, "manage": true},
				"editor":        map[string]any{"translate": true, "manage": false},
			},
			"run_paid_jobs_without_confirmation": runPaid,
			"x_default":                          nil,
			"suggestion":                         map[string]any{"enabled": false, "position": "bottom", "home_when_missing": false, "texts": map[string]any{}},
			"setup":                              map[string]any{"translate_by_hand": false, "switcher_placed": false},
			"sources":                            map[string]any{},
		},
	}
	if keep {
		st.KeepActivity, st.KeepOldChangeRecords = "1_year", "1_year"
	}
	return st
}

// How long records may be kept, as the plugin's settings take it.
var (
	keepActivityChoices      = []string{"90_days", "1_year", "2_years", "forever"}
	keepChangeRecordsChoices = []string{"3_months", "1_year", "forever"}
)

// keepFor reads how long a kind of record is kept: one of choices, or a
// problem with the plugin's sentence.
func (k *settingsCheck) keepFor(field string, v any, choices []string, what string) (string, bool) {
	if value, ok := v.(string); ok && containsText(choices, value) {
		return value, true
	}
	k.problem(field, fmt.Sprintf("Choose how long %s kept: one of %s.", what, strings.Join(choices, ", ")))
	return "", false
}

// Public types of the fixture site, the default when a type list is null.
var (
	publicPostTypes  = []string{"post", "page"}
	publicTaxonomies = []string{"category", "post_tag"}
	// Types the plugin never translates.
	excludedPostTypes  = map[string]bool{"attachment": true, "revision": true, "nav_menu_item": true, "wp_block": true}
	excludedTaxonomies = map[string]bool{"nav_menu": true, "link_category": true, "post_format": true}
	typeName           = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
)

const (
	glossaryLimit     = 500
	textLimit         = 500
	instructionsLimit = 1000
	readersLimit      = 60
	baseLimit         = 100
)

// The reader choices of a translation note, the default first.
var (
	measurementChoices = []string{"original_first", "readers_first", "as_written"}
	localFactChoices   = []string{"explain", "keep"}
)

// readersEverywhere is where the readers live when a note names no place:
// the fixture languages' tags name no region, so their default is
// everywhere.
const readersEverywhere = "everywhere"

// translatorLines are the English lines the plugin gives every source for
// a language's note, in its words (TranslationNotes::lines): the form of
// address when the site chose one, the readers, the market's units,
// measurements, facts that hold in one country, numbers and dates, and the
// site's instructions. m is the language's own market details, nil for a
// plain language: its readers then live in the market's country unless
// the note names a place, and converted measurements name its units.
func translatorLines(note map[string]any, m *market) []string {
	lines := []string{}
	if form, _ := note["form_of_address"].(string); form == "formal" || form == "informal" {
		lines = append(lines, "Address the reader in the "+form+" form.")
	}
	// The fixture's languages have plain tags, so without market details
	// their readers default to everywhere.
	readers, _ := note["readers"].(string)
	if readers = strings.TrimSpace(readers); readers == "" && m != nil {
		readers = countryNames[m.Country]
	}
	if readers == "" || readers == readersEverywhere {
		lines = append(lines, "The readers live in many countries, so do not assume they live where the original was written.")
	} else {
		lines = append(lines, "The readers live in this country or region: "+strings.TrimRight(readers, ".")+".")
	}
	const never = "Never convert doses of medicine, lab values or nutrient amounts unless the site's instructions ask for it."
	if note["measurements"] != "as_written" && m != nil {
		units := "metric"
		if m.Units == "imperial" {
			units = "imperial"
		}
		lines = append(lines, "The readers use "+units+" units.")
	}
	switch note["measurements"] {
	case "as_written":
		lines = append(lines, "Keep every measurement and unit exactly as the original writes it.")
	case "readers_first":
		lines = append(lines, `Give measurements in the units the readers usually use, with the original's value in brackets, for example "3.1 miles (5 km)".`, never)
	default:
		lines = append(lines, `Keep the original's measurements, and where the readers usually use other units, add the converted value in brackets, for example "5 km (3.1 miles)".`, never)
	}
	if note["local_facts"] == "keep" {
		lines = append(lines, "Translate facts that hold only in one country as the original states them, without adding hints.")
	} else {
		lines = append(lines, "When the original states something that holds only in one country, such as a law, health insurance, a public office, a phone number or a price, say which country it applies to, and where it helps, add one short hint for readers elsewhere.")
	}
	lines = append(lines, "Write numbers, dates and times the way readers of the target language write them.")
	if text, _ := note["instructions"].(string); strings.TrimSpace(text) != "" {
		lines = append(lines, "Instructions from the site: "+strings.TrimSpace(text))
	}
	return lines
}

// mainBases are the main language's words that each key of bases
// translates. The fixture's permalink structure starts with front, "blog"
// unless a test changes it; an empty front is an empty list.
func mainBases(front string) map[string]any {
	fronts := []any{}
	if front != "" {
		fronts = append(fronts, front)
	}
	return map[string]any{
		"taxonomies": map[string]any{"category": []any{"category"}, "post_tag": []any{"tag"}},
		"author":     []any{"author"}, "search": []any{"search"}, "page": []any{"page"}, "front": fronts,
	}
}

// data is the settings as GET /settings answers them.
func (st settings) data() map[string]any {
	list := func(v []string) any {
		if v == nil {
			return nil
		}
		return append([]string{}, v...)
	}
	effective := func(v, def []string) []string {
		if v == nil {
			return append([]string{}, def...)
		}
		return append([]string{}, v...)
	}
	glossary := []any{}
	for _, entry := range st.Glossary {
		glossary = append(glossary, entry)
	}
	notes := map[string]any{}
	for id, note := range st.Notes {
		notes[id] = note
	}
	bases, previous := map[string]any{}, map[string]any{}
	for id, entry := range st.Bases {
		bases[id] = entry
	}
	for id, entry := range st.Previous {
		previous[id] = entry
	}
	out := map[string]any{
		"delete_data_on_uninstall": st.DeleteData,
		"translatable_post_types":  list(st.PostTypes),
		"translatable_taxonomies":  list(st.Taxonomies),
		"glossary":                 glossary,
		"translation_notes":        notes,
		"translatable_meta_keys":   append([]string{}, st.MetaKeys...),
		"translated_now": map[string]any{
			"post_types": effective(st.PostTypes, publicPostTypes),
			"taxonomies": effective(st.Taxonomies, publicTaxonomies),
		},
		// What a translation of a type does not get; the fixture site has
		// no WooCommerce, whose products are the only types with a note.
		"type_notes":             map[string]any{"post_types": map[string]any{}, "taxonomies": map[string]any{}},
		"market_page_post_types": append([]string{}, st.MarketPagePostTypes...),
		"market_page_taxonomies": append([]string{}, st.MarketPageTaxonomies...),
		"bases":                  bases,
		"bases_active":           true,
		"bases_previous":         previous,
		"bases_main":             mainBases(st.MainFront),
		// Read-only: the rules the theme's and plugins' wpml-config.xml
		// files set; the fixture site has none.
		"rule_sources": map[string]any{"meta_keys": map[string]any{}, "post_types": map[string]any{}, "taxonomies": map[string]any{}, "options": map[string]any{}},
	}
	if st.KeepActivity != "" {
		out["keep_activity"], out["keep_old_change_records"] = st.KeepActivity, st.KeepOldChangeRecords
	}
	for name, value := range st.Newer {
		out[name] = value
	}
	return out
}

// settingsData is the settings as answers show them: data, and on a
// plugin with IndexNow the read-only indexnow state, whose key file only
// a caller who may manage the site sees. The caller holds s.mu.
func (s *Site) settingsData(r *http.Request, c *call, st settings) map[string]any {
	out := st.data()
	if s.has(WorkIndexNow) {
		view := s.indexNowView(r, st.IndexNow)
		if c == nil || !c.caller.has("manage") {
			view["key_url"] = nil
		}
		out["indexnow"] = view
	}
	return out
}

func (s *Site) getSettings(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return 200, s.settingsData(r, c, s.settings)
}

// settingsCheck collects the problems of the fields every translation
// source receives, so one answer names all of them, as the plugin does.
type settingsCheck struct {
	editions map[string]bool
	problems []map[string]any
}

func (k *settingsCheck) problem(field, message string) {
	k.problems = append(k.problems, map[string]any{"code": "sitechorus_invalid_setting", "field": field, "message": message})
}

func (k *settingsCheck) text(field string, v any, limit int) (string, bool) {
	s, ok := v.(string)
	switch {
	case !ok:
		k.problem(field, "This value must be text.")
	case strings.TrimSpace(s) == "":
		k.problem(field, "This value cannot be empty.")
	case utf8.RuneCountInString(s) > limit:
		k.problem(field, fmt.Sprintf("This text can have at most %d characters.", limit))
	default:
		return s, true
	}
	return "", false
}

func (k *settingsCheck) glossary(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		k.problem("glossary", "The glossary must be a list of terms.")
		return nil
	}
	if len(list) > glossaryLimit {
		k.problem("glossary", fmt.Sprintf("The glossary can have at most %d terms.", glossaryLimit))
		return nil
	}
	out := []map[string]any{}
	seen := map[string]bool{}
	for i, raw := range list {
		field := fmt.Sprintf("glossary[%d]", i)
		entry, ok := raw.(map[string]any)
		if !ok {
			k.problem(field, "Each glossary entry must be an object with a term.")
			continue
		}
		clean := map[string]any{"translations": map[string]any{}}
		if term, ok := k.text(field+".term", entry["term"], textLimit); ok {
			if seen[strings.ToLower(term)] {
				k.problem(field+".term", fmt.Sprintf("The glossary lists %q twice.", term))
			}
			seen[strings.ToLower(term)] = true
			clean["term"] = term
		}
		for key, value := range entry {
			switch key {
			case "term":
			case "translations":
				texts, ok := value.(map[string]any)
				if !ok {
					k.problem(field+".translations", "Glossary translations must be an object with one text per language ID.")
					continue
				}
				kept := map[string]any{}
				for edition, text := range texts {
					at := field + ".translations." + edition
					if !k.editions[edition] {
						k.problem(at, fmt.Sprintf("There is no language with the ID %q.", edition))
						continue
					}
					if s, isText := text.(string); isText && s == "" {
						continue
					}
					if s, ok := k.text(at, text, textLimit); ok {
						kept[edition] = s
					}
				}
				clean["translations"] = kept
			case "note":
				if s, isText := value.(string); isText && s == "" {
					continue
				}
				if s, ok := k.text(field+".note", value, textLimit); ok {
					clean["note"] = s
				}
			default:
				k.problem(field+"."+key, fmt.Sprintf("Glossary entries have no field called %q.", key))
			}
		}
		out = append(out, clean)
	}
	return out
}

func (k *settingsCheck) notes(v any) map[string]map[string]any {
	object, ok := v.(map[string]any)
	if !ok {
		k.problem("translation_notes", "The translation notes must be an object with one entry per language ID.")
		return nil
	}
	out := map[string]map[string]any{}
	for edition, raw := range object {
		field := "translation_notes." + edition
		if !k.editions[edition] {
			k.problem(field, fmt.Sprintf("There is no language with the ID %q.", edition))
			continue
		}
		entry, ok := raw.(map[string]any)
		if !ok {
			k.problem(field, `Each translation note must be an object with "form_of_address" and "instructions".`)
			continue
		}
		note := map[string]any{"form_of_address": "default", "instructions": "", "measurements": measurementChoices[0], "local_facts": localFactChoices[0]}
		for key, value := range entry {
			switch key {
			case "readers":
				// Absent or null is the language's default, which is stored
				// as absent; so is naming the default.
				place, isText := value.(string)
				place = strings.TrimSpace(place)
				switch {
				case value == nil:
				case !isText || place == "":
					k.problem(field+".readers", "Name the country or region where the readers live.")
				case utf8.RuneCountInString(place) > readersLimit:
					k.problem(field+".readers", fmt.Sprintf("Where the readers live can have at most %d characters.", readersLimit))
				case place != readersEverywhere:
					note[key] = place
				}
			case "measurements":
				if choice, _ := value.(string); containsText(measurementChoices, choice) {
					note[key] = choice
				} else {
					k.problem(field+".measurements", `Measurements are "original_first", "readers_first" or "as_written".`)
				}
			case "local_facts":
				if choice, _ := value.(string); containsText(localFactChoices, choice) {
					note[key] = choice
				} else {
					k.problem(field+".local_facts", `Facts that hold in one country are "explain" or "keep".`)
				}
			case "form_of_address":
				if form, _ := value.(string); form == "default" || form == "formal" || form == "informal" {
					note[key] = form
				} else {
					k.problem(field+".form_of_address", `The form of address must be "default", "formal" or "informal".`)
				}
			case "instructions":
				text, isText := value.(string)
				switch {
				case !isText:
					k.problem(field+".instructions", "The instructions must be text.")
				case utf8.RuneCountInString(text) > instructionsLimit:
					k.problem(field+".instructions", fmt.Sprintf("The instructions can have at most %d characters.", instructionsLimit))
				default:
					note[key] = text
				}
			default:
				k.problem(field+"."+key, fmt.Sprintf("Translation notes have no field called %q.", key))
			}
		}
		// An entry with only defaults is dropped.
		if note["form_of_address"] != "default" || note["instructions"] != "" || note["readers"] != nil ||
			note["measurements"] != measurementChoices[0] || note["local_facts"] != localFactChoices[0] {
			out[edition] = note
		}
	}
	return out
}

// baseWord is one address word as bases takes it: lowercase slug
// segments, slashes allowed between them.
var baseWord = regexp.MustCompile(`^[a-z0-9-]+(/[a-z0-9-]+)*$`)

// reservedBases are words WordPress keeps for itself.
var reservedBases = map[string]bool{"feed": true, "page": true, "embed": true, "comments": true, "trackback": true, "xmlrpc": true}

// bases reads a change of the address words: it replaces the whole entry
// of each language it names, and null or an empty object removes it.
// Words a change replaces go to the front of previous. The caller holds
// s.mu.
func (k *settingsCheck) bases(v any, current, previous map[string]map[string]any, mainID string) (map[string]map[string]any, map[string]map[string]any) {
	object, ok := v.(map[string]any)
	if !ok {
		k.problem("bases", "The address words must be an object with one entry per language ID.")
		return current, previous
	}
	out, earlier := map[string]map[string]any{}, map[string]map[string]any{}
	for id, entry := range current {
		out[id] = entry
	}
	for id, entry := range previous {
		earlier[id] = entry
	}
	word := func(field string, raw any) (string, bool) {
		text, isText := raw.(string)
		first := strings.SplitN(text, "/", 2)[0]
		switch {
		case !isText:
			k.problem(field, "An address word must be text.")
		case text == "":
			return "", false
		case len(text) > baseLimit || !baseWord.MatchString(text):
			k.problem(field, fmt.Sprintf("Use lowercase words of letters, digits and hyphens, joined by slashes, at most %d characters.", baseLimit))
		case reservedBases[first] || strings.HasPrefix(first, "wp-") || k.editions[first]:
			k.problem(field, fmt.Sprintf("%q is a word WordPress or a language address uses already.", first))
		default:
			return text, true
		}
		return "", false
	}
	for id, raw := range object {
		field := "bases." + id
		switch {
		case !k.editions[id]:
			k.problem(field, fmt.Sprintf("There is no language with the ID %q.", id))
			continue
		case id == mainID:
			k.problem(field, "The main language uses WordPress's own permalink settings.")
			continue
		}
		entry, isObject := raw.(map[string]any)
		if raw != nil && !isObject {
			k.problem(field, "Each language's address words must be an object.")
			continue
		}
		clean := map[string]any{}
		for key, value := range entry {
			switch key {
			case "author", "search", "page", "front":
				if text, ok := word(field+"."+key, value); ok {
					clean[key] = text
				}
			case "taxonomies", "post_types":
				words, isMap := value.(map[string]any)
				if !isMap {
					k.problem(field+"."+key, "Give one word per type.")
					continue
				}
				kept := map[string]any{}
				for name, w := range words {
					if text, ok := word(field+"."+key+"."+name, w); ok {
						kept[name] = text
					}
				}
				if len(kept) > 0 {
					clean[key] = kept
				}
			default:
				k.problem(field+"."+key, fmt.Sprintf("Address words have no field called %q.", key))
			}
		}
		earlier[id] = previousWords(out[id], clean, earlier[id])
		if len(earlier[id]) == 0 {
			delete(earlier, id)
		}
		if len(clean) == 0 {
			delete(out, id)
		} else {
			out[id] = clean
		}
	}
	return out, earlier
}

// previousWords keeps the words a change replaces, newest first, at most
// five per word.
func previousWords(old, now, previous map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range previous {
		out[key] = value
	}
	for _, key := range []string{"author", "search", "page", "front"} {
		list, _ := out[key].([]any)
		if was, _ := old[key].(string); was != "" && was != now[key] {
			list = append([]any{was}, list...)
		}
		// A word the language uses again is no longer an earlier one.
		kept := []any{}
		for _, word := range list {
			if word != now[key] && len(kept) < 5 {
				kept = append(kept, word)
			}
		}
		if len(kept) > 0 {
			out[key] = kept
		} else {
			delete(out, key)
		}
	}
	return out
}

func (k *settingsCheck) metaKeys(v any) []string {
	list, ok := v.([]any)
	if !ok {
		k.problem("translatable_meta_keys", "The custom fields to translate must be a list of field names.")
		return nil
	}
	out := []string{}
	for i, raw := range list {
		field := fmt.Sprintf("translatable_meta_keys[%d]", i)
		key, isText := raw.(string)
		if !isText || key == "" || len(key) > 255 {
			k.problem(field, "A custom field name must be text of 1 to 255 characters.")
			continue
		}
		for _, prefix := range []string{"_sitechorus_", "_wp_", "_edit_"} {
			if strings.HasPrefix(key, prefix) {
				k.problem(field, fmt.Sprintf("The custom field %q belongs to WordPress or SiteChorus and cannot be translated.", key))
			}
		}
		out = append(out, key)
	}
	return out
}

// settingRefusal refuses one setting with a 400 answer.
type settingRefusal struct {
	code, message string
	details       map[string]any
}

func invalidSetting(field string) *settingRefusal {
	return &settingRefusal{"sitechorus_invalid_setting", fmt.Sprintf("The value for %q is not valid.", field), map[string]any{"field": field}}
}

// typeList reads a list of post type or taxonomy names; nil is the default.
func typeList(field string, v any, excluded map[string]bool) ([]string, *settingRefusal) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	invalid := invalidSetting(field)
	if !ok {
		return nil, invalid
	}
	out := []string{}
	var refused []string
	seen := map[string]bool{}
	for _, raw := range list {
		name, isText := raw.(string)
		if !isText || !typeName.MatchString(name) {
			return nil, invalid
		}
		if excluded[name] {
			refused = append(refused, name)
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if len(refused) > 0 {
		return nil, &settingRefusal{"sitechorus_type_not_translatable",
			fmt.Sprintf("These types can never be translated: %s. Media files are shared by every language.", strings.Join(refused, ", ")),
			map[string]any{"field": field, "types": refused}}
	}
	return out, nil
}

func (s *Site) updateSettings(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	check := &settingsCheck{editions: map[string]bool{}}
	for _, e := range s.editions {
		check.editions[e.ID] = true
	}
	before := s.settings
	after := before
	fields := make([]string, 0, len(c.body))
	for field := range c.body {
		if field != "dry_run" {
			fields = append(fields, field)
		}
	}
	sort.Strings(fields)
	for _, field := range fields {
		value := c.body[field]
		var refusal *settingRefusal
		switch field {
		case "delete_data_on_uninstall":
			on, ok := value.(bool)
			if !ok {
				refusal = invalidSetting(field)
			}
			after.DeleteData = on
		case "translatable_post_types":
			after.PostTypes, refusal = typeList(field, value, excludedPostTypes)
		case "translatable_taxonomies":
			after.Taxonomies, refusal = typeList(field, value, excludedTaxonomies)
		case "market_page_post_types", "market_page_taxonomies":
			var list []string
			excluded := excludedPostTypes
			if field == "market_page_taxonomies" {
				excluded = excludedTaxonomies
			}
			list, refusal = typeList(field, value, excluded)
			if refusal != nil && refusal.code == "sitechorus_type_not_translatable" {
				// Only translatable, public types can be market pages, and
				// naming another is refused at the field itself.
				refusal = invalidSetting(field)
			}
			if list == nil {
				list = []string{}
			}
			if field == "market_page_post_types" {
				after.MarketPagePostTypes = list
			} else {
				after.MarketPageTaxonomies = list
			}
		case "glossary":
			after.Glossary = check.glossary(value)
		case "translation_notes":
			after.Notes = check.notes(value)
		case "translatable_meta_keys":
			after.MetaKeys = check.metaKeys(value)
		case "bases":
			after.Bases, after.Previous = check.bases(value, before.Bases, before.Previous, s.mainID())
		case "x_default":
			if id, ok := check.xDefault(value); ok {
				after.Newer = withNewer(after.Newer, field, id)
			}
		case "keep_activity", "keep_old_change_records":
			if !s.has(WorkDeepL) {
				refusal = &settingRefusal{"sitechorus_unknown_field", fmt.Sprintf("The settings have no field called %q.", field), map[string]any{"field": field}}
				break
			}
			if field == "keep_activity" {
				if value, ok := check.keepFor(field, value, keepActivityChoices, "activity is"); ok {
					after.KeepActivity = value
				}
			} else if value, ok := check.keepFor(field, value, keepChangeRecordsChoices, "old change records are"); ok {
				after.KeepOldChangeRecords = value
			}
		case "indexnow":
			if !s.has(WorkIndexNow) {
				refusal = &settingRefusal{"sitechorus_unknown_field", fmt.Sprintf("The settings have no field called %q.", field), map[string]any{"field": field}}
				break
			}
			if on, ok := check.indexNow(value); ok {
				after.IndexNow = on
			}
		case "roles", "suggestion", "setup":
			// A change names only the parts it changes; the others stay
			// as they are.
			current, _ := before.Newer[field].(map[string]any)
			named, ok := value.(map[string]any)
			if !ok || current == nil {
				after.Newer = withNewer(after.Newer, field, value)
				continue
			}
			after.Newer = withNewer(after.Newer, field, mergeNamed(current, named, field == "roles"))
		default:
			if _, newer := before.Newer[field]; newer {
				after.Newer = withNewer(after.Newer, field, value)
				continue
			}
			refusal = &settingRefusal{"sitechorus_unknown_field", fmt.Sprintf("The settings have no field called %q.", field), map[string]any{"field": field}}
		}
		if refusal != nil {
			return apiError(400, refusal.code, refusal.message, refusal.details)
		}
	}
	if len(check.problems) > 0 {
		problems := make([]any, len(check.problems))
		for i, p := range check.problems {
			problems[i] = p
		}
		return apiError(400, "sitechorus_invalid_setting", check.problems[0]["message"].(string), map[string]any{"errors": problems})
	}
	old, now := asPlain(before.data()), asPlain(after.data())
	old["indexnow"], now["indexnow"] = before.IndexNow, after.IndexNow
	changed := []string{}
	for _, field := range settingFields(before) {
		a, _ := json.Marshal(old[field])
		b, _ := json.Marshal(now[field])
		if string(a) != string(b) {
			changed = append(changed, field)
		}
	}
	if !c.dryRun && len(changed) > 0 {
		s.offerAgain(before, after)
		s.settings = after
		s.logActivity(c, "settings_changed", changeSentence(changed, before, after), nil, "", map[string]any{"fields": changed})
		if before.IndexNow != after.IndexNow {
			s.indexNowTurned(after.IndexNow)
		}
	}
	notesChanged := s.notesChanged(before, after)
	answer := map[string]any{"action": "update_settings", "dry_run": c.dryRun, "changed": len(changed) > 0, "fields": changed,
		"notes_changed": notesChanged, "settings": s.settingsData(r, c, after)}
	if s.has(WorkIndexNow) {
		_, namesXDefault := c.body["x_default"]
		summary := s.settingsSummary(changed, before, after, namesXDefault, c.dryRun)
		if containsText(changed, "glossary") || containsText(changed, "translation_notes") {
			// What the change leads to follows the sentence about the
			// change itself.
			summary = append(summary[:1], append([]string{s.instructionSentence(notesChanged, c.dryRun)}, summary[1:]...)...)
		}
		answer["summary"] = summary
	}
	return 200, answer
}

// settingOrder is the order in which the plugin reports changed settings
// (Settings::to_array).
var settingOrder = []string{
	"delete_data_on_uninstall", "translatable_post_types", "translatable_taxonomies", "glossary", "translation_notes",
	"translatable_meta_keys", "run_paid_jobs_without_confirmation", "sources", "bases", "x_default", "suggestion", "setup",
	"copied_meta_keys", "roles", "ignored_meta_keys", "untranslated_post_types", "untranslated_taxonomies",
	"keep_activity", "keep_old_change_records", "indexnow", "market_page_post_types", "market_page_taxonomies",
}

// settingFields are the settings a change can report, in the plugin's
// order, then the settings a test added with AddSetting by name.
func settingFields(st settings) []string {
	own := map[string]bool{"delete_data_on_uninstall": true, "translatable_post_types": true, "translatable_taxonomies": true,
		"glossary": true, "translation_notes": true, "translatable_meta_keys": true, "bases": true, "indexnow": true,
		"keep_activity": true, "keep_old_change_records": true, "market_page_post_types": true, "market_page_taxonomies": true}
	var names, added []string
	for _, name := range settingOrder {
		if _, newer := st.Newer[name]; own[name] || newer {
			names = append(names, name)
		}
	}
	for name := range st.Newer {
		if !containsText(settingOrder, name) {
			added = append(added, name)
		}
	}
	sort.Strings(added)
	return append(names, added...)
}

// mergeNamed is current with the parts named set: the keys of named, and
// for roles and the suggestion's texts the keys within each named part.
func mergeNamed(current, named map[string]any, deep bool) map[string]any {
	out := copyMap(current)
	for key, value := range named {
		inner, isMap := value.(map[string]any)
		old, hadMap := current[key].(map[string]any)
		if isMap && hadMap && (deep || key == "texts") {
			out[key] = mergeNamed(old, inner, false)
			continue
		}
		out[key] = value
	}
	return out
}

// withNewer is newer with one setting of a newer plugin set, as a new map,
// so the settings before a change keep theirs.
func withNewer(newer map[string]any, field string, value any) map[string]any {
	next := map[string]any{field: value}
	for k, v := range newer {
		if k != field {
			next[k] = v
		}
	}
	return next
}

// xDefault reads a new x_default: null for the main language, "none", or
// the ID of one of the site's languages, hidden or live.
func (k *settingsCheck) xDefault(v any) (any, bool) {
	if id, isText := v.(string); v == nil || isText && (id == "none" || k.editions[id]) {
		return v, true
	}
	k.problem("x_default", `Choose one of your languages for x-default, or "none" to leave it out.`)
	return nil, false
}

// indexNow reads a new indexnow: {"enabled": true} or {"enabled": false};
// only enabled can be changed.
func (k *settingsCheck) indexNow(v any) (bool, bool) {
	switch v := v.(type) {
	case map[string]any:
		for key := range v {
			if key != "enabled" {
				k.problem("indexnow", `Only "enabled" can be changed.`)
				return false, false
			}
		}
		if on, ok := v["enabled"].(bool); ok {
			return on, true
		}
	case []any:
		// The plugin reads a list as an array whose keys are 0, 1 and so
		// on: keys other than enabled.
		if len(v) > 0 {
			k.problem("indexnow", `Only "enabled" can be changed.`)
			return false, false
		}
	}
	k.problem("indexnow", `Send "indexnow" as {"enabled": true} or {"enabled": false}.`)
	return false, false
}

// settingLabels name the settings in "Changed …" as the plugin's labels do
// (Labels::setting).
var settingLabels = map[string]string{
	"delete_data_on_uninstall":           "whether deleting SiteChorus deletes its data",
	"translatable_post_types":            "which content is translated",
	"translatable_taxonomies":            "which categories and tags are translated",
	"translatable_types":                 "which content, categories and tags are translated",
	"untranslated_post_types":            "which content stays in its own language",
	"untranslated_taxonomies":            "which categories and tags stay in their own language",
	"untranslated_types":                 "which content, categories and tags stay in their own language",
	"market_page_post_types":             "which kinds of pages market languages show as market pages",
	"market_page_taxonomies":             "which archives of categories and tags market languages show",
	"glossary":                           "the glossary",
	"translation_notes":                  "how to translate",
	"translatable_meta_keys":             "which custom fields are translated",
	"copied_meta_keys":                   "which custom fields are copied into translations",
	"ignored_meta_keys":                  "which custom fields are left alone",
	"run_paid_jobs_without_confirmation": "whether paid runs need a confirmation",
	"bases":                              "the words in addresses",
	"x_default":                          "the default version for search engines",
	"indexnow":                           "whether search engines are told about changes (IndexNow)",
	"keep_activity":                      "how long activity is kept",
	"keep_old_change_records":            "how long old change records are kept",
	"suggestion":                         "the language suggestion",
	"setup":                              "the answers of the setup checklist",
	"roles":                              "who can translate",
	"sources":                            "the translation sources",
}

// changeSentence is what a real change of settings did, in the plugin's
// words: the setup checklist's own sentences, or "Changed …" with the
// settings' labels.
func changeSentence(fields []string, before, after settings) string {
	if len(fields) == 1 && fields[0] == "setup" {
		flag := func(st settings, name string) bool {
			setup, _ := st.Newer["setup"].(map[string]any)
			on, _ := setup[name].(bool)
			return on
		}
		byHand := flag(after, "translate_by_hand") && !flag(before, "translate_by_hand")
		placed := flag(after, "switcher_placed") && !flag(before, "switcher_placed")
		switch {
		case byHand && placed:
			return "Chose to translate by hand and to place the language switcher on the site by hand."
		case byHand:
			return "Chose to translate by hand."
		case placed:
			return "Chose to place the language switcher on the site by hand."
		}
	}
	changed := fields
	for _, pair := range [][3]string{{"translatable_post_types", "translatable_taxonomies", "translatable_types"}, {"untranslated_post_types", "untranslated_taxonomies", "untranslated_types"}} {
		if containsText(changed, pair[0]) && containsText(changed, pair[1]) {
			var merged []string
			for _, f := range changed {
				switch f {
				case pair[0]:
					merged = append(merged, pair[2])
				case pair[1]:
				default:
					merged = append(merged, f)
				}
			}
			changed = merged
		}
	}
	labels := make([]string, 0, len(changed))
	for _, f := range changed {
		label, ok := settingLabels[f]
		if !ok {
			label = "other settings"
		}
		labels = append(labels, label)
	}
	return "Changed " + wpList(labels) + "."
}

// wpList joins items as WordPress lists them (wp_sprintf_l): "a", "a and
// b", "a, b, and c".
func wpList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
}

// settingsSummary is what a change of settings did, or for a dry run would
// do, in the plugin's sentences (SettingsService::summary): the change
// itself, then IndexNow's sentence when it changed, with the warning of a
// site that discourages search engines or of another sender when it was
// turned on, then the sentence of an x-default language that is still
// hidden when the change names x_default. The caller holds s.mu.
func (s *Site) settingsSummary(changed []string, before, after settings, namesXDefault, dryRun bool) []string {
	var summary []string
	switch {
	case len(changed) == 0 && dryRun:
		summary = []string{"Nothing would change."}
	case len(changed) == 0:
		summary = []string{"Nothing changed."}
	case dryRun:
		summary = []string{"Change these settings: " + strings.Join(changed, ", ") + "."}
	default:
		summary = []string{changeSentence(changed, before, after)}
	}
	if containsText(changed, "indexnow") {
		switch {
		case after.IndexNow && dryRun:
			summary = append(summary, "SiteChorus would tell search engines about new and changed pages (IndexNow).")
		case after.IndexNow:
			summary = append(summary, "SiteChorus now tells search engines about new and changed pages (IndexNow).")
		case dryRun:
			summary = append(summary, "SiteChorus would no longer tell search engines about changes (IndexNow).")
		default:
			summary = append(summary, "SiteChorus no longer tells search engines about changes (IndexNow).")
		}
		switch {
		case after.IndexNow && s.opts.DiscouragesSearchEngines:
			summary = append(summary, indexNowDiscouraged)
		case after.IndexNow && s.opts.IndexNowSender != "":
			summary = append(summary, indexNowSenderSentence(s.opts.IndexNowSender))
		}
	}
	if id, _ := after.Newer["x_default"].(string); namesXDefault && id != "" {
		if i := s.findEdition(id); i >= 0 && s.editions[i].State != "live" {
			name := s.editions[i].Name
			summary = append(summary, fmt.Sprintf("%[1]s is hidden. Pages get no x-default link until %[1]s goes live.", name))
		}
	}
	return summary
}

// instructionSentence says, as the plugin does, which languages' pages
// are translated with new instructions after a change of the translation
// notes or the glossary, and whose translations SiteChorus offers to
// translate again. The caller holds s.mu.
func (s *Site) instructionSentence(changed []string, dryRun bool) string {
	if len(changed) == 0 {
		return "No language's translation instructions change."
	}
	var names, offered []string
	pages := 0
	for _, id := range changed {
		name := s.editionNameLocked(id)
		names = append(names, name)
		if n, _ := s.againCounts(id); n > 0 {
			offered = append(offered, name)
			pages += n
		}
	}
	page := "pages"
	if pages == 1 {
		page = "page"
	}
	every := len(offered) == len(names)
	switch {
	case len(offered) == 0 && dryRun:
		return fmt.Sprintf("From now on, %s pages would be translated with the new instructions.", joinNames(names))
	case len(offered) == 0:
		return fmt.Sprintf("From now on, %s pages are translated with the new instructions.", joinNames(names))
	case dryRun && every:
		return fmt.Sprintf("From now on, %s pages would be translated with the new instructions, and SiteChorus would offer to translate their %d %s again.", joinNames(names), pages, page)
	case dryRun:
		return fmt.Sprintf("From now on, %s pages would be translated with the new instructions, and SiteChorus would offer to translate the %d %s %s again.", joinNames(names), pages, joinNames(offered), page)
	case every:
		return fmt.Sprintf("From now on, %s pages are translated with the new instructions. SiteChorus offers to translate their %d %s again under Needs attention.", joinNames(names), pages, page)
	}
	return fmt.Sprintf("From now on, %s pages are translated with the new instructions. SiteChorus offers to translate the %d %s %s again under Needs attention.", joinNames(names), pages, joinNames(offered), page)
}

// asPlain turns a value into plain JSON values, so two values compare by
// their JSON.
func asPlain(v map[string]any) map[string]any {
	m, _ := asMap(v)
	return m
}

// activityEntry is one entry of the activity log.
type activityEntry struct {
	seq     int
	id      string
	at      time.Time
	action  string
	object  map[string]any
	edition string
	userID  int
	channel string
	client  string
	conn    string
	message string
	details map[string]any
}

func activityID(n int) string { return fmt.Sprintf("01JACT%020d", n) }

// seedActivity is the fixture site's log before the tests change anything.
func seedActivity() []*activityEntry {
	at := func(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, time.UTC) }
	return []*activityEntry{
		{seq: 1, id: activityID(1), at: at(1, 9), action: "edition_created", edition: "de", userID: 1, channel: "admin", message: "Added German, hidden at /de/.", details: map[string]any{}},
		{seq: 2, id: activityID(2), at: at(1, 10), action: "edition_launched", edition: "de", userID: 1, channel: "admin", message: "Made German live.", details: map[string]any{}},
		{seq: 3, id: activityID(3), at: at(2, 8), action: "translation_copied", object: map[string]any{"kind": "post", "id": 13}, edition: "de", userID: 1,
			channel: "api", client: "sitechorus-cli", conn: "01JC0NNECT10N0000000000000", message: `Copied "Hello world" into German as a draft.`, details: map[string]any{"source_id": 12}},
	}
}

// logActivity records an entry for the caller. Call it with s.mu held.
func (s *Site) logActivity(c *call, action, message string, object map[string]any, edition string, details map[string]any) {
	seq := len(s.activity) + 1
	client, conn := "", ""
	if c.caller.conn != nil {
		client, conn = "sitechorus-cli", c.caller.conn.id
	} else if c.caller.token != "" {
		client, conn = "sitechorus-cli", "01JC0NNECT10N0000000000000"
	}
	s.activity = append(s.activity, &activityEntry{
		seq: seq, id: activityID(seq), at: s.offsetNow(), action: action, object: object, edition: edition,
		userID: 1, channel: "api", client: client, conn: conn, message: message, details: details,
	})
}

// ActivityEntry is an entry a test adds to the activity log, as the plugin
// writes one for another person, channel or tool.
type ActivityEntry struct {
	// UserID is the person; 0 for none.
	UserID int
	// Channel is admin, cli, api, system or automatic.
	Channel string
	// Client is the connected tool's client ID; "" for none.
	Client  string
	Action  string
	Message string
	Edition string
	Details map[string]any
}

// AddActivity adds an entry to the activity log, now. An entry with a
// client gets a connection of its own.
func (s *Site) AddActivity(e ActivityEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seq := len(s.activity) + 1
	conn := ""
	if e.Client != "" {
		conn = fmt.Sprintf("01JC0NNECT10N%013d", 9000+e.UserID)
	}
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	s.activity = append(s.activity, &activityEntry{
		seq: seq, id: activityID(seq), at: s.offsetNow(), action: e.Action, edition: e.Edition,
		userID: e.UserID, channel: e.Channel, client: e.Client, conn: conn, message: e.Message, details: details,
	})
}

// EraseUser does to the activity log what the plugin's eraser of personal
// data does to what the CLI reads: the person's entries keep their channel
// but name no person, tool or connection any more, and one entry
// personal_data_erased, by user 1 in wp-admin, says how many entries were
// anonymised and how many connected tools ended (the connections the
// person's entries named), in the plugin's words. The fake's runs all
// belong to user 1, so the eraser counts no runs for anybody else.
func (s *Site) EraseUser(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, runs := 0, 0
	tools := map[string]bool{}
	for _, e := range s.activity {
		if e.userID != id {
			continue
		}
		entries++
		if e.conn != "" {
			tools[e.conn] = true
		}
		e.userID, e.client, e.conn = 0, "", ""
	}
	if id == 1 {
		for _, j := range s.jobs {
			if j.status != "estimated" && j.finished != nil {
				runs++
			}
		}
	}
	var anonymised, ended, totals []string
	if entries > 0 {
		anonymised = append(anonymised, pluralWord(entries, "activity entry", "activity entries"))
	}
	if runs > 0 {
		anonymised = append(anonymised, plural(runs, "run"))
	}
	if len(tools) > 0 {
		ended = append(ended, plural(len(tools), "connected tool"))
	}
	if len(anonymised) > 0 {
		totals = append(totals, wpList(anonymised)+" anonymised")
	}
	if len(ended) > 0 {
		totals = append(totals, wpList(ended)+" ended")
	}
	message := "Erased the personal data SiteChorus kept about a user."
	if len(totals) > 0 {
		message = fmt.Sprintf("Erased the personal data SiteChorus kept about a user: %s.", strings.Join(totals, ", "))
	}
	seq := len(s.activity) + 1
	s.activity = append(s.activity, &activityEntry{
		seq: seq, id: activityID(seq), at: s.offsetNow(), action: "personal_data_erased", userID: 1, channel: "admin", message: message,
		details: map[string]any{"activity_entries": entries, "runs": runs, "connected_tools": len(tools), "personal_access_tokens": 0},
	})
}

// pluralWord is "1 activity entry" or "140 activity entries".
func pluralWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return number(n) + " " + many
}

func (e *activityEntry) view() map[string]any {
	var object any
	if e.object != nil {
		object = e.object
	}
	return map[string]any{
		"id": e.id, "created_at": e.at.Format(time.RFC3339), "action": e.action, "kind": activityKind(e.action), "object": object,
		"edition": e.edition, "group": "", "user_id": e.userID, "channel": e.channel, "client": e.client,
		"connection": e.conn, "message": e.message, "details": e.details,
	}
}

// activityKind is the group of an action, as the activity log's kind
// filter uses it.
func activityKind(action string) string {
	switch {
	case strings.HasPrefix(action, "edition_"):
		return "languages"
	case strings.HasPrefix(action, "translation_"), strings.HasPrefix(action, "update_"),
		action == "equivalents_set", action == "menu_translated", action == "menu_texts_updated", action == "site_texts_changed", action == "string_set",
		action == "media_version_changed":
		return "translations"
	case strings.HasPrefix(action, "job_"), action == "run_dismissed", action == "translate_again_offer_dismissed":
		return "runs"
	case action == "settings_changed", action == "switcher_placed", action == "import_started",
		action == "source_key_changed", action == "personal_data_erased":
		return "settings"
	case strings.HasPrefix(action, "tool_"), action == "personal_token_created", action == "refresh_token_reused":
		return "tools"
	case strings.HasPrefix(action, "search_engines_"):
		return "search_engines"
	}
	return "other"
}

// activityKinds are the kinds the activity log's kind filter takes.
var activityKinds = []string{"languages", "translations", "runs", "settings", "tools", "search_engines"}

const activityCursorPrefix = "activity:"

// listActivity is GET /activity, newest first. Of its filters the fake
// takes kind.
func (s *Site) listActivity(r *http.Request, c *call) (int, any) {
	kind := c.query.Get("kind")
	if kind != "" && !containsText(activityKinds, kind) {
		return apiError(400, "sitechorus_invalid_parameter", "Some parameters are missing or not valid: kind.", map[string]any{"params": map[string]any{"kind": "kind is not one of " + wpList(activityKinds) + "."}})
	}
	s.mu.Lock()
	entries := make([]any, 0, len(s.activity))
	ids := make([]string, 0, len(s.activity))
	for i := len(s.activity) - 1; i >= 0; i-- {
		if kind != "" && activityKind(s.activity[i].action) != kind {
			continue
		}
		entries = append(entries, s.activity[i].view())
		ids = append(ids, s.activity[i].id)
	}
	s.mu.Unlock()
	return page(c, activityCursorPrefix, ids, entries)
}

// page answers one page of a list in the plugin's shape: limit (default 50,
// at most 200) and an opaque cursor naming the last item of the previous
// page. ids are the items' IDs in list order.
func page(c *call, prefix string, ids []string, items []any) (int, any) {
	limit := 50
	if v := c.query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return apiError(400, "sitechorus_invalid_parameter", "limit must be a number from 1 to 200.", map[string]any{"params": map[string]any{"limit": "Use a number from 1 to 200."}})
		}
		limit = n
	}
	start := 0
	if cur := c.query.Get("cursor"); cur != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cur)
		after, ok := strings.CutPrefix(string(raw), prefix)
		if err != nil || !ok {
			return apiError(400, "sitechorus_invalid_cursor", "The cursor does not belong to this list. Start again without one.", nil)
		}
		start = len(ids)
		for i, id := range ids {
			if id == after {
				start = i + 1
				break
			}
		}
	}
	end := min(start+limit, len(ids))
	var next *string
	if end < len(ids) {
		cur := base64.RawURLEncoding.EncodeToString([]byte(prefix + ids[end-1]))
		next = &cur
	}
	return 200, map[string]any{"items": append([]any{}, items[start:end]...), "next_cursor": next}
}
