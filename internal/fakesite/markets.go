package fakesite

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// market is a language's market details, as Market in the plugin's
// documents defines them: the country it is for, its currency (nil for
// none), its units and extra details by short lowercase key.
type market struct {
	Country  string         `json:"country"`
	Currency *string        `json:"currency"`
	Units    string         `json:"units"`
	Data     map[string]any `json:"data"`
}

// MarshalJSON writes data as an object also when it is empty.
func (m market) MarshalJSON() ([]byte, error) {
	type plain market
	if m.Data == nil {
		m.Data = map[string]any{}
	}
	return json.Marshal(plain(m))
}

func (m *market) same(other *market) bool {
	a, _ := json.Marshal(m)
	b, _ := json.Marshal(other)
	return string(a) == string(b)
}

var (
	marketCountry  = regexp.MustCompile(`^[A-Z]{2}$`)
	marketCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
	marketKey      = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
)

// marketRefusal is a market the plugin refuses, with the field it names.
type marketRefusal struct{ field, message string }

// readMarket checks a market as PUT /editions/{id}/market takes it, with
// the plugin's messages (EditionValidator).
func readMarket(v map[string]any) (*market, *marketRefusal) {
	for field := range v {
		switch field {
		case "country", "currency", "units", "data":
		default:
			return nil, &marketRefusal{"market", `Market data has the fields "country", "currency", "units" and "data", or is empty for a plain language.`}
		}
	}
	m := &market{Units: "metric", Data: map[string]any{}}
	country, _ := v["country"].(string)
	if !marketCountry.MatchString(country) {
		return nil, &marketRefusal{"market.country", `The market country must be a two-letter country code like "AT".`}
	}
	m.Country = country
	if raw, ok := v["currency"]; ok && raw != nil {
		code, _ := raw.(string)
		if !marketCurrency.MatchString(code) {
			return nil, &marketRefusal{"market.currency", `The market currency must be a three-letter currency code like "EUR".`}
		}
		m.Currency = &code
	}
	if raw, ok := v["units"]; ok {
		units, _ := raw.(string)
		if units != "metric" && units != "imperial" {
			return nil, &marketRefusal{"market.units", `The market units must be "metric" or "imperial".`}
		}
		m.Units = units
	}
	if raw, ok := v["data"]; ok && raw != nil {
		data, isMap := raw.(map[string]any)
		if !isMap {
			return nil, &marketRefusal{"market.data", "Market data must map short lowercase keys to text, numbers or true and false."}
		}
		for key, value := range data {
			fits := marketKey.MatchString(key)
			switch value := value.(type) {
			case string:
				fits = fits && utf8.RuneCountInString(value) <= 1000
			case float64, bool:
			default:
				fits = false
			}
			if !fits {
				return nil, &marketRefusal{"market.data", "Market data must map short lowercase keys to text, numbers or true and false."}
			}
			m.Data[key] = value
		}
	}
	return m, nil
}

// countryNames and currencyNames are the names the fake's sentences use;
// a code it does not know reads as itself.
var countryNames = map[string]string{
	"AT": "Austria", "CH": "Switzerland", "DE": "Germany", "ES": "Spain", "FR": "France",
	"GB": "United Kingdom", "MX": "Mexico", "US": "United States", "BE": "Belgium", "NL": "Netherlands",
}

var currencyNames = map[string]string{"EUR": "Euro", "CHF": "Swiss Franc", "USD": "US Dollar", "GBP": "British Pound", "MXN": "Mexican Peso"}

func countryName(code string) string {
	if name, ok := countryNames[code]; ok {
		return name
	}
	return code
}

func currencyName(code string) string {
	if name, ok := currencyNames[code]; ok {
		return name
	}
	return code
}

// regionOf is the region of a language tag, such as AT for de-AT, or "".
func regionOf(language string) string {
	parts := strings.Split(language, "-")
	if len(parts) < 2 || len(parts[len(parts)-1]) != 2 {
		return ""
	}
	return strings.ToUpper(parts[len(parts)-1])
}

