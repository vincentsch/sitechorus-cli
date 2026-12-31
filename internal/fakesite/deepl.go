package fakesite

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
)

// DeepL follows the plugin's DeepL source: the site's own DeepL API key,
// checked with DeepL when it is saved and never shown again, the plan's
// use in characters, and the languages DeepL listed at the last check.

// The keys the plugin's lab fake of DeepL accepts: a DeepL API Free key
// with 480,000 of 500,000 characters left, and a paid key whose plan has
// no character limit. DeepL refuses every other key.
const (
	DeepLFreeKey = "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b3f9a:fx"
	DeepLPaidKey = "b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c7c2e"
)

// deeplMaxKeyLength is the longest key the plugin takes.
const deeplMaxKeyLength = 512

// deeplPlan is a plan's use: the characters used and the limit, 0 for a
// plan without a character limit.
type deeplPlan struct{ used, limit int }

// deeplPlans are the plans of the keys DeepL accepts.
var deeplPlans = map[string]deeplPlan{
	DeepLFreeKey: {used: 20000, limit: 500000},
	DeepLPaidKey: {used: 1234567},
}

// deeplTarget is what DeepL does for a target language: formal and
// informal forms, custom instructions and glossaries.
type deeplTarget struct{ formality, instructions, glossary bool }

// deeplTargets are DeepL's target languages by base code, as the plugin's
// fake of DeepL lists them (a base such as en or pt stands for its
// regional targets).
var deeplTargets = map[string]deeplTarget{
	"ar": {glossary: true}, "cs": {glossary: true}, "da": {glossary: true},
	"de": {formality: true, instructions: true, glossary: true},
	"el": {glossary: true}, "en": {instructions: true, glossary: true},
	"es": {formality: true, instructions: true, glossary: true},
	"fi": {glossary: true},
	"fr": {formality: true, instructions: true, glossary: true},
	"it": {formality: true, instructions: true, glossary: true},
	"ja": {formality: true, instructions: true, glossary: true},
	"ko": {instructions: true, glossary: true}, "nb": {glossary: true},
	"nl": {formality: true, glossary: true}, "pl": {formality: true, glossary: true},
	"pt": {formality: true, glossary: true}, "ru": {formality: true, glossary: true},
	"sv": {glossary: true}, "th": {}, "tr": {glossary: true}, "uk": {glossary: true},
	"zh": {instructions: true, glossary: true},
}

// deeplLanguages are the base codes of DeepL's target languages, as a
// source's capabilities.languages lists them after a key check.
var deeplLanguages = []string{"ar", "cs", "da", "de", "el", "en", "es", "fi", "fr", "it", "ja", "ko", "nb", "nl", "pl", "pt", "ru", "sv", "th", "tr", "uk", "zh"}

// deeplAccount is DeepL's saved key and what the last check found, as the
// plugin's Account stores them, with the fake's switches for DeepL itself.
type deeplAccount struct {
	// key is the saved key; "" while none is saved.
	key     string
	savedAt time.Time
	// state is ok, refused (DeepL refuses the key in every call) or
	// unreadable (the site can no longer read it) while a key is saved.
	state string
	// plan is the plan's use at the last check, at checkedAt.
	plan      deeplPlan
	checkedAt time.Time
	// unreachable makes DeepL answer no call; usedUp makes it refuse to
	// translate, as for a plan without characters left.
	unreachable, usedUp bool
	// received are the keys the site was sent, so a test can tell that a
	// key reached the site.
	received []string
}

// reason is why DeepL cannot be used, as the plugin's readiness reason
// says it; "" when it can.
func (a *deeplAccount) reason() string {
	switch {
	case a.key == "":
		return "no_key"
	case a.state == "unreadable":
		return "key_unreadable"
	case a.state == "refused":
		return "key_refused"
	}
	return ""
}

// deeplNextStep is the next step of a readiness reason, a sentence as the
// plugin sends it.
func deeplNextStep(reason string) string {
	if reason == "no_key" {
		return "Add your key in Translation sources."
	}
	return "Replace the key in Translation sources."
}

// endsWith is the last four characters of a key, without the :fx of a
// Free key.
func endsWith(key string) string {
	body := strings.TrimSuffix(key, ":fx")
	if len(body) < 4 {
		return body
	}
	return body[len(body)-4:]
}

// keyView is the saved key without the key itself.
func (a *deeplAccount) keyView() map[string]any {
	if a.key == "" {
		return map[string]any{"saved": false, "ends_with": nil, "plan": nil, "state": "none", "saved_at": nil}
	}
	plan := "paid"
	if strings.HasSuffix(a.key, ":fx") {
		plan = "free"
	}
	return map[string]any{"saved": true, "ends_with": endsWith(a.key), "plan": plan, "state": a.state, "saved_at": a.savedAt.Format(time.RFC3339)}
}

