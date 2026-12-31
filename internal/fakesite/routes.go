package fakesite

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed testdata/openapi.json
var openAPIDocument []byte

// OpenAPIDocument returns the vendored copy of the plugin's OpenAPI document.
func OpenAPIDocument() []byte { return append([]byte(nil), openAPIDocument...) }

type address struct {
	Mode   string `json:"mode"`
	Prefix string `json:"prefix,omitempty"`
	Domain string `json:"domain,omitempty"`
}

// edition is an edition as GET /editions/{id} returns it.
type edition struct {
	ID              string  `json:"id"`
	Language        string  `json:"language"`
	Locale          string  `json:"locale"`
	FallbackLocale  *string `json:"fallback_locale"`
	Name            string  `json:"name"`
	NativeName      string  `json:"native_name"`
	Direction       string  `json:"direction"`
	Address         address `json:"address"`
	FallbackEdition *string `json:"fallback_edition"`
	State           string  `json:"state"`
	Flag            *string `json:"flag"`
	Market          *market `json:"market"`
	ContentPolicy   string  `json:"content_policy"`
	UpdateRule      string  `json:"update_rule"`
	Order           int     `json:"order"`
	Main            bool    `json:"main"`

	// autoTranslate is set while new pages and posts of the main language
	// are translated into this language by themselves.
	autoTranslate *autoTranslate
	// mainName and lines are what Site.view adds for an answer: the main
	// language's name and the translator lines of the language's notes.
	mainName string
	lines    []string
	// standIn and baseName are what Site.view adds for the content
	// policy's sentence: the language that stands in where a page has no
	// version (for market pages, every language of the chain with the
	// language's base language, "German (Switzerland) or German"), and the
	// name of its base language.
	standIn, baseName string
}

// autoTranslate is a language's automatic translation of new pages and
// posts: the source, who turned it on and when.
type autoTranslate struct {
	source, label string
	by            map[string]any
	since         time.Time
}

// autoTranslateView is auto_translate_new as every edition answer carries
// it: off unless SetAutoTranslateNew turned it on, and without a sentence
// for the main language, where new pages and posts are written.
func (e edition) autoTranslateView() map[string]any {
	out := map[string]any{"on": false, "source": nil, "by": nil, "since": nil, "sentence": nil}
	if e.Main {
		return out
	}
	if a := e.autoTranslate; a != nil {
		out["on"], out["source"], out["by"], out["since"] = true, a.source, a.by, a.since.Format(time.RFC3339)
		out["sentence"] = fmt.Sprintf("New pages and posts in %s are translated into %s with %s a few minutes after they are published.", e.mainName, e.Name, a.label)
		return out
	}
	out["sentence"] = fmt.Sprintf("New pages and posts in %s are not translated into %s automatically.", e.mainName, e.Name)
	return out
}

// updateRuleTexts are the sentences the plugin sends as update_rule_text,
// the ones its Language edit screen shows under each update rule.
var updateRuleTexts = map[string]string{
	"publish":   "When a translation source updates a page, the new text replaces the old one right away. Drafts stay drafts.",
	"draft":     "When a translation source updates a published page, visitors keep seeing the current text, and the update waits on What changed until you apply it. Drafts are updated directly.",
	"flag_only": "Translation sources do not update pages in this language. When the original changes, its translations are marked as outdated, and you update them yourself.",
}

// contentPolicyText is the sentence the plugin sends as
// content_policy_text for the content policy hide: what the language's
// pages show where a page has no version in it. Every fake language uses
// hide, and the fake cannot set another policy.
func contentPolicyText(e edition) string {
	switch {
	case e.Main || e.ContentPolicy == "hide" || e.ContentPolicy == "":
	case e.ContentPolicy == "fallback":
		return fmt.Sprintf("%[1]s lists show the %[2]s page where a %[1]s one is missing. Search engines are asked not to index %[1]s pages that show only %[2]s content.", e.Name, e.standIn)
	case e.ContentPolicy == "market_pages" && e.standIn == "":
		return fmt.Sprintf(`%s shows no market pages yet: none of the languages it falls back to is in %s. Choose one under "Falls back to".`, e.Name, e.baseName)
	case e.ContentPolicy == "market_pages":
		return fmt.Sprintf("%[1]s shows the chosen kinds of %[2]s pages at its own address, with its own details, where it has no version of its own. Other pages and posts stay at their %[2]s address.", e.Name, e.standIn)
	}
	return fmt.Sprintf("%[1]s lists show only %[1]s pages. Where a page has no %[1]s version, the switcher links the %[1]s home.", e.Name)
}