// marketSummary is what setting a language's market details says, as the
// plugin's EditionService::market_summary writes it.
func marketSummary(e edition, dryRun bool) []string {
	m := e.Market
	if m == nil {
		return []string{fmt.Sprintf("%s has no market details.", e.Name)}
	}
	parts := []string{countryName(m.Country)}
	if m.Currency != nil {
		parts = append(parts, currencyName(*m.Currency))
	}
	if m.Units == "imperial" {
		parts = append(parts, "imperial units")
	} else {
		parts = append(parts, "metric units")
	}
	if n := len(m.Data); n > 0 {
		parts = append(parts, plural(n, "extra detail"))
	}
	sentence := fmt.Sprintf("%s now has market details: %s.", e.Name, listWords(parts))
	if dryRun {
		sentence = fmt.Sprintf("%s gets market details: %s.", e.Name, listWords(parts))
	}
	out := []string{sentence}
	if region := regionOf(e.Language); region != "" && region != m.Country {
		out = append(out, fmt.Sprintf("The country, %s, differs from the language's region, %s.", countryName(m.Country), countryName(region)))
	}
	return out
}

// marketRequired refuses a language that shows market pages without
// market details, as the plugin's check_market_policy does: removing
// says to choose another content policy first, choosing the policy says
// to add the details first.
func marketRequired(e edition, removing bool) (int, any) {
	if removing {
		return apiError(409, "sitechorus_market_required", fmt.Sprintf(`%s shows market pages, which need market details. Choose another option under "When a page is not translated" first.`, e.Name), map[string]any{"edition": e.ID, "field": "market"})
	}
	return apiError(409, "sitechorus_market_required", fmt.Sprintf("%s has no market details, so it cannot show market pages. Add its market details first.", e.Name), map[string]any{"edition": e.ID, "field": "content_policy"})
}

// setMarket is PUT /editions/{id}/market: the whole market, as the request
// names it, with the plugin's summary on both calls.
func (s *Site) setMarket(r *http.Request, c *call) (int, any) {
	id := c.params[0]
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.findEdition(id)
	if i < 0 {
		return editionNotFound(id)
	}
	body := copyMap(c.body)
	delete(body, "dry_run")
	m, refusal := readMarket(body)
	if refusal != nil {
		return apiError(400, "sitechorus_invalid_market", refusal.message, map[string]any{"edition": id, "field": refusal.field})
	}
	before := s.editions[i]
	after := before
	after.Market = m
	fields := []string{}
	if before.Market == nil || !before.Market.same(m) {
		fields = append(fields, "market")
	}
	if !c.dryRun && len(fields) > 0 {
		s.editions[i] = after
		s.logActivity(c, "edition_updated", fmt.Sprintf("Changed the market details of %s.", after.Name), nil, id, map[string]any{"fields": fields})
	}
	out := s.editionChanged("update", c.dryRun, fields, before, after)
	out["summary"] = marketSummary(after, c.dryRun)
	return 200, out
}

// clearMarket is DELETE /editions/{id}/market, refused while the language
// shows market pages.
func (s *Site) clearMarket(r *http.Request, c *call) (int, any) {
	id := c.params[0]
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.findEdition(id)
	if i < 0 {
		return editionNotFound(id)
	}
	before := s.editions[i]
	if before.ContentPolicy == "market_pages" && !before.Main {
		return marketRequired(before, true)
	}
	after := before
	after.Market = nil
	fields := []string{}
	if before.Market != nil {
		fields = append(fields, "market")
	}
	summary := fmt.Sprintf("%s has no market details.", before.Name)
	switch {
	case len(fields) > 0 && c.dryRun:
		summary = fmt.Sprintf("The market details of %s would be removed.", before.Name)
	case len(fields) > 0:
		summary = fmt.Sprintf("Removed the market details of %s.", before.Name)
		s.editions[i] = after
		s.logActivity(c, "edition_updated", summary, nil, id, map[string]any{"fields": fields})
	}
	out := s.editionChanged("update", c.dryRun, fields, before, after)
	out["summary"] = []string{summary}
	return 200, out
}

