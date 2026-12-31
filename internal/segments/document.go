package segments

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Format is the format name of a segments document.
const Format = "sitechorus.segments.v1"

// Part is one part of a segments document, with the fields the CLI reads.
type Part struct {
	Key     string  `json:"key"`
	Hash    *string `json:"hash"`
	Text    *string `json:"text"`
	Kind    string  `json:"kind"`
	Context struct {
		Field     string `json:"field"`
		MaxLength *int   `json:"max_length"`
	} `json:"context"`
	ExistingTranslation *string `json:"existing_translation"`
	TargetHash          *string `json:"target_hash"`
	Locked              bool    `json:"locked"`
	Status              *string `json:"status"`
	// Reason names why a decision is needed: changed,
	// removed_by_hand or removed_in_original.
	Reason *string `json:"reason"`
	Change *struct {
		Before *string `json:"before"`
		After  *string `json:"after"`
	} `json:"change"`
}

// Document is a segments document as the site serves it.
type Document struct {
	Format            string `json:"format"`
	BatchID           string `json:"batch_id"`
	SourceFingerprint string `json:"source_fingerprint"`
	SourceEdition     string `json:"source_edition"`
	TargetEdition     string `json:"target_edition"`
	Object            struct {
		Kind  string `json:"kind"`
		ID    int    `json:"id"`
		Type  string `json:"type"`
		URL   string `json:"url"`
		Title string `json:"title"`
	} `json:"object"`
	Segments   []Part    `json:"segments"`
	Structure  Structure `json:"structure"`
	NextCursor *string   `json:"next_cursor"`
}

// Structure is what an update carries over without a text: the keys of
// parts the original removed or moved, and what it changed outside its
// texts. Markup is nil from a site that does not carry that over. Every
// page of a document has the same structure.
type Structure struct {
	Removed []string       `json:"removed"`
	Moved   []string       `json:"moved"`
	Markup  []MarkupChange `json:"markup"`
}

// MarkupChange is one change of an original outside its texts: what
// happened (changed, added, removed or moved), to what (link, code, image,
// layout or other), and what to find it by, such as an image's file name;
// "" when there is nothing to name it by.
type MarkupChange struct {
	Change string `json:"change"`
	What   string `json:"what"`
	About  string `json:"about"`
}

// NeedsTexts reports whether a document with every part of a page has a
// part whose text is still to be translated: one that is missing, new,
// changed, or of a translation not checked yet. A part that waits for a
// decision needs none.
func (d *Document) NeedsTexts() bool {
	for _, p := range d.Segments {
		if p.Status == nil || *p.Status != "up_to_date" && *p.Status != "conflict" {
			return true
		}
	}
	return false
}

// Join puts the pages of one document together: the first page's fields
// with every page's parts and no next cursor. Every page must name the same
// batch and source fingerprint.
func Join(pages [][]byte) (json.RawMessage, *Document, error) {
	if len(pages) == 0 {
		return nil, nil, errors.New("no pages")
	}
	var first map[string]json.RawMessage
	if err := json.Unmarshal(pages[0], &first); err != nil {
		return nil, nil, err
	}
	joined := &Document{}
	var parts []json.RawMessage
	for i, page := range pages {
		var doc Document
		var raw struct {
			Segments []json.RawMessage `json:"segments"`
		}
		if err := json.Unmarshal(page, &doc); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(page, &raw); err != nil {
			return nil, nil, err
		}
		if i == 0 {
			*joined = doc
			joined.Segments = nil
		} else if doc.BatchID != joined.BatchID || doc.SourceFingerprint != joined.SourceFingerprint {
			return nil, nil, fmt.Errorf("page %d belongs to another batch", i+1)
		}
		joined.Segments = append(joined.Segments, doc.Segments...)
		parts = append(parts, raw.Segments...)
	}
	joined.NextCursor = nil
	if parts == nil {
		parts = []json.RawMessage{}
	}
	first["segments"], _ = json.Marshal(parts)
	if _, ok := first["next_cursor"]; ok {
		first["next_cursor"] = json.RawMessage("null")
	}
	out, err := json.Marshal(first)
	return out, joined, err
}