// updateRuleScope ends every update_rule_text of a language view: what
// the rule does not cover. The guide lists the rules with their own
// sentences only, as the plugin's does.
const updateRuleScope = "The rule is for translation sources only: parts you send yourself, such as with sitechorus segments apply, and edits by hand are saved at once."

// MarshalJSON adds the read-only fields every edition answer carries: the
// sentences of the update rule, with what it does not cover, and of the
// content policy, the earlier addresses (none in the fake), the automatic
// translation of new pages and posts, and the translator lines. A site
// whose plugin predates the sentences drops them again (see decorate).
func (e edition) MarshalJSON() ([]byte, error) {
	type plain edition
	lines := append([]string{}, e.lines...)
	return json.Marshal(struct {
		plain
		ContentPolicyText string         `json:"content_policy_text"`
		UpdateRuleText    string         `json:"update_rule_text"`
		PreviousAddresses []any          `json:"previous_addresses"`
		AutoTranslateNew  map[string]any `json:"auto_translate_new"`
		TranslatorLines   []string       `json:"translator_lines"`
	}{plain(e), contentPolicyText(e), updateRuleTexts[e.UpdateRule] + " " + updateRuleScope, []any{}, e.autoTranslateView(), lines})
}

// view is an edition as answers show it, with what depends on the rest of
// the site: the main language's name and the translator lines of the
// language's notes. The caller holds s.mu.
func (s *Site) view(e edition) edition {
	for _, m := range s.editions {
		if m.Main {
			e.mainName = m.Name
		}
	}
	e.lines = translatorLines(s.settings.Notes[e.ID], e.Market)
	e.standIn, e.baseName = e.mainName, baseLanguage(e.Language)
	if e.FallbackEdition != nil {
		if i := s.findEdition(*e.FallbackEdition); i >= 0 {
			e.standIn = s.editions[i].Name
		}
	}
	if e.ContentPolicy == "market_pages" {
		var names []string
		for _, other := range s.marketChain(e) {
			names = append(names, other.Name)
		}
		e.standIn = strings.Join(names, " or ")
		for _, other := range s.editions {
			if strings.EqualFold(other.Language, e.baseName) {
				e.baseName = other.Name
			}
		}
	}
	return e
}

// SetAutoTranslateNew turns on the automatic translation of new pages and
// posts into a language with a source, for the fixture user since at, as a
// person does on the language's page; an empty source turns it off.
func (s *Site) SetAutoTranslateNew(edition, source string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.findEdition(edition)
	if i < 0 {
		return
	}
	s.editions[i].autoTranslate = nil
	if src := s.findSource(source); src != nil {
		s.editions[i].autoTranslate = &autoTranslate{source: src.id, label: src.label, by: map[string]any{"id": 1, "name": "Lena Hartmann"}, since: at.UTC()}
	}
}

func newEdition(id, language, locale, name, native string, order int) edition {
	return edition{
		ID: id, Language: language, Locale: locale, Name: name, NativeName: native,
		Direction: "ltr", Address: address{Mode: "prefix", Prefix: id}, State: "hidden",
		ContentPolicy: "hide", UpdateRule: "publish", Order: order,
	}
}

// seedEditions is the fixture site's languages: English (main), German, a
// hidden Spanish edition, and a hidden edition "empty" without content for
// deletion probes.
func seedEditions() []edition {
	en := newEdition("en", "en", "en_US", "English", "English", 0)
	en.Main, en.State, en.Address = true, "live", address{Mode: "root"}
	de := newEdition("de", "de", "de_DE", "German", "Deutsch", 1)
	de.State = "live"
	es := newEdition("es", "es", "es_ES", "Spanish", "Español", 2)
	empty := newEdition("empty", "eo", "eo", "Empty", "Empty", 3)
	return []edition{en, de, es, empty}
}