// AddMarketLanguage adds German (Austria) to the site: de-at at /at/, a
// hidden language that falls back to German. With details it has the
// market details of Austria (Euro, metric units and two extra details,
// hotline and partner_tag) and shows market pages, as a person sets them
// up in wp-admin; without, it is a plain language.
func (s *Site) AddMarketLanguage(details bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findEdition("de-at") >= 0 {
		return
	}
	order := 0
	for _, e := range s.editions {
		order = max(order, e.Order)
	}
	fallback := "de"
	e := edition{
		ID: "de-at", Language: "de-AT", Locale: "de_AT", Name: "German (Austria)", NativeName: "Deutsch (Österreich)",
		Direction: "ltr", Address: address{Mode: "prefix", Prefix: "at"}, FallbackEdition: &fallback, State: "hidden",
		ContentPolicy: "hide", UpdateRule: "publish", Order: order + 1,
	}
	if details {
		euro := "EUR"
		e.Market = &market{Country: "AT", Currency: &euro, Units: "metric", Data: map[string]any{"hotline": "+43 1 234 56 78", "partner_tag": "at-2026"}}
		e.ContentPolicy = "market_pages"
	}
	s.editions = append(s.editions, e)
}

// SetMarketPageTypes chooses the post types and taxonomies market
// languages show as market pages (market_page_post_types and
// market_page_taxonomies), as a person does in the settings.
func (s *Site) SetMarketPageTypes(postTypes, taxonomies []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.MarketPagePostTypes = append([]string{}, postTypes...)
	s.settings.MarketPageTaxonomies = append([]string{}, taxonomies...)
}

// TrashPost moves a post to the trash, as a person does in wp-admin. A
// translation in the trash counts as missing in its language; an adapted
// version keeps its place there as a draft.
func (s *Site) TrashPost(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.findObject("post", id); o != nil {
		o.Trashed = true
	}
}

// showsMarketPages reports whether a language shows market pages: it has
// market details and the content policy market_pages, and is not the
// main language. The caller holds s.mu.
func (s *Site) showsMarketPages(e edition) bool {
	return !e.Main && e.Market != nil && e.ContentPolicy == "market_pages"
}

// marketChain is the languages a market language takes its market pages
// from: those of its fallback chain with its base language, nearest
// first. The caller holds s.mu.
func (s *Site) marketChain(e edition) []edition {
	var out []edition
	seen := map[string]bool{e.ID: true}
	for next := e.FallbackEdition; next != nil && !seen[*next]; {
		i := s.findEdition(*next)
		if i < 0 {
			break
		}
		other := s.editions[i]
		seen[other.ID] = true
		if baseLanguage(other.Language) == baseLanguage(e.Language) {
			out = append(out, other)
		}
		next = other.FallbackEdition
	}
	return out
}

// marketStandIn is the version a market language shows of o's group as a
// market page: the published version of the nearest language of its
// chain with its base language. The caller holds s.mu.
func (s *Site) marketStandIn(o *object, e edition) *object {
	for _, other := range s.marketChain(e) {
		v := s.versionIn(o, other.ID)
		if v != nil && !v.Trashed && (v.Kind == "term" || v.PostStatus == "publish") {
			return v
		}
	}
	return nil
}

// originOf is the original of o's group, or o itself when it has no
// group. The caller holds s.mu.
func (s *Site) originOf(o *object) *object {
	if o.Group == "" {
		return o
	}
	for _, m := range s.members(o.Kind, o.Group) {
		if m.Role == "original" {
			return m
		}
	}
	return o
}

// slug is a post's address word: its own slug, or one made from its title.
func (o *object) slug() string {
	if o.Slug != "" {
		return o.Slug
	}
	return slugOf(o.Title)
}

// addressHolder is the published post of a market language, or of a
// language it shows first, that already answers at the address a market
// page of v would get there. The caller holds s.mu.
func (s *Site) addressHolder(v *object, e edition) *object {
	for _, other := range s.objects {
		if other.Kind != v.Kind || other.Edition != e.ID || other.Trashed || (other.Group != "" && other.Group == v.Group) || other == v {
			continue
		}
		if (other.Kind == "term" || other.PostStatus == "publish") && other.slug() == v.slug() {
			return other
		}
	}
	return nil
}

// pair is what one language has of an object's group, as the translation
// entries and members say it.
type pair struct {
	member                     *object
	status                     string
	leftBy, marketReason       string
	takenBy                    *object
	marketPage                 *object
	needsUpdate                bool
	conflicts                  int
	changedParts               *int
	marketEdition, marketTitle string
}

