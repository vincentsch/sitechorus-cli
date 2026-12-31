package fakesite

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// object is a post or term of the fake site with its place in a group.
type object struct {
	Kind  string
	ID    int
	Type  string
	Title string
	// Edition is the object's own edition.
	Edition string
	// Group is the translation group, or "" when it is not linked.
	Group    string
	Role     string
	SourceID int
	Origin   string
	// PostStatus is the WordPress status of a post; "" for terms.
	PostStatus string
	Modified   time.Time
	Words      int
	// Slug is a translation's slug, set when it is created part by part.
	Slug string
	// NewSlug is the slug a site part gets when it moves to another
	// language, because that language already uses its own (MakeSitePart).
	NewSlug string
	// Parts are the translatable parts of a post, in order.
	Parts []part
	// Markup is what changed in an original outside its texts since the
	// site was seeded, oldest first (ChangeMarkup).
	Markup []markupChange
	// Track is a translation's sync state; nil for translations without a
	// baseline that were never applied part by part.
	Track *tracking
	// Unreadable marks an object whose title the caller may not read: the
	// lists of objects name it with a null title.
	Unreadable bool
	// Trashed marks a post in the trash (TrashPost).
	Trashed bool
	// LeftOut holds the market languages an original is left out of
	// (POST /content/post/{id}/market-page with shown false).
	LeftOut map[string]bool
	// Equivalents are a post's equivalents: by language, the post that
	// stands for it there without being a version of it.
	Equivalents map[string]int
	// Images are the media library's images the post shows (ShowImages).
	Images []int
}

func (o *object) ref() map[string]any { return map[string]any{"kind": o.Kind, "id": o.ID} }

// readableTitle is the title the lists of objects carry: null for an
// object the caller may not read.
func (o *object) readableTitle() *string {
	if o.Unreadable {
		return nil
	}
	title := o.Title
	return &title
}

// AddPosts adds n published posts to an edition, titled "<title> 1" and
// so on, and returns their IDs.
func (s *Site) AddPosts(edition, title string, n int) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []int
	for i := 1; i <= n; i++ {
		o := &object{Kind: "post", ID: s.nextObjectID(), Type: "post", Title: fmt.Sprintf("%s %d", title, i), Edition: edition, PostStatus: "publish", Modified: time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC), Words: 10}
		o.Parts = defaultParts(o.Title)
		s.objects = append(s.objects, o)
		ids = append(ids, o.ID)
	}
	return ids
}

// HideTitle makes an object's title unreadable to the caller, so the lists
// of objects in answers name it with a null title.
func (s *Site) HideTitle(kind string, id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.findObject(kind, id); o != nil {
		o.Unreadable = true
	}
}

// SetPostStatus sets the WordPress status of a post, such as draft or
// pending, so tests can list unpublished originals.
func (s *Site) SetPostStatus(id int, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.findObject("post", id); o != nil {
		o.PostStatus = status
	}
}

func (o *object) label() string { return fmt.Sprintf("%s %d", o.Kind, o.ID) }

func groupID(n int) string { return fmt.Sprintf("01JGR0VP%018d", n) }

// seedObjects is the fixture site's content: two linked post groups (one
// with a German draft), a linked category pair, and unlinked posts, pages
// and categories in English and German.
func seedObjects() []*object {
	day := func(d int) time.Time { return time.Date(2026, 10, d, 9, 0, 0, 0, time.UTC) }
	post := func(id int, typ, title, edition string, d int) *object {
		return &object{Kind: "post", ID: id, Type: typ, Title: title, Edition: edition, PostStatus: "publish", Modified: day(d), Words: 100 + id}
	}
	term := func(id int, title, edition string) *object {
		return &object{Kind: "term", ID: id, Type: "category", Title: title, Edition: edition}
	}
	link := func(group int, original *object, translations ...*object) {
		original.Group, original.Role = groupID(group), "original"
		for _, t := range translations {
			t.Group, t.Role, t.SourceID, t.Origin = groupID(group), "translation", original.ID, "human"
		}
	}
	hello, hallo := post(12, "post", "Hello world", "en", 1), post(13, "post", "Hallo Welt", "de", 2)
	link(1, hello, hallo)
	garden, gardenDE := post(15, "post", "Garden notes", "en", 3), post(16, "post", "Gartennotizen", "de", 4)
	gardenDE.PostStatus = "draft"
	link(2, garden, gardenDE)
	baking, backen := term(5, "Baking", "en"), term(9, "Backen", "de")
	link(3, baking, backen)
	objects := []*object{
		hello, hallo,
		post(14, "page", "Contact", "en", 5),
		garden, gardenDE,
		post(20, "page", "Kontakt", "de", 6),
		post(21, "post", "Plum cake", "en", 7),
		post(22, "post", "Pflaumenkuchen", "en", 8),
		post(23, "post", "Rye bread", "en", 9),
	}
	for _, o := range objects {
		o.Parts = defaultParts(o.Title)
	}
	objects = append(objects, seedSyncPosts(post, link)...)
	return append(objects, baking, term(7, "Garden", "en"), term(8, "Garten", "en"), backen)
}

