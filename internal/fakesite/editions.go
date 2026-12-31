package fakesite

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// The edition writes keep only the rules the CLI's flows and tests need: the
// main edition stays live and cannot be deleted, an edition with content
// needs reassign_to or delete_content, a fallback target cannot be deleted,
// and a reorder must name every edition once.

// findEdition returns the index of an edition in s.editions, or -1. The
// caller holds s.mu.
func (s *Site) findEdition(id string) int {
	for i, e := range s.editions {
		if e.ID == id {
			return i
		}
	}
	return -1
}

// orderedIDs lists the edition IDs in display order. The caller holds s.mu.
func (s *Site) orderedIDs() []string {
	list := append([]edition(nil), s.editions...)
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].ID < list[j].ID
	})
	ids := make([]string, len(list))
	for i, e := range list {
		ids[i] = e.ID
	}
	return ids
}

// applyEditionFields copies the editable fields of a create or update body
// onto e and returns the names of the fields that changed. The caller holds
// s.mu.
func (s *Site) applyEditionFields(e *edition, body map[string]any) ([]string, *fieldRefusal) {
	var changed []string
	text := func(field string, target *string) {
		if v, ok := body[field].(string); ok && v != *target {
			*target = v
			changed = append(changed, field)
		}
	}
	text("language", &e.Language)
	text("locale", &e.Locale)
	text("name", &e.Name)
	text("native_name", &e.NativeName)
	if v, ok := body["direction"]; ok {
		dir, _ := v.(string)
		if dir != "ltr" && dir != "rtl" {
			return nil, &fieldRefusal{400, "sitechorus_invalid_direction", "The text direction must be ltr or rtl.", nil}
		}
		if dir != e.Direction {
			e.Direction = dir
			changed = append(changed, "direction")
		}
	}
	if v, ok := body["address"].(map[string]any); ok {
		next := address{}
		next.Mode, _ = v["mode"].(string)
		switch next.Mode {
		case "root":
			if !e.Main {
				return nil, &fieldRefusal{400, "sitechorus_root_address_not_main", "Only the main language can use the site's root address.", nil}
			}
		case "prefix":
			next.Prefix, _ = v["prefix"].(string)
			if next.Prefix == "" {
				next.Prefix = e.ID
			}
		case "domain":
			next.Domain, _ = v["domain"].(string)
		default:
			return nil, &fieldRefusal{400, "sitechorus_invalid_address", "The address mode must be root, prefix or domain.", nil}
		}
		if next != e.Address {
			e.Address = next
			changed = append(changed, "address")
		}
	}
	if v, ok := body["fallback_edition"]; ok {
		var next *string
		if id, isText := v.(string); isText && id != "" {
			if s.findEdition(id) < 0 || id == e.ID {
				return nil, &fieldRefusal{400, "sitechorus_fallback_edition_not_found", fmt.Sprintf("There is no other language with the ID %q to fall back to.", id), nil}
			}
			next = &id
		}
		if !sameText(next, e.FallbackEdition) {
			e.FallbackEdition = next
			changed = append(changed, "fallback_edition")
		}
	}
	if v, ok := body["content_policy"]; ok {
		policy, _ := v.(string)
		switch {
		case policy != "hide" && policy != "fallback" && policy != "market_pages":
			return nil, &fieldRefusal{400, "sitechorus_invalid_content_policy", "The content policy must be hide, fallback or market_pages.", map[string]any{"field": "content_policy"}}
		case e.Main && policy == "market_pages":
			return nil, &fieldRefusal{400, "sitechorus_invalid_setting", "The main language cannot show market pages, because they come from it.", map[string]any{"field": "content_policy"}}
		case policy != e.ContentPolicy:
			e.ContentPolicy = policy
			changed = append(changed, "content_policy")
		}
	}
	if _, ok := body["content_policy"]; ok && !e.Main && e.ContentPolicy == "market_pages" && e.Market == nil {
		// Market pages need market details, as the plugin's
		// check_market_policy says.
		return nil, &fieldRefusal{409, "sitechorus_market_required", fmt.Sprintf("%s has no market details, so it cannot show market pages. Add its market details first.", e.Name), map[string]any{"edition": e.ID, "field": "content_policy"}}
	}
	if changed == nil {
		changed = []string{}
	}
	return changed, nil
}