// pairOf is the state of o's group in an edition: its version there with
// its status, or why it has none: a market page, left out of the market,
// kept only in its own language, or missing. The caller holds s.mu.
func (s *Site) pairOf(o *object, editionID string) pair {
	member := s.versionIn(o, editionID)
	if member != nil && member.Trashed && member.Role == "translation" {
		// A translation in the trash counts as missing.
		member = nil
	}
	if member != nil {
		p := pair{member: member}
		switch member.Role {
		case "translation":
			p.status = s.memberStatus(member)
			src := s.sourceOf(member)
			// Without a baseline nothing is compared, so no work is known
			// to be outstanding.
			_, p.needsUpdate = statusOf(src, member)
			p.needsUpdate = p.needsUpdate && member.Track != nil && member.Track.accepted != nil
			if src != nil && member.Track != nil && member.Track.accepted != nil {
				st := stateOf(src, member.Track)
				p.conflicts = len(st.decisions)
				if p.status == "outdated" {
					n := len(st.changed) + len(st.added) + len(st.removed) + min(len(st.markup), 1)
					p.changedParts = &n
				}
			}
		case "adaptation":
			src := s.sourceOf(member)
			p.status, p.needsUpdate = statusOf(src, member)
			if member.Trashed {
				p.status = "draft"
			}
			if src != nil && member.Track != nil && member.Track.accepted != nil {
				st := stateOf(src, member.Track)
				if p.status == "outdated" {
					n := len(st.changed) + len(st.added) + len(st.removed) + min(len(st.markup), 1) + len(st.decisions)
					p.changedParts = &n
				}
			}
		}
		return p
	}
	origin := s.originOf(o)
	if origin.Role == "market_only" {
		return pair{status: "left_untranslated", leftBy: "market_only"}
	}
	i := s.findEdition(editionID)
	if i < 0 || !s.showsMarketPages(s.editions[i]) {
		return pair{status: "missing"}
	}
	e := s.editions[i]
	stand := s.marketStandIn(o, e)
	if stand == nil {
		return pair{status: "missing"}
	}
	chosen := s.settings.MarketPagePostTypes
	if stand.Kind == "term" {
		chosen = s.settings.MarketPageTaxonomies
	}
	switch {
	case !containsText(chosen, stand.Type):
		return pair{status: "left_untranslated", leftBy: "market", marketReason: "type"}
	case origin.LeftOut[editionID]:
		return pair{status: "left_untranslated", leftBy: "market", marketReason: "left_out"}
	}
	if holder := s.addressHolder(stand, e); holder != nil {
		return pair{status: "left_untranslated", leftBy: "market", marketReason: "address", takenBy: holder}
	}
	return pair{status: "market_page", marketPage: stand}
}

// marketURL is the market address a market language shows a page at.
// The caller holds s.mu.
func (s *Site) marketURL(r *http.Request, editionID string, stand *object) any {
	i := s.findEdition(editionID)
	if i < 0 || stand == nil {
		return nil
	}
	if stand.Kind == "term" {
		return s.editionHome(r, s.editions[i]) + stand.Type + "/" + stand.slug() + "/"
	}
	return s.editionHome(r, s.editions[i]) + stand.slug() + "/"
}

// takenByView is the post or term that has a market address, as the
// entries name it.
func takenByView(holder *object) any {
	if holder == nil {
		return nil
	}
	return map[string]any{"kind": holder.Kind, "id": holder.ID, "edition": holder.Edition, "title": holder.Title}
}

// ownPath is a post's own address without the site's own address, in its
// own language: "/de/impressum/". The caller holds s.mu.
func (s *Site) ownPath(o *object) string {
	if i := s.findEdition(o.Edition); i >= 0 {
		return s.marketPath(s.editions[i], o.slug())
	}
	return "/" + o.slug() + "/"
}

// marketPath is a market address without the site's own address, as the
// plugin's sentences write it: "/at/impressum/".
func (s *Site) marketPath(e edition, slug string) string {
	if e.Address.Mode == "prefix" {
		return "/" + e.Address.Prefix + "/" + slug + "/"
	}
	return "/" + slug + "/"
}