// defaultParts are the parts of a seeded post without parts of its own: the
// title and two paragraphs, the second with a link.
func defaultParts(title string) []part {
	return []part{
		{Key: "title", Kind: "title", Text: title},
		{Key: "blocks/0/p", Kind: "paragraph", Text: title + ": the first paragraph."},
		{Key: "blocks/1/p", Kind: "paragraph", Text: "Read <1>the whole story</1> on the blog."},
	}
}

// seedSyncPosts are the posts of the agent workflow, all English originals
// with German translations:
//
//   - 40 "Watering tomatoes" and 41: outdated, with one part changed, one
//     added, one removed, and one edited by hand whose original changed (a
//     decision);
//   - 42 "Pruning roses" and 43: up to date, with one part edited by hand
//     (locked) whose original did not change;
//   - 44 "Planting garlic" and 45: outdated, with a pending update;
//   - 50 "Complete garden guide": 231 parts and no German translation.
func seedSyncPosts(post func(int, string, string, string, int) *object, link func(int, *object, ...*object)) []*object {
	sixty := 60
	tomatoes := post(40, "post", "Watering tomatoes", "en", 10)
	tomatoes.Parts = []part{
		{Key: "title", Kind: "title", Text: "Watering tomatoes"},
		{Key: "blocks/0/h2", Kind: "heading", Text: "When to water"},
		{Key: "blocks/1/p", Kind: "paragraph", Text: "Water <1>in the morning</1>, before the sun is high."},
		{Key: "blocks/2/p", Kind: "paragraph", Text: "Use a can with a fine rose.<2/>"},
		{Key: "blocks/3/p", Kind: "paragraph", Text: "Give each plant two litres a day."},
		{Key: "blocks/4/p", Kind: "paragraph", Text: "Mulch keeps the soil moist."},
		{Key: "meta/seo_title", Kind: "field", Text: "Watering tomatoes the right way", MaxLength: &sixty},
	}
	tomaten := post(41, "post", "Tomaten gießen", "de", 11)
	tomaten.Track = trackingFor(tomatoes.Parts, map[string][2]string{
		"title":          {"Watering tomatoes", "Tomaten gießen"},
		"blocks/0/h2":    {"When to water", "Wann gießen"},
		"blocks/1/p":     {"Water <1>early</1>, before the sun is high.", "Gieße <1>früh</1>, bevor die Sonne hoch steht."},
		"blocks/2/p":     {"Use a can with a fine rose.<2/>", "Nimm eine Kanne mit feiner Brause.<2/>"},
		"blocks/3/p":     {"Give each plant one litre a day.", "Gib jeder Pflanze täglich einen guten Liter."},
		"blocks/9/p":     {"Remove yellow leaves.", "Entferne gelbe Blätter."},
		"meta/seo_title": {"Watering tomatoes the right way", "Tomaten richtig gießen"},
	}, "blocks/3/p")
	link(10, tomatoes, tomaten)

	roses := post(42, "post", "Pruning roses", "en", 12)
	roses.Parts = []part{
		{Key: "title", Kind: "title", Text: "Pruning roses"},
		{Key: "blocks/0/p", Kind: "paragraph", Text: "Prune in early spring."},
		{Key: "blocks/1/p", Kind: "paragraph", Text: "Cut above an outward bud."},
	}
	rosen := post(43, "post", "Rosen schneiden", "de", 13)
	rosen.Track = trackingFor(roses.Parts, map[string][2]string{
		"title":      {"Pruning roses", "Rosen schneiden"},
		"blocks/0/p": {"Prune in early spring.", "Schneide im zeitigen Frühjahr."},
		"blocks/1/p": {"Cut above an outward bud.", "Schneide knapp über einem Auge, das nach außen zeigt."},
	}, "blocks/1/p")
	link(11, roses, rosen)

	garlic := post(44, "post", "Planting garlic", "en", 14)
	garlic.Parts = []part{
		{Key: "title", Kind: "title", Text: "Planting garlic"},
		{Key: "blocks/0/p", Kind: "paragraph", Text: "Plant the cloves in October."},
	}
	knoblauch := post(45, "post", "Knoblauch pflanzen", "de", 15)
	knoblauch.Track = trackingFor(garlic.Parts, map[string][2]string{
		"title":      {"Planting garlic", "Knoblauch pflanzen"},
		"blocks/0/p": {"Plant the cloves in autumn.", "Pflanze die Zehen im Herbst."},
	})
	knoblauch.Track.pending = map[string]string{"blocks/0/p": "Pflanze die Zehen im Oktober."}
	knoblauch.Track.source = "wordpress-ai"
	link(12, garlic, knoblauch)

	guide := post(50, "post", "Complete garden guide", "en", 16)
	guide.Parts = []part{{Key: "title", Kind: "title", Text: "Complete garden guide"}}
	for i := 0; i < 230; i++ {
		text := fmt.Sprintf("Step %d of the garden guide.", i+1)
		if i%10 == 0 {
			text = fmt.Sprintf("Step %d: read <1>the notes</1> first.", i+1)
		}
		guide.Parts = append(guide.Parts, part{Key: fmt.Sprintf("blocks/%d/p", i), Kind: "paragraph", Text: text})
	}
	guide.Words = 1400
	return []*object{tomatoes, tomaten, roses, rosen, garlic, knoblauch, guide}
}

