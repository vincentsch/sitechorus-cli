package fakesite

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
)

// The sync model keeps what the CLI's agent workflow needs: an original's
// parts, and per translation the original's text it was made from (its
// baseline), its own text per part, the parts edited by hand, the parts
// that moved, and an update a source prepared. Statuses and decisions are
// derived from these as the plugin derives them.

// part is one translatable part of an original post.
type part struct {
	Key, Kind, Text string
	MaxLength       *int
}

// markupChange is one change of an original outside its texts, as the
// segments document and the sync report list it.
type markupChange struct {
	Change string `json:"change"`
	What   string `json:"what"`
	About  string `json:"about"`
}

// tracking is a translation's sync state against the original it tracks.
type tracking struct {
	// accepted maps part keys to the original's text the translation was
	// made from. Nil means there is no baseline: Not checked yet.
	accepted map[string]string
	// texts is the translation's own text of each part.
	texts  map[string]string
	locked map[string]bool
	// moved marks parts that moved in the original since the baseline.
	moved map[string]bool
	// markup is how many of the original's changes outside its texts the
	// translation has.
	markup int
	// pending holds texts a source run prepared but did not apply.
	pending map[string]string
	// source is the source that last updated the translation; "" for a
	// person or an agent.
	source string
	// unknown marks the parts whose text the fake does not know: marking
	// a translation as up to date fills in the original's text for the
	// parts it had no text of, which stand for the translation's own.
	unknown map[string]bool
}

func (t *tracking) clone() *tracking {
	if t == nil {
		return &tracking{texts: map[string]string{}, locked: map[string]bool{}, moved: map[string]bool{}}
	}
	c := &tracking{texts: copyMap(t.texts), locked: copyMap(t.locked), moved: copyMap(t.moved), markup: t.markup, source: t.source, unknown: copyMap(t.unknown)}
	if t.accepted != nil {
		c.accepted = copyMap(t.accepted)
	}
	if t.pending != nil {
		c.pending = copyMap(t.pending)
	}
	return c
}

func copyMap[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// fingerprintOf identifies the structure and texts of an original, and
// what stands around its texts.
func fingerprintOf(src *object) string {
	h := sha256.New()
	for _, p := range src.Parts {
		h.Write([]byte(p.Key + "\x00" + hashOf(p.Text) + "\x00"))
	}
	for _, m := range src.Markup {
		h.Write([]byte(m.Change + " " + m.What + "\x00"))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func batchID(fingerprint, edition string) string {
	sum := sha256.Sum256([]byte(fingerprint + edition))
	return "01JB" + strings.ToUpper(hex.EncodeToString(sum[:]))[:22]
}

func partByKey(parts []part, key string) (part, bool) {
	for _, p := range parts {
		if p.Key == key {
			return p, true
		}
	}
	return part{}, false
}

// decision is an open decision: a part edited by hand whose original
// changed, or was removed.
type decision struct {
	key, reason string
}

// syncState is what a translation lacks against its original.
type syncState struct {
	changed, added, removed, moved []string
	markup                         []markupChange
	decisions                      []decision
}

func (st syncState) empty() bool {
	return !st.work() && len(st.decisions) == 0
}

// work reports whether an update has something to do that waits for no
// decision.
func (st syncState) work() bool {
	return len(st.changed)+len(st.added)+len(st.removed)+len(st.moved)+len(st.markup) > 0
}

func (st syncState) decided(key string) bool {
	for _, d := range st.decisions {
		if d.key == key {
			return true
		}
	}
	return false
}

// stateOf compares a translation's baseline with its original.
func stateOf(src *object, t *tracking) syncState {
	var st syncState
	if t == nil || t.accepted == nil {
		return st
	}
	current := map[string]bool{}
	for _, p := range src.Parts {
		current[p.Key] = true
		accepted, ok := t.accepted[p.Key]
		switch {
		case !ok:
			st.added = append(st.added, p.Key)
		case accepted != p.Text && t.locked[p.Key]:
			st.decisions = append(st.decisions, decision{p.Key, "changed"})
		case accepted != p.Text:
			st.changed = append(st.changed, p.Key)
		}
		if ok && t.moved[p.Key] {
			st.moved = append(st.moved, p.Key)
		}
	}
	var gone []string
	for key := range t.accepted {
		if !current[key] {
			gone = append(gone, key)
		}
	}
	sort.Strings(gone)
	for _, key := range gone {
		if t.locked[key] {
			st.decisions = append(st.decisions, decision{key, "removed_in_original"})
		} else {
			st.removed = append(st.removed, key)
		}
	}
	st.markup = src.Markup[min(t.markup, len(src.Markup)):]
	return st
}

// statusOf is a translation's display status and whether work is
// outstanding.
func statusOf(src, t *object) (string, bool) {
	if t.Kind == "term" || src == nil {
		if t.PostStatus == "draft" {
			return "draft", false
		}
		return "unknown_baseline", false
	}
	needs := t.Track == nil || t.Track.accepted == nil || !stateOf(src, t.Track).empty()
	switch {
	case t.PostStatus == "draft":
		return "draft", needs
	case t.Track == nil || t.Track.accepted == nil:
		return "unknown_baseline", true
	case needs:
		return "outdated", true
	}
	return "up_to_date", false
}

// sourceOf is the original a translation tracks. The caller holds s.mu.
func (s *Site) sourceOf(t *object) *object {
	if t.SourceID == 0 {
		return nil
	}
	return s.findObject(t.Kind, t.SourceID)
}

// sourceObject reads the path object of a sync route and checks that it
// can be addressed as the source a translation tracks. The caller holds
// s.mu.
func (s *Site) sourceObject(c *call) (*object, int, any) {
	src, status, body := s.pathObject(c.params[0], c.params[1])
	if src == nil {
		return nil, status, body
	}
	if src.Kind == "term" {
		status, body := apiError(409, "sitechorus_segments_unsupported", "Terms cannot be translated part by part yet.", map[string]any{"kind": "term", "id": src.ID})
		return nil, status, body
	}
	if src.Role == "translation" {
		status, body := apiError(409, "sitechorus_tracks_other_source", fmt.Sprintf("Post %d is a translation. Address its translations through the original, post %d.", src.ID, src.SourceID), map[string]any{"source_id": src.SourceID})
		return nil, status, body
	}
	return src, 0, nil
}

// syncTarget is sourceObject for one target edition. The caller holds
// s.mu.
func (s *Site) syncTarget(c *call, edition string) (*object, int, any) {
	src, status, body := s.sourceObject(c)
	if src == nil {
		return nil, status, body
	}
	if edition == "" {
		status, body := apiError(400, "sitechorus_invalid_parameter", "Name the language of the translation with edition.", map[string]any{"params": map[string]any{"edition": "edition is required."}})
		return nil, status, body
	}
	if s.findEdition(edition) < 0 {
		status, body := editionNotFound(edition)
		return nil, status, body
	}
	if src.Edition == edition {
		status, body := apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("Post %d is already in %s. Name the language to translate it into.", src.ID, edition), map[string]any{"params": map[string]any{"edition": "Use another edition than the original's."}})
		return nil, status, body
	}
	return src, 0, nil
}

func (s *Site) editionLanguage(id string) string {
	if i := s.findEdition(id); i >= 0 {
		return s.editions[i].Language
	}
	return id
}

// slugMaxLength is the most characters a slug may have.
const slugMaxLength = 200

// offeredParts are the parts a translation into an edition is made of: the
// original's parts, and while the translation does not exist yet its slug
// after the title, as the plugin offers it only when it creates the
// translation.
func offeredParts(src *object, member *object) []part {
	if member != nil {
		return src.Parts
	}
	limit := slugMaxLength
	slug := part{Key: "slug", Kind: "slug", Text: slugOf(src.Title), MaxLength: &limit}
	out := make([]part, 0, len(src.Parts)+1)
	for i, p := range src.Parts {
		out = append(out, p)
		if i == 0 {
			out = append(out, slug)
		}
	}
	return out
}

func slugOf(title string) string {
	return strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(title), "-"), "-")
}