// Entry is one translated part to send.
type Entry struct {
	// Index is the part's position in its file, from 1.
	Index      int     `json:"-"`
	Key        string  `json:"key"`
	Hash       string  `json:"hash"`
	Text       string  `json:"text"`
	TargetHash *string `json:"target_hash,omitempty"`
}

// File is a file of translated parts, read from either form agents use:
// a segments document with each text translated, or the API's own form
// ({batch_id, source_fingerprint, segments} or a plain list).
type File struct {
	BatchID           string
	SourceFingerprint string
	// TargetEdition is the document's target_edition; "" for the API's
	// own forms, which do not name it.
	TargetEdition string
	// SourceID is the ID of the original the document belongs to, its
	// object.id; 0 for the API's own forms, which do not name it.
	SourceID int
	Entries  []Entry
	// Locked lists the keys of parts marked locked, which are left out.
	Locked []string
}

// Issue is one problem the local check found.
type Issue struct {
	// Index is the part's position in the file, from 1.
	Index     int       `json:"index"`
	Key       string    `json:"key,omitempty"`
	Code      string    `json:"code"`
	Message   string    `json:"message"`
	Problems  []Problem `json:"problems,omitempty"`
	MaxLength *int      `json:"max_length,omitempty"`
	Length    *int      `json:"length,omitempty"`
}

// Codes of the local check, the same the plugin uses for each problem.
const (
	CodeInvalidSegments     = "sitechorus_invalid_segments"
	CodeUnknownSegment      = "sitechorus_unknown_segment"
	CodePlaceholderMismatch = "sitechorus_placeholder_mismatch"
	CodeTextTooLong         = "sitechorus_text_too_long"
)

// ErrNotParts means the file is not JSON, or not a list of parts in either
// form.
var ErrNotParts = errors.New("not a list of parts")

// ReadFile reads a file of translated parts. It returns the problems with
// single entries (no string key, hash or text, a repeated key) as issues;
// the error is for a file that is not a list of parts at all.
func ReadFile(data []byte) (*File, []Issue, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, nil, ErrNotParts
	}
	if dec.More() {
		return nil, nil, ErrNotParts
	}
	file := &File{}
	var list []any
	switch v := value.(type) {
	case []any:
		list = v
	case map[string]any:
		items, ok := v["segments"].([]any)
		if !ok {
			return nil, nil, ErrNotParts
		}
		list = items
		file.BatchID, _ = v["batch_id"].(string)
		file.SourceFingerprint, _ = v["source_fingerprint"].(string)
		file.TargetEdition, _ = v["target_edition"].(string)
		if object, ok := v["object"].(map[string]any); ok {
			if id, ok := object["id"].(float64); ok && id >= 1 && id == float64(int(id)) {
				file.SourceID = int(id)
			}
		}
	default:
		return nil, nil, ErrNotParts
	}
	var issues []Issue
	seen := map[string]bool{}
	for i, item := range list {
		index := i + 1
		m, ok := item.(map[string]any)
		if !ok {
			issues = append(issues, Issue{Index: index, Code: CodeInvalidSegments, Message: fmt.Sprintf("Part %d is not an object with key, hash and text.", index)})
			continue
		}
		key, keyOK := m["key"].(string)
		if locked, _ := m["locked"].(bool); locked && keyOK {
			file.Locked = append(file.Locked, key)
			continue
		}
		hash, hashOK := m["hash"].(string)
		text, textOK := m["text"].(string)
		var missing []string
		for _, f := range []struct {
			name string
			ok   bool
		}{{"key", keyOK && key != ""}, {"hash", hashOK && hash != ""}, {"text", textOK}} {
			if !f.ok {
				missing = append(missing, f.name)
			}
		}
		if len(missing) > 0 {
			issues = append(issues, Issue{Index: index, Key: key, Code: CodeInvalidSegments, Message: fmt.Sprintf("Part %d has no %s. Each part needs a key, a hash and a text, all as strings.", index, joinOr(missing))})
			continue
		}
		if seen[key] {
			issues = append(issues, Issue{Index: index, Key: key, Code: CodeInvalidSegments, Message: fmt.Sprintf("The part %s appears more than once.", key)})
			continue
		}
		seen[key] = true
		entry := Entry{Index: index, Key: key, Hash: hash, Text: text}
		if th, ok := m["target_hash"].(string); ok && th != "" {
			entry.TargetHash = &th
		}
		file.Entries = append(file.Entries, entry)
	}
	return file, issues, nil
}