// trackingFor builds a translation's baseline: for each key, the original's
// text it was made from and the translation's text. locked lists the parts
// edited by hand.
func trackingFor(parts []part, texts map[string][2]string, locked ...string) *tracking {
	t := &tracking{accepted: map[string]string{}, texts: map[string]string{}, locked: map[string]bool{}, moved: map[string]bool{}}
	for key, pair := range texts {
		t.accepted[key], t.texts[key] = pair[0], pair[1]
	}
	for _, key := range locked {
		t.locked[key] = true
	}
	return t
}

// sortedObjects lists the content posts first, then by ascending ID. The
// caller holds s.mu.
func (s *Site) sortedObjects() []*object {
	out := append([]*object(nil), s.objects...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "post"
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// findObject returns a post or term. The caller holds s.mu.
func (s *Site) findObject(kind string, id int) *object {
	for _, o := range s.objects {
		if o.Kind == kind && o.ID == id {
			return o
		}
	}
	return nil
}

// members lists a group's members. The caller holds s.mu.
func (s *Site) members(kind, group string) []*object {
	var out []*object
	for _, o := range s.sortedObjects() {
		if o.Kind == kind && o.Group == group && group != "" {
			out = append(out, o)
		}
	}
	return out
}

// memberIn returns the group's member in an edition, or nil. The caller
// holds s.mu.
func (s *Site) memberIn(kind, group, edition string) *object {
	for _, o := range s.members(kind, group) {
		if o.Edition == edition {
			return o
		}
	}
	return nil
}

func (s *Site) removeObject(gone *object) {
	for i, o := range s.objects {
		if o == gone {
			s.objects = append(s.objects[:i], s.objects[i+1:]...)
			return
		}
	}
}

// versionIn is o's version in an edition: o itself, its group's member
// there, or nil. The caller holds s.mu.
func (s *Site) versionIn(o *object, edition string) *object {
	if o.Edition == edition {
		return o
	}
	return s.memberIn(o.Kind, o.Group, edition)
}

// entryFor is the translation entry of an edition for o's group: the
// member with its role and status, or why there is none (missing, a
// market page, left out of the market, kept only in its own language).
// The caller holds s.mu.
func (s *Site) entryFor(r *http.Request, o *object, edition string) map[string]any {
	p := s.pairOf(o, edition)
	var id, role, url, changed any
	if p.member != nil {
		id, role = p.member.ID, nullable(p.member.Role)
	}
	if p.status == "market_page" {
		url = s.marketURL(r, edition, p.marketPage)
	}
	if p.changedParts != nil {
		changed = *p.changedParts
	}
	return map[string]any{
		"id": id, "role": role, "status": nullable(p.status), "needs_update": p.needsUpdate, "conflicts": p.conflicts,
		"left_untranslated_by": nullable(p.leftBy), "market_reason": nullable(p.marketReason), "taken_by": takenByView(p.takenBy),
		"url": url, "changed_parts": changed,
	}
}

// memberFor is the members entry of the detail view: entryFor with the
// version's title and its WordPress status (post_status), each null for a
// missing version and one the caller may not read, and the status also
// null for terms, whether the caller may edit it, its last writer and
// origin, whether a run works on it and its page. The list items'
// translations keep their shape without them, as the plugin's do. The
// caller holds s.mu.
func (s *Site) memberFor(r *http.Request, o *object, edition string) map[string]any {
	entry := s.entryFor(r, o, edition)
	var title *string
	var postStatus, source, origin, view any
	editable := false
	if member := s.pairOf(o, edition).member; member != nil {
		title = member.readableTitle()
		if member.Kind == "post" && title != nil {
			postStatus = member.PostStatus
		}
		editable = true
		if member.Track != nil {
			source = nullable(member.Track.source)
		}
		if member.Role == "translation" || member.Role == "adaptation" {
			origin = originName(member.Origin)
		}
		if member.Kind == "post" && member.PostStatus == "publish" && !member.Trashed {
			view = fmt.Sprintf("%s/?p=%d", s.baseURL(r), member.ID)
		}
	}
	entry["title"], entry["post_status"], entry["editable"] = title, postStatus, editable
	entry["source"], entry["origin"], entry["translating"], entry["auto_update_queued"], entry["view"] = source, origin, false, false, view
	return entry
}

// originName is where a translation came from, as the plugin names it:
// human, agent, machine:<source id> or imported.
func originName(origin string) any {
	switch origin {
	case "":
		return nil
	case "machine":
		return "machine:wordpress-ai"
	case "copy":
		return "human"
	}
	return origin
}

// memberStatus is a member's translation status: none for originals and
// unlinked objects, otherwise the status against the original it tracks.
// The caller holds s.mu.
func (s *Site) memberStatus(o *object) string {
	if o.Role != "translation" && o.Role != "adaptation" {
		return ""
	}
	status, _ := statusOf(s.sourceOf(o), o)
	if o.Role == "adaptation" && o.Trashed {
		status = "draft"
	}
	return status
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// item is o as GET /content lists it. The caller holds s.mu.
func (s *Site) item(r *http.Request, o *object) map[string]any {
	admin := fmt.Sprintf("%s/wp-admin/post.php?post=%d&action=edit", s.baseURL(r), o.ID)
	view := fmt.Sprintf("%s/?p=%d", s.baseURL(r), o.ID)
	var postStatus, modified any
	if o.Kind == "term" {
		admin = fmt.Sprintf("%s/wp-admin/term.php?taxonomy=%s&tag_ID=%d", s.baseURL(r), o.Type, o.ID)
		view = fmt.Sprintf("%s/?cat=%d", s.baseURL(r), o.ID)
	} else {
		postStatus, modified = o.PostStatus, o.Modified.Format(time.RFC3339)
	}
	translations := &orderedObject{}
	for _, id := range s.orderedIDs() {
		if id != o.Edition {
			translations.set(id, s.entryFor(r, o, id))
		}
	}
	return map[string]any{
		"id": o.ID, "kind": o.Kind, "type": o.Type, "title": o.Title, "edition": o.Edition,
		"group": nullable(o.Group), "role": nullable(o.Role), "post_status": postStatus,
		"modified_at": modified, "words": o.Words,
		"links":        map[string]any{"admin": admin, "view": view, "api": s.routeURL(r, fmt.Sprintf("/content/%s/%d", o.Kind, o.ID))},
		"translations": translations,
	}
}

// orderedObject is a JSON object that keeps its keys in the order they
// were set, as the plugin lists editions in their display order.
type orderedObject struct {
	keys   []string
	values map[string]any
}

func (o *orderedObject) set(key string, value any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	o.keys = append(o.keys, key)
	o.values[key] = value
}

func (o *orderedObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		value, err := json.Marshal(o.values[k])
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

const contentCursorPrefix = "content:"

var contentStatuses = map[string]bool{"missing": true, "left_untranslated": true, "market_page": true, "draft": true, "unknown_baseline": true, "up_to_date": true, "outdated": true, "any": true}

// contentStatusWords lists the statuses GET /content filters by.
const contentStatusWords = "missing, left_untranslated, market_page, draft, unknown_baseline, outdated, up_to_date or any"

func (s *Site) listContent(r *http.Request, c *call) (int, any) {
	q := c.query
	limit := 50
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return apiError(400, "sitechorus_invalid_parameter", "limit must be a number from 1 to 200.", map[string]any{"params": map[string]any{"limit": "Use a number from 1 to 200."}})
		}
		limit = n
	}
	edition, status := q.Get("edition"), q.Get("status")
	if status != "" && !contentStatuses[status] {
		return apiError(400, "sitechorus_invalid_parameter", "status must be "+contentStatusWords+".", map[string]any{"params": map[string]any{"status": "Use " + contentStatusWords + "."}})
	}
	if status != "" && edition == "" {
		return apiError(400, "sitechorus_invalid_filter", "A status filter needs an edition: the language whose translations you are asking about.", map[string]any{"filter": "status", "needs": "edition"})
	}
	var modifiedAfter time.Time
	if v := q.Get("modified_after"); v != "" {
		t, err := parseTime(v)
		if err != nil {
			return apiError(400, "sitechorus_invalid_parameter", "modified_after must be a date and time in ISO 8601 form.", map[string]any{"params": map[string]any{"modified_after": "Use a time such as 2026-10-01T09:00:00Z."}})
		}
		modifiedAfter = t
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if edition != "" && s.findEdition(edition) < 0 {
		return editionNotFound(edition)
	}
	var sourceEditions []string
	if v := q.Get("source_edition"); v != "" {
		for _, id := range strings.Split(v, ",") {
			if s.findEdition(id) < 0 {
				return editionNotFound(id)
			}
			sourceEditions = append(sourceEditions, id)
		}
	}
	kind, postType, taxonomy := q.Get("kind"), q.Get("post_type"), q.Get("taxonomy")
	search := strings.ToLower(q.Get("search"))
	var matches []*object
	for _, o := range s.sortedObjects() {
		switch {
		case kind != "" && o.Kind != kind,
			postType != "" && (o.Kind != "post" || o.Type != postType),
			taxonomy != "" && (o.Kind != "term" || o.Type != taxonomy),
			search != "" && !strings.Contains(strings.ToLower(o.Title), search),
			!modifiedAfter.IsZero() && (o.Kind != "post" || !o.Modified.After(modifiedAfter)):
			continue
		case status == "" && edition != "" && o.Edition != edition:
			continue
		case status == "any" && (o.Role == "translation" || o.Role == "adaptation" || (o.Edition == edition && o.Group != "")):
			continue
		case status != "" && status != "any" && (o.Role == "translation" || o.Role == "adaptation" || o.Edition == edition || s.pairOf(o, edition).status != status):
			continue
		case len(sourceEditions) > 0 && !containsText(sourceEditions, s.originOf(o).Edition):
			continue
		}
		matches = append(matches, o)
	}
	start := 0
	if cur := q.Get("cursor"); cur != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cur)
		after, ok := strings.CutPrefix(string(raw), contentCursorPrefix)
		if err != nil || !ok {
			return apiError(400, "sitechorus_invalid_cursor", "The cursor does not belong to this list. Start again without one.", nil)
		}
		start = len(matches)
		for i, o := range matches {
			if o.label() == after {
				start = i + 1
				break
			}
		}
	}
	end := min(start+limit, len(matches))
	items := []any{}
	for _, o := range matches[start:end] {
		items = append(items, s.item(r, o))
	}
	var next *string
	if end < len(matches) {
		cur := base64.RawURLEncoding.EncodeToString([]byte(contentCursorPrefix + matches[end-1].label()))
		next = &cur
	}
	return 200, map[string]any{"items": items, "next_cursor": next}
}

func parseTime(v string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("not a time")
}

// pathObject reads the kind and ID path parameters. The caller holds s.mu.
func (s *Site) pathObject(kind, rawID string) (*object, int, any) {
	id, err := strconv.Atoi(rawID)
	if (kind != "post" && kind != "term") || err != nil || id < 1 {
		status, body := apiError(400, "sitechorus_invalid_parameter", "Name a post or term by its kind and a positive ID.", nil)
		return nil, status, body
	}
	o := s.findObject(kind, id)
	if o == nil {
		status, body := objectNotFound(kind, id)
		return nil, status, body
	}
	return o, 0, nil
}

func objectNotFound(kind string, id int) (int, any) {
	return apiError(404, "sitechorus_object_not_found", fmt.Sprintf("There is no %s with the ID %d.", kind, id), map[string]any{"kind": kind, "id": id})
}

func (s *Site) showContent(r *http.Request, c *call) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, status, body := s.pathObject(c.params[0], c.params[1])
	if o == nil {
		return status, body
	}
	return 200, s.detail(r, o)
}

