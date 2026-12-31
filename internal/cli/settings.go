package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// settingKind is how sitechorus reads a setting from the command line,
// following the plugin's SettingsChanges schema.
type settingKind int

const (
	settingBool settingKind = iota
	// settingTypeList is a list of type names, or null for the default;
	// for a list whose default is empty (none), --default sends [].
	settingTypeList
	settingNameList
	settingGlossary
	settingNotes
	// settingBases is the words of each language's addresses.
	settingBases
	// settingIndexNow is true or false on the command line and
	// {"enabled": …} in the request; the site answers more about it.
	settingIndexNow
	// settingXDefault is a language ID, "none", or null for the main
	// language.
	settingXDefault
	// settingChoice is one value of a list, such as 1_year. The site
	// checks it; the list is for the help.
	settingChoice
	// settingJSON is a setting that settings set takes only as JSON from a
	// file.
	settingJSON
	settingReadOnly
)

// setting is one setting sitechorus knows.
type setting struct {
	name string
	kind settingKind
	// label names the setting for people, and subject in sentences when
	// it differs; plural says whether it takes "are" or "is".
	label   string
	subject string
	plural  bool
	// all names every public type, for the null default of a type list;
	// empty for a type list whose default is no type at all.
	all string
	// now is the key of translated_now that a type list's default shows.
	now string
	// fixed says why a read-only setting cannot be set; elsewhere, that
	// settings get shows its value in the row of another setting.
	fixed     string
	elsewhere bool
	// choices are the values of a setting from a list; note is the line
	// settings get adds after its value, and forever the line for the
	// value forever when it differs.
	choices []string
	note    string
	forever string
}

// settings in the order settings get shows them.
var settings = []setting{
	{name: "translatable_post_types", kind: settingTypeList, label: "Translated content types", plural: true, all: "every public content type", now: "post_types"},
	{name: "untranslated_post_types", kind: settingJSON, label: "Content types left untranslated"},
	{name: "translatable_taxonomies", kind: settingTypeList, label: "Translated taxonomies", plural: true, all: "every public taxonomy", now: "taxonomies"},
	{name: "untranslated_taxonomies", kind: settingJSON, label: "Taxonomies left untranslated"},
	{name: "market_page_post_types", kind: settingTypeList, label: "Kinds of market pages", subject: "Kinds of pages that market languages show as market pages", plural: true},
	{name: "market_page_taxonomies", kind: settingTypeList, label: "Archives of market pages", subject: "Kinds of archives that market languages show as market pages", plural: true},
	{name: "translatable_meta_keys", kind: settingNameList, label: "Translated custom fields", plural: true},
	{name: "copied_meta_keys", kind: settingJSON, label: "Copied custom fields"},
	{name: "ignored_meta_keys", kind: settingJSON, label: "Custom fields left alone"},
	{name: "rule_sources", kind: settingReadOnly, label: "Rules from wpml-config.xml", fixed: "rule_sources cannot be set: it lists the rules the theme and plugins bring in their wpml-config.xml files. Your own settings, such as translatable_meta_keys, win over them."},
	{name: "glossary", kind: settingGlossary, label: "Glossary"},
	{name: "translation_notes", kind: settingNotes, label: "Translation notes", plural: true},
	{name: "sources", kind: settingReadOnly, label: "Translation sources", fixed: "sources cannot be set here. Change a source's cap or settings with `sitechorus sources set`, such as `sitechorus sources set wordpress-ai --cap 50000`."},
	{name: "run_paid_jobs_without_confirmation", kind: settingJSON, label: "Paid runs without confirmation"},
	{name: "bases", kind: settingBases, label: "Address words", plural: true},
	{name: "x_default", kind: settingXDefault, label: "Default version (x-default)", subject: "Default version for search engines (x-default)"},
	{name: "indexnow", kind: settingIndexNow, label: "IndexNow", subject: "Telling search engines about changes (IndexNow)"},
	{name: "suggestion", kind: settingJSON, label: "Language suggestion"},
	{name: "roles", kind: settingJSON, label: "Who can translate"},
	{name: "keep_activity", kind: settingChoice, label: "Keep activity", subject: "How long activity is kept",
		choices: []string{"90_days", "1_year", "2_years", "forever"}, note: "Older entries are deleted once a day.", forever: "Nothing is deleted."},
	{name: "keep_old_change_records", kind: settingChoice, label: "Keep old change records", subject: "How long old change records are kept",
		choices: []string{"3_months", "1_year", "forever"}, note: "The current record of each translation is always kept."},
	{name: "delete_data_on_uninstall", kind: settingBool, label: "Delete data on uninstall", subject: "Deleting SiteChorus's data when the plugin is deleted"},
	{name: "setup", kind: settingJSON, label: "Setup checklist"},
	{name: "translated_now", kind: settingReadOnly, elsewhere: true, label: "Translated now", fixed: "translated_now cannot be set: it shows what is translated now. Change translatable_post_types or translatable_taxonomies instead."},
	// The address words of the main language, the earlier words and
	// whether the words work show with bases.
	{name: "bases_main", kind: settingReadOnly, elsewhere: true, label: "Main address words", fixed: "bases_main cannot be set: it lists the main language's address words, which WordPress's permalink settings decide. Set a language's words with bases."},
	{name: "bases_previous", kind: settingReadOnly, elsewhere: true, label: "Earlier address words", fixed: "bases_previous cannot be set: it lists the address words a language had before, whose addresses redirect. Set a language's words with bases."},
	{name: "bases_active", kind: settingReadOnly, elsewhere: true, label: "Address words active", fixed: "bases_active cannot be set: it says whether address words work, which they do except with plain permalinks."},
}