type fieldRefusal struct {
	status        int
	code, message string
	// details are added to those of the answer, such as the field.
	details map[string]any
}

func (r *fieldRefusal) answer(details map[string]any) (int, any) {
	for k, v := range r.details {
		if details == nil {
			details = map[string]any{}
		}
		details[k] = v
	}
	return apiError(r.status, r.code, r.message, details)
}

func sameText(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Site) updateEdition(r *http.Request, c *call) (int, any) {
	id := c.params[0]
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.findEdition(id)
	if i < 0 {
		return editionNotFound(id)
	}
	before := s.editions[i]
	after := before
	fields, refusal := s.applyEditionFields(&after, c.body)
	if refusal != nil {
		return refusal.answer(map[string]any{"edition": id})
	}
	if !c.dryRun {
		s.editions[i] = after
	}
	return 200, s.editionChanged("update", c.dryRun, fields, before, after)
}

// editionChanged is the answer of a change to an edition. The caller holds
// s.mu.
func (s *Site) editionChanged(action string, dryRun bool, fields []string, before, after edition) map[string]any {
	return map[string]any{"action": action, "dry_run": dryRun, "changed": len(fields) > 0, "fields": fields, "edition": s.view(after), "before": s.view(before)}
}

func (s *Site) launchEdition(r *http.Request, c *call) (int, any) {
	return s.setState(r, c, "launch", "live")
}

func (s *Site) hideEdition(r *http.Request, c *call) (int, any) {
	return s.setState(r, c, "hide", "hidden")
}

// setState launches or hides an edition. As the plugin does, a change
// answers its facts and their sentences as the summary, on the dry run and
// the real call; a launch or hide that changes nothing says so.
func (s *Site) setState(r *http.Request, c *call, action, state string) (int, any) {
	id := c.params[0]
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.findEdition(id)
	if i < 0 {
		return editionNotFound(id)
	}
	before := s.editions[i]
	if before.Main && state != "live" {
		return apiError(400, "sitechorus_main_edition_must_be_live", "The main language is always live, so it cannot be hidden.", map[string]any{"edition": id})
	}
	after := before
	fields := []string{}
	if after.State != state {
		after.State = state
		fields = append(fields, "state")
	}
	if !c.dryRun {
		s.editions[i] = after
		if len(fields) > 0 && action == "launch" {
			s.languageWentLive(id)
		}
	}
	report := s.editionChanged(action, c.dryRun, fields, before, after)
	switch {
	case len(fields) > 0 && action == "launch":
		facts := s.launchFacts(r, after, !c.dryRun)
		report["facts"], report["summary"] = facts, facts["sentences"]
	case len(fields) > 0:
		facts := s.hideFacts(r, after, !c.dryRun)
		report["facts"], report["summary"] = facts, facts["sentences"]
	case c.dryRun:
		report["summary"] = []string{"Nothing would change."}
	default:
		report["summary"] = []string{"Nothing changed."}
	}
	return 200, report
}

// editionHome is an edition's home address. The caller holds s.mu.
func (s *Site) editionHome(r *http.Request, e edition) string {
	home := s.baseURL(r) + "/"
	switch e.Address.Mode {
	case "prefix":
		home += e.Address.Prefix + "/"
	case "domain":
		home = "https://" + e.Address.Domain + "/"
	}
	return home
}

// readableAddress is an address without its scheme, as the plugin's
// sentences write it: "example.com/fr/".
func readableAddress(url string) string {
	if _, rest, ok := strings.Cut(url, "://"); ok {
		return rest
	}
	return url
}