// planUsage is the plan's use at the last check; nil before one.
func (a *deeplAccount) planUsage() any {
	if a.key == "" || a.checkedAt.IsZero() {
		return nil
	}
	var limit, left any
	if a.plan.limit > 0 {
		limit, left = a.plan.limit, max(a.plan.limit-a.plan.used, 0)
	}
	return map[string]any{"used": a.plan.used, "limit": limit, "left": left, "unit": "characters", "checked_at": a.checkedAt.Format(time.RFC3339)}
}

// readinessCheckedAt is when the readiness was last checked: nil without
// a key.
func (a *deeplAccount) readinessCheckedAt() any {
	if a.key == "" || a.checkedAt.IsZero() {
		return nil
	}
	return a.checkedAt.Format(time.RFC3339)
}

// languages are DeepL's target languages from the last key check; nil
// before one.
func (a *deeplAccount) languages() any {
	if a.key == "" || a.checkedAt.IsZero() {
		return nil
	}
	return append([]string{}, deeplLanguages...)
}

// allowance is what is left on the plan, as an estimate's check finds it:
// nil for a plan without a character limit, and when DeepL does not
// answer. The caller holds s.mu.
func (a *deeplAccount) allowance(now time.Time) any {
	if a.key == "" || a.state != "ok" || a.unreachable {
		return nil
	}
	a.checkedAt = now
	if a.plan.limit == 0 {
		return nil
	}
	return map[string]any{"used": a.plan.used, "limit": a.plan.limit, "left": max(a.plan.limit-a.plan.used, 0), "unit": "characters", "checked_at": now.Format(time.RFC3339)}
}

// SetDeepLKey saves key as DeepL's key, as if someone had saved it and
// DeepL accepted it, with the plan of the test key; "" removes it.
func (s *Site) SetDeepLKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.findSource("deepl").deepl
	if key == "" {
		a.key, a.state, a.checkedAt = "", "", time.Time{}
		return
	}
	now := s.offsetNow()
	a.key, a.savedAt, a.state, a.plan, a.checkedAt = key, now, "ok", deeplPlans[key], now
	if a.usedUp && a.plan.limit > 0 {
		a.plan.used = a.plan.limit
	}
}

// SetDeepLKeyState makes the saved key refused (DeepL refuses it in every
// call from now on), unreadable (the site can no longer read it) or ok.
func (s *Site) SetDeepLKeyState(state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.findSource("deepl").deepl.state = state
}

// SetDeepLUnreachable makes DeepL answer no call, or answer again.
func (s *Site) SetDeepLUnreachable(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.findSource("deepl").deepl.unreachable = on
}

// SetDeepLUsedUp uses up the plan of the saved key: DeepL then refuses to
// translate, and run items fail as on a plan without characters left.
func (s *Site) SetDeepLUsedUp(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.findSource("deepl").deepl
	a.usedUp = on
	if on && a.plan.limit > 0 {
		a.plan.used = a.plan.limit
	}
}

// DeepLKeysReceived are the keys the site was sent for DeepL, in order,
// dry runs included.
func (s *Site) DeepLKeysReceived() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.findSource("deepl").deepl.received...)
}

// whiteSpace finds white space in a key.
var whiteSpace = regexp.MustCompile(`\s`)

// deeplKeyRefused refuses a key with sitechorus_deepl_key_invalid at
// api_key, as the plugin's validation error.
func deeplKeyRefused(message string) (int, any) {
	return apiError(400, "sitechorus_deepl_key_invalid", message, map[string]any{"errors": []any{
		map[string]any{"code": "sitechorus_deepl_key_invalid", "field": "api_key", "message": message},
	}})
}

// deeplUnreachable is the refusal when DeepL does not answer.
func deeplUnreachable() (int, any) {
	return apiError(409, "sitechorus_deepl_unreachable", "DeepL did not answer. Try again in a minute.", map[string]any{"source": "deepl"})
}