func settingNamed(name string) (setting, bool) {
	for _, s := range settings {
		if s.name == name {
			return s, true
		}
	}
	return setting{}, false
}

// sentenceSubject starts a sentence about the setting.
func (s setting) sentenceSubject() string {
	if s.subject != "" {
		return s.subject
	}
	return s.label
}

// the is the setting inside a sentence: "the translated content types",
// "deleting SiteChorus's data when the plugin is deleted".
func (s setting) the() string {
	subject := s.sentenceSubject()
	label := strings.ToLower(subject[:1]) + subject[1:]
	if s.kind == settingBool || s.kind == settingIndexNow || s.kind == settingChoice {
		return label
	}
	return "the " + label
}

// keepWords are the values of the record-keeping settings in words;
// a value sitechorus does not know shows as it comes.
var keepWords = map[string]string{"90_days": "90 days", "3_months": "3 months", "1_year": "1 year", "2_years": "2 years", "forever": "forever"}

// choiceWord is a setting's value from a list in words.
func choiceWord(value string) string {
	if words, ok := keepWords[value]; ok {
		return words
	}
	return value
}

// choiceList is a setting's values for its help: "90_days, 1_year,
// 2_years or forever".
func (s setting) choiceList() string {
	if len(s.choices) < 2 {
		return strings.Join(s.choices, "")
	}
	return strings.Join(s.choices[:len(s.choices)-1], ", ") + " or " + s.choices[len(s.choices)-1]
}

func (s setting) verb() string {
	if s.plural {
		return "are"
	}
	return "is"
}

// glossaryEntry is one term of the glossary.
type glossaryEntry struct {
	Term         string            `json:"term"`
	Translations map[string]string `json:"translations"`
	Note         string            `json:"note"`
}

// translationNote is one language's translation note. Readers is absent
// for the default its language tag gives; Measurements and LocalFacts are
// empty from plugins before the reader choices.
type translationNote struct {
	FormOfAddress string  `json:"form_of_address"`
	Instructions  string  `json:"instructions"`
	Readers       *string `json:"readers"`
	Measurements  string  `json:"measurements"`
	LocalFacts    string  `json:"local_facts"`
}

// choices are the note's reader choices in words, such as "readers:
// Austria; measurements: readers_first; local facts: keep". Notes from
// plugins without them have none.
func (n translationNote) choices() string {
	if n.Readers == nil && n.Measurements == "" && n.LocalFacts == "" {
		return ""
	}
	return fmt.Sprintf("readers: %s; measurements: %s; local facts: %s", readersWords(n.Readers), orWord(n.Measurements, "original_first"), orWord(n.LocalFacts, "explain"))
}

// readersWords is where a note says the readers live: a place,
// everywhere, or the default the language's tag gives.
func readersWords(readers *string) string {
	if readers == nil || *readers == "" {
		return "the language's default"
	}
	return *readers
}

// indexNowView is the indexnow setting as the site answers it: whether it
// is on, the key file's address, another plugin that already tells search
// engines, what waits to be sent, the last request's result, and the
// setting's sentence.
type indexNowView struct {
	Enabled     bool    `json:"enabled"`
	KeyURL      *string `json:"key_url"`
	OtherSender *string `json:"other_sender"`
	Pending     struct {
		Pages    int      `json:"pages"`
		Launches []string `json:"launches"`
	} `json:"pending"`
	Last *struct {
		Sentence string `json:"sentence"`
	} `json:"last"`
	Sentence string `json:"sentence"`
}

// words puts the indexnow setting in words: on or off with its sentence,
// then a line each for the key file, another plugin that tells search
// engines, what waits to be sent and the last request.
func (v indexNowView) words() (string, []string) {
	value := "Off."
	if v.Enabled {
		value = "On."
	}
	if v.Sentence != "" {
		value += " " + v.Sentence
	}
	var lines []string
	switch {
	case v.KeyURL != nil && *v.KeyURL != "":
		lines = append(lines, "  Key file: "+*v.KeyURL)
	case v.Enabled:
		// Whoever has the key can send addresses in the site's name, so
		// the site shows its file only to people who may manage it.
		lines = append(lines, "  Key file: not shown, because only people who may manage the site see it")
	}
	if v.OtherSender != nil && *v.OtherSender != "" {
		lines = append(lines, "  Another plugin that tells search engines: "+*v.OtherSender)
	}
	if pages, launches := v.Pending.Pages, v.Pending.Launches; v.Enabled || pages > 0 || len(launches) > 0 {
		waiting := "no pages"
		if pages > 0 {
			waiting = counted(pages, "page")
		}
		switch len(launches) {
		case 0:
			waiting += ", no launches"
		case 1:
			waiting += ", 1 launch (" + launches[0] + ")"
		default:
			waiting += fmt.Sprintf(", %d launches (%s)", len(launches), joinAnd(launches...))
		}
		lines = append(lines, "  Waiting to be sent: "+waiting)
	}
	if v.Last != nil && v.Last.Sentence != "" {
		lines = append(lines, "  Last request: "+v.Last.Sentence)
	}
	return value, lines
}