// segmentEntry is one part as the segments document lists it.
func segmentEntry(parts []part, i int, member *object, st syncState) (map[string]any, string) {
	p := parts[i]
	field := "content"
	switch {
	case p.Key == "title" || p.Key == "excerpt" || p.Key == "slug":
		field = p.Key
	case strings.HasPrefix(p.Key, "meta/"):
		field = p.Key
	}
	neighbour := func(j int) any {
		if j < 0 || j >= len(parts) {
			return nil
		}
		text := segments.StripMarkers(parts[j].Text)
		if r := []rune(text); len(r) > 200 {
			text = string(r[:199]) + "…"
		}
		return text
	}
	var maxLength any
	if p.MaxLength != nil {
		maxLength = *p.MaxLength
	}
	entry := map[string]any{
		"key": p.Key, "hash": hashOf(p.Text), "text": p.Text, "kind": p.Kind,
		"context":              map[string]any{"field": field, "max_length": maxLength, "before": neighbour(i - 1), "after": neighbour(i + 1)},
		"existing_translation": nil, "target_hash": nil, "locked": false, "status": "missing",
		"reason": nil, "change": nil,
	}
	if member == nil {
		return entry, "missing"
	}
	t := member.Track
	if t != nil {
		if text, ok := t.texts[p.Key]; ok {
			entry["existing_translation"], entry["target_hash"] = text, hashOf(text)
		}
	}
	if t == nil || t.accepted == nil {
		entry["status"] = "unknown"
		return entry, "unknown"
	}
	entry["locked"] = t.locked[p.Key]
	status := "up_to_date"
	accepted, ok := t.accepted[p.Key]
	switch {
	case !ok:
		status = "added"
	case st.decided(p.Key):
		status = "conflict"
		entry["reason"] = "changed"
	case accepted != p.Text:
		status = "changed"
	}
	if status == "changed" || status == "conflict" {
		entry["change"] = map[string]any{"before": accepted, "after": p.Text}
	}
	entry["status"] = status
	return entry, status
}

// removedEntry is a decision about a part the original no longer has.
func removedEntry(t *tracking, key string) map[string]any {
	text := t.texts[key]
	return map[string]any{
		"key": key, "hash": nil, "text": nil, "kind": nil,
		"context":              map[string]any{"field": "content", "max_length": nil, "before": nil, "after": nil},
		"existing_translation": text, "target_hash": hashOf(text), "locked": true,
		"status": "conflict", "reason": "removed_in_original",
		"change": map[string]any{"before": t.accepted[key], "after": nil},
	}
}

var onlyFilters = map[string]map[string]bool{
	"":          nil,
	"changed":   {"changed": true, "added": true, "conflict": true, "missing": true, "unknown": true},
	"missing":   {"added": true, "missing": true},
	"conflicts": {"conflict": true},
}

const segmentsCursorPrefix = "segments:"

func (s *Site) getSegments(r *http.Request, c *call) (int, any) {
	edition, only := c.query.Get("edition"), c.query.Get("only")
	filter, ok := onlyFilters[only]
	if !ok {
		return apiError(400, "sitechorus_invalid_parameter", "only must be changed, missing or conflicts.", map[string]any{"params": map[string]any{"only": "Use changed, missing or conflicts."}})
	}
	limit := 50
	if v := c.query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return apiError(400, "sitechorus_invalid_parameter", "limit must be a number from 1 to 200.", map[string]any{"params": map[string]any{"limit": "Use a number from 1 to 200."}})
		}
		limit = n
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, status, body := s.syncTarget(c, edition)
	if src == nil {
		return status, body
	}
	fingerprint := fingerprintOf(src)
	start := 0
	if cur := c.query.Get("cursor"); cur != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cur)
		fields := strings.Split(strings.TrimPrefix(string(raw), segmentsCursorPrefix), "|")
		if err != nil || !strings.HasPrefix(string(raw), segmentsCursorPrefix) || len(fields) != 4 || fields[1] != edition || fields[2] != only {
			return apiError(400, "sitechorus_invalid_cursor", "The cursor does not belong to this list. Start again without one.", nil)
		}
		if fields[0] != fingerprint {
			return apiError(409, "sitechorus_source_changed", "The original changed while you were fetching its parts.", map[string]any{"source_fingerprint": fingerprint})
		}
		start, _ = strconv.Atoi(fields[3])
	}
	member := s.memberIn(src.Kind, src.Group, edition)
	var st syncState
	if member != nil {
		st = stateOf(src, member.Track)
	}
	var entries []any
	parts := offeredParts(src, member)
	for i := range parts {
		entry, status := segmentEntry(parts, i, member, st)
		if filter == nil || filter[status] {
			entries = append(entries, entry)
		}
	}
	if member != nil && member.Track != nil && (only == "changed" || only == "conflicts") {
		for _, d := range st.decisions {
			if d.reason == "removed_in_original" {
				entries = append(entries, removedEntry(member.Track, d.key))
			}
		}
	}
	end := min(start+limit, len(entries))
	start = min(start, end)
	var next any
	if end < len(entries) {
		next = base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s%s|%s|%s|%d", segmentsCursorPrefix, fingerprint, edition, only, end)))
	}
	page := entries[start:end]
	if page == nil {
		page = []any{}
	}
	var translation any
	if member != nil {
		status, needs := statusOf(src, member)
		translation = map[string]any{"id": member.ID, "status": status, "needs_update": needs, "conflicts": len(st.decisions)}
	}
	structure := map[string]any{"removed": nonNil(st.removed), "moved": nonNil(st.moved)}
	if s.has(WorkMarkup) {
		structure["markup"] = append([]markupChange{}, st.markup...)
	}
	return 200, map[string]any{
		"format":             segments.Format,
		"batch_id":           batchID(fingerprint, edition),
		"source_fingerprint": fingerprint,
		"source_language":    s.editionLanguage(src.Edition),
		"target_language":    s.editionLanguage(edition),
		"source_edition":     src.Edition,
		"target_edition":     edition,
		"content_format":     "blocks",
		"object":             map[string]any{"kind": src.Kind, "id": src.ID, "type": src.Type, "url": fmt.Sprintf("%s/?p=%d", s.baseURL(r), src.ID), "title": src.Title},
		"segments":           page,
		"structure":          structure,
		"translation":        translation,
		"glossary":           []any{},
		"notes":              s.partsNotes("default", edition),
		"next_cursor":        next,
	}
}

// partsNotes are the notes of a page's parts in a language: its form of
// address, as a value and in the plugin's sentence for it, the site's
// instructions (none in the fake), and the translator lines those and the
// language's market details give. The caller holds s.mu.
func (s *Site) partsNotes(form, edition string) map[string]any {
	var m *market
	if i := s.findEdition(edition); i >= 0 {
		m = s.editions[i].Market
	}
	return notesOf(form, s.editionNameLocked(edition), m)
}