// changeDeepLKey saves, replaces or removes DeepL's key (nil removes it),
// as the plugin's DeepLSource::change_key does: a dry run only checks the
// key's form, a real save has DeepL check the key first and stores
// nothing when it refuses or does not answer, and a removal forgets the
// key, the plan's use and the languages without contacting DeepL. The
// caller holds s.mu.
func (s *Site) changeDeepLKey(c *call, a *deeplAccount, key *string, now time.Time) (int, any) {
	if key == nil {
		if !c.dryRun && a.key != "" {
			a.key, a.state, a.checkedAt, a.plan = "", "", time.Time{}, deeplPlan{}
			s.logActivity(c, "source_key_changed", "Removed the DeepL key.", nil, "", map[string]any{"source": "deepl", "change": "removed"})
		}
		return 0, nil
	}
	a.received = append(a.received, *key)
	k := strings.TrimSpace(*key)
	if k == "" || len(k) > deeplMaxKeyLength || whiteSpace.MatchString(k) {
		return deeplKeyRefused("Paste the DeepL API key as your DeepL account shows it, under API keys.")
	}
	if c.dryRun {
		return 0, nil
	}
	s.providerCalls++
	if a.unreachable {
		return deeplUnreachable()
	}
	plan, accepted := deeplPlans[k]
	if !accepted {
		return deeplKeyRefused("DeepL did not accept this key. Copy it again from your DeepL account, under API keys.")
	}
	if a.usedUp && plan.limit > 0 {
		plan.used = plan.limit
	}
	change, message := "added", "Added a DeepL key."
	if a.key != "" {
		change, message = "replaced", "Replaced the DeepL key."
	}
	a.key, a.savedAt, a.state, a.plan, a.checkedAt = k, now, "ok", plan, now
	s.logActivity(c, "source_key_changed", message, nil, "", map[string]any{"source": "deepl", "change": change})
	return 0, nil
}

// testDeepL checks DeepL as the plugin's DeepLSource::check_key does: it
// reads the plan's use and the languages, which uses no characters. The
// message is the check's sentence, or "" when there was nothing to check.
// The caller holds s.mu.
func (s *Site) testDeepL(a *deeplAccount, now time.Time) (string, int, any) {
	if a.key == "" || a.state == "unreadable" {
		return "", 0, nil
	}
	s.providerCalls++
	if a.unreachable {
		status, body := deeplUnreachable()
		return "", status, body
	}
	if a.state != "ok" {
		return "", 0, nil
	}
	a.checkedAt = now
	if a.plan.limit == 0 {
		return "DeepL accepted the key. Your DeepL plan has no character limit.", 0, nil
	}
	return fmt.Sprintf("DeepL accepted the key. %s left on your DeepL plan.", plural(max(a.plan.limit-a.plan.used, 0), "character")), 0, nil
}

// deeplNotes says per language other than the main one which of the
// translation notes DeepL follows, in the plugin's words (Notes::facts);
// empty while no key is saved. The caller holds s.mu.
func (s *Site) deeplNotes(a *deeplAccount) map[string]any {
	out := map[string]any{}
	if a.key == "" {
		return out
	}
	main := s.mainID()
	for _, e := range s.editions {
		if e.ID == main {
			continue
		}
		out[e.ID] = s.deeplNote(a, e)
	}
	return out
}

// deeplNote is one language's entry of deeplNotes. The caller holds s.mu.
func (s *Site) deeplNote(a *deeplAccount, e edition) map[string]any {
	result := func(followed, notFollowed []string, sentence string) map[string]any {
		return map[string]any{"followed": nonNil(followed), "not_followed": nonNil(notFollowed), "sentence": sentence, "left_out": false}
	}
	if a.checkedAt.IsZero() {
		return result(nil, nil, fmt.Sprintf("Test the key to see which of your notes DeepL follows for %s.", e.Name))
	}
	target, ok := deeplTargets[baseLanguage(e.Language)]
	if !ok {
		return result(nil, nil, fmt.Sprintf("DeepL does not translate into %s.", e.Name))
	}
	hasTerms := false
	for _, entry := range s.settings.Glossary {
		translations, _ := entry["translations"].(map[string]any)
		if text, _ := translations[e.ID].(string); text != "" {
			hasTerms = true
		}
	}
	form, _ := s.settings.Notes[e.ID]["form_of_address"].(string)
	var followed, notFollowed, missing []string
	if hasTerms {
		if target.glossary {
			followed = append(followed, "glossary")
		} else {
			notFollowed, missing = append(notFollowed, "glossary"), append(missing, "glossaries")
		}
	}
	if form == "formal" || form == "informal" {
		if target.formality || target.instructions {
			followed = append(followed, "form_of_address")
		} else {
			notFollowed, missing = append(notFollowed, "form_of_address"), append(missing, "formal and informal forms")
		}
	}
	if target.instructions {
		followed = append(followed, "instructions")
	} else {
		notFollowed, missing = append(notFollowed, "instructions"), append(missing, "instructions")
	}
	return result(followed, notFollowed, deeplNotesSentence(e.Name, followed, notFollowed, missing))
}