// describe puts a setting's value in plain words: a short summary and,
// for the glossary, the notes and IndexNow, one line per entry. doc is the
// whole settings document, for the types a null list stands for now;
// sentences pass nil and leave them out.
func (s setting) describe(raw json.RawMessage, doc map[string]json.RawMessage) (string, []string) {
	if len(raw) == 0 {
		return "-", nil
	}
	names := func() (string, bool) {
		var list []string
		if json.Unmarshal(raw, &list) != nil {
			return "", false
		}
		if len(list) == 0 {
			return "none", true
		}
		return joinAnd(list...), true
	}
	switch s.kind {
	case settingBool:
		var on bool
		if json.Unmarshal(raw, &on) == nil {
			return map[bool]string{true: "on", false: "off"}[on], nil
		}
	case settingTypeList:
		if string(raw) == "null" {
			words := "the default, " + s.all
			var now map[string][]string
			if doc != nil && json.Unmarshal(doc["translated_now"], &now) == nil && len(now[s.now]) > 0 {
				words += " (now " + joinAnd(now[s.now]...) + ")"
			}
			return words, nil
		}
		if words, ok := names(); ok {
			return words, nil
		}
	case settingNameList:
		if words, ok := names(); ok {
			return words, nil
		}
	case settingGlossary:
		var entries []glossaryEntry
		if json.Unmarshal(raw, &entries) == nil {
			var lines []string
			for _, e := range entries {
				line := "  " + e.Term
				var editions []string
				for id := range e.Translations {
					editions = append(editions, id)
				}
				sort.Strings(editions)
				var texts []string
				for _, id := range editions {
					texts = append(texts, fmt.Sprintf("%s %q", id, e.Translations[id]))
				}
				if len(texts) > 0 {
					line += ": " + strings.Join(texts, ", ")
				}
				if e.Note != "" {
					line += ". Note: " + e.Note
				}
				lines = append(lines, line)
			}
			return counted(len(entries), "term"), lines
		}
	case settingNotes:
		var notes map[string]translationNote
		if json.Unmarshal(raw, &notes) == nil {
			var editions []string
			for id := range notes {
				editions = append(editions, id)
			}
			sort.Strings(editions)
			var lines []string
			for _, id := range editions {
				n := notes[id]
				line := fmt.Sprintf("  %s: %s form of address", id, orWord(n.FormOfAddress, "default"))
				if choices := n.choices(); choices != "" {
					line += "; " + choices
				}
				if n.Instructions != "" {
					line += ". " + n.Instructions
				}
				lines = append(lines, line)
			}
			if len(notes) == 0 {
				return "none", nil
			}
			return counted(len(notes), "language"), lines
		}
	case settingBases:
		var bases map[string]map[string]any
		if json.Unmarshal(raw, &bases) == nil {
			return describeBases(bases, doc)
		}
	case settingIndexNow:
		var v indexNowView
		if string(raw) != "null" && json.Unmarshal(raw, &v) == nil {
			if doc == nil {
				return map[bool]string{true: "on", false: "off"}[v.Enabled], nil
			}
			return v.words()
		}
	case settingChoice:
		var value string
		if json.Unmarshal(raw, &value) == nil {
			// A sentence names the value alone; settings get adds what it
			// means.
			if doc == nil {
				return choiceWord(value), nil
			}
			note := s.note
			if value == "forever" && s.forever != "" {
				note = s.forever
			}
			return choiceWord(value) + ". " + note, nil
		}
	case settingXDefault:
		var id *string
		if json.Unmarshal(raw, &id) == nil {
			// A sentence names the value as it is typed, since its own
			// "(was …)" follows; settings get explains it.
			switch {
			case id == nil:
				return "the main language", nil
			case *id == "none" && doc == nil:
				return "none", nil
			case *id == "none":
				return "none (left out)", nil
			}
			return *id, nil
		}
	case settingJSON, settingReadOnly:
		switch s.name {
		case "untranslated_post_types", "untranslated_taxonomies", "copied_meta_keys", "ignored_meta_keys":
			if words, ok := names(); ok {
				return words, nil
			}
		case "run_paid_jobs_without_confirmation":
			var on bool
			if json.Unmarshal(raw, &on) == nil {
				return map[bool]string{true: "on", false: "off"}[on], nil
			}
		case "rule_sources":
			if words, ok := ruleSourcesWords(raw); ok {
				return words, nil
			}
		case "sources":
			return "sitechorus sources list shows their caps and settings", nil
		case "suggestion":
			if words, ok := suggestionWords(raw); ok {
				return words, nil
			}
		case "roles":
			if translate, manage, ok := rolesWords(raw); ok {
				return translate, []string{"  languages and settings: " + manage}
			}
		case "setup":
			if words, ok := setupWords(raw); ok {
				return words, nil
			}
		case "translated_now":
			var now map[string][]string
			if json.Unmarshal(raw, &now) == nil {
				list := func(names []string) string {
					if len(names) == 0 {
						return "none"
					}
					return joinAnd(names...)
				}
				return fmt.Sprintf("%s (content types); %s (taxonomies)", list(now["post_types"]), list(now["taxonomies"])), nil
			}
		case "bases_main":
			var entry map[string]any
			if json.Unmarshal(raw, &entry) == nil {
				return wordsLine(flatWords(entry)), nil
			}
		case "bases_previous":
			var previous map[string]map[string]any
			if json.Unmarshal(raw, &previous) == nil {
				return describeEarlierBases(previous)
			}
		case "bases_active":
			var active bool
			if json.Unmarshal(raw, &active) == nil {
				if active {
					return "yes", nil
				}
				return "no, address words do nothing while the site uses plain permalinks", nil
			}
		}
	}
	return plainValue(raw), nil
}