// detail is o as GET /content/{kind}/{id} returns it. The caller holds
// s.mu.
func (s *Site) detail(r *http.Request, o *object) map[string]any {
	out := s.item(r, o)
	members := &orderedObject{}
	for _, id := range s.orderedIDs() {
		members.set(id, s.memberFor(r, o, id))
	}
	var source any
	if o.SourceID != 0 {
		source = o.SourceID
	}
	out["source_id"], out["origin"] = source, nullable(o.Origin)
	out["status"], out["members"] = nullable(s.memberStatus(o)), members
	out["baseline"] = baselineOf(o)
	out["equivalents"] = s.equivalentsView(r, o)
	return out
}

// baselineOf is the record of what a tracked translation was made from, or
// nil without one. The fake keeps no history, so the record is fixed.
func baselineOf(o *object) any {
	if o.Track == nil || o.Track.accepted == nil {
		return nil
	}
	source := o.Track.source
	if source == "" {
		source = "manual"
	}
	return map[string]any{
		"id": fmt.Sprintf("01JBASE%019d", o.ID), "created_at": "2026-11-02T08:00:00Z", "source": source,
		"by": map[string]any{"user": 1, "channel": "api"},
	}
}

// MakeSitePart makes a post a template part, which has a slug but no
// address. When it moves to another language it gets newSlug there, or
// keeps its slug when newSlug is "".
func (s *Site) MakeSitePart(id int, title, newSlug string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.findObject("post", id)
	o.Type, o.Title, o.NewSlug = "wp_template_part", title, newSlug
}

