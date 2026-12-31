package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// This file changes one language's entry of a setting: the reader choices
// of its translation notes, and the front of its addresses in bases. Each
// reads the stored setting first and sends the language's whole entry, so
// the choices and words it does not name stay.

// noteChoices are the reader choices of a translation note: the flag of
// settings set and the note's key.
var noteChoices = []struct{ flag, key string }{{"readers", "readers"}, {"measurements", "measurements"}, {"local-facts", "local_facts"}}

// noteDefaults are what the site stores for the fields a translation note
// leaves out. Readers have no default: without them the language's tag
// says where they live.
var noteDefaults = map[string]any{"form_of_address": "default", "instructions": "", "measurements": "original_first", "local_facts": "explain"}

var (
	measurementChoices = []string{"original_first", "readers_first", "as_written"}
	localFactChoices   = []string{"explain", "keep"}
)

const (
	notesExample = "sitechorus settings set translation_notes --edition de --readers Austria"
	frontExample = "sitechorus settings set bases --edition de --front artikel"
)

// addLanguageFlags gives settings set the flags that change one language's
// entry.
func addLanguageFlags(cmd *cobra.Command) {
	cmd.Flags().String("edition", "", "With translation_notes or bases: the language whose entry changes; the other languages keep theirs")
	cmd.Flags().String("readers", "", "With translation_notes --edition: where the readers live, as a country or region, everywhere, or default for what the language's tag gives")
	cmd.Flags().String("measurements", "", "With translation_notes --edition: original_first, readers_first or as_written")
	cmd.Flags().String("local-facts", "", "With translation_notes --edition: explain or keep")
	cmd.Flags().String("front", "", "With bases --edition: the fixed words at the start of the language's post addresses; \"\" removes them")
}

// readLanguageFlags reads --edition with the reader choices or --front
// into in. It leaves in alone when none of them is given. value says
// whether a value was given on the command line.
func readLanguageFlags(cmd *cobra.Command, in *settingInput, value bool) error {
	flags := cmd.Flags()
	var choices []string
	for _, c := range noteChoices {
		if flags.Changed(c.flag) {
			choices = append(choices, "--"+c.flag)
		}
	}
	front, edition := flags.Changed("front"), flags.Changed("edition")
	switch {
	case len(choices) == 0 && !front && !edition:
		return nil
	case len(choices) > 0 && in.name != "translation_notes":
		return usageError(fmt.Sprintf("%s %s only with translation_notes, such as `%s`.", joinAnd(choices...), worksWord(len(choices)), notesExample))
	case front && in.name != "bases":
		return usageError(fmt.Sprintf("--front works only with bases, such as `%s`.", frontExample))
	case edition && in.name != "translation_notes" && in.name != "bases":
		return usageError(fmt.Sprintf("--edition works only with translation_notes (with --readers, --measurements or --local-facts) and with bases (with --front), not with %s.", in.name))
	}
	what, example, named := "translation notes", notesExample, choices
	if in.name == "bases" {
		what, example, named = "address words", frontExample, []string{"--front"}
		if !front {
			named = nil
		}
	}
	for _, other := range []struct {
		given bool
		name  string
	}{{value, "a value"}, {flags.Changed("file"), "--file"}, {flagOn(cmd, "empty"), "--empty"}, {flagOn(cmd, "default"), "--default"}} {
		if !other.given {
			continue
		}
		used := "--edition"
		if len(named) > 0 {
			used = joinAnd(named...)
		}
		return usageError(fmt.Sprintf("%s and %s cannot be combined: %s %s one language's %s and %s the rest, while %s replaces the whole setting.", used, other.name, used, changesWord(len(named)), what, keepsWord(len(named)), other.name))
	}
	if !edition {
		return usageError(fmt.Sprintf("%s %s --edition: the language whose %s change, such as `%s`.", joinAnd(named...), needsWord(len(named)), what, example))
	}
	id, _ := flags.GetString("edition")
	if err := checkEditionID(id); err != nil {
		return err
	}
	switch {
	case in.name == "translation_notes" && len(choices) == 0:
		return usageError(fmt.Sprintf("Name what to change for %s: --readers, --measurements or --local-facts, such as `%s`. To replace all the notes, use --file without --edition.", id, notesExample))
	case in.name == "bases" && !front:
		return usageError(fmt.Sprintf("Name the front for %s with --front, such as `%s`. To set a language's other address words, use --file without --edition.", id, frontExample))
	}
	in.edition = id
	if in.name == "bases" {
		words, _ := flags.GetString("front")
		in.front = &words
		return nil
	}
	in.choices = map[string]any{}
	for _, c := range noteChoices {
		if !flags.Changed(c.flag) {
			continue
		}
		v, _ := flags.GetString(c.flag)
		switch {
		case c.key == "readers" && v == "default":
			in.choices[c.key] = nil
			continue
		case c.key == "measurements" && !contains(measurementChoices, v):
			return usageError(fmt.Sprintf("--measurements is original_first, readers_first or as_written, not %q.", v))
		case c.key == "local_facts" && !contains(localFactChoices, v):
			return usageError(fmt.Sprintf("--local-facts is explain or keep, not %q.", v))
		}
		in.choices[c.key] = v
	}
	return nil
}