// ruleSourcesWords counts the rules the theme and plugins bring in their
// wpml-config.xml files, by kind: "2 custom fields and 1 taxonomy", or
// "none".
func ruleSourcesWords(raw json.RawMessage) (string, bool) {
	var rules map[string]map[string]json.RawMessage
	if json.Unmarshal(raw, &rules) != nil {
		return "", false
	}
	var counts []string
	for _, kind := range []struct{ field, one, more string }{
		{"meta_keys", "custom field", "custom fields"},
		{"post_types", "content type", "content types"},
		{"taxonomies", "taxonomy", "taxonomies"},
		{"options", "site text", "site texts"},
	} {
		switch n := len(rules[kind.field]); n {
		case 0:
		case 1:
			counts = append(counts, "1 "+kind.one)
		default:
			counts = append(counts, thousands(n)+" "+kind.more)
		}
	}
	return orWord(joinAnd(counts...), "none"), true
}

// suggestionWords says whether the site suggests visitors their language,
// and where on the page.
func suggestionWords(raw json.RawMessage) (string, bool) {
	var v struct {
		Enabled  bool   `json:"enabled"`
		Position string `json:"position"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	switch {
	case !v.Enabled:
		return "off", true
	case v.Position == "":
		return "on", true
	}
	return "on, at the " + v.Position + " of the page", true
}

// rolesWords are the roles that may translate, and those that may manage
// languages and settings, in the site's order.
func rolesWords(raw json.RawMessage) (translate, manage string, ok bool) {
	roles, ok := objectFields(raw)
	if !ok {
		return "", "", false
	}
	var translators, managers []string
	for _, role := range roles {
		var may struct {
			Translate bool `json:"translate"`
			Manage    bool `json:"manage"`
		}
		if json.Unmarshal(role.value, &may) != nil {
			return "", "", false
		}
		if may.Translate {
			translators = append(translators, role.key)
		}
		if may.Manage {
			managers = append(managers, role.key)
		}
	}
	return orWord(joinAnd(translators...), "none"), orWord(joinAnd(managers...), "none"), true
}

// setupWords are the answers a person gave in the setup checklist.
func setupWords(raw json.RawMessage) (string, bool) {
	var v struct {
		TranslateByHand bool `json:"translate_by_hand"`
		SwitcherPlaced  bool `json:"switcher_placed"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	var answers []string
	if v.TranslateByHand {
		answers = append(answers, "translate by hand")
	}
	if v.SwitcherPlaced {
		answers = append(answers, "place the switcher myself")
	}
	return orWord(joinAnd(answers...), "no answers"), true
}

func orWord(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// renderSettings shows every setting in plain words: the known ones in
// their order, then any the plugin added, by their names.
func renderSettings(w io.Writer, body []byte) {
	fields, ok := objectFields(body)
	if !ok {
		writeIndented(w, body)
		return
	}
	doc := map[string]json.RawMessage{}
	for _, f := range fields {
		doc[f.key] = f.value
	}
	type row struct {
		label, value string
		lines        []string
	}
	var rows []row
	for _, s := range settings {
		raw, ok := doc[s.name]
		if !ok || s.elsewhere {
			continue
		}
		value, lines := s.describe(raw, doc)
		rows = append(rows, row{s.label, value, lines})
	}
	for _, f := range fields {
		if _, known := settingNamed(f.key); !known {
			rows = append(rows, row{f.key, plainValue(f.value), nil})
		}
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r.label))
	}
	for _, r := range rows {
		fmt.Fprintf(w, "%-*s  %s\n", width+1, r.label+":", r.value)
		for _, line := range r.lines {
			fmt.Fprintln(w, line)
		}
	}
}

func settingsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "settings",
		Short: "Show and change the site's SiteChorus settings",
		Long: "Show and change the settings: which content types, taxonomies and custom fields are translated, the glossary and the translation notes every translation source gets, " +
			"the words of each language's addresses, the default version for search engines (x-default), whether SiteChorus tells search engines about changes (IndexNow), " +
			"how long activity and old change records are kept (keep_activity, keep_old_change_records), and whether SiteChorus's data is deleted with the plugin.",
		Examples: []string{
			"sitechorus settings get",
			"sitechorus settings set translatable_post_types post,page,product",
			"sitechorus settings set glossary --file glossary.json --dry-run",
			"sitechorus settings set translation_notes --edition de --readers Austria --dry-run",
			"sitechorus settings set bases --edition de --front artikel --dry-run",
			"sitechorus settings set indexnow true --dry-run",
			"sitechorus settings set x_default fr --dry-run",
			"sitechorus settings set keep_activity 2_years --dry-run",
		},
		Related: []string{"sitechorus activity"},
	}
	cmd.AddCommand(settingsGetCommand(d), withIdempotencyKey(settingsSetCommand(d)))
	return cmd
}

func settingsGetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "get [<field>]",
		Short: "Show the settings, or one of them",
		Long: "Show every setting in plain words, or only the one you name. With --json, the whole settings document as the site sends it, or only the named field's value: " +
			"`sitechorus settings get glossary --json > glossary.json` gives a file that `sitechorus settings set glossary --file glossary.json` takes back.\n\n" +
			"Fields: translatable_post_types, untranslated_post_types, translatable_taxonomies, untranslated_taxonomies, market_page_post_types, market_page_taxonomies, translatable_meta_keys, copied_meta_keys, ignored_meta_keys, glossary, translation_notes, " +
			"run_paid_jobs_without_confirmation, bases, x_default, indexnow, suggestion, roles, keep_activity, keep_old_change_records, delete_data_on_uninstall, setup, " +
			"the read-only rule_sources, sources, translated_now, bases_main, bases_previous and bases_active, plus any a newer plugin adds.\n\n" +
			"untranslated_post_types and untranslated_taxonomies are left in their own language on purpose. " +
			"market_page_post_types are the kinds of pages, and market_page_taxonomies the archives of categories and tags, that a language showing market pages shows from its fallback language where it has no version of its own; none until a kind is chosen. " +
			"copied_meta_keys are custom fields copied unchanged into new translations, and ignored_meta_keys are neither translated nor copied. " +
			"rule_sources counts the rules the theme and plugins bring in their wpml-config.xml files. " +
			"run_paid_jobs_without_confirmation says whether the site starts runs with a paid source without a confirmed estimate. " +
			"suggestion is the bar that suggests visitors their language, roles says who may translate and who may change languages and settings, and setup holds the answers to the setup checklist.\n\n" +
			"x_default is the language whose version search engines get as the default version of a page (x-default): a language ID, the main language, or none when x-default is left out. " +
			"indexnow says whether SiteChorus tells search engines about new and changed pages, in the site's sentence, with the key file's address, another plugin that already tells them, " +
			"what waits to be sent, and the last request's result. " +
			"keep_activity and keep_old_change_records say how long activity entries and the change records of older versions are kept, with what that means.\n\n" +
			"For people, translation_notes shows each language's form of address, where its readers live, how to write measurements and facts that hold in one country (local facts), and its instructions. " +
			"bases shows each language's address words, its front among them, with the main language's word (bases_main) and the earlier words, whose addresses redirect (bases_previous), beside each. " +
			"`sitechorus settings get bases --json` prints only bases; bases_main and bases_previous are separate, read-only fields that `sitechorus settings get --json` prints.",
		Examples: []string{
			"sitechorus settings get",
			"sitechorus settings get translatable_post_types",
			"sitechorus settings get glossary --json",
			"sitechorus settings get bases",
			"sitechorus settings get indexnow",
			"sitechorus settings get keep_activity",
		},
		Related:      []string{"sitechorus settings set"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.MaximumNArgs(1),
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			resp, err := featureDo(cmd.Context(), client, featureSettings, wpapi.Request{Method: http.MethodGet, Route: "/settings"})
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return writeAnswer(f, client, resp, false, func(w io.Writer) { renderSettings(w, resp.Body) })
			}
			name := args[0]
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(resp.Body, &doc); err != nil {
				return unexpectedAnswer("settings")
			}
			raw, ok := doc[name]
			if !ok {
				return unknownSetting(name)
			}
			model, err := wpapi.DecodeJSON(raw)
			if err != nil {
				return err
			}
			meta := output.Meta{}
			setRequestIDs(&meta, client, resp)
			return writeResultWithMeta(f, model, meta, func(w io.Writer) {
				def, known := settingNamed(name)
				if !known {
					fmt.Fprintln(w, plainValue(raw))
					return
				}
				value, lines := def.describe(raw, doc)
				fmt.Fprintln(w, value)
				for _, line := range lines {
					fmt.Fprintln(w, strings.TrimPrefix(line, "  "))
				}
			})
		},
	}
}

func unknownSetting(name string) error {
	return &wpapi.Error{
		Message: fmt.Sprintf("The settings have no field called %q.", name),
		Exit:    rungrad.ExitUsage,
		Code:    "cli_unknown_setting",
		Details: map[string]any{"field": name},
		Next:    &wpapi.NextStep{Text: "See the settings this site has.", CLI: "sitechorus settings get"},
	}
}

// settingInput is how settings set was given its value.
type settingInput struct {
	name  string
	def   setting
	known bool
	// value is the value from the command line, already converted; file
	// is --file, read in Run.
	value any
	file  string
	// edition names the language whose entry changes: choices are the
	// reader choices of its translation note (nil for a default), front
	// the front of its address words.
	edition string
	choices map[string]any
	front   *string
}