// launchCounts counts an edition's pages and posts apart from its
// categories and tags, as the launch facts give them. The caller holds
// s.mu.
func (s *Site) launchCounts(edition string) (posts, terms map[string]int) {
	posts = map[string]int{"total": 0, "translated": 0, "draft": 0, "missing": 0, "left_untranslated": 0, "market_pages": 0}
	terms = map[string]int{"total": 0, "translated": 0, "missing": 0, "left_untranslated": 0, "market_pages": 0}
	postTypes, taxonomies := s.countedTypes()
	for _, o := range s.sortedObjects() {
		if o.Edition == edition || o.Role == "translation" || o.Role == "adaptation" {
			continue
		}
		counts, types := posts, postTypes
		if o.Kind == "term" {
			counts, types = terms, taxonomies
		}
		if !containsText(types, o.Type) {
			continue
		}
		counts["total"]++
		pair := s.pairOf(o, edition)
		member := pair.member
		switch {
		case member == nil && pair.status == "market_page":
			counts["market_pages"]++
		case member == nil && pair.status == "left_untranslated":
			counts["left_untranslated"]++
		case member == nil:
			counts["missing"]++
		case o.Kind == "post" && member.PostStatus != "publish":
			counts["draft"]++
		default:
			counts["translated"]++
		}
	}
	return posts, terms
}