func flagOn(cmd *cobra.Command, name string) bool {
	on, _ := cmd.Flags().GetBool(name)
	return on
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func worksWord(n int) string   { return pick(n, "works", "work") }
func needsWord(n int) string   { return pick(n, "needs", "need") }
func changesWord(n int) string { return pick(n, "changes", "change") }
func keepsWord(n int) string   { return pick(n, "keeps", "keep") }

// pick is one for a single flag and many for several.
func pick(n int, one, many string) string {
	if n > 1 {
		return many
	}
	return one
}

// setLanguageEntry changes one language's entry of translation_notes or
// bases: it reads the stored setting, changes the named choices or the
// front, and sends the whole entry. People see the change in words, and
// after a real change of the notes the language's new translator lines.
func setLanguageEntry(f *rungrad.Factory, cmd *cobra.Command, d deps, in settingInput) error {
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
	if before == nil {
		return &wpapi.Error{
			Message: fmt.Sprintf("This login may not read the settings, so sitechorus cannot change one language's entry of %s and keep the others. Nothing was changed.", in.name),
			Exit:    rungrad.ExitForbidden,
			Code:    "cli_settings_unreadable",
			Next:    &wpapi.NextStep{Text: fmt.Sprintf("Log in with the read scope, or send the whole setting with sitechorus settings set %s --file.", in.name)},
		}
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(before, &doc); err != nil {
		return unexpectedAnswer("settings")
	}
	var all map[string]any
	_ = json.Unmarshal(doc[in.name], &all)
	if all == nil {
		all = map[string]any{}
	}
	old, _ := all[in.edition].(map[string]any)
	entry := map[string]any{}
	for k, v := range old {
		entry[k] = v
	}
	var body map[string]any
	if in.name == "bases" {
		if *in.front == "" {
			delete(entry, "front")
		} else {
			entry["front"] = *in.front
		}
		body = map[string]any{"bases": map[string]any{in.edition: entry}}
	} else {
		// The site stores a note whole, so the note goes there whole: a
		// repeated call reads it back with these defaults, and must send
		// what the first one sent to get its answer.
		for k, v := range noteDefaults {
			if _, ok := entry[k]; !ok {
				entry[k] = v
			}
		}
		for k, v := range in.choices {
			entry[k] = v
		}
		all[in.edition] = entry
		body = map[string]any{"translation_notes": all}
	}
	req := wpapi.Request{Method: http.MethodPatch, Route: "/settings", Body: mustJSON(body), DryRun: f.DryRun(), IdempotencyKey: key}
	resp, err := featureDo(ctx, client, featureSettings, req)
	if err != nil {
		return settingsRefusal(err)
	}
	var change settingsChange
	var now map[string]json.RawMessage
	if json.Unmarshal(resp.Body, &change) != nil || json.Unmarshal(change.Settings, &now) != nil {
		return unexpectedAnswer("settings")
	}
	var stored map[string]map[string]any
	_ = json.Unmarshal(now[in.name], &stored)
	if resp.Replayed {
		// The first call changed what was read before this one, so what it
		// was before the change is not known any more.
		old = stored[in.edition]
	}
	name := editionName(ctx, client, in.edition)
	return writeOwnWords(f, client, resp, req.DryRun, func(w io.Writer) {
		if in.name == "bases" {
			fmt.Fprintln(w, frontSentence(name, old, stored[in.edition], doc, change.Changed, req.DryRun))
			writeSummaryRest(w, resp.Body)
			return
		}
		fmt.Fprintln(w, choicesSentence(name, old, stored[in.edition], in.choices, change.Changed, req.DryRun))
		writeSummaryRest(w, resp.Body)
		if !change.Changed || req.DryRun {
			return
		}
		// The lines every source now gets, as the site builds them; a
		// site that cannot say them leaves them out.
		lines, err := translatorLinesOf(cmd, client, in.edition)
		if err != nil || len(lines) == 0 {
			return
		}
		fmt.Fprintf(w, "Translator lines for %s now:\n", name)
		for _, line := range lines {
			fmt.Fprintln(w, "  "+line)
		}
	})
}

// translatorLinesOf reads the lines every translation source gets for a
// language: translator_lines of GET /editions/{id}.
func translatorLinesOf(cmd *cobra.Command, client *wpapi.Client, edition string) ([]string, error) {
	resp, err := client.Do(cmd.Context(), wpapi.Request{Method: http.MethodGet, Route: "/editions/" + edition})
	if err != nil {
		return nil, err
	}
	var view struct {
		Lines []string `json:"translator_lines"`
	}
	if err := json.Unmarshal(resp.Body, &view); err != nil {
		return nil, errors.New("unexpected answer")
	}
	return view.Lines, nil
}

// choiceWords is one reader choice of a stored note in words: absent
// choices are their defaults.
func choiceWords(note map[string]any, key string) string {
	v, _ := note[key].(string)
	switch {
	case v != "":
		return v
	case key == "readers":
		return "the language's default"
	case key == "measurements":
		return "original_first"
	}
	return "explain"
}

var choiceNames = map[string]string{"readers": "readers", "measurements": "measurements", "local_facts": "local facts"}

// choicesSentence says what a change of a language's reader choices did,
// or would do, with each named choice before and after.
func choicesSentence(language string, old, now, named map[string]any, changed, dryRun bool) string {
	var parts []string
	for _, c := range noteChoices {
		if _, ok := named[c.key]; !ok {
			continue
		}
		part := choiceNames[c.key] + " " + choiceWords(now, c.key)
		if was := choiceWords(old, c.key); changed && was != choiceWords(now, c.key) {
			part += fmt.Sprintf(" (was %s)", was)
		}
		parts = append(parts, part)
	}
	list := strings.Join(parts, ", ")
	switch {
	case !changed:
		return fmt.Sprintf("Nothing to change: the translation notes for %s already have %s.", language, list)
	case dryRun:
		return fmt.Sprintf("Change the translation notes for %s: %s.", language, list)
	}
	return fmt.Sprintf("Changed the translation notes for %s: %s.", language, list)
}

// frontSentence says what a change of a language's front did, or would
// do: the words after, and before when they were others, and that addresses
// move with them. While the permalink structure starts with no fixed words
// (bases_main.front is empty), the site ignores a language's front, so no
// address moves.
func frontSentence(language string, old, now map[string]any, doc map[string]json.RawMessage, changed, dryRun bool) string {
	was, _ := old["front"].(string)
	is, _ := now["front"].(string)
	var main struct {
		Front []string `json:"front"`
	}
	_ = json.Unmarshal(doc["bases_main"], &main)
	mainFront := strings.Join(main.Front, ", ")
	idle := doc["bases_main"] != nil && mainFront == ""
	quoted := func(words string) string {
		switch {
		case words != "":
			return fmt.Sprintf("%q", words)
		case mainFront != "":
			return fmt.Sprintf("the main language's %q", mainFront)
		}
		return "none"
	}
	before := ""
	if was != is {
		before = fmt.Sprintf(" (was %s)", quoted(was))
	}
	var change string
	switch {
	case !changed && is == "":
		return fmt.Sprintf("Nothing to change: the addresses of %s have no front of their own.", language)
	case !changed:
		return fmt.Sprintf("Nothing to change: the front of %s's addresses is already %q.", language, is)
	case dryRun && is == "":
		change = fmt.Sprintf("Remove the front of %s's addresses%s", language, before)
	case is == "":
		change = fmt.Sprintf("Removed the front of %s's addresses%s", language, before)
	case dryRun:
		change = fmt.Sprintf("Set the front of %s's addresses to %q%s", language, is, before)
	default:
		change = fmt.Sprintf("The front of %s's addresses is now %q%s", language, is, before)
	}
	if is == "" && !idle {
		change += fmt.Sprintf("; they use %s again", quoted(""))
	}
	var addresses string
	switch {
	case idle && dryRun:
		addresses = "No address would move: the site's permalink structure starts with no fixed words, so a front has no effect for now."
	case idle:
		addresses = "No address moved: the site's permalink structure starts with no fixed words, so a front has no effect for now."
	case dryRun:
		addresses = "Addresses that use it would move, and the old ones would answer one 301."
	case is == "":
		addresses = "Addresses that used it moved, and the old ones answer one 301."
	default:
		addresses = "Addresses that use it moved, and the old ones answer one 301."
	}
	return change + ". " + addresses
}

// basesSentence says what a change of bases from a file did, or would do:
// for each language the file names, its words as the site stored them, or
// that it now has none of its own.
func basesSentence(sent any, stored json.RawMessage, changed, dryRun bool) string {
	named, _ := sent.(map[string]any)
	var now map[string]map[string]any
	_ = json.Unmarshal(stored, &now)
	ids := make([]string, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var parts []string
	for _, id := range ids {
		var words []string
		for _, w := range flatWords(now[id]) {
			words = append(words, w.key+" "+wordList(w.words))
		}
		if len(words) == 0 {
			parts = append(parts, id+": the main language's words")
			continue
		}
		parts = append(parts, id+": "+strings.Join(words, ", "))
	}
	list := strings.Join(parts, "; ")
	switch {
	case len(parts) == 0:
		return "Nothing to change: the file names no language."
	case !changed:
		return "Nothing to change: the address words are already " + list + "."
	case dryRun:
		return "Replace the address words of the languages the file names: " + list + "."
	}
	return "Replaced the address words of the languages the file names: " + list + ". Addresses that use a changed word moved, and the old ones answer one 301."
}

// basesOrder is the order of a language's single address words; the
// words of taxonomies and post types follow by name.
var basesOrder = []string{"front", "author", "search", "page"}

// addressWords is one key of a language's address words with its words.
type addressWords struct {
	key   string
	words []string
}

// flatWords lists the address words of a bases entry, of bases_main or
// of bases_previous in order: the front, author, search and page words,
// then taxonomies and post types by name. Values are a word or a list.
func flatWords(entry map[string]any) []addressWords {
	var out []addressWords
	add := func(key string, v any) {
		switch v := v.(type) {
		case string:
			if v != "" {
				out = append(out, addressWords{key, []string{v}})
			}
		case []any:
			var list []string
			for _, word := range v {
				if s, ok := word.(string); ok {
					list = append(list, s)
				}
			}
			out = append(out, addressWords{key, list})
		}
	}
	for _, key := range basesOrder {
		if v, ok := entry[key]; ok {
			add(key, v)
		}
	}
	for _, group := range []string{"taxonomies", "post_types"} {
		named, _ := entry[group].(map[string]any)
		keys := make([]string, 0, len(named))
		for k := range named {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k, named[k])
		}
	}
	return out
}

func wordsFor(list []addressWords, key string) ([]string, bool) {
	for _, w := range list {
		if w.key == key {
			return w.words, true
		}
	}
	return nil, false
}

func wordList(words []string) string {
	if len(words) == 0 {
		return "none"
	}
	return strings.Join(words, ", ")
}

// wordsLine is one language's address words in a line, such as "front
// blog; author author; category category".
func wordsLine(words []addressWords) string {
	if len(words) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, w.key+" "+wordList(w.words))
	}
	return strings.Join(parts, "; ")
}