// newSlug is the new_slug of an object's move; "" when it keeps its slug.
// The caller holds s.mu.
func (s *Site) newSlug(o *object) string {
	if !s.has(WorkMarkup) {
		return ""
	}
	return o.NewSlug
}

// linkMember is one requested member of POST /groups.
type linkMember struct {
	obj     *object
	edition string
}

func (s *Site) linkGroup(r *http.Request, c *call) (int, any) {
	raw, _ := c.body["members"].([]any)
	s.mu.Lock()
	defer s.mu.Unlock()
	var requested []linkMember
	seen := map[string]bool{}
	for _, entry := range raw {
		m, _ := entry.(map[string]any)
		kind, _ := m["kind"].(string)
		id, _ := m["id"].(float64)
		edition, _ := m["edition"].(string)
		o := s.findObject(kind, int(id))
		if o == nil {
			return objectNotFound(kind, int(id))
		}
		if edition != "" && s.findEdition(edition) < 0 {
			return editionNotFound(edition)
		}
		if seen[o.label()] {
			return apiError(400, "sitechorus_duplicate_member", "Each post or term can be named only once.", nil)
		}
		seen[o.label()] = true
		requested = append(requested, linkMember{o, edition})
	}
	if len(requested) < 2 {
		return apiError(400, "sitechorus_link_needs_two", "Name at least two posts or two terms to link.", nil)
	}
	kind := requested[0].obj.Kind
	group := ""
	for _, m := range requested {
		if m.obj.Kind != kind || m.obj.Type != requested[0].obj.Type {
			return apiError(409, "sitechorus_group_type_mismatch", "Only posts of the same post type, or terms of the same taxonomy, can be translations of each other.", nil)
		}
		if m.obj.Group != "" && group != "" && m.obj.Group != group {
			return apiError(409, "sitechorus_groups_would_merge", "These objects belong to different groups of translations, and groups are never merged. Unlink one first.", nil)
		}
		if m.obj.Group != "" {
			group = m.obj.Group
		}
	}
	// The final edition of every member; each edition may hold one member.
	final := map[*object]string{}
	for _, o := range s.members(kind, group) {
		final[o] = o.Edition
	}
	var assignments []map[string]any
	for _, m := range requested {
		edition := m.obj.Edition
		if m.edition != "" && m.edition != edition {
			if m.obj.Group != "" {
				return apiError(409, "sitechorus_object_linked", fmt.Sprintf("%s is already linked, so its language cannot change here. Unlink it first.", strings.ToUpper(m.obj.label()[:1])+m.obj.label()[1:]), m.obj.ref())
			}
			assignment := map[string]any{"kind": m.obj.Kind, "id": m.obj.ID, "type": m.obj.Type, "title": m.obj.readableTitle(), "from": edition, "to": m.edition}
			if slug := s.newSlug(m.obj); slug != "" {
				assignment["new_slug"] = slug
			}
			assignments = append(assignments, assignment)
			edition = m.edition
		}
		final[m.obj] = edition
	}
	taken := map[string]*object{}
	for o, edition := range final {
		if other := taken[edition]; other != nil {
			return apiError(409, "sitechorus_edition_taken", fmt.Sprintf("Two of these objects are in %s. A group of translations has at most one per language.", edition), map[string]any{"edition": edition})
		}
		taken[edition] = o
	}
	var original *object
	for _, o := range s.members(kind, group) {
		if o.Role == "original" {
			original = o
		}
	}
	main := ""
	for _, e := range s.editions {
		if e.Main {
			main = e.ID
		}
	}
	if original == nil {
		for _, m := range requested {
			if final[m.obj] == main {
				original = m.obj
				break
			}
		}
	}
	if original == nil {
		original = requested[0].obj
	}
	joins := 0
	for _, m := range requested {
		if m.obj.Group == "" {
			joins++
		}
	}
	changed := joins > 0 || len(assignments) > 0
	newGroup := group == ""
	// The joining pages and posts that stay Not checked yet: published
	// translations without a baseline.
	var unchecked []*object
	for _, m := range requested {
		if m.obj.Group == "" && m.obj != original && m.obj.Kind == "post" && m.obj.PostStatus == "publish" && m.obj.Track == nil {
			unchecked = append(unchecked, m.obj)
		}
	}
	if !c.dryRun && changed {
		if newGroup {
			s.groupSeq++
			group = groupID(100 + s.groupSeq)
		}
		for o, edition := range final {
			o.Edition = edition
			if o.Group == "" {
				o.Group, o.Role, o.SourceID, o.Origin = group, "translation", original.ID, "human"
			}
		}
		original.Role, original.SourceID, original.Origin = "original", 0, ""
	}
	var members []any
	ordered := make([]*object, 0, len(final))
	for o := range final {
		ordered = append(ordered, o)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	for _, o := range ordered {
		role, source := "translation", any(original.ID)
		if o == original {
			role, source = "original", nil
		}
		members = append(members, map[string]any{"kind": o.Kind, "id": o.ID, "type": o.Type, "title": o.readableTitle(), "edition": final[o], "role": role, "source_id": source})
	}
	if assignments == nil {
		assignments = []map[string]any{}
	}
	status := 200
	if !c.dryRun && changed && newGroup {
		status = 201
	}
	return status, map[string]any{
		"action": "link", "dry_run": c.dryRun, "changed": changed, "group": nullable(group),
		"new_group": newGroup, "members": members, "assignments": assignments,
		"summary": s.linkSummary(ordered, final, assignments, original, unchecked, changed, c.dryRun),
	}
}

// linkSummary says what a link does, or did, in the plugin's words: the
// members by title with their languages, the moves to another language
// first, that texts, publication states and addresses stay, and which
// joining page stays Not checked yet. The caller holds s.mu.
func (s *Site) linkSummary(members []*object, final map[*object]string, assignments []map[string]any, original *object, unchecked []*object, changed, dryRun bool) []string {
	if !changed {
		if dryRun {
			return []string{"Nothing would change."}
		}
		return []string{"Nothing changed."}
	}
	var names []string
	for _, o := range members {
		names = append(names, fmt.Sprintf("%q (%s)", o.Title, s.editionNameLocked(final[o])))
	}
	lines := []string{fmt.Sprintf("Linked %s as translations of each other.", listWords(names))}
	if dryRun {
		lines[0] = fmt.Sprintf("Link these as translations of each other: %s.", strings.Join(names, ", "))
	}
	for _, a := range assignments {
		title, _ := a["title"].(*string)
		name := fmt.Sprintf("%s %v", a["kind"], a["id"])
		if title != nil {
			name = strconv.Quote(*title)
		}
		verb := "Moved"
		if dryRun {
			verb = "Move"
		}
		lines = append(lines, fmt.Sprintf("%s %s from %s to %s first.", verb, name, s.editionNameLocked(fmt.Sprint(a["from"])), s.editionNameLocked(fmt.Sprint(a["to"]))))
	}
	if dryRun {
		lines = append(lines, "Their texts and publication states stay as they are.")
	} else {
		lines = append(lines, "Their texts and publication states did not change.")
	}
	if len(assignments) == 0 {
		if dryRun {
			lines = append(lines, "Their addresses stay as they are.")
		} else {
			lines = append(lines, "Their addresses did not change.")
		}
	}
	if dryRun {
		lines = append(lines, "The language switcher will lead between them where they are published in a live language, and the language links for search engines will join the pages they may index.")
	} else {
		lines = append(lines, "The language switcher now leads between them where they are published in a live language, and the language links for search engines join the pages they may index.")
	}
	for _, o := range unchecked {
		line := fmt.Sprintf("SiteChorus has no record yet of which version of %q %q matches, so it is Not checked yet until someone marks it as up to date.", original.Title, o.Title)
		if s.has(WorkIndexNow) {
			line += " Until then, a change of the original does not mark it as outdated."
		}
		lines = append(lines, line)
	}
	return lines
}

// unlinkPlan is what taking o out of its group does.
type unlinkPlan struct {
	dissolved bool
	cleared   []*object
	original  *object
	updates   []map[string]any
}

// planUnlink follows the plugin: a group left with one member is
// dissolved; otherwise a leaving original is succeeded by the member in the
// main edition, or else the lowest ID. The caller holds s.mu.
func (s *Site) planUnlink(o *object) unlinkPlan {
	var remaining []*object
	for _, m := range s.members(o.Kind, o.Group) {
		if m != o {
			remaining = append(remaining, m)
		}
	}
	if len(remaining) <= 1 {
		return unlinkPlan{dissolved: true, cleared: append([]*object{o}, remaining...)}
	}
	plan := unlinkPlan{cleared: []*object{o}}
	for _, m := range remaining {
		if m.Role == "original" {
			plan.original = m
		}
	}
	if plan.original == nil {
		plan.original = remaining[0]
		for _, m := range remaining {
			if m.Edition == s.mainID() {
				plan.original = m
				break
			}
		}
		plan.updates = append(plan.updates, map[string]any{"kind": plan.original.Kind, "id": plan.original.ID, "role": "original", "source_id": nil})
	}
	for _, m := range remaining {
		if m != plan.original && (m.SourceID == 0 || m.SourceID == o.ID) {
			plan.updates = append(plan.updates, map[string]any{"kind": m.Kind, "id": m.ID, "role": "translation", "source_id": plan.original.ID})
		}
	}
	return plan
}

func (s *Site) mainID() string {
	for _, e := range s.editions {
		if e.Main {
			return e.ID
		}
	}
	return ""
}

// leave applies an unlink plan. The caller holds s.mu.
func (s *Site) leave(o *object) unlinkPlan {
	plan := s.planUnlink(o)
	for _, m := range plan.cleared {
		m.Group, m.Role, m.SourceID, m.Origin = "", "", 0, ""
	}
	for _, u := range plan.updates {
		m := s.findObject(u["kind"].(string), u["id"].(int))
		m.Role = u["role"].(string)
		m.SourceID = 0
		if id, ok := u["source_id"].(int); ok {
			m.SourceID = id
		}
	}
	return plan
}

func (s *Site) unlinkMember(r *http.Request, c *call) (int, any) {
	group := c.params[0]
	s.mu.Lock()
	defer s.mu.Unlock()
	o, status, body := s.pathObject(c.params[1], c.params[2])
	if o == nil {
		return status, body
	}
	if o.Group != group {
		return apiError(404, "sitechorus_not_in_group", fmt.Sprintf("%s is not a member of this group of translations.", strings.ToUpper(o.label()[:1])+o.label()[1:]), map[string]any{"kind": o.Kind, "id": o.ID, "group": group})
	}
	plan := s.planUnlink(o)
	if !c.dryRun {
		s.leave(o)
	}
	cleared := []any{}
	for _, m := range plan.cleared {
		cleared = append(cleared, m.ref())
	}
	var original any
	if plan.original != nil {
		original = plan.original.ref()
	}
	updates := []any{}
	for _, u := range plan.updates {
		updates = append(updates, u)
	}
	return 200, map[string]any{
		"action": "unlink", "dry_run": c.dryRun, "changed": true, "object": o.ref(), "group": group,
		"dissolved": plan.dissolved, "original": original, "cleared": cleared, "updates": updates,
	}
}