func (s *Site) sortedEditions() []edition {
	s.mu.Lock()
	out := append([]edition(nil), s.editions...)
	s.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// sortedViews are the editions in display order as answers show them.
func (s *Site) sortedViews() []edition {
	out := s.sortedEditions()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range out {
		out[i] = s.view(out[i])
	}
	return out
}

func (s *Site) discovery(r *http.Request, c *call) (int, any) {
	type discoveryEdition struct {
		ID         string `json:"id"`
		Language   string `json:"language"`
		Locale     string `json:"locale"`
		Name       string `json:"name"`
		NativeName string `json:"native_name"`
		Direction  string `json:"direction"`
		State      string `json:"state"`
		Main       bool   `json:"main"`
		URL        string `json:"url"`
	}
	editions := []discoveryEdition{}
	main := ""
	for _, e := range s.sortedEditions() {
		if e.Main {
			main = e.ID
		}
		if e.State != "live" && !c.caller.has("read") {
			continue
		}
		home := s.baseURL(r) + "/"
		if e.Address.Mode == "prefix" {
			home += e.Address.Prefix + "/"
		}
		editions = append(editions, discoveryEdition{e.ID, e.Language, e.Locale, e.Name, e.NativeName, e.Direction, e.State, e.Main, home})
	}
	permalinks := "pretty"
	if s.opts.Plain {
		permalinks = "plain"
	}
	doc := map[string]any{
		"name":           "Fixture Site",
		"url":            s.baseURL(r),
		"plugin_version": s.pluginVersion(),
		"api": map[string]any{
			"namespace": namespace,
			"version":   s.opts.APIVersion,
			"root":      s.root(r),
			"openapi":   s.routeURL(r, "/openapi.json"),
		},
		"permalinks": permalinks,
		"authentication": map[string]any{
			"methods":              []string{"cookie", "application_password", "token"},
			"authenticated":        c.caller.loggedIn(),
			"oauth_metadata":       s.routeURL(r, "/oauth/metadata"),
			"authorization_header": c.caller.headerArrived,
		},
		"main_edition": main,
		"editions":     editions,
	}
	if s.opts.Legacy {
		return 200, doc
	}
	if s.has(WorkGuide) {
		api := doc["api"].(map[string]any)
		api["guide"] = s.routeURL(r, "/guide")
		api["docs"] = docsURL
		doc["authentication"].(map[string]any)["login_hint"] = "sitechorus login " + s.baseURL(r)
	}
	features := map[string]any{
		"segments": true, "coverage": true, "jobs": true, "sources": s.sourceFlags(),
		"seo":           map[string]any{"integration": nil, "fields": []string{}},
		"polylang_data": s.polylangWaiting(), "waiting_for_import": false,
	}
	if s.has(WorkMarkets) {
		features["markets"] = true
	}
	for name, value := range s.opts.Features {
		if value == nil {
			delete(features, name)
		} else {
			features[name] = value
		}
	}
	doc["features"] = features
	doc["limits"] = map[string]any{"list_limit_max": 200, "segments_per_put": segmentsPerPut, "job_items_max": jobItemsMax}
	return 200, doc
}

// docsURL is the API documentation discovery links as api.docs.
const docsURL = "https://www.sitechorus.com/docs/api/"

// jobItemsMax is the most items one run may have.
const jobItemsMax = 500

// sourceFlags is discovery's features.sources: each source with its ready
// state and reason.
func (s *Site) sourceFlags() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []any{}
	for _, src := range s.sources {
		isReady, reason := src.readiness()
		out = append(out, map[string]any{"id": src.id, "ready": isReady, "reason": reason})
	}
	return out
}

// segmentsPerPut is the most parts one PUT …/segments accepts.
const segmentsPerPut = 200

// pluginVersion is the version discovery reports: 0.1.0 for the fake's
// oldest plugin (Options.Legacy), 0.2.0 for every other. Both are only the
// fake's labels for the two plugins it simulates, not the versions of real
// releases: the CLI shows the version, but decides by the features and the
// routes a site has.
func (s *Site) pluginVersion() string {
	if s.opts.Legacy {
		return "0.1.0"
	}
	return "0.2.0"
}

func (s *Site) me(r *http.Request, c *call) (int, any) {
	auth := map[string]any{
		"method":     "token",
		"scopes":     c.caller.scopes,
		"expires_at": nil,
		"client":     nil,
		"connection": "01JC0NNECT10N0000000000000",
	}
	if conn := c.caller.conn; conn != nil {
		view := conn.view()
		auth["client"], auth["connection"] = view["client"], conn.id
		if c.caller.expiresAt != nil {
			auth["expires_at"] = c.caller.expiresAt.Format(time.RFC3339)
		}
	}
	return 200, map[string]any{
		"user_id":        1,
		"display_name":   "Fixture Admin",
		"email":          "admin@example.test",
		"capabilities":   []string{"sitechorus_manage", "sitechorus_translate"},
		"authentication": auth,
	}
}