func containsText(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// launchFacts are the facts of making an edition live (LaunchFacts), in
// the plugin's words: what visitors will see, or after the launch what
// they can see. The caller holds s.mu.
func (s *Site) launchFacts(r *http.Request, e edition, done bool) map[string]any {
	posts, terms := s.launchCounts(e.ID)
	url := s.editionHome(r, e)
	main := s.editionNameLocked(s.mainID())
	sentences := []string{fmt.Sprintf("%s becomes visible at %s.", e.Name, readableAddress(url))}
	if done {
		sentences[0] = fmt.Sprintf("%s is live at %s.", e.Name, readableAddress(url))
	}
	shown := posts["total"] - posts["left_untranslated"]
	switch {
	case posts["missing"]+posts["draft"]+terms["missing"] == 0:
		all := posts["total"] + terms["total"] - posts["left_untranslated"] - terms["left_untranslated"]
		if all == 1 {
			sentences = append(sentences, "1 item is translated.")
		} else {
			sentences = append(sentences, fmt.Sprintf("All %d items are translated.", all))
		}
	case shown > 0:
		noun := "pages and posts"
		if shown == 1 {
			noun = "page or post"
		}
		line := fmt.Sprintf("Visitors will see %d of %d %s in %s.", posts["translated"], shown, noun, e.Name)
		if done {
			line = fmt.Sprintf("Visitors can see %d of %d %s in %s.", posts["translated"], shown, noun, e.Name)
		}
		if n := posts["draft"]; n == 1 {
			line += " 1 is still a draft."
		} else if n > 1 {
			line += fmt.Sprintf(" %d are still drafts.", n)
		}
		if n := posts["missing"]; n == 1 {
			line += " 1 is missing."
		} else if n > 1 {
			line += fmt.Sprintf(" %d are missing.", n)
		}
		if posts["draft"]+posts["missing"] > 0 {
			switch e.ContentPolicy {
			case "fallback":
				line += fmt.Sprintf(" They are shown in %s instead, hidden from search engines.", main)
			case "market_pages":
				line += fmt.Sprintf(" They are shown in %s instead, as market pages.", main)
			default:
				line += fmt.Sprintf(" They are left out of %s pages.", e.Name)
			}
		}
		sentences = append(sentences, line)
	}
	if posts["translated"] < 1 {
		if done {
			sentences = append(sentences, fmt.Sprintf("Visitors find nothing in %s yet: no page or post is published there. Publish a translation to change that.", e.Name))
		} else {
			sentences = append(sentences, fmt.Sprintf("Visitors would find nothing in %s: no page or post is published there yet. Publish at least one translation first, or go live anyway.", e.Name))
		}
	}
	sentences = append(sentences, fmt.Sprintf("Search engines are told about the %s pages through language links and the sitemap.", e.Name))
	newer := s.has(WorkIndexNow)
	indexnow := newer && s.indexNowSends()
	xDefault := newer && s.settings.Newer["x_default"] == e.ID
	if indexnow && done {
		sentences = append(sentences, "SiteChorus also tells them through IndexNow within a few minutes.")
	} else if indexnow {
		sentences = append(sentences, "SiteChorus also tells them through IndexNow a few minutes after the launch.")
	}
	if xDefault {
		line := fmt.Sprintf("%[1]s is the default version for search engines (x-default), so after the launch, pages with a version in %[1]s name it as the default.", e.Name)
		if done {
			line = fmt.Sprintf("%[1]s is the default version for search engines (x-default): pages with a version in %[1]s now name it as the default.", e.Name)
		}
		sentences = append(sentences, line)
	}
	placed := len(s.switcher) > 0
	if !placed {
		sentences = append(sentences, fmt.Sprintf("The language switcher is not on your site yet. Visitors can only reach %s through links.", e.Name))
	}
	facts := map[string]any{
		"url":               url,
		"total":             posts["total"] + terms["total"],
		"translated":        posts["translated"] + terms["translated"],
		"draft":             posts["draft"],
		"missing":           posts["missing"] + terms["missing"],
		"left_untranslated": posts["left_untranslated"] + terms["left_untranslated"],
		"market_pages":      posts["market_pages"] + terms["market_pages"],
		"posts":             posts,
		"terms":             terms,
		"content_policy":    e.ContentPolicy,
		"switcher_placed":   placed,
		"sentences":         sentences,
	}
	if newer {
		facts["indexnow"], facts["x_default"] = indexnow, xDefault
	}
	return facts
}

// hideFacts are the facts of hiding an edition (HideFacts), in the words
// of the plugin's Hide dialog. The caller holds s.mu.
func (s *Site) hideFacts(r *http.Request, e edition, done bool) map[string]any {
	posts, _ := s.launchCounts(e.ID)
	public := posts["translated"]
	first := fmt.Sprintf("Visitors get a 404 on %s pages until you make %s live again. %d pages and posts are public in %s now.", e.Name, e.Name, public, e.Name)
	if public == 1 {
		first = fmt.Sprintf("Visitors get a 404 on %s pages until you make %s live again. 1 page or post is public in %s now.", e.Name, e.Name, e.Name)
	}
	if done {
		first = fmt.Sprintf("%s is hidden. Visitors get a 404 on %s pages until you make %s live again.", e.Name, e.Name, e.Name)
	}
	return map[string]any{
		"url":    s.editionHome(r, e),
		"public": public,
		"sentences": []string{
			first,
			fmt.Sprintf("The language switcher, the language links and the sitemap leave %s out. Search engines drop the %s pages over time.", e.Name, e.Name),
			fmt.Sprintf("Your %s translations stay.", e.Name),
		},
	}
}

func (s *Site) reorderEditions(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.orderedIDs()
	raw, _ := c.body["editions"].([]any)
	order := make([]string, 0, len(raw))
	seen := map[string]bool{}
	valid := len(raw) == len(current)
	for _, v := range raw {
		id, _ := v.(string)
		if seen[id] || s.findEdition(id) < 0 {
			valid = false
		}
		seen[id] = true
		order = append(order, id)
	}
	if !valid {
		return apiError(400, "sitechorus_invalid_order", "List every language exactly once to change the order.", map[string]any{"editions": current})
	}
	changed := strings.Join(order, ",") != strings.Join(current, ",")
	if !c.dryRun {
		for pos, id := range order {
			s.editions[s.findEdition(id)].Order = pos
		}
	}
	return 200, map[string]any{"action": "reorder", "dry_run": c.dryRun, "changed": changed, "editions": order}
}

// objectRef is one entry of the moved, trashed and deleted_terms lists:
// the object with its type and its title from before the change, null
// when the caller may not read it. GroupMember names the member that
// stays in the group when a move leaves it, and is null otherwise.
type objectRef struct {
	Kind        string     `json:"kind"`
	ID          int        `json:"id"`
	Type        string     `json:"type"`
	Title       *string    `json:"title"`
	LeftGroup   bool       `json:"left_group"`
	GroupMember *memberRef `json:"group_member"`
}

// memberRef names a group member by its ID and title, null when the caller
// may not read it.
type memberRef struct {
	ID    int     `json:"id"`
	Title *string `json:"title"`
}

func refOf(o *object, left bool) objectRef {
	return objectRef{Kind: o.Kind, ID: o.ID, Type: o.Type, Title: o.readableTitle(), LeftGroup: left}
}

// movedObject is an entry of moved: the object as objectRef names it, and
// what it is after the move. PostStatus is its WordPress status, which the
// move keeps (null for terms); Role is its role in its group afterwards
// (null when it is in none, because it had none or left it); Original is
// the original it is then a translation of (null unless Role is
// translation). NewSlug is the slug a site part gets that could not keep
// its own.
type movedObject struct {
	objectRef
	PostStatus *string    `json:"post_status"`
	Role       *string    `json:"role"`
	Original   *memberRef `json:"original"`
	NewSlug    string     `json:"new_slug,omitempty"`
}

// movedRef is a moved object's entry: a move that leaves its group names
// the group's member already in the target language, which stays linked
// to the original, and has no role afterwards. The caller holds s.mu.
func (s *Site) movedRef(o, stays *object) movedObject {
	ref := movedObject{objectRef: refOf(o, stays != nil), NewSlug: s.newSlug(o)}
	if o.Kind == "post" {
		status := o.PostStatus
		ref.PostStatus = &status
	}
	if stays != nil {
		ref.GroupMember = &memberRef{ID: stays.ID, Title: stays.readableTitle()}
		return ref
	}
	if o.Group == "" || (o.Role != "original" && o.Role != "translation") {
		return ref
	}
	role := o.Role
	ref.Role = &role
	if role == "translation" {
		for _, m := range s.members(o.Kind, o.Group) {
			if m.Role == "original" {
				ref.Original = &memberRef{ID: m.ID, Title: m.readableTitle()}
				break
			}
		}
	}
	return ref
}

func (s *Site) deleteEdition(r *http.Request, c *call) (int, any) {
	id := c.params[0]
	reassign := c.query.Get("reassign_to")
	deleteContent := isTrue(c.query.Get("delete_content"))
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.findEdition(id)
	if i < 0 {
		return editionNotFound(id)
	}
	e := s.editions[i]
	details := map[string]any{"edition": id}
	switch {
	case reassign != "" && deleteContent:
		return apiError(400, "sitechorus_delete_options_conflict", "Use either reassign_to or delete_content, not both.", details)
	case reassign == id:
		return apiError(400, "sitechorus_reassign_to_same", "Content cannot be moved to the language that is being deleted.", details)
	case reassign != "" && s.findEdition(reassign) < 0:
		return editionNotFound(reassign)
	case e.Main:
		return apiError(409, "sitechorus_main_edition_delete_refused", "The main language cannot be deleted.", details)
	}
	for _, other := range s.editions {
		if other.FallbackEdition != nil && *other.FallbackEdition == id {
			return apiError(409, "sitechorus_edition_is_fallback", fmt.Sprintf("%s falls back to this language. Choose another fallback for it first.", other.Name), map[string]any{"edition": id, "fallback_for": []string{other.ID}})
		}
	}
	var mine []*object
	posts, terms := 0, 0
	for _, o := range s.objects {
		if o.Edition == id {
			mine = append(mine, o)
			if o.Kind == "post" {
				posts++
			} else {
				terms++
			}
		}
	}
	if len(mine) > 0 && reassign == "" && !deleteContent {
		return apiError(409, "sitechorus_edition_has_content", fmt.Sprintf("%s still has content. Move it with reassign_to or remove it with delete_content.", e.Name), map[string]any{"edition": id, "posts": posts, "terms": terms})
	}
	goes := s.deletedWith(id)
	moved, trashed, deletedTerms := []movedObject{}, []objectRef{}, []objectRef{}
	// Every entry is read before anything moves, so the real call names
	// what its dry run named.
	stays := map[*object]*object{}
	for _, o := range mine {
		switch {
		case reassign != "":
			stays[o] = s.memberIn(o.Kind, o.Group, reassign)
			moved = append(moved, s.movedRef(o, stays[o]))
		case o.Kind == "post":
			trashed = append(trashed, refOf(o, o.Group != ""))
		default:
			deletedTerms = append(deletedTerms, refOf(o, o.Group != ""))
		}
	}
	if !c.dryRun && reassign != "" {
		for _, o := range mine {
			if stays[o] != nil {
				s.leave(o)
			}
			o.Edition = reassign
		}
	}
	if !c.dryRun {
		if deleteContent {
			for _, o := range mine {
				if o.Group != "" {
					s.leave(o)
				}
				s.removeObject(o)
			}
		}
		s.editions = append(s.editions[:i], s.editions[i+1:]...)
		if s.has(WorkIndexNow) {
			s.forgetEdition(id)
		}
	}
	var reassignTo *string
	if reassign != "" {
		reassignTo = &reassign
	}
	summary := deleteSummary(e.Name, s.editionNameLocked(reassign), len(moved), len(trashed), len(deletedTerms), !c.dryRun)
	if line := s.movedVisitors(reassign, moved, !c.dryRun); line != "" {
		summary = append(summary, line)
	}
	if s.has(WorkIndexNow) {
		summary = append(summary, deletedWithSentences(goes, s.editionNameLocked(s.mainID()), !c.dryRun)...)
	}
	return 200, map[string]any{
		"action": "delete", "dry_run": c.dryRun, "changed": true, "edition": s.view(e),
		"reassign_to": reassignTo, "delete_content": deleteContent,
		"content": map[string]any{"posts": posts, "terms": terms},
		"moved":   moved, "trashed": trashed, "deleted_terms": deletedTerms,
		"summary": summary,
	}
}

// deleteSummary is what deleting a language did, or for a dry run would
// do, in the plugin's sentences: the language, then how many posts and
// terms moved to another language, went to the trash or were deleted.
func deleteSummary(name, target string, moved, trashed, terms int, done bool) []string {
	tense := func(would, did string) string {
		if done {
			return did
		}
		return would
	}
	lines := []string{fmt.Sprintf(tense("Delete the language %s.", "Deleted the language %s."), name)}
	if moved > 0 {
		noun := pick(moved, "post or term", "posts and terms")
		lines = append(lines, fmt.Sprintf(tense("Move %d %s to %s.", "Moved %d %s to %s."), moved, noun, target))
	}
	if trashed > 0 {
		lines = append(lines, fmt.Sprintf(tense("Move %d %s to the trash.", "Moved %d %s to the trash."), trashed, pick(trashed, "post", "posts")))
	}
	if terms > 0 {
		lines = append(lines, fmt.Sprintf(tense("Delete %d %s.", "Deleted %d %s."), terms, pick(terms, "term", "terms")))
	}
	return lines
}

// movedVisitors is the sentence after the delete summary's counts: what
// visitors of the target language see of the moved pages and posts. A
// hidden language shows them nothing yet; a live one shows the published
// ones. Nothing is said when nothing moved, or only categories and tags
// moved to a live language. The caller holds s.mu.
func (s *Site) movedVisitors(target string, moved []movedObject, done bool) string {
	i := s.findEdition(target)
	if target == "" || len(moved) == 0 || i < 0 {
		return ""
	}
	posts, published := 0, 0
	for _, m := range moved {
		if m.Kind != "post" {
			continue
		}
		posts++
		if m.PostStatus != nil && *m.PostStatus == "publish" {
			published++
		}
	}
	name := s.editions[i].Name
	tense := func(would, did string) string {
		if done {
			return did
		}
		return would
	}
	switch {
	case s.editions[i].State != "live":
		return fmt.Sprintf(tense("%s is hidden, so its visitors will see none of them yet.", "%s is hidden, so its visitors see none of them yet."), name)
	case posts == 0:
		return ""
	case published == 0:
		return fmt.Sprintf(tense("None of the %s is published, so visitors of %s will not see them.", "None of the %s is published, so visitors of %s do not see them."), pagesAndPosts(posts), name)
	}
	line := fmt.Sprintf(tense("Visitors of %s will see the %s that %s published.", "Visitors of %s now see the %s that %s published."), name, pagesAndPosts(published), pick(published, "is", "are"))
	switch unpublished := posts - published; {
	case unpublished == 1:
		line += " 1 is not published."
	case unpublished > 1:
		line += fmt.Sprintf(" %d are not published.", unpublished)
	}
	return line
}

// deletedWith is what a language takes with it besides its content: its
// notes for translators, its texts for the language suggestion, the
// images it has texts on, and whether the default version for search
// engines names it. The caller holds s.mu.
func (s *Site) deletedWith(id string) map[string]any {
	images := 0
	for _, m := range s.images {
		if len(m.texts[id]) > 0 {
			images++
		}
	}
	_, notes := s.settings.Notes[id]
	return map[string]any{
		"notes": notes, "suggestion_texts": len(suggestionTexts(s.settings)[id]) > 0,
		"images": images, "x_default": s.settings.Newer["x_default"] == id,
	}
}

// suggestionTexts are the texts of the language suggestion by edition.
func suggestionTexts(st settings) map[string]map[string]any {
	suggestion, _ := st.Newer["suggestion"].(map[string]any)
	out := map[string]map[string]any{}
	switch texts := suggestion["texts"].(type) {
	case map[string]any:
		for id, v := range texts {
			if m, ok := v.(map[string]any); ok {
				out[id] = m
			}
		}
	case map[string]map[string]any:
		out = texts
	}
	return out
}

// deletedWithSentences say what a deleted language takes with it, in the
// plugin's words: one sentence naming what exists, and one more when the
// default version for search engines named the language.
func deletedWithSentences(goes map[string]any, main string, done bool) []string {
	var parts []string
	if goes["notes"] == true {
		parts = append(parts, "its notes for translators")
	}
	if goes["suggestion_texts"] == true {
		parts = append(parts, "its texts for the language suggestion")
	}
	if n, _ := goes["images"].(int); n > 0 {
		parts = append(parts, fmt.Sprintf("its texts on %s %s", number(n), pick(n, "image", "images")))
	}
	var lines []string
	if len(parts) > 0 {
		what := capitalizeFirst(wpList(parts))
		if done {
			lines = append(lines, what+" were deleted with it.")
		} else {
			lines = append(lines, what+" are deleted with it.")
		}
	}
	if goes["x_default"] == true {
		if done {
			lines = append(lines, fmt.Sprintf("The default version for search engines went back to %s, the main language.", main))
		} else {
			lines = append(lines, fmt.Sprintf("The default version for search engines goes back to %s, the main language.", main))
		}
	}
	return lines
}

// forgetEdition removes what a deleted language leaves in the settings and
// the media library: its notes, its texts for the language suggestion,
// its address words, its texts on images and its image versions, its
// offer to be translated again, and an x_default that named it. The
// caller holds s.mu.
func (s *Site) forgetEdition(id string) {
	st := s.settings
	st.Notes = copyMap(st.Notes)
	delete(st.Notes, id)
	st.Bases, st.Previous = copyMap(st.Bases), copyMap(st.Previous)
	delete(st.Bases, id)
	delete(st.Previous, id)
	if st.Newer["x_default"] == id {
		st.Newer = withNewer(st.Newer, "x_default", nil)
	}
	if suggestion, ok := st.Newer["suggestion"].(map[string]any); ok {
		next := copyMap(suggestion)
		texts := map[string]any{}
		for key, v := range suggestionTexts(st) {
			if key != id {
				texts[key] = v
			}
		}
		next["texts"] = texts
		st.Newer = withNewer(st.Newer, "suggestion", next)
	}
	s.settings = st
	for _, m := range s.images {
		delete(m.texts, id)
		delete(m.versions, id)
	}
	delete(s.offers, id)
}