// deeplNotesSentence says which notes DeepL follows for a language, as the
// plugin's Notes::sentence does.
func deeplNotesSentence(name string, followed, notFollowed, missing []string) string {
	// Instructions are always one of the two lists, so a single note is
	// them: "your notes" then, "your other notes" next to the others.
	alone := len(followed)+len(notFollowed) == 1
	labels := make([]string, 0, len(followed))
	for _, note := range followed {
		switch {
		case alone:
			labels = append(labels, "your notes")
		case note == "glossary":
			labels = append(labels, "your glossary")
		case note == "form_of_address":
			labels = append(labels, "the form of address")
		default:
			labels = append(labels, "your other notes")
		}
	}
	these := joinNames(labels)
	if len(notFollowed) == 0 {
		return fmt.Sprintf("For %s, DeepL follows %s.", name, these)
	}
	lacks := eitherOf(missing)
	if len(followed) == 0 {
		return fmt.Sprintf("For %[1]s, DeepL follows none of your notes: it has no %[2]s for %[1]s.", name, lacks)
	}
	return fmt.Sprintf("For %[1]s, DeepL follows %[2]s only: it has no %[3]s for %[1]s.", name, these, lacks)
}

// eitherOf is "a", "a or b" or "a, b or c".
func eitherOf(things []string) string {
	switch len(things) {
	case 1:
		return things[0]
	case 2:
		return things[0] + " or " + things[1]
	}
	return strings.Join(things[:len(things)-1], ", ") + " or " + things[len(things)-1]
}

// checkLanguages refuses a run into a language its source does not
// translate into: DeepL's languages from the last key check. The caller
// holds s.mu.
func (s *Site) checkLanguages(src *source, spec runSpec) (int, any) {
	if src.deepl == nil || src.deepl.languages() == nil {
		return 0, nil
	}
	var ids, names []string
	for _, id := range spec.editions {
		i := s.findEdition(id)
		if i < 0 {
			continue
		}
		if _, ok := deeplTargets[baseLanguage(s.editions[i].Language)]; !ok {
			ids, names = append(ids, id), append(names, s.editions[i].Name)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	return apiError(409, "sitechorus_unsupported_language", fmt.Sprintf("%s does not translate into %s.", src.label, wpList(names)),
		map[string]any{"source": src.id, "editions": ids, "languages": deeplLanguages})
}

// charsOf counts the characters of a part's text as a source that counts
// characters is sent it.
func charsOf(text string) int { return utf8.RuneCountInString(segments.StripMarkers(text)) }

// roundedCount rounds a count to two significant digits (793 to 790,
// 9,812 to 9,800), to the nearest ten from 20 to 99, and keeps it below
// 20, as the plugin's Labels::rounded does.
func roundedCount(n int) int {
	if n < 20 {
		return max(n, 0)
	}
	step := math.Pow(10, math.Max(1, math.Floor(math.Log10(float64(n)))-1))
	return int(math.Round(float64(n)/step) * step)
}

// aboutCharacters is "about 61,000 characters".
func aboutCharacters(n int) string {
	rounded := roundedCount(n)
	if rounded == 1 {
		return "about 1 character"
	}
	return "about " + number(rounded) + " characters"
}

// charactersSentence is the estimate of a source that counts characters
// against the site's plan, as the plugin's
// JobService::characters_sentence words it: what is translated, its words
// and about how many characters, then what is left on the plan, or the
// warning when the run needs more than that.
func charactersSentence(label, what string, words, chars int, allowance any) string {
	sentence := fmt.Sprintf("%s, %s, %s. %s counts characters against your plan.", what, plural(words, "word"), aboutCharacters(chars), label)
	plan, ok := allowance.(map[string]any)
	if !ok {
		return sentence
	}
	left := plan["left"].(int)
	if chars > left {
		return sentence + fmt.Sprintf(" This run needs %[1]s, but your %[2]s plan has %[3]s left. %[2]s stops translating when they run out.", aboutCharacters(chars), label, number(left))
	}
	return sentence + fmt.Sprintf(" Your %s plan has %s left.", label, plural(left, "character"))
}

// quotaExceeded is a run item's error when DeepL's plan has no characters
// left, with the details Runner::fail_from_source keeps and the next step
// NextStep::for_item gives it.
func quotaExceeded() map[string]any {
	return map[string]any{
		"code": "sitechorus_source_failed", "message": "Your DeepL plan has no characters left.",
		"details": map[string]any{"charged": "no", "reason": "quota_exceeded", "status": 456},
		"next_step": map[string]any{
			"text": "Retry the failed items when your plan has characters again, or change your plan in your DeepL account.",
			"docs": errorDocs("sitechorus_source_failed"),
		},
	}
}