// setMarketPage is POST /content/post/{id}/market-page: leave an original
// out of a market language, or show it there again.
func (s *Site) setMarketPage(r *http.Request, c *call) (int, any) {
	editionID, _ := c.body["edition"].(string)
	shown, isBool := c.body["shown"].(bool)
	if editionID == "" || !isBool {
		return apiError(400, "sitechorus_invalid_parameter", "Name the market language with edition and say with shown whether the page is shown there.", map[string]any{"params": map[string]any{"edition": "edition is required.", "shown": "shown is true or false."}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, status, body := s.pathObject("post", c.params[0])
	if o == nil {
		return status, body
	}
	i := s.findEdition(editionID)
	if i < 0 {
		return editionNotFound(editionID)
	}
	e := s.editions[i]
	if o.Role == "translation" || o.Role == "adaptation" {
		return apiError(409, "sitechorus_not_an_original", "This is a version of another post. Show or leave out its original instead.", map[string]any{"kind": "post", "id": o.ID, "source_id": o.SourceID})
	}
	if e.ID == o.Edition {
		return apiError(409, "sitechorus_not_a_market", fmt.Sprintf("This is written in %s, so it is never a market page there.", e.Name), map[string]any{"kind": "post", "id": o.ID, "edition": e.ID})
	}
	if e.Market == nil {
		return apiError(409, "sitechorus_not_a_market", fmt.Sprintf("%s has no market details, so it shows no market pages. Add market details to it first.", e.Name), map[string]any{"kind": "post", "id": o.ID, "edition": e.ID})
	}
	stand := s.marketStandIn(o, e)
	if stand == nil {
		stand = o
	}
	path := s.marketPath(e, stand.slug())
	if shown {
		if holder := s.addressHolder(stand, e); holder != nil {
			status, body := apiError(409, "sitechorus_slug_taken",
				fmt.Sprintf("%s is already the address of %q in %s, so %q cannot be shown there. Link the two as versions of each other, or change the address of one of them.", path, holder.Title, e.Name, stand.Title),
				map[string]any{"edition": e.ID, "conflicts": []any{map[string]any{"object": stand.ref(), "slug": stand.slug(), "edition": e.ID, "conflicts_with": holder.ref()}}})
			return status, body
		}
	}
	changed := shown == o.LeftOut[e.ID]
	after := *o
	after.LeftOut = copyMap(o.LeftOut)
	if after.LeftOut == nil {
		after.LeftOut = map[string]bool{}
	}
	if shown {
		delete(after.LeftOut, e.ID)
	} else {
		after.LeftOut[e.ID] = true
	}
	// The pair afterwards, as the plugin reports it also for a dry run.
	saved := o.LeftOut
	o.LeftOut = after.LeftOut
	p := s.pairOf(o, e.ID)
	if c.dryRun || !changed {
		o.LeftOut = saved
	}
	var summary []string
	own := s.versionIn(o, e.ID)
	switch {
	case !s.showsMarketPages(e):
		summary = []string{fmt.Sprintf("%s shows no market pages yet. The choice applies once it does.", e.Name)}
	case own != nil && own.PostStatus != "publish":
		summary = []string{fmt.Sprintf("Its own version in %s is not published yet. Once it is, it is shown there instead.", e.Name)}
	case own != nil:
		summary = []string{fmt.Sprintf("It has its own version in %s, which is shown there instead.", e.Name)}
	case shown && c.dryRun:
		summary = []string{fmt.Sprintf("%s would be a market page.", path)}
	case shown:
		summary = []string{fmt.Sprintf("%s is a market page now.", path)}
	case c.dryRun:
		summary = []string{fmt.Sprintf("%s would lead to %s.", path, s.ownPath(stand))}
	default:
		summary = []string{fmt.Sprintf("%s now leads to %s.", path, s.ownPath(stand))}
	}
	if !changed {
		summary = []string{"Nothing changed."}
		if c.dryRun {
			summary = []string{"Nothing would change."}
		}
	}
	if !c.dryRun && changed {
		message := fmt.Sprintf("Left %q out of %s.", o.Title, e.Name)
		if shown {
			message = fmt.Sprintf("Set %q to be shown in %s again.", o.Title, e.Name)
		}
		s.logActivity(c, "market_page_changed", message, o.ref(), e.ID, nil)
	}
	var url any
	if p.status == "market_page" {
		url = s.marketURL(r, e.ID, p.marketPage)
	}
	return 200, map[string]any{
		"action": "market_page", "dry_run": c.dryRun, "changed": changed, "object": map[string]any{"kind": "post", "id": o.ID},
		"edition": e.ID, "shown": shown, "status": p.status, "left_untranslated_by": nullable(p.leftBy),
		"market_reason": nullable(p.marketReason), "taken_by": takenByView(p.takenBy), "url": url, "summary": summary,
	}
}

// objectLabel is a post as the plugin's sentences name it: the page
// "Contact".
func objectLabel(o *object) string {
	kind := "post"
	if o.Type == "page" {
		kind = "page"
	}
	return fmt.Sprintf("the %s %q", kind, o.Title)
}

func capitalized(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// setRole is POST /content/{kind}/{id}/role: a version made from another
// post becomes an adapted version or a translation again, and a post
// without versions is kept only in its own language or no longer.
func (s *Site) setRole(r *http.Request, c *call) (int, any) {
	raw, named := c.body["role"]
	role, isText := raw.(string)
	if !named || (raw != nil && !isText) || (isText && role != "translation" && role != "adaptation" && role != "market_only") {
		return apiError(400, "sitechorus_invalid_parameter", "role must be translation, adaptation, market_only or null.", map[string]any{"params": map[string]any{"role": "Use translation, adaptation, market_only or null."}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, status, body := s.pathObject(c.params[0], c.params[1])
	if o == nil {
		return status, body
	}
	if o.Kind == "term" {
		return apiError(409, "sitechorus_posts_only", "Only pages and posts have adapted versions. Categories, tags and other terms have none.", map[string]any{"kind": "term", "id": o.ID})
	}
	version := o.Role == "translation" || o.Role == "adaptation"
	switch {
	case (role == "translation" || role == "adaptation") && !version:
		return apiError(409, "sitechorus_not_a_translation", fmt.Sprintf("%s is not a translation of another post. Only a version made from another post can be an adapted version or a translation of it.", capitalized(objectLabel(o))), map[string]any{"kind": "post", "id": o.ID, "post": o.ID})
	case (role == "market_only" || raw == nil) && version:
		return apiError(409, "sitechorus_not_a_translation", fmt.Sprintf("%s is a version of another post. Only a post without versions is kept only in its own language.", capitalized(objectLabel(o))), map[string]any{"kind": "post", "id": o.ID, "post": o.ID})
	case (role == "market_only" || raw == nil) && o.Group != "" && len(s.members(o.Kind, o.Group)) > 1:
		return apiError(409, "sitechorus_has_versions", fmt.Sprintf("%s has versions in other languages. Unlink them first, or leave it out of single languages instead.", capitalized(objectLabel(o))), map[string]any{"kind": "post", "id": o.ID, "post": o.ID})
	}
	previous := nullable(o.Role)
	next := nullable(role)
	changed := fmt.Sprint(previous) != fmt.Sprint(next)
	name := s.editionNameLocked(o.Edition)
	var summary []string
	switch {
	case !changed && c.dryRun:
		summary = []string{"Nothing would change."}
	case !changed:
		summary = []string{"Nothing changed."}
	case role == "adaptation":
		summary = []string{fmt.Sprintf("Made the %s version of %q an adapted version.", name, s.titleOfSource(o)), "Runs no longer update it."}
		if c.dryRun {
			summary = []string{fmt.Sprintf("Make the %s version of %q an adapted version.", name, s.titleOfSource(o)), "Runs would no longer update it."}
		}
	case role == "translation":
		summary = []string{"Made it a translation again.", "Runs and automatic updates update it from now on; parts edited by hand stay as they are."}
		if c.dryRun {
			summary = []string{fmt.Sprintf("Make the %s version of %q a translation again.", name, s.titleOfSource(o)), "Runs and automatic updates would update it from then on; parts edited by hand stay as they are."}
		}
	case role == "market_only":
		summary = []string{fmt.Sprintf("%q is only in %s now.", o.Title, name), "No other language counts it as missing or shows it, and runs leave it alone unless they name it."}
		if c.dryRun {
			summary = []string{fmt.Sprintf("Keep %q only in %s.", o.Title, name), "No other language would count it as missing or show it, and runs would leave it alone unless they name it."}
		}
	default:
		summary = []string{fmt.Sprintf("%q is no longer only in %s.", o.Title, name), "Other languages treat it like any other page again."}
		if c.dryRun {
			summary = []string{fmt.Sprintf("Stop keeping %q only in %s.", o.Title, name), "Other languages would treat it like any other page again."}
		}
	}
	if changed && !c.dryRun {
		o.Role = role
		s.logActivity(c, "role_changed", summary[0], o.ref(), o.Edition, map[string]any{"role": next, "previous_role": previous})
	}
	var versionStatus any
	if version {
		versionStatus = nullable(s.versionStatus(o))
	}
	return 200, map[string]any{
		"action": "change_role", "dry_run": c.dryRun, "changed": changed, "object": o.ref(), "edition": o.Edition,
		"role": next, "previous_role": previous, "status": versionStatus, "summary": summary,
	}
}

// versionStatus is the status of a version in its own language, as the
// original's entry for that language says it. The caller holds s.mu.
func (s *Site) versionStatus(v *object) string {
	if src := s.sourceOf(v); src != nil {
		return s.pairOf(src, v.Edition).status
	}
	return ""
}

// titleOfSource is the title of the original a version was made from.
// The caller holds s.mu.
func (s *Site) titleOfSource(v *object) string {
	if src := s.sourceOf(v); src != nil {
		return src.Title
	}
	return v.Title
}

// setEquivalents is PUT /content/{kind}/{id}/equivalents, as the plugin
// answers it: posts of other languages that stand for this one without
// being versions of it, null removing one, and the posts that had none
// in this post's language linked back.
func (s *Site) setEquivalents(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, status, body := s.pathObject(c.params[0], c.params[1])
	if o == nil {
		return status, body
	}
	if o.Kind == "term" {
		return apiError(409, "sitechorus_posts_only", "Only pages and posts have equivalents. Categories, tags and other terms have none.", map[string]any{"kind": "term", "id": o.ID})
	}
	var languages []string
	for key := range c.body {
		if key != "dry_run" {
			languages = append(languages, key)
		}
	}
	if len(languages) == 0 {
		return apiError(400, "sitechorus_invalid_parameter", "Name at least one language with the ID of its equivalent, or with nothing to remove it.", map[string]any{"params": map[string]any{"body": `Send a language ID with a post ID, such as {"de-at": 123}.`}})
	}
	sort.SliceStable(languages, func(a, b int) bool { return s.editionOrder(languages[a]) < s.editionOrder(languages[b]) })
	after := copyMap(o.Equivalents)
	if after == nil {
		after = map[string]int{}
	}
	others := map[*object]map[string]int{}
	var lines []string
	var linked []any
	for _, lang := range languages {
		i := s.findEdition(lang)
		if i < 0 {
			return editionNotFound(lang)
		}
		e := s.editions[i]
		if lang == o.Edition {
			return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("%s is in %s itself. Name another language.", capitalized(objectLabel(o)), e.Name), map[string]any{"params": map[string]any{lang: "Name another language."}})
		}
		before, had := o.Equivalents[lang]
		raw := c.body[lang]
		if raw == nil {
			delete(after, lang)
			if had {
				if c.dryRun {
					lines = append(lines, fmt.Sprintf("Remove the equivalent of %q in %s.", o.Title, e.Name))
				} else {
					lines = append(lines, fmt.Sprintf("Removed the equivalent of %q in %s.", o.Title, e.Name))
				}
				if old := s.findObject("post", before); old != nil && old.Equivalents[o.Edition] == o.ID {
					theirs := copyMap(old.Equivalents)
					delete(theirs, o.Edition)
					others[old] = theirs
					if c.dryRun {
						lines = append(lines, fmt.Sprintf("%q would no longer lead back to %q.", old.Title, o.Title))
					} else {
						lines = append(lines, fmt.Sprintf("%q no longer leads back to %q.", old.Title, o.Title))
					}
				}
			}
			continue
		}
		n, isNumber := raw.(float64)
		if !isNumber || n < 1 || n != float64(int(n)) {
			return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("The equivalent in %s must be a post ID or null.", e.Name), map[string]any{"params": map[string]any{lang: "Use a post ID or null."}})
		}
		target := s.findObject("post", int(n))
		if target == nil {
			return objectNotFound("post", int(n))
		}
		switch {
		case target.Edition != lang:
			return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("Post %d is in %s, not %s.", target.ID, s.editionNameLocked(target.Edition), e.Name), map[string]any{"params": map[string]any{lang: "Name a post of that language."}})
		case target.Group != "" && target.Group == o.Group:
			return apiError(400, "sitechorus_invalid_parameter", "That post is a version of this page. Equivalents are other pages.", map[string]any{"params": map[string]any{lang: "Name a post that is not a version of this one."}})
		}
		after[lang] = target.ID
		lines = append(lines, fmt.Sprintf("Set %q as the equivalent of %q in %s.", target.Title, o.Title, e.Name))
		if had && before != target.ID {
			if old := s.findObject("post", before); old != nil && old.Equivalents[o.Edition] == o.ID {
				theirs := copyMap(old.Equivalents)
				delete(theirs, o.Edition)
				others[old] = theirs
			}
		}
		theirs, has := target.Equivalents[o.Edition]
		switch {
		case has && theirs == o.ID:
		case has:
			lines = append(lines, fmt.Sprintf("%q keeps the equivalent it already has in %s.", target.Title, s.editionNameLocked(o.Edition)))
		default:
			back := copyMap(target.Equivalents)
			if back == nil {
				back = map[string]int{}
			}
			back[o.Edition] = o.ID
			others[target] = back
			linked = append(linked, map[string]any{"object": map[string]any{"kind": "post", "id": target.ID}, "edition": lang})
			if c.dryRun {
				lines = append(lines, fmt.Sprintf("%q gets %q as its equivalent in %s.", target.Title, o.Title, s.editionNameLocked(o.Edition)))
			} else {
				lines = append(lines, fmt.Sprintf("%q now has %q as its equivalent in %s.", target.Title, o.Title, s.editionNameLocked(o.Edition)))
			}
		}
	}
	a, _ := json.Marshal(o.Equivalents)
	b, _ := json.Marshal(after)
	changed := (string(a) != string(b) && !(len(o.Equivalents) == 0 && len(after) == 0)) || len(others) > 0
	if changed && !c.dryRun {
		o.Equivalents = after
		for other, theirs := range others {
			other.Equivalents = theirs
		}
		s.logActivity(c, "equivalents_set", lines[0], o.ref(), o.Edition, nil)
	}
	if !changed {
		lines = []string{"Nothing changed."}
		if c.dryRun {
			lines = []string{"Nothing would change."}
		}
	}
	equivalents := &orderedObject{}
	for _, id := range s.orderedIDs() {
		if post, ok := after[id]; ok {
			equivalents.set(id, post)
		}
	}
	if linked == nil {
		linked = []any{}
	}
	return 200, map[string]any{"action": "set_equivalents", "dry_run": c.dryRun, "changed": changed, "object": o.ref(),
		"equivalents": equivalents, "linked_back": linked, "summary": lines}
}

// editionOrder is an edition's place in the display order. The caller
// holds s.mu.
func (s *Site) editionOrder(id string) int {
	for i, e := range s.orderedIDs() {
		if e == id {
			return i
		}
	}
	return len(s.editions)
}

// equivalentsView is a post's equivalents as one object's detail lists
// them. The caller holds s.mu.
func (s *Site) equivalentsView(r *http.Request, o *object) *orderedObject {
	out := &orderedObject{}
	if o.Kind != "post" {
		return out
	}
	for _, id := range s.orderedIDs() {
		post, ok := o.Equivalents[id]
		target := s.findObject("post", post)
		if !ok || target == nil || target.Edition != id || (target.Group != "" && target.Group == o.Group) {
			continue
		}
		var url any
		if target.PostStatus == "publish" {
			url = fmt.Sprintf("%s/?p=%d", s.baseURL(r), target.ID)
		}
		out.set(id, map[string]any{"id": target.ID, "title": target.readableTitle(), "status": target.PostStatus, "url": url, "editable": true})
	}
	return out
}