// notesOf are the notes of parts in the language named language.
func notesOf(form, language string, m *market) map[string]any {
	text := fmt.Sprintf("No form of address is set for %[1]s. Use the one the %[1]s pages already use, and keep it the same throughout.", language)
	switch form {
	case "formal":
		text = fmt.Sprintf("Address readers formally in %s, as this site asks.", language)
	case "informal":
		text = fmt.Sprintf("Address readers informally in %s, as this site asks.", language)
	}
	return map[string]any{"form_of_address": form, "form_of_address_text": text, "instructions": "", "lines": translatorLines(map[string]any{"form_of_address": form}, m)}
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// rejection is one part the plugin did not apply.
func (s *Site) rejection(r *http.Request, c *call, key, code, message string, details map[string]any) map[string]any {
	out := map[string]any{"key": key, "code": code, "message": message}
	for k, v := range details {
		out[k] = v
	}
	if !s.opts.Legacy {
		details = copyMap(details)
		details["key"] = key
		out["next_step"] = s.nextStep(r, c, code, details)
	}
	return out
}

func (s *Site) putSegments(r *http.Request, c *call) (int, any) {
	edition := c.params[2]
	raw, ok := c.body["segments"].([]any)
	if !ok {
		return apiError(400, "sitechorus_invalid_segments", "Send the parts as a list in segments.", map[string]any{"errors": []any{map[string]any{"field": "segments", "code": "required", "message": "segments must be a list."}}})
	}
	if len(raw) > segmentsPerPut {
		return apiError(400, "sitechorus_too_many_segments", fmt.Sprintf("Send at most %d parts at a time.", segmentsPerPut), map[string]any{"limit": segmentsPerPut, "sent": len(raw)})
	}
	type sent struct {
		key, hash, text, targetHash string
	}
	var entries []sent
	var problems []any
	seen := map[string]bool{}
	for i, item := range raw {
		m, _ := item.(map[string]any)
		key, keyOK := m["key"].(string)
		hash, hashOK := m["hash"].(string)
		text, textOK := m["text"].(string)
		switch {
		case !keyOK || !hashOK || !textOK:
			problems = append(problems, map[string]any{"field": fmt.Sprintf("segments[%d]", i), "code": "invalid", "message": "Each part needs a key, a hash and a text."})
		case seen[key]:
			problems = append(problems, map[string]any{"field": fmt.Sprintf("segments[%d].key", i), "code": "duplicate", "message": "The key " + key + " appears more than once."})
		default:
			seen[key] = true
			th, _ := m["target_hash"].(string)
			entries = append(entries, sent{key, hash, text, th})
		}
	}
	if len(problems) > 0 {
		return apiError(400, "sitechorus_invalid_segments", "Some parts are not well-formed, so none were applied.", map[string]any{"errors": problems})
	}
	publish, _ := c.body["status"].(string)
	if publish != "" && publish != "publish" && publish != "draft" {
		return apiError(400, "sitechorus_invalid_parameter", "status must be publish or draft.", map[string]any{"params": map[string]any{"status": "Use publish or draft."}})
	}
	if batch, _ := c.body["batch_id"].(string); batch == "" {
		// As the plugin does: only a non-empty batch_id is checked.
		const message = "Send the batch_id of the parts you fetched."
		return apiError(400, "sitechorus_invalid_parameter", message, map[string]any{"errors": []any{map[string]any{"code": "sitechorus_invalid_parameter", "field": "batch_id", "message": message}}})
	}
	fingerprint, _ := c.body["source_fingerprint"].(string)

	s.mu.Lock()
	defer s.mu.Unlock()
	src, status, body := s.syncTarget(c, edition)
	if src == nil {
		return status, body
	}
	member := s.memberIn(src.Kind, src.Group, edition)
	var trashed *object
	switch {
	case member != nil && member.Trashed && member.Role == "adaptation":
		// An adapted version in the trash keeps its language: nothing
		// writes into it or takes its place.
		status, body := apiError(409, "sitechorus_adapted_version_in_trash", fmt.Sprintf("The adapted version in %s is in the trash, so nothing was changed. Restore it to change it, or delete it permanently to translate the page into that language.", s.editionNameLocked(edition)), map[string]any{"post": member.ID, "edition": edition})
		e := body.(wpError)
		e.Data.NextStep = map[string]any{"text": "Ask the person: restoring the adapted version brings it back as it was, and deleting it permanently makes the language free to translate into.", "api": map[string]any{"method": "GET", "path": fmt.Sprintf("/content/post/%d", member.ID)}}
		return status, e
	case member != nil && member.Trashed && member.Role == "translation":
		// A translation in the trash does not count: the parts make a new
		// translation, which takes its place in the group.
		trashed, member = member, nil
	}
	var target object
	if member == nil {
		target = object{Kind: "post", Type: src.Type, Title: src.Title, Edition: edition, Role: "translation", SourceID: src.ID, PostStatus: "draft", Modified: src.Modified, Words: src.Words, Group: src.Group}
		target.Track = &tracking{accepted: map[string]string{}, texts: map[string]string{}, locked: map[string]bool{}, moved: map[string]bool{}, markup: len(src.Markup)}
		for _, p := range src.Parts {
			target.Track.texts[p.Key] = p.Text
		}
	} else {
		target = *member
		target.Track = member.Track.clone()
	}
	t := target.Track
	if t.accepted == nil {
		// A translation that was not checked yet: its first baseline accepts
		// every part as it is, as if it had been marked up to date.
		t.accepted = map[string]string{}
		for _, p := range src.Parts {
			t.accepted[p.Key] = p.Text
		}
		t.markup = len(src.Markup)
	}
	before := stateOf(src, t)
	if tags := s.htmlFiltered[pageKey(src.ID, edition)]; member != nil && len(tags) > 0 && (len(entries) > 0 || before.work()) {
		return s.htmlRemoved(member, tags)
	}
	offered := offeredParts(src, member)
	applied, skipped, rejected := []any{}, []any{}, []any{}
	for _, e := range entries {
		p, ok := partByKey(offered, e.key)
		current := t.texts[e.key]
		switch {
		case !ok:
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_unknown_segment", fmt.Sprintf("This page has no part %s.", e.key), nil))
			continue
		case e.hash != hashOf(p.Text):
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_source_changed", fmt.Sprintf("The original part %s changed since you fetched it.", e.key), map[string]any{"current_hash": hashOf(p.Text)}))
			continue
		case t.locked[e.key] && before.decided(e.key):
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_segment_locked", fmt.Sprintf("Part %s was edited by hand and its original changed. Resolve it first.", e.key), nil))
			continue
		case t.locked[e.key]:
			skipped = append(skipped, map[string]any{"key": e.key, "text": current})
			continue
		case e.targetHash != "" && e.targetHash != hashOf(current):
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_target_changed", fmt.Sprintf("The translation of part %s changed since you fetched it.", e.key), map[string]any{"current_target_hash": hashOf(current)}))
			continue
		}
		if pp := segments.Placeholders(p.Text, e.text); len(pp) > 0 {
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_placeholder_mismatch", fmt.Sprintf("The text for part %s must keep each marker of the original exactly once and properly nested.", e.key), map[string]any{"problems": pp}))
			continue
		}
		if p.MaxLength != nil && segments.Length(e.text) > *p.MaxLength {
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_text_too_long", fmt.Sprintf("The text for part %s can have at most %d characters.", e.key, *p.MaxLength), map[string]any{"max_length": *p.MaxLength, "length": segments.Length(e.text)}))
			continue
		}
		if tags, filtered := s.htmlFiltered[fmt.Sprintf("%d:%s:%s", src.ID, edition, e.key)]; filtered && member == nil {
			names := make([]string, len(tags))
			for i, tag := range tags {
				names[i] = "<" + tag + ">"
			}
			rejected = append(rejected, s.rejection(r, c, e.key, "sitechorus_html_removed",
				fmt.Sprintf("WordPress removed %s from part %q when it saved the %s page, because the person it was saved for may not publish that HTML. The part was not written. Someone who may publish any HTML can send it again.", strings.Join(names, " and "), e.key, s.editionNameLocked(edition)),
				map[string]any{"details": map[string]any{"key": e.key, "tags": tags, "filtered": true}}))
			continue
		}
		switch e.key {
		case "slug":
			// The slug is set once, when the translation is created, and is
			// not tracked against the original.
			target.Slug = e.text
			applied = append(applied, e.key)
			continue
		case "title":
			target.Title = e.text
		}
		t.texts[e.key], t.accepted[e.key] = e.text, p.Text
		delete(t.unknown, e.key)
		applied = append(applied, e.key)
	}
	structure := "none"
	var changes map[string]any
	switch {
	case len(before.removed)+len(before.moved)+len(before.markup) == 0:
	case fingerprint == "":
		structure = "pending"
	case fingerprint != fingerprintOf(src):
		structure = "stale"
	default:
		changes = map[string]any{"removed": len(before.removed), "moved": len(before.moved)}
		carried := len(before.removed) + len(before.moved)
		if after := stateOf(src, t); s.has(WorkMarkup) && len(after.changed)+len(after.added) == 0 {
			// What changed outside the texts waits until every new text of
			// the update is there.
			changes["markup"] = len(before.markup)
			carried += len(before.markup)
			t.markup = len(src.Markup)
		}
		if carried > 0 {
			structure = "applied"
		}
		for _, key := range before.removed {
			delete(t.accepted, key)
			delete(t.texts, key)
		}
		t.moved = map[string]bool{}
	}
	if len(entries) > 0 && len(applied) == 0 && structure != "applied" {
		return apiError(409, "sitechorus_segments_rejected", "None of the parts could be applied.", map[string]any{"applied": applied, "skipped": skipped, "rejected": rejected, "structure": structure})
	}
	if publish != "" {
		target.PostStatus = publish
	}
	target.Origin = "agent"
	var translation any
	if !c.dryRun {
		if member == nil {
			target.ID = s.nextObjectID()
			if src.Group == "" {
				s.groupSeq++
				src.Group, src.Role = groupID(100+s.groupSeq), "original"
				target.Group = src.Group
			}
			if trashed != nil {
				// The post in the trash leaves the group and stays there.
				trashed.Group, trashed.Role, trashed.SourceID = "", "", 0
			}
			s.objects = append(s.objects, &target)
			member = &target
		} else {
			*member = target
		}
	}
	if member != nil {
		view := member
		if c.dryRun {
			view = &target
		}
		translation = s.detail(r, view)
	}
	result, needs := statusOf(src, &target)
	// The translation is new when it did not exist before this call; a dry
	// run reports what the real call would create.
	created := c.dryRun && member == nil || !c.dryRun && member == &target
	if changes == nil {
		changes = map[string]any{"removed": 0, "moved": 0}
	}
	if _, counted := changes["markup"]; !counted && s.has(WorkMarkup) {
		changes["markup"] = 0
	}
	out := map[string]any{
		"action": "apply_segments", "dry_run": c.dryRun, "changed": created || len(applied) > 0 || structure == "applied",
		"created": created, "source_id": src.ID, "edition": edition,
		"applied": applied, "skipped": skipped, "rejected": rejected, "structure": structure, "structure_changes": changes, "html_removed": nil,
		"status": result, "needs_update": needs, "translation": translation,
		"next_step": s.draftNextStep(src, edition, publish, created, c.dryRun),
	}
	out["summary"] = applySummary(src.Title, s.editionNameLocked(edition), target.PostStatus, created, !c.dryRun, len(applied), len(skipped), len(rejected), structure, changes)
	return 200, out
}

// draftNextStep is the next step of parts that create a translation of a
// published original as a draft because the request named no status, in
// the plugin's words; nil otherwise.
func (s *Site) draftNextStep(src *object, edition, publish string, created, dryRun bool) any {
	if publish != "" || !created || src.PostStatus != "publish" {
		return nil
	}
	text := "Visitors do not see drafts. To publish it, send the same parts again with the status \"publish\" (on the command line: the same command with --status publish)."
	if dryRun {
		text = fmt.Sprintf("Visitors do not see drafts. To publish the new %s translation, send the parts with the status \"publish\" (on the command line: --status publish).", s.editionNameLocked(edition))
	}
	return map[string]any{"text": text, "api": map[string]any{"method": "PUT", "path": fmt.Sprintf("/content/post/%d/translations/%s/segments", src.ID, edition)}}
}

// applySummary is the summary of PUT …/segments, in the plugin's words:
// what a dry run would do, or in the past tense what the real call did.
// status is the new translation's status, as asked for on a dry run and
// as it got on the real call.
func applySummary(title, language, status string, created, done bool, applied, skipped, rejected int, structure string, changes map[string]any) []string {
	// tense picks the dry run's sentence or the real call's.
	tense := func(would, did string) string {
		if done {
			return did
		}
		return would
	}
	var lines []string
	if created && status == "publish" {
		lines = append(lines, fmt.Sprintf(tense("Create a published %s translation of %q.", "Created a published %s translation of %q."), language, title))
	} else if created {
		lines = append(lines, fmt.Sprintf(tense("Create a %s draft of %q and link it as its translation.", "Created a %s draft of %q and linked it as its translation."), language, title))
	}
	markup, sendsMarkup := changes["markup"].(int)
	removed, _ := changes["removed"].(int)
	moved, _ := changes["moved"].(int)
	if applied > 0 || !sendsMarkup || skipped+rejected+removed+moved+markup == 0 {
		// The plugin before it carried over changes outside the texts named
		// the parts applied also when there were none.
		lines = append(lines, fmt.Sprintf(tense("Apply %s.", "Applied %s."), plural(applied, "part")))
	}
	if skipped == 1 {
		lines = append(lines, tense("Keep 1 part that was edited by hand.", "Kept 1 part that was edited by hand."))
	} else if skipped > 1 {
		lines = append(lines, fmt.Sprintf(tense("Keep %d parts that were edited by hand.", "Kept %d parts that were edited by hand."), skipped))
	}
	if rejected > 0 {
		lines = append(lines, fmt.Sprintf(tense("Reject %s; see rejected for why.", "Rejected %s; see rejected for why."), plural(rejected, "part")))
	}
	if n := removed; n == 1 {
		lines = append(lines, tense("Remove 1 part the original no longer has.", "Removed 1 part the original no longer has."))
	} else if n > 1 {
		lines = append(lines, fmt.Sprintf(tense("Remove %d parts the original no longer has.", "Removed %d parts the original no longer has."), n))
	}
	if n := moved; n == 1 {
		lines = append(lines, tense("Move 1 part to where the original now has it.", "Moved 1 part to where the original now has it."))
	} else if n > 1 {
		lines = append(lines, fmt.Sprintf(tense("Move %d parts to where the original now has them.", "Moved %d parts to where the original now has them."), n))
	}
	if markup == 1 {
		lines = append(lines, tense("Carry over 1 change outside the texts, such as to code, an image or the layout.", "Carried over 1 change outside the texts, such as to code, an image or the layout."))
	} else if markup > 1 {
		lines = append(lines, fmt.Sprintf(tense("Carry over %d changes outside the texts, such as to code, images or the layout.", "Carried over %d changes outside the texts, such as to code, images or the layout."), markup))
	}
	switch {
	case structure == "pending" && sendsMarkup:
		lines = append(lines, tense("Leave what was removed, moved or changed outside the texts for later: send source_fingerprint to apply it.", "Left what was removed, moved or changed outside the texts for later: send source_fingerprint to apply it."))
	case structure == "stale" && sendsMarkup:
		lines = append(lines, tense("Leave what was removed, moved or changed outside the texts alone: the original changed since its parts were fetched.", "Left what was removed, moved or changed outside the texts alone: the original changed since its parts were fetched."))
	case structure == "pending":
		lines = append(lines, tense("Leave the removed and moved parts for later: send source_fingerprint to apply them.", "Left the removed and moved parts for later: send source_fingerprint to apply them."))
	case structure == "stale":
		lines = append(lines, tense("Leave the removed and moved parts alone: the original changed since its parts were fetched.", "Left the removed and moved parts alone: the original changed since its parts were fetched."))
	}
	return lines
}

func (s *Site) nextObjectID() int {
	next := 100
	for _, o := range s.objects {
		if o.Kind == "post" && o.ID >= next {
			next = o.ID + 1
		}
	}
	return next
}

// syncEntry is one edition's sync report.
func (s *Site) syncEntry(src *object, edition string) map[string]any {
	member := s.memberIn(src.Kind, src.Group, edition)
	entry := map[string]any{
		"edition": edition, "status": "missing", "needs_update": true,
		"change_set":         s.changeSet(src, nil, syncState{}),
		"conflicts":          []any{},
		"baseline":           nil,
		"pending_update":     nil,
		"words_to_translate": src.Words,
		"translation_id":     nil,
		// Without a baseline nothing is compared, so there is no diff.
		"diff": nil,
	}
	if member == nil {
		return entry
	}
	status, needs := statusOf(src, member)
	entry["status"], entry["needs_update"], entry["words_to_translate"], entry["translation_id"] = status, needs, 0, member.ID
	t := member.Track
	if t == nil || t.accepted == nil {
		return entry
	}
	entry["diff"] = ""
	st := stateOf(src, t)
	entry["change_set"] = s.changeSet(src, t, st)
	conflicts := []any{}
	for _, d := range st.decisions {
		p, ok := partByKey(src.Parts, d.key)
		decision := map[string]any{
			"key": d.key, "reason": d.reason, "kind": "paragraph", "lock": "edited", "locked_at": "2026-10-20T10:00:00Z",
			"before": t.accepted[d.key], "after": nil, "translation": t.texts[d.key], "target": d.key,
		}
		if ok {
			decision["kind"], decision["after"] = p.Kind, p.Text
		}
		conflicts = append(conflicts, decision)
	}
	entry["conflicts"] = conflicts
	entry["baseline"] = map[string]any{
		"id": fmt.Sprintf("01JBASE%019d", member.ID), "created_at": "2026-10-20T09:00:00Z", "source": lastSource(t),
		"by": map[string]any{"user": 1, "channel": "api"},
	}
	if t.pending != nil {
		// texts has the prepared text of each part, in the original's order.
		texts := []any{}
		for _, p := range src.Parts {
			text, ok := t.pending[p.Key]
			if !ok {
				continue
			}
			var current any
			if now, has := t.texts[p.Key]; has {
				current = now
			}
			texts = append(texts, map[string]any{"key": p.Key, "text": text, "current": current})
		}
		entry["pending_update"] = map[string]any{"id": "01JPND00000000000000000001", "created_at": "2026-10-21T09:00:00Z", "source": "wordpress-ai", "parts": len(texts), "texts": texts}
	}
	words := 0
	var diff strings.Builder
	for _, p := range src.Parts {
		accepted, ok := t.accepted[p.Key]
		switch {
		case !ok:
			fmt.Fprintf(&diff, "@@ %s (added) @@\n+%s\n", p.Key, p.Text)
			words += len(strings.Fields(segments.StripMarkers(p.Text)))
		case accepted != p.Text:
			fmt.Fprintf(&diff, "@@ %s @@\n-%s\n+%s\n", p.Key, accepted, p.Text)
			words += len(strings.Fields(segments.StripMarkers(p.Text)))
		}
	}
	for _, key := range append(append([]string{}, st.removed...), removedDecisions(st)...) {
		fmt.Fprintf(&diff, "@@ %s (removed) @@\n-%s\n", key, t.accepted[key])
	}
	if diff.Len() > 0 {
		entry["diff"] = "--- accepted\n+++ current\n" + diff.String()
	}
	entry["words_to_translate"] = words
	return entry
}

// changeSet is what an update has to do, as the sync report lists it: the
// parts with their kind and the original's text before and after, and what
// changed outside the texts. The caller holds s.mu.
func (s *Site) changeSet(src *object, t *tracking, st syncState) map[string]any {
	parts := func(keys []string) []any {
		out := []any{}
		for _, key := range keys {
			entry := map[string]any{"key": key, "kind": "paragraph", "target": nil, "before": nil, "after": nil}
			if p, ok := partByKey(src.Parts, key); ok {
				entry["kind"], entry["after"] = p.Kind, p.Text
			}
			if text, ok := t.accepted[key]; ok {
				entry["target"], entry["before"] = key, text
			}
			out = append(out, entry)
		}
		return out
	}
	set := map[string]any{"changed": parts(st.changed), "added": parts(st.added), "removed": parts(st.removed), "moved": parts(st.moved)}
	if s.has(WorkMarkup) {
		set["markup"] = append([]markupChange{}, st.markup...)
	}
	return set
}

func removedDecisions(st syncState) []string {
	var out []string
	for _, d := range st.decisions {
		if d.reason == "removed_in_original" {
			out = append(out, d.key)
		}
	}
	return out
}

func (s *Site) getSync(r *http.Request, c *call) (int, any) {
	edition := c.query.Get("edition")
	s.mu.Lock()
	defer s.mu.Unlock()
	if edition != "" {
		src, status, body := s.syncTarget(c, edition)
		if src == nil {
			return status, body
		}
		out := s.syncEntry(src, edition)
		out["source_id"] = src.ID
		return 200, out
	}
	src, status, body := s.sourceObject(c)
	if src == nil {
		return status, body
	}
	editions := []any{}
	for _, id := range s.orderedIDs() {
		if id != src.Edition {
			editions = append(editions, s.syncEntry(src, id))
		}
	}
	return 200, map[string]any{"source_id": src.ID, "editions": editions}
}

// trackedMember is the translation in edition of a sync write. The caller
// holds s.mu.
func (s *Site) trackedMember(c *call, edition string) (*object, *object, int, any) {
	src, status, body := s.syncTarget(c, edition)
	if src == nil {
		return nil, nil, status, body
	}
	member := s.memberIn(src.Kind, src.Group, edition)
	if member == nil {
		status, body := apiError(409, "sitechorus_translation_missing", fmt.Sprintf("Post %d has no translation in %s yet.", src.ID, edition), map[string]any{"edition": edition})
		return nil, nil, status, body
	}
	return src, member, 0, nil
}

// syncResult is the common answer of the sync writes.
func (s *Site) syncResult(r *http.Request, c *call, action string, src, member *object, track *tracking, extra map[string]any) map[string]any {
	view := *member
	view.Track = track
	status, needs := statusOf(src, &view)
	out := map[string]any{
		"action": action, "dry_run": c.dryRun, "source_id": src.ID, "edition": view.Edition,
		"status": status, "needs_update": needs,
	}
	for k, v := range extra {
		out[k] = v
	}
	if !c.dryRun {
		member.Track = track
		view = *member
	}
	out["translation"] = s.detail(r, &view)
	return out
}

func (s *Site) postSync(r *http.Request, c *call) (int, any) {
	if _, ok := c.body["pending"]; !ok {
		return s.syncUpdate(r, c)
	}
	edition, _ := c.body["edition"].(string)
	pending, _ := c.body["pending"].(string)
	if pending != "apply" && pending != "discard" {
		return apiError(400, "sitechorus_invalid_parameter", "pending must be apply or discard.", map[string]any{"params": map[string]any{"pending": "Use apply or discard."}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, member, status, body := s.trackedMember(c, edition)
	if src == nil {
		return status, body
	}
	if member.Track == nil || member.Track.pending == nil {
		return apiError(409, "sitechorus_no_pending_update", fmt.Sprintf("The %s version of post %d has no pending update.", edition, src.ID), map[string]any{"edition": edition})
	}
	t := member.Track.clone()
	if pending == "apply" {
		if tags := s.htmlFiltered[pageKey(src.ID, edition)]; len(tags) > 0 {
			return s.htmlRemoved(member, tags)
		}
		for key, text := range t.pending {
			if p, ok := partByKey(src.Parts, key); ok {
				t.texts[key], t.accepted[key] = text, p.Text
			}
		}
		t.markup = len(src.Markup)
	}
	t.pending = nil
	return 200, s.syncResult(r, c, "sync", src, member, t, map[string]any{"pending": pending})
}

func (s *Site) markUpToDate(r *http.Request, c *call) (int, any) {
	edition, _ := c.body["edition"].(string)
	s.mu.Lock()
	defer s.mu.Unlock()
	src, member, status, body := s.trackedMember(c, edition)
	if src == nil {
		return status, body
	}
	before, _ := statusOf(src, member)
	same := s.sameAsOriginal(src, member)
	t := member.Track.clone()
	accepted := map[string]string{}
	for _, p := range src.Parts {
		accepted[p.Key] = p.Text
		if _, ok := t.texts[p.Key]; !ok {
			t.texts[p.Key] = p.Text
			if t.unknown == nil {
				t.unknown = map[string]bool{}
			}
			t.unknown[p.Key] = true
		}
	}
	for key := range t.accepted {
		if _, ok := accepted[key]; !ok {
			delete(t.locked, key)
		}
	}
	t.accepted, t.moved, t.markup = accepted, map[string]bool{}, len(src.Markup)
	changed := before != "up_to_date"
	extra := map[string]any{"changed": changed}
	if s.has(WorkGuide) {
		var baseline any
		if !c.dryRun {
			baseline = fmt.Sprintf("01JBASE%019d", member.ID)
		}
		extra["recorded"] = map[string]any{
			"baseline": baseline, "source_fingerprint": fingerprintOf(src),
			"original_modified_at": src.Modified.UTC().Format(time.RFC3339), "original_revision": nil,
		}
		extra["next_change"] = markedNextChange
		done := fmt.Sprintf("Marked post %d (%s) as up to date: it now counts as matching the original as it is, for every part. Its text did not change.", member.ID, edition)
		switch {
		case c.dryRun && changed:
			done = fmt.Sprintf("Mark post %d (%s) as up to date: accept the original as it is now for every part the translation has.", member.ID, edition)
		case c.dryRun:
			done = fmt.Sprintf("Post %d (%s) is already up to date. Nothing would change.", member.ID, edition)
		}
		extra["summary"] = []string{done, markedNextChange}
	}
	if s.has(WorkIndexNow) {
		extra["same_as_original"] = same
		if line := s.sameAsOriginalSentence(src, same, !c.dryRun); line != "" {
			summary, _ := extra["summary"].([]string)
			extra["summary"] = append([]string{line}, summary...)
		}
	}
	return 200, s.syncResult(r, c, "mark_up_to_date", src, member, t, extra)
}

// sameAsOriginalListed is the most parts same_as_original lists; its count
// counts them all.
const sameAsOriginalListed = 20

// sameAsOriginal is same_as_original of marking a translation as up to
// date (Sync\SameAsOriginal): the translation's parts whose text, trimmed
// and with runs of white space collapsed, is still the text of one of the
// original's parts with at least three words, in the translation's order.
// The address never counts, and nothing counts between two variants of
// one language. The fake knows a translation's texts from its tracking,
// apart from the ones marking filled in, and a copy that was never
// tracked still has the original's texts. The caller holds s.mu.
func (s *Site) sameAsOriginal(src, member *object) map[string]any {
	parts := []any{}
	none := map[string]any{"count": 0, "parts": parts}
	if baseLanguage(s.editionLanguage(src.Edition)) == baseLanguage(s.editionLanguage(member.Edition)) {
		return none
	}
	texts := map[string]string{}
	if member.Origin == "copy" {
		for _, p := range src.Parts {
			texts[p.Key] = p.Text
		}
	}
	if member.Track != nil {
		for key, text := range member.Track.texts {
			if !member.Track.unknown[key] {
				texts[key] = text
			}
		}
	}
	originals := map[string]bool{}
	for _, p := range src.Parts {
		if text := normalizedText(p.Text); p.Kind != "slug" && len(letterRuns.FindAllString(text, -1)) >= 3 {
			originals[text] = true
		}
	}
	count := 0
	for _, p := range src.Parts {
		text, ok := texts[p.Key]
		if !ok || p.Kind == "slug" || !originals[normalizedText(text)] {
			continue
		}
		count++
		if len(parts) < sameAsOriginalListed {
			parts = append(parts, map[string]any{"key": p.Key, "text": normalizedText(text)})
		}
	}
	return map[string]any{"count": count, "parts": parts}
}

// sameAsOriginalSentence is the sentence about the parts that still have
// the original's text, first in the summary: a warning on the dry run,
// what the mark left as it was on the real call; "" when none counts. The
// caller holds s.mu.
func (s *Site) sameAsOriginalSentence(src *object, same map[string]any, marked bool) string {
	count, _ := same["count"].(int)
	parts, _ := same["parts"].([]any)
	if count < 1 || len(parts) == 0 {
		return ""
	}
	first, _ := parts[0].(map[string]any)
	text := htmlExcerpt(fmt.Sprint(first["text"]), 60)
	language := s.editionNameLocked(src.Edition)
	switch {
	case marked && count == 1:
		return fmt.Sprintf(`1 part still had the same text as the %s original: "%s". Marking did not change it: edit it side by side, or translate the page again.`, language, text)
	case marked:
		return fmt.Sprintf(`%s parts still had the same text as the %s original, such as "%s". Marking did not change them: edit them side by side, or translate the page again.`, number(count), language, text)
	case count == 1:
		return fmt.Sprintf(`1 part still has the same text as the %s original: "%s". Check it side by side before you mark the translation as up to date.`, language, text)
	}
	return fmt.Sprintf(`%s parts still have the same text as the %s original, such as "%s". Check them side by side before you mark the translation as up to date.`, number(count), language, text)
}

var (
	letterRuns = regexp.MustCompile(`[\p{L}\p{M}]+`)
	whiteRuns  = regexp.MustCompile(`[\s\p{Z}]+`)
	anyTag     = regexp.MustCompile(`<[^>]*>`)
)

// normalizedText is a text trimmed, with each run of white space as one
// space.
func normalizedText(text string) string {
	return strings.TrimSpace(whiteRuns.ReplaceAllString(text, " "))
}

// htmlExcerpt is a text without tags and markers, at most limit
// characters, with "…" when it was cut (wp_html_excerpt).
func htmlExcerpt(text string, limit int) string {
	plain := strings.TrimSpace(whiteRuns.ReplaceAllString(anyTag.ReplaceAllString(text, ""), " "))
	runes := []rune(plain)
	if len(runes) <= limit {
		return plain
	}
	return strings.TrimSpace(string(runes[:limit])) + "…"
}

// baseLanguage is the base of a language tag: "de" for "de" and "de-AT".
func baseLanguage(tag string) string {
	base, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(tag), "_", "-"), "-")
	return base
}

// markedNextChange is what marking as up to date means for later changes
// of the original, in the plugin's words.
const markedNextChange = "This does not stop the tracking: when the original changes later, the translation shows as outdated again, with the parts that changed."

// decisionOutcome is where a settled part stands, in the plugin's words:
// part_state, locked, next_change and the summary.
func decisionOutcome(resolution, key string, removed, dryRun bool, target int) map[string]any {
	var state any = "unchanged"
	locked := !removed
	next := "The part stays locked as edited by hand, so no update replaces it. When the original changes this part again, it needs a decision again."
	if removed {
		state = nil
		next = "The part stays in the translation as its own text and is no longer compared with the original, so later changes of the original leave it alone."
		if resolution == "take" {
			next = "The part is removed from the translation, as the original no longer has it. Later changes of the original are tracked as usual."
		}
	}
	var done string
	switch {
	case resolution == "keep" && removed && dryRun:
		done = fmt.Sprintf("Keep part %q in post %d as the translation's own text, although the original no longer has it.", key, target)
	case resolution == "keep" && removed:
		done = fmt.Sprintf("Kept part %q in post %d as the translation's own text.", key, target)
	case resolution == "keep" && dryRun:
		done = fmt.Sprintf("Keep the text of part %q in post %d as it is and accept the original's new version.", key, target)
	case resolution == "keep":
		done = fmt.Sprintf("Kept the text of part %q in post %d as it is and accepted the original's new version.", key, target)
	case resolution == "text" && dryRun:
		done = fmt.Sprintf("Save the text sent for part %q in post %d as the person's own text.", key, target)
	case resolution == "text":
		done = fmt.Sprintf("Saved the text sent for part %q in post %d as the person's own text.", key, target)
	case dryRun:
		done = fmt.Sprintf("Remove part %q from post %d, as the original no longer has it.", key, target)
	default:
		done = fmt.Sprintf("Removed part %q from post %d, as the original no longer has it.", key, target)
	}
	return map[string]any{"part_state": state, "locked": locked, "next_change": next, "summary": []string{done, next}}
}

func (s *Site) resolveConflict(r *http.Request, c *call) (int, any) {
	edition, _ := c.body["edition"].(string)
	key, _ := c.body["key"].(string)
	resolution, _ := c.body["resolution"].(string)
	text, hasText := c.body["text"].(string)
	switch {
	case key == "":
		return apiError(400, "sitechorus_invalid_parameter", "Name the part with key.", map[string]any{"params": map[string]any{"key": "key is required."}})
	case resolution != "keep" && resolution != "text" && resolution != "take":
		return apiError(400, "sitechorus_invalid_parameter", "resolution must be keep, text or take.", map[string]any{"params": map[string]any{"resolution": "Use keep, text or take."}})
	case resolution == "text" && !hasText:
		return apiError(400, "sitechorus_invalid_parameter", "A text resolution needs the text.", map[string]any{"params": map[string]any{"text": "text is required with resolution text."}})
	case resolution == "take" && !c.caller.has("translate"):
		return apiError(403, "sitechorus_insufficient_scope", insufficientScopeMessage("translate"), map[string]any{"scope": "translate"})
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	src, member, status, body := s.trackedMember(c, edition)
	if src == nil {
		return status, body
	}
	reason := ""
	for _, d := range stateOf(src, member.Track).decisions {
		if d.key == key {
			reason = d.reason
		}
	}
	if reason == "" {
		return apiError(404, "sitechorus_conflict_not_found", fmt.Sprintf("Part %s of the %s version needs no decision.", key, edition), map[string]any{"key": key, "edition": edition})
	}
	t := member.Track.clone()
	removed := reason == "removed_in_original"
	switch {
	case resolution == "keep" && removed:
		delete(t.accepted, key)
		delete(t.locked, key)
		delete(t.texts, key)
	case resolution == "keep":
		p, _ := partByKey(src.Parts, key)
		t.accepted[key] = p.Text
	case resolution == "text" && removed:
		return apiError(409, "sitechorus_resolution_unsupported", "The original no longer has this part, so there is nothing to translate. Keep it or remove it.", map[string]any{"key": key})
	case resolution == "text":
		p, _ := partByKey(src.Parts, key)
		if problems := segments.Placeholders(p.Text, text); len(problems) > 0 {
			return apiError(400, "sitechorus_placeholder_mismatch", fmt.Sprintf("The text for part %s must keep each marker of the original exactly once and properly nested.", key), map[string]any{"key": key, "problems": problems})
		}
		t.texts[key], t.accepted[key] = text, p.Text
		t.locked[key] = true
	case removed:
		delete(t.accepted, key)
		delete(t.locked, key)
		delete(t.texts, key)
	default:
		return s.takeConflict(c, src, member, edition, key, now)
	}
	left := []any{}
	for _, d := range stateOf(src, t).decisions {
		left = append(left, map[string]any{"key": d.key, "reason": d.reason})
	}
	// Settling a decision always changes the translation's record of it.
	extra := map[string]any{"key": key, "resolution": resolution, "conflicts": left, "changed": true}
	if s.has(WorkGuide) {
		for k, v := range decisionOutcome(resolution, key, removed, c.dryRun, member.ID) {
			extra[k] = v
		}
	}
	return 200, s.syncResult(r, c, "resolve_conflict", src, member, t, extra)
}

// coverageCounts adds one item to a coverage row.
type coverageCounts struct {
	total, upToDate, outdated, missing, draft, unknown, left, marketPages, needsUpdate, conflicts, words, wordsOutdated int
}

func (s *Site) coverage(r *http.Request, c *call) (int, any) {
	by := c.query.Get("by")
	if by == "" {
		by = "edition"
	}
	if by != "edition" && by != "type" {
		return apiError(400, "sitechorus_invalid_parameter", "by must be edition or type.", map[string]any{"params": map[string]any{"by": "Use edition or type."}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// As the plugin does: one row per language and kind, pages and posts
	// before categories and tags, and with by=type one per type of the
	// kind, each row there even when it counts nothing.
	postTypes, taxonomies := s.countedTypes()
	type rowKey struct{ edition, kind, typ string }
	rows := map[rowKey]*coverageCounts{}
	var order []rowKey
	for _, edition := range s.orderedIDs() {
		for _, kind := range []string{"post", "term"} {
			types := postTypes
			if kind == "term" {
				types = taxonomies
			}
			if len(types) == 0 {
				continue
			}
			keys := []string{""}
			if by == "type" {
				keys = append([]string{}, types...)
				sort.Strings(keys)
			}
			for _, typ := range keys {
				k := rowKey{edition: edition, kind: kind, typ: typ}
				rows[k] = &coverageCounts{}
				order = append(order, k)
			}
		}
		for _, o := range s.sortedObjects() {
			if o.Edition == edition || o.Role == "translation" || o.Role == "adaptation" {
				continue
			}
			k := rowKey{edition: edition, kind: o.Kind}
			if by == "type" {
				k.typ = o.Type
			}
			row := rows[k]
			if row == nil {
				continue
			}
			row.total++
			pair := s.pairOf(o, edition)
			member := pair.member
			switch {
			case member == nil && pair.status == "market_page":
				row.marketPages++
				continue
			case member == nil && pair.status == "left_untranslated":
				row.left++
				continue
			case member == nil:
				row.missing++
				row.needsUpdate++
				row.words += o.Words
				continue
			}
			status, needs := statusOf(o, member)
			if o.Kind == "term" && status == "unknown_baseline" {
				// As the plugin counts them: a term translation is up to date
				// once it exists, never Not checked yet.
				status = "up_to_date"
			}
			switch status {
			case "up_to_date":
				row.upToDate++
			case "outdated":
				row.outdated++
			case "draft":
				row.draft++
			default:
				row.unknown++
			}
			if needs {
				row.needsUpdate++
			}
			if o.Kind == "post" && member.Track != nil && member.Track.accepted != nil {
				st := stateOf(o, member.Track)
				if len(st.decisions) > 0 {
					row.conflicts++
				}
				words := 0
				for _, key := range append(append([]string{}, st.changed...), st.added...) {
					p, _ := partByKey(o.Parts, key)
					words += len(strings.Fields(segments.StripMarkers(p.Text)))
				}
				row.words += words
				row.wordsOutdated += words
			}
		}
	}
	items := []any{}
	for _, k := range order {
		row := rows[k]
		item := map[string]any{
			"edition": k.edition, "kind": k.kind, "type": nullable(k.typ), "total": row.total, "up_to_date": row.upToDate, "outdated": row.outdated,
			"missing": row.missing, "draft": row.draft, "unknown_baseline": row.unknown, "left_untranslated": row.left, "market_pages": row.marketPages, "needs_update": row.needsUpdate,
			"conflicts": row.conflicts, "words_to_translate": row.words, "words_outdated": row.wordsOutdated,
		}
		items = append(items, item)
	}
	return 200, map[string]any{"by": by, "items": items, "counted": countedRule(postTypes, taxonomies), "media": s.mediaCoverage()}
}

// countedTypes are the post types and taxonomies coverage counts: those
// the settings translate now. The caller holds s.mu.
func (s *Site) countedTypes() (postTypes, taxonomies []string) {
	postTypes, taxonomies = publicPostTypes, publicTaxonomies
	if s.settings.PostTypes != nil {
		postTypes = s.settings.PostTypes
	}
	if s.settings.Taxonomies != nil {
		taxonomies = s.settings.Taxonomies
	}
	return append([]string{}, postTypes...), append([]string{}, taxonomies...)
}

// typeNames name post types and taxonomies as the plugin's coverage
// sentence does: WordPress's plural labels in lower case.
var typeNames = map[string]string{"post": "posts", "page": "pages", "category": "categories", "post_tag": "tags"}

// countedRule is coverage's counted: the types it counts and the rule in
// the plugin's words.
func countedRule(postTypes, taxonomies []string) map[string]any {
	names := func(types []string) string {
		var out []string
		for _, t := range types {
			if name, ok := typeNames[t]; ok {
				out = append(out, name)
			} else {
				out = append(out, t)
			}
		}
		return listWords(out)
	}
	posts, terms := names(postTypes), names(taxonomies)
	first := "Counts nothing: no post type or taxonomy is translatable."
	switch {
	case posts != "" && terms != "":
		first = fmt.Sprintf("Counts published %s, and %s, in rows of their own.", posts, terms)
	case posts != "":
		first = fmt.Sprintf("Counts published %s.", posts)
	case terms != "":
		first = fmt.Sprintf("Counts %s.", terms)
	}
	return map[string]any{
		"post_types": postTypes,
		"taxonomies": taxonomies,
		"sentence":   first + " Site parts such as templates and menus, and unpublished originals, are not counted. The content list shows them.",
	}
}

// listWords joins words as WordPress's wp_sprintf_l does: "a and b",
// "a, b, and c".
func listWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	case 2:
		return words[0] + " and " + words[1]
	}
	return strings.Join(words[:len(words)-1], ", ") + ", and " + words[len(words)-1]
}

func (s *Site) copyContent(r *http.Request, c *call) (int, any) {
	edition, _ := c.body["edition"].(string)
	method, _ := c.body["method"].(string)
	status, _ := c.body["status"].(string)
	role, _ := c.body["role"].(string)
	switch {
	case edition == "":
		return apiError(400, "sitechorus_invalid_parameter", "Name the edition to copy into.", map[string]any{"params": map[string]any{"edition": "edition is required."}})
	case method != "" && method != "copy" && method != "translate":
		return apiError(400, "sitechorus_invalid_parameter", "method must be copy or translate.", map[string]any{"params": map[string]any{"method": "Use copy or translate."}})
	case status != "" && status != "draft" && status != "publish":
		return apiError(400, "sitechorus_invalid_status", "status must be draft or publish.", nil)
	case role != "" && role != "translation" && role != "adaptation":
		return apiError(400, "sitechorus_invalid_parameter", "role must be translation or adaptation.", map[string]any{"params": map[string]any{"role": "Use translation or adaptation."}})
	case role == "adaptation" && method == "translate":
		// A source translates; an adapted version starts as a copy that a
		// person changes.
		return apiError(400, "sitechorus_invalid_parameter", "An adapted version is made as a copy. Leave out method translate, or make a translation.", map[string]any{"params": map[string]any{"role": "adaptation works with method copy."}})
	}
	if role == "" {
		role = "translation"
	}
	if method == "translate" {
		return s.translateContent(r, c)
	}
	if status == "" {
		status = "draft"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, code, body := s.pathObject(c.params[0], c.params[1])
	if src == nil {
		return code, body
	}
	trashed := s.memberIn(src.Kind, src.Group, edition)
	switch {
	case src.Kind == "term" && role == "adaptation":
		return apiError(409, "sitechorus_posts_only", "Only pages and posts have adapted versions. Categories, tags and other terms have none.", map[string]any{"kind": "term", "id": src.ID})
	case src.Kind == "term":
		return apiError(409, "sitechorus_copy_unsupported", "Terms cannot be copied yet.", map[string]any{"kind": "term", "id": src.ID})
	case s.findEdition(edition) < 0:
		return editionNotFound(edition)
	case src.Edition == edition || trashed != nil && !(trashed.Trashed && trashed.Role == "translation"):
		// An adapted version in the trash keeps its place.
		return apiError(409, "sitechorus_edition_taken", fmt.Sprintf("Post %d already has a version in %s.", src.ID, edition), map[string]any{"edition": edition})
	}
	var unlinked any
	var summary []string
	name := s.editionNameLocked(edition)
	if trashed != nil {
		// A translation in the trash counts as missing; the copy takes its
		// place, and it leaves the group.
		unlinked = trashed.ID
		if c.dryRun {
			summary = append(summary, fmt.Sprintf("Unlink the %s version in the trash from %q. It stays in the trash.", name, src.Title))
		} else {
			summary = append(summary, fmt.Sprintf("Unlinked the %s version in the trash from %q. It stays in the trash.", name, src.Title))
		}
	}
	if role == "adaptation" {
		made := fmt.Sprintf("Made a draft adapted version of %q for %s.", src.Title, name)
		if status == "publish" {
			made = fmt.Sprintf("Made an adapted version of %q for %s.", src.Title, name)
		}
		if c.dryRun {
			made = "Make" + strings.TrimPrefix(made, "Made")
		}
		kind := "original"
		if src.Type == "page" || src.Type == "post" {
			kind = src.Type
		}
		summary = append(summary, made, fmt.Sprintf("Changes of the %s %s will show on What changed, but nothing updates it automatically.", s.editionNameLocked(src.Edition), kind))
	}
	report := map[string]any{
		"action": "copy", "dry_run": c.dryRun, "changed": true, "post_id": nil, "source_id": src.ID,
		"edition": edition, "status": status, "group": nullable(src.Group), "role": role, "unlinked_id": unlinked, "html_removed": nil,
		"parent":    map[string]any{"source": 0, "copy": 0, "missing_translation": false},
		"terms":     map[string]any{"mapped": []any{}, "copied": []any{}, "left_off": []any{}},
		"post":      nil,
		"next_step": s.copyNextStep(src, edition, status),
	}
	if role == "adaptation" {
		report["next_step"] = s.adaptedNextStep(src, edition, status, 0)
	}
	if summary != nil {
		report["summary"] = summary
	}
	if c.dryRun {
		return 200, report
	}
	if trashed != nil {
		trashed.Group, trashed.Role, trashed.SourceID = "", "", 0
	}
	if src.Group == "" {
		s.groupSeq++
		src.Group, src.Role = groupID(100+s.groupSeq), "original"
	}
	copied := &object{
		Kind: "post", ID: s.nextObjectID(), Type: src.Type, Title: src.Title, Edition: edition, Group: src.Group,
		Role: role, SourceID: src.ID, Origin: "copy", PostStatus: status, Modified: src.Modified, Words: src.Words,
	}
	if role == "adaptation" {
		// An adapted version starts from the original's text, so it counts
		// as up to date until the original changes.
		copied.Track = &tracking{accepted: map[string]string{}, texts: map[string]string{}, locked: map[string]bool{}, moved: map[string]bool{}, source: "manual"}
		for _, p := range src.Parts {
			copied.Track.accepted[p.Key], copied.Track.texts[p.Key] = p.Text, p.Text
		}
	}
	s.objects = append(s.objects, copied)
	report["post_id"], report["group"], report["post"] = copied.ID, src.Group, s.detail(r, copied)
	if role == "adaptation" {
		report["next_step"] = s.adaptedNextStep(src, edition, status, copied.ID)
	}
	return 201, report
}

// adaptedNextStep is the next step of an adapted version that is not
// published, in the plugin's words: change what differs, then publish it;
// with the command that shows it once it exists. A published one has
// none. The caller holds s.mu.
func (s *Site) adaptedNextStep(src *object, edition, status string, id int) any {
	if status == "publish" {
		return nil
	}
	step := map[string]any{"text": fmt.Sprintf("The %s adapted version is a draft with the %s text. Change what differs, then publish it.", s.editionNameLocked(edition), s.editionNameLocked(src.Edition))}
	if id > 0 {
		step["cli"] = fmt.Sprintf("sitechorus content show post %d", id)
		step["wp_cli"] = fmt.Sprintf("wp post get %d", id)
		step["api"] = map[string]any{"method": "GET", "path": fmt.Sprintf("/content/post/%d", id)}
	}
	return step
}

// copyNextStep is the next step of a copy that is not published, in the
// plugin's words: it still has the original's text, so translate its parts
// next. A published copy has none. The caller holds s.mu.
func (s *Site) copyNextStep(src *object, edition, status string) any {
	if status == "publish" {
		return nil
	}
	text := fmt.Sprintf("The %s copy is not published and still has the %s text. Translate its parts next.", s.editionNameLocked(edition), s.editionNameLocked(src.Edition))
	if src.PostStatus == "publish" {
		text = fmt.Sprintf("The %s copy is not published yet and still has the %s text. Translate its parts next, and publish it with them.", s.editionNameLocked(edition), s.editionNameLocked(src.Edition))
	}
	return map[string]any{
		"text":   text,
		"cli":    fmt.Sprintf("sitechorus segments get %d --edition %s --json", src.ID, edition),
		"wp_cli": fmt.Sprintf("wp sitechorus segments get %d --edition=%s", src.ID, edition),
		"api":    map[string]any{"method": "GET", "path": fmt.Sprintf("/content/post/%d/segments?edition=%s", src.ID, edition)},
	}
}

// FilterHTML makes WordPress remove the named tags from a part of a new
// translation when its parts are applied, as for a person who may not post
// unfiltered HTML: the part is rejected with sitechorus_html_removed.
func (s *Site) FilterHTML(postID int, edition, key string, tags ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.htmlFiltered[fmt.Sprintf("%d:%s:%s", postID, edition, key)] = tags
}

// FilterPageHTML makes WordPress remove the named tags from a page's
// translation whenever it saves it, as for a person who may not post
// unfiltered HTML: every update of the translation is refused with
// sitechorus_html_removed, and applying a waiting update too.
func (s *Site) FilterPageHTML(postID int, edition string, tags ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.htmlFiltered[pageKey(postID, edition)] = tags
}

// pageKey is a page's entry in htmlFiltered, beside those of its parts.
func pageKey(postID int, edition string) string { return fmt.Sprintf("%d:%s", postID, edition) }

// tagNames is what WordPress would remove, for people: "<iframe> and <form>".
func tagNames(tags []string) string {
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = "<" + tag + ">"
	}
	return strings.Join(names, " and ")
}

// htmlRemoved refuses an update that would take HTML from a translation,
// in the plugin's words. The caller holds s.mu.
func (s *Site) htmlRemoved(member *object, tags []string) (int, any) {
	return apiError(409, "sitechorus_html_removed",
		fmt.Sprintf("WordPress would remove %s from the %s page, because you may not publish that HTML, so nothing was changed. Someone who may publish any HTML can make this update.", tagNames(tags), s.editionNameLocked(member.Edition)),
		map[string]any{"post": member.ID, "tags": tags, "filtered": true, "nothing_written": true})
}

// ChangeMarkup records a change of an original outside its texts, such as
// ("changed", "image", "roses.jpg"): what happened, to what, and what to
// find it by. A site without WorkMarkup does not notice it.
func (s *Site) ChangeMarkup(id int, change, what, about string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.has(WorkMarkup) {
		o := s.findObject("post", id)
		o.Markup = append(o.Markup, markupChange{change, what, about})
	}
}

// EditPart changes the text of an original's part, or adds the part at the
// end when the original has no part with that key.
func (s *Site) EditPart(id int, key, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.findObject("post", id)
	for i := range o.Parts {
		if o.Parts[i].Key == key {
			o.Parts[i].Text = text
			return
		}
	}
	o.Parts = append(o.Parts, part{Key: key, Kind: "paragraph", Text: text})
}

// RemovePart removes a part from an original.
func (s *Site) RemovePart(id int, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.findObject("post", id)
	for i := range o.Parts {
		if o.Parts[i].Key == key {
			o.Parts = append(o.Parts[:i], o.Parts[i+1:]...)
			return
		}
	}
}

// MovePart moves an original's part to position to (from 0), and records
// the move in every translation that tracks the original.
func (s *Site) MovePart(id int, key string, to int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.findObject("post", id)
	for i, p := range o.Parts {
		if p.Key != key {
			continue
		}
		rest := append(append([]part{}, o.Parts[:i]...), o.Parts[i+1:]...)
		o.Parts = append(append(append([]part{}, rest[:to]...), p), rest[to:]...)
		break
	}
	for _, m := range s.members(o.Kind, o.Group) {
		if m.Track != nil && m.Track.accepted != nil && m.SourceID == o.ID {
			m.Track.moved[key] = true
		}
	}
}

// EditByHand changes a translation's text of one part the way a person
// does in WordPress, which locks the part.
func (s *Site) EditByHand(id int, edition, key, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.findObject("post", id)
	m := s.memberIn(o.Kind, o.Group, edition)
	m.Track.texts[key] = text
	m.Track.locked[key] = true
}

// PartCount is the number of parts of an original.
func (s *Site) PartCount(id int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.findObject("post", id).Parts)
}