// readSettingInput checks settings set's arguments and turns a value given
// on the command line into the setting's type.
func readSettingInput(cmd *cobra.Command, args []string) (settingInput, error) {
	if len(args) == 0 || len(args) > 2 || args[0] == "" {
		return settingInput{}, usageError("Name the setting and its value, such as `sitechorus settings set translatable_post_types post,page`.")
	}
	in := settingInput{name: args[0]}
	in.def, in.known = settingNamed(in.name)
	if err := readLanguageFlags(cmd, &in, len(args) == 2); err != nil || in.edition != "" {
		return in, err
	}
	flags := cmd.Flags()
	in.file, _ = flags.GetString("file")
	empty, _ := flags.GetBool("empty")
	useDefault, _ := flags.GetBool("default")
	given := 0
	for _, on := range []bool{len(args) == 2, flags.Changed("file"), empty, useDefault} {
		if on {
			given++
		}
	}
	if in.known && in.def.kind == settingReadOnly {
		return in, usageError(in.def.fixed)
	}
	if given > 1 {
		return in, usageError("Give the value one way only: on the command line, with --file, with --empty or with --default.")
	}
	if !in.known {
		if !flags.Changed("file") {
			return in, usageError(fmt.Sprintf("sitechorus does not know the setting %q. If the site has it, send its value as JSON with --file. `sitechorus settings get` lists the settings.", in.name))
		}
		return in, checkFileFlag(in.file)
	}
	kind := in.def.kind
	switch {
	case flags.Changed("file"):
		return in, checkFileFlag(in.file)
	case kind == settingBases || kind == settingJSON:
		return in, usageError(missingValue(in.def))
	case (useDefault || empty) && kind == settingChoice:
		return in, usageError(fmt.Sprintf("%s takes one of its values, such as 1_year.", in.name))
	case useDefault && (kind == settingBool || kind == settingIndexNow):
		return in, usageError(fmt.Sprintf("%s has no default to go back to. Give true or false.", in.name))
	case useDefault && kind != settingTypeList && kind != settingXDefault:
		return in, usageError(fmt.Sprintf("%s has no default to go back to. Give a value, or --empty.", in.name))
	case useDefault && kind == settingTypeList && in.def.all == "":
		// The default of this list is no type at all.
		in.value = []any{}
		return in, nil
	case useDefault:
		in.value = nil
		return in, nil
	case empty && (kind == settingBool || kind == settingIndexNow):
		return in, usageError(fmt.Sprintf("%s is true or false.", in.name))
	case empty && kind == settingXDefault:
		return in, usageError("x_default has no empty value: none leaves x-default out, and --default goes back to the main language.")
	case empty && kind == settingNotes:
		in.value = map[string]any{}
		return in, nil
	case empty:
		in.value = []any{}
		return in, nil
	case given == 0:
		return in, usageError(missingValue(in.def))
	}
	raw := args[1]
	switch kind {
	case settingBool, settingIndexNow:
		if raw != "true" && raw != "false" {
			return in, usageError(fmt.Sprintf("%s is true or false, not %q.", in.name, raw))
		}
		in.value = raw == "true"
		if kind == settingIndexNow {
			in.value = map[string]any{"enabled": raw == "true"}
		}
	case settingXDefault:
		if raw != "none" && !editionIDPattern.MatchString(raw) {
			return in, usageError(fmt.Sprintf("%q is not a language ID. %s", raw, missingValue(in.def)))
		}
		in.value = raw
	case settingChoice:
		// The site checks the value against its list, so a list that grows
		// in a newer plugin works as it is.
		in.value = raw
	case settingTypeList, settingNameList:
		list, err := nameList(raw)
		if err != nil {
			return in, err
		}
		in.value = list
	default:
		return in, usageError(missingValue(in.def))
	}
	return in, nil
}

func missingValue(s setting) string {
	switch s.kind {
	case settingBool, settingIndexNow:
		return fmt.Sprintf("Give %s as true or false.", s.name)
	case settingXDefault:
		return "Give x_default as a language ID, such as fr, as none to leave x-default out, or --default for the main language."
	case settingChoice:
		return fmt.Sprintf("Give %s as one of its values: %s.", s.name, s.choiceList())
	case settingTypeList:
		if s.all == "" {
			return fmt.Sprintf("Give %s as names separated by commas, such as page,post, or --empty for none.", s.name)
		}
		return fmt.Sprintf("Give %s as names separated by commas, such as post,page; --empty for none, or --default for every public type.", s.name)
	case settingNameList:
		return fmt.Sprintf("Give %s as names separated by commas, such as subtitle,teaser, or --empty for none.", s.name)
	case settingGlossary:
		return "Give the glossary in a JSON file with --file glossary.json (- reads standard input), or --empty to clear it. `sitechorus settings get glossary --json` shows the format."
	case settingBases:
		return fmt.Sprintf("Give a language's front with --edition and --front, such as `%s`, or the whole entry of each language in a JSON file with --file bases.json (- reads standard input). `sitechorus settings get bases --json` shows the format.", frontExample)
	case settingJSON:
		return fmt.Sprintf("%[1]s takes its value as JSON with --file (- reads standard input). `sitechorus settings get %[1]s --json` shows the format.", s.name)
	}
	return "Give the translation notes in a JSON file with --file notes.json (- reads standard input), or --empty to clear them. `sitechorus settings get translation_notes --json` shows the format."
}

// nameList reads names separated by commas. Spaces around the commas are
// fine; an empty name is not.
func nameList(raw string) ([]any, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, usageError("The list is empty. Use --empty to send an empty list.")
	}
	var out []any
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			return nil, usageError(fmt.Sprintf("The list %q has an empty name. Separate names with commas, such as post,page.", raw))
		}
		out = append(out, name)
	}
	return out, nil
}

func checkFileFlag(path string) error {
	if path == "" {
		return usageError("--file needs a path, or - for standard input.")
	}
	return nil
}

// readSettingFile reads the value of one setting from --file: the value
// itself, such as the glossary list, not a settings object around it.
func readSettingFile(f *rungrad.Factory, in settingInput) (any, error) {
	var data []byte
	var err error
	if in.file == "-" {
		data, err = io.ReadAll(f.Stdin)
	} else {
		data, err = os.ReadFile(in.file)
	}
	if err != nil {
		reason := err
		if inner := errors.Unwrap(err); inner != nil {
			reason = inner
		}
		return nil, wpapi.UsageError(wpapi.CodeFileError, fmt.Sprintf("The file %s could not be read: %v.", in.file, reason))
	}
	value, err := decodeValue(data)
	if err != nil {
		return nil, wpapi.UsageError(wpapi.CodeFileError, fmt.Sprintf("The file %s is not valid JSON.", in.file))
	}
	if object, ok := value.(map[string]any); ok && len(object) == 1 && in.known {
		if _, wrapped := object[in.name]; wrapped {
			return nil, usageError(fmt.Sprintf("The file holds a settings object around %s. Put only the value in the file, such as the glossary list itself.", in.name))
		}
	}
	return value, nil
}