// SplitDocuments reads a file that holds one document per language,
// {"documents": [...]}, and returns each document as it is. A file in any
// other form is one document: it comes back alone, with wrapped false.
func SplitDocuments(data []byte) (docs [][]byte, wrapped bool, err error) {
	var wrapper struct {
		Documents *[]json.RawMessage `json:"documents"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if dec.Decode(&wrapper) != nil || dec.More() || wrapper.Documents == nil {
		return [][]byte{data}, false, nil
	}
	if len(*wrapper.Documents) == 0 {
		return nil, true, ErrNotParts
	}
	for _, doc := range *wrapper.Documents {
		docs = append(docs, doc)
	}
	return docs, true, nil
}

// creationOnly lists the parts the site offers only while the translation
// does not exist yet: the slug is set when the translation is created.
var creationOnly = map[string]bool{"slug": true}

// WithoutCreationOnly leaves out the parts that exist only while a
// translation is created, when the page's current parts no longer list
// them because the translation exists now. An earlier run, or an earlier
// chunk of an interrupted run, created it, so the same file can be sent
// again. It returns the entries to send and the keys left out.
func WithoutCreationOnly(entries []Entry, current []Part) ([]Entry, []string) {
	listed := map[string]bool{}
	for _, p := range current {
		listed[p.Key] = true
	}
	var kept []Entry
	var dropped []string
	for _, e := range entries {
		if creationOnly[e.Key] && !listed[e.Key] {
			dropped = append(dropped, e.Key)
			continue
		}
		kept = append(kept, e)
	}
	return kept, dropped
}

// Check compares the entries with the page's current parts. A key that is
// not a part of the page is an issue. For a part whose hash is still
// current, the placeholders must match the original and the text must fit
// context.max_length. Parts with an older hash are left to the plugin,
// which answers with the current hash.
func Check(entries []Entry, current []Part) []Issue {
	parts := map[string]Part{}
	for _, p := range current {
		parts[p.Key] = p
	}
	var issues []Issue
	for i, e := range entries {
		index := e.Index
		if index == 0 {
			index = i + 1
		}
		p, ok := parts[e.Key]
		if !ok {
			issues = append(issues, Issue{Index: index, Key: e.Key, Code: CodeUnknownSegment, Message: fmt.Sprintf("%s is not a part of this page.", e.Key)})
			continue
		}
		if p.Hash == nil || *p.Hash != e.Hash || p.Text == nil {
			continue
		}
		if problems := Placeholders(*p.Text, e.Text); len(problems) > 0 {
			issues = append(issues, Issue{Index: index, Key: e.Key, Code: CodePlaceholderMismatch, Message: placeholderMessage(e.Key, *p.Text), Problems: problems})
		}
		if max := p.Context.MaxLength; max != nil {
			if n := Length(e.Text); n > *max {
				issues = append(issues, Issue{Index: index, Key: e.Key, Code: CodeTextTooLong, Message: fmt.Sprintf("The text for part %s can have at most %d characters; it has %d.", e.Key, *max, n), MaxLength: max, Length: &n})
			}
		}
	}
	return issues
}

func placeholderMessage(key, original string) string {
	var list []string
	for _, p := range markers(original) {
		list = append(list, p.value)
	}
	if len(list) == 0 {
		return fmt.Sprintf("The text for part %s has markers such as <1>, but the original part has none. Remove them.", key)
	}
	return fmt.Sprintf("The text for part %s must keep each of the markers %s exactly once and properly nested.", key, strings.Join(list, " "))
}

func joinOr(list []string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " or " + list[len(list)-1]
}