// describeEarlierBases shows bases_previous: per language, the address
// words it had before, whose addresses redirect to the current ones.
func describeEarlierBases(previous map[string]map[string]any) (string, []string) {
	if len(previous) == 0 {
		return "none", nil
	}
	ids := make([]string, 0, len(previous))
	for id := range previous {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		lines = append(lines, fmt.Sprintf("  %s: %s", id, wordsLine(flatWords(previous[id]))))
	}
	return counted(len(previous), "language"), lines
}

// describeBases shows the address words: a line with the main language's
// words (bases_main), then a line per language with its words, each with
// the main language's word and the earlier words (bases_previous) beside
// it, and a front that has no effect because the permalink structure
// starts with no fixed words. Sentences pass no doc and get only the count.
func describeBases(bases map[string]map[string]any, doc map[string]json.RawMessage) (string, []string) {
	summary := "none"
	if len(bases) > 0 {
		summary = counted(len(bases), "language")
	}
	if doc == nil {
		return summary, nil
	}
	var active *bool
	_ = json.Unmarshal(doc["bases_active"], &active)
	if active != nil && !*active {
		summary += " (kept, but they do nothing while the site uses plain permalinks)"
	}
	var mainEntry map[string]any
	var previous map[string]map[string]any
	_ = json.Unmarshal(doc["bases_main"], &mainEntry)
	_ = json.Unmarshal(doc["bases_previous"], &previous)
	main := flatWords(mainEntry)
	// Plain permalinks are said once in the summary; otherwise an empty
	// main front means that the site ignores every language's front.
	mainFront, hasFront := wordsFor(main, "front")
	idleFront := hasFront && len(mainFront) == 0 && (active == nil || *active)
	var lines []string
	if mainEntry != nil {
		lines = append(lines, "  main language: "+wordsLine(main))
	}
	ids := map[string]bool{}
	for id := range bases {
		ids[id] = true
	}
	for id := range previous {
		ids[id] = true
	}
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	for _, id := range sorted {
		current, earlier := flatWords(bases[id]), flatWords(previous[id])
		var parts []string
		for _, w := range current {
			part := w.key + " " + wordList(w.words)
			var beside []string
			if m, ok := wordsFor(main, w.key); ok {
				beside = append(beside, "main "+wordList(m))
			}
			if e, ok := wordsFor(earlier, w.key); ok && len(e) > 0 {
				beside = append(beside, "earlier "+wordList(e))
			}
			if w.key == "front" && idleFront && len(w.words) > 0 {
				beside = append(beside, "no effect while the permalink structure starts with no fixed words")
			}
			if len(beside) > 0 {
				part += " (" + strings.Join(beside, "; ") + ")"
			}
			parts = append(parts, part)
		}
		for _, w := range earlier {
			if _, ok := wordsFor(current, w.key); !ok && len(w.words) > 0 {
				parts = append(parts, fmt.Sprintf("%s as in the main language (earlier %s)", w.key, wordList(w.words)))
			}
		}
		lines = append(lines, fmt.Sprintf("  %s: %s", id, strings.Join(parts, "; ")))
	}
	return summary, lines
}