// settingsChange is the plugin's answer to PATCH /settings.
type settingsChange struct {
	DryRun   bool            `json:"dry_run"`
	Changed  bool            `json:"changed"`
	Fields   []string        `json:"fields"`
	Settings json.RawMessage `json:"settings"`
}

func settingsSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <field> [<value>] [--file <path>|-] [--empty] [--default] [--edition <id> --readers|--measurements|--local-facts|--front <value>]",
		Short: "Change one setting",
		Long: "Change one setting. Each call sends exactly that one field.\n\n" +
			"- delete_data_on_uninstall: true or false.\n" +
			"- translatable_post_types, translatable_taxonomies: names separated by commas, such as post,page,product. --empty translates none; --default goes back to every public type.\n" +
			"- market_page_post_types, market_page_taxonomies: the kinds of pages, and the taxonomies whose archives, a language that shows market pages shows from its fallback language, such as page,post or category. Only translated, public types. --empty (or --default) chooses none, so no page is a market page.\n" +
			"- translatable_meta_keys: custom field names separated by commas, such as subtitle,teaser. --empty for none.\n" +
			"- glossary: the list of terms in a JSON file, --file glossary.json, or --empty. A change replaces the whole glossary.\n" +
			"- translation_notes: the notes by language ID in a JSON file, --file notes.json, or --empty. A change replaces all notes. " +
			"To change one language's reader choices and keep everything else, name the language with --edition and the choices: --readers (where the readers live: a country or region such as Austria, everywhere, or default for what the language's tag gives), " +
			"--measurements (original_first keeps the original's values and adds the readers' units in brackets, readers_first gives the readers' units first, as_written keeps them as written) and --local-facts (explain says which country a fact holds in, with a short hint; keep keeps it as the original states it).\n" +
			"- bases: the words of a language's addresses. --edition with --front sets the fixed words at the start of its post addresses and keeps its other words; --front \"\" removes them. " +
			"--file sets the other words (category, tag and post type bases, the author, search and page words) and replaces the whole entry of each language the file names, such as {\"de\": {\"front\": \"artikel\", \"search\": \"suche\"}}.\n" +
			"- x_default: the language whose version search engines get as the default version of a page (x-default): a language ID, such as fr, or none to leave x-default out. --default goes back to the main language. " +
			"A hidden language gets no x-default link until it goes live.\n" +
			"- indexnow: true or false, whether SiteChorus tells search engines about new and changed pages through IndexNow. " +
			"--file takes {\"enabled\": true}; the object `sitechorus settings get indexnow --json` prints cannot be sent back, because only enabled can be changed.\n" +
			"- keep_activity: how long activity entries are kept: 90_days, 1_year (the default), 2_years or forever. Older entries are deleted once a day.\n" +
			"- keep_old_change_records: how long the change records of older versions are kept: 3_months, 1_year (the default) or forever. The current record of each translation is always kept.\n" +
			"- untranslated_post_types, untranslated_taxonomies, copied_meta_keys, ignored_meta_keys, run_paid_jobs_without_confirmation, suggestion, roles, setup: only as JSON with --file, in the form `sitechorus settings get <field> --json` prints. " +
			"suggestion, roles and setup change only what the file names. `sitechorus settings get --help` says what each is.\n\n" +
			"The front: every address of the language that uses it moves (posts, date and author archives, and the archives whose rewrite uses the front; pages and search never carry it), and the old addresses answer one 301, so run the change as a dry run first and tell the person. " +
			"It has no effect while bases_main.front is empty, because the permalink structure then starts with no fixed words. " +
			"A page of that language whose slug equals the front keeps its own address, but its child pages, its page 2 and its feed answer 404, because those addresses now lead below the front.\n\n" +
			"--edition changes only the named language's entry: sitechorus reads the setting, changes what you name and sends the whole entry back. " +
			"People see the change in words, then what the site adds to it, such as that a hidden language gets no x-default link yet, and after a real change of the reader choices the language's new translator lines (`sitechorus editions show <id>`). " +
			"--json prints the site's answer, with its summary.\n\n" +
			"--file holds only the field's value (- reads standard input); `sitechorus settings get <field> --json` prints it in that form. " +
			"A setting that a newer plugin added works with --file. translated_now, rule_sources, bases_main, bases_previous and bases_active are read-only, and what sources holds changes with `sitechorus sources set`. When the site refuses a value, each problem is shown with its field, such as glossary[2].term or translation_notes.de.readers.",
		Examples: []string{
			"sitechorus settings set translatable_post_types post,page,product",
			"sitechorus settings set translatable_post_types --default",
			"sitechorus settings set market_page_post_types page,post --dry-run",
			"sitechorus settings set glossary --file glossary.json --dry-run",
			"sitechorus settings set translation_notes --edition de --readers Austria --measurements readers_first --dry-run",
			"sitechorus settings set translation_notes --edition de --readers default",
			"sitechorus settings set bases --edition de --front artikel --dry-run",
			"sitechorus settings set indexnow true --dry-run",
			"sitechorus settings set x_default fr --dry-run",
			"sitechorus settings set keep_activity 2_years --dry-run",
			"sitechorus settings set delete_data_on_uninstall false",
		},
		Related:      []string{"sitechorus settings get", "sitechorus activity"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := readSettingInput(cmd, args)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("file", "", "Read the value as JSON from this file, or - for standard input")
			cmd.Flags().Bool("empty", false, "Send an empty list, or no notes")
			cmd.Flags().Bool("default", false, "Go back to the default: every public type for the translated type lists, none for the market page lists, the main language for x_default")
			addLanguageFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			in, _ := readSettingInput(cmd, args)
			if in.edition != "" {
				return setLanguageEntry(f, cmd, d, in)
			}
			value := in.value
			if cmd.Flags().Changed("file") {
				var err error
				if value, err = readSettingFile(f, in); err != nil {
					return err
				}
				in.value = value
			}
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			before, err := settingsBefore(ctx, client)
			if err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodPatch, Route: "/settings", Body: mustJSON(map[string]any{in.name: value}), DryRun: f.DryRun(), IdempotencyKey: key}
			resp, err := featureDo(ctx, client, featureSettings, req)
			if err != nil {
				return settingsRefusal(err)
			}
			if resp.Replayed {
				// What was read before this call is what the first one saved.
				before = nil
			}
			return writeOwnWords(f, client, resp, req.DryRun, func(w io.Writer) {
				fmt.Fprintln(w, settingSentence(in, before, resp.Body, req.DryRun))
				writeSummaryRest(w, resp.Body)
			})
		},
	}
}