func (s *Site) openAPI(r *http.Request, c *call) (int, any) {
	var doc map[string]any
	if err := json.Unmarshal(openAPIDocument, &doc); err != nil {
		return apiError(500, "sitechorus_request_failed", "The API description could not be built.", nil)
	}
	doc["servers"] = []map[string]any{{"url": s.root(r)}}
	return 200, doc
}

const cursorPrefix = "editions:"

func (s *Site) listEditions(r *http.Request, c *call) (int, any) {
	limit := 50
	if v := c.query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return apiError(400, "sitechorus_invalid_parameter", "limit must be a number from 1 to 200.", map[string]any{"params": map[string]any{"limit": "Use a number from 1 to 200."}})
		}
		limit = n
	}
	all := s.sortedViews()
	start := 0
	if cur := c.query.Get("cursor"); cur != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cur)
		after, ok := strings.CutPrefix(string(raw), cursorPrefix)
		if err != nil || !ok {
			return apiError(400, "sitechorus_invalid_cursor", "The cursor does not belong to this list. Start again without one.", nil)
		}
		start = len(all)
		for i, e := range all {
			if e.ID == after {
				start = i + 1
				break
			}
		}
	}
	end := start + limit
	if end > len(all) {
		end = len(all)
	}
	items := all[start:end]
	var next *string
	if end < len(all) {
		cur := base64.RawURLEncoding.EncodeToString([]byte(cursorPrefix + all[end-1].ID))
		next = &cur
	}
	return 200, map[string]any{"items": items, "next_cursor": next}
}

func (s *Site) getEdition(r *http.Request, c *call) (int, any) {
	id := c.params[0]
	for _, e := range s.sortedViews() {
		if e.ID == id {
			return 200, e
		}
	}
	return editionNotFound(id)
}

// editionIDRule is the plugin's sentence for every refused language ID.
const editionIDRule = `The language ID must be lowercase letters and numbers with at least one letter, optionally joined by hyphens, at most 20 characters, for example "de" or "de-at". "all", "none" and "default" are reserved.`

var (
	editionIDForm   = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	editionIDLetter = regexp.MustCompile(`[a-z]`)
)

// validEditionID is the plugin's rule for a new language's ID: lowercase
// letters and digits with at least one letter, joined by single hyphens,
// at most 20 characters, and not reserved.
func validEditionID(id string) bool {
	return len(id) <= 20 && editionIDForm.MatchString(id) && editionIDLetter.MatchString(id) && id != "all" && id != "none" && id != "default"
}

func editionNotFound(id string) (int, any) {
	return apiError(404, "sitechorus_edition_not_found", fmt.Sprintf("There is no language with the ID %q.", id), map[string]any{"edition": id})
}

func (s *Site) createEdition(r *http.Request, c *call) (int, any) {
	problems := map[string]any{}
	field := func(name string) string {
		v, ok := c.body[name].(string)
		if !ok || strings.TrimSpace(v) == "" {
			problems[name] = name + " is required."
		}
		return v
	}
	id, language, locale, name := field("id"), field("language"), field("locale"), field("name")
	if len(problems) > 0 {
		return apiError(400, "sitechorus_invalid_parameter", "Some fields are missing or not valid.", map[string]any{"params": problems})
	}
	if s.has(WorkIndexNow) && !validEditionID(strings.TrimSpace(id)) {
		problem := map[string]any{"code": "sitechorus_invalid_edition_id", "field": "id", "message": editionIDRule}
		return apiError(400, "sitechorus_invalid_edition_id", editionIDRule, map[string]any{"errors": []any{problem}})
	}
	e := newEdition(id, language, locale, name, name, 0)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findEdition(id) >= 0 {
		return apiError(409, "sitechorus_edition_exists", fmt.Sprintf("There is already a language with the ID %q.", id), map[string]any{"edition": id})
	}
	if _, refusal := s.applyEditionFields(&e, c.body); refusal != nil {
		return refusal.answer(map[string]any{"edition": id})
	}
	e.Order = len(s.editions)
	report := map[string]any{"action": "create", "dry_run": c.dryRun, "changed": true, "edition": s.view(e)}
	if c.dryRun {
		return 200, report
	}
	s.editions = append(s.editions, e)
	return 201, report
}