// writeSummaryRest prints a settings change's summary from its second
// sentence on: the first says what changed, which the command says in its
// own words, and the others add what follows, such as that a hidden
// language gets no x-default link yet. An answer without a summary, from
// an older plugin, prints nothing.
func writeSummaryRest(w io.Writer, body []byte) {
	if summary := summaryOf(body); len(summary) > 1 {
		for _, line := range summary[1:] {
			fmt.Fprintln(w, line)
		}
	}
}

// settingsBefore reads the settings before a change, so the change can say
// what the value was. Changing settings needs only the manage permission
// and reading them needs read, so a login that may change but not read
// them gets nil and the change is still sent.
func settingsBefore(ctx context.Context, client *wpapi.Client) ([]byte, error) {
	resp, err := featureDo(ctx, client, featureSettings, wpapi.Request{Method: http.MethodGet, Route: "/settings"})
	var e *wpapi.Error
	if errors.As(err, &e) && e.Exit == rungrad.ExitForbidden {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// settingSentence says what a change did, or would do, to one setting,
// with its value before when before is known.
func settingSentence(in settingInput, before, after []byte, dryRun bool) string {
	var change settingsChange
	var old, now map[string]json.RawMessage
	_ = json.Unmarshal(before, &old)
	if json.Unmarshal(after, &change) != nil || json.Unmarshal(change.Settings, &now) != nil {
		return "The site answered with an unexpected report."
	}
	if !in.known || in.def.kind == settingJSON {
		switch {
		case !change.Changed:
			return fmt.Sprintf("Nothing to change: %s already has this value.", in.name)
		case dryRun:
			return fmt.Sprintf("Change the setting %s.", in.name)
		}
		return fmt.Sprintf("Changed the setting %s.", in.name)
	}
	s := in.def
	if s.kind == settingBases {
		return basesSentence(in.value, now[s.name], change.Changed, dryRun)
	}
	was, _ := s.describe(old[s.name], nil)
	is, _ := s.describe(now[s.name], nil)
	replaces := s.kind == settingGlossary || s.kind == settingNotes
	if replaces && old != nil {
		// A replaced glossary or set of notes says how many it had.
		var entries map[string]json.RawMessage
		var list []json.RawMessage
		switch {
		case json.Unmarshal(old[s.name], &list) == nil:
			was = strconv.Itoa(len(list))
		case json.Unmarshal(old[s.name], &entries) == nil:
			was = strconv.Itoa(len(entries))
		}
	}
	switch {
	case !change.Changed && replaces:
		return fmt.Sprintf("Nothing to change: %s %s already exactly these (%s).", s.the(), s.verb(), is)
	case !change.Changed:
		return fmt.Sprintf("Nothing to change: %s %s already %s.", s.the(), s.verb(), is)
	}
	wasPart := fmt.Sprintf(" (was %s)", was)
	if old == nil {
		wasPart = ""
	}
	switch {
	case replaces && dryRun:
		return fmt.Sprintf("Replace %s: %s%s.", s.the(), is, wasPart)
	case replaces:
		return fmt.Sprintf("Replaced %s: %s%s.", s.the(), is, wasPart)
	case dryRun:
		return fmt.Sprintf("Set %s to %s%s.", s.the(), is, wasPart)
	}
	return fmt.Sprintf("%s %s now %s%s.", s.sentenceSubject(), s.verb(), is, wasPart)
}

// settingsRefusal shows each problem of a refused setting on its own line
// with its field, such as "glossary[2].term: …".
func settingsRefusal(err error) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != "sitechorus_invalid_setting" {
		return err
	}
	details, _ := e.Details.(map[string]any)
	var lines []string
	if list, ok := details["errors"].([]any); ok {
		for _, item := range list {
			problem, _ := item.(map[string]any)
			field, _ := problem["field"].(string)
			message, _ := problem["message"].(string)
			if field == "" {
				lines = append(lines, message)
				continue
			}
			lines = append(lines, field+": "+message)
		}
	} else if field, ok := details["field"].(string); ok {
		lines = append(lines, field+": "+e.Message)
	}
	if len(lines) == 0 {
		return err
	}
	e.Message = fmt.Sprintf("The site did not save the setting (%s):\n%s", counted(len(lines), "problem"), strings.Join(lines, "\n"))
	return err
}
