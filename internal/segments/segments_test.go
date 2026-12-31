package segments

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The parity fixture holds the plugin's own answer for each case, written
// by placeholder-parity.php from the plugin's src/Sync/Placeholders.php.
func TestPlaceholderParityWithPlugin(t *testing.T) {
	data, err := os.ReadFile("testdata/placeholder-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name      string    `json:"name"`
		Original  string    `json:"original"`
		Text      string    `json:"text"`
		MaxLength *int      `json:"max_length"`
		Problems  []Problem `json:"problems"`
		Length    int       `json:"length"`
		TooLong   bool      `json:"too_long"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 15 {
		t.Fatalf("only %d parity cases", len(cases))
	}
	for _, tc := range cases {
		got := Placeholders(tc.Original, tc.Text)
		if len(got) == 0 && len(tc.Problems) == 0 {
			got = tc.Problems
		}
		if !reflect.DeepEqual(got, tc.Problems) {
			t.Errorf("%s: problems %v, the plugin found %v", tc.Name, got, tc.Problems)
		}
		if n := Length(tc.Text); n != tc.Length {
			t.Errorf("%s: length %d, the plugin counted %d", tc.Name, n, tc.Length)
		}
		// The local check gives the same answer as the plugin.
		hash := "sha256:current"
		part := Part{Key: "blocks/1/p", Hash: &hash, Text: &tc.Original}
		part.Context.MaxLength = tc.MaxLength
		issues := Check([]Entry{{Key: "blocks/1/p", Hash: hash, Text: tc.Text}}, []Part{part})
		var mismatch, tooLong bool
		for _, issue := range issues {
			mismatch = mismatch || issue.Code == CodePlaceholderMismatch
			tooLong = tooLong || issue.Code == CodeTextTooLong
		}
		if mismatch != (len(tc.Problems) > 0) || tooLong != tc.TooLong {
			t.Errorf("%s: local check %v, the plugin: problems %v, too long %v", tc.Name, issues, tc.Problems, tc.TooLong)
		}
	}
}

func TestReadFileForms(t *testing.T) {
	document := `{
		"format": "sitechorus.segments.v1", "batch_id": "01JB", "source_fingerprint": "sha256:fp",
		"target_edition": "de", "object": {"kind": "post", "id": 40, "title": "Watering tomatoes"},
		"segments": [
			{"key": "title", "hash": "sha256:1", "text": "Watering tomatoes", "kind": "title", "target_hash": null, "locked": false},
			{"key": "blocks/3/p", "hash": "sha256:3", "text": "Kept", "locked": true, "status": "conflict"},
			{"key": "blocks/4/p", "hash": "sha256:4", "text": "Mulch", "target_hash": "sha256:t4"}
		]}`
	file, issues, err := ReadFile([]byte(document))
	if err != nil || len(issues) > 0 {
		t.Fatalf("document form: %v %v", err, issues)
	}
	if file.BatchID != "01JB" || file.SourceFingerprint != "sha256:fp" || file.TargetEdition != "de" || file.SourceID != 40 || len(file.Entries) != 2 || !reflect.DeepEqual(file.Locked, []string{"blocks/3/p"}) {
		t.Fatalf("document form read as %+v", file)
	}
	if file.Entries[0].TargetHash != nil || file.Entries[1].TargetHash == nil || *file.Entries[1].TargetHash != "sha256:t4" {
		t.Fatalf("target hashes: %+v", file.Entries)
	}

	file, issues, err = ReadFile([]byte(`[{"key": "title", "hash": "sha256:1", "text": "A"}]`))
	if err != nil || len(issues) > 0 || file.BatchID != "" || file.SourceFingerprint != "" || file.SourceID != 0 || len(file.Entries) != 1 {
		t.Fatalf("plain list: %+v %v %v", file, issues, err)
	}

	for _, bad := range []string{`"text"`, `{"items": []}`, `[1] [2]`, `not json`} {
		if _, _, err := ReadFile([]byte(bad)); !errors.Is(err, ErrNotParts) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestReadFileListsEveryProblem(t *testing.T) {
	_, issues, err := ReadFile([]byte(`{"segments": [
		{"key": "title", "hash": "sha256:1", "text": "A"},
		{"key": "title", "hash": "sha256:1", "text": "B"},
		{"hash": "sha256:2", "text": "C"},
		{"key": "blocks/1/p", "hash": 5},
		"text"
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, issue := range issues {
		got = append(got, issue.Message)
	}
	want := []string{
		"The part title appears more than once.",
		"Part 3 has no key. Each part needs a key, a hash and a text, all as strings.",
		"Part 4 has no hash or text. Each part needs a key, a hash and a text, all as strings.",
		"Part 5 is not an object with key, hash and text.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("issues:\n%s", strings.Join(got, "\n"))
	}
}

func TestCheckListsEveryProblemAndSkipsStaleParts(t *testing.T) {
	str := func(s string) *string { return &s }
	limit := 10
	seo := Part{Key: "meta/seo_title", Hash: str("sha256:seo"), Text: str("Größe")}
	seo.Context.MaxLength = &limit
	current := []Part{
		{Key: "title", Hash: str("sha256:title"), Text: str("Hallo")},
		{Key: "blocks/1/p", Hash: str("sha256:p1"), Text: str("Lies <1>das</1>.")},
		seo,
	}
	issues := Check([]Entry{
		{Key: "title", Hash: "sha256:title", Text: "Hello"},
		{Key: "blocks/1/p", Hash: "sha256:p1", Text: "Read this."},
		{Key: "meta/seo_title", Hash: "sha256:seo", Text: "Ärger übers"},
		{Key: "blocks/9/p", Hash: "sha256:x", Text: "Gone"},
		// A stale part is not checked locally, even with broken markers.
		{Key: "blocks/1/p", Hash: "sha256:old", Text: "<7>"},
	}, current)
	var codes []string
	for _, issue := range issues {
		codes = append(codes, issue.Key+" "+issue.Code)
	}
	want := []string{
		"blocks/1/p sitechorus_placeholder_mismatch",
		"meta/seo_title sitechorus_text_too_long",
		"blocks/9/p sitechorus_unknown_segment",
	}
	if !reflect.DeepEqual(codes, want) {
		t.Fatalf("issues: %v", codes)
	}
	if issues[1].Length == nil || *issues[1].Length != 11 {
		t.Fatalf("length counted in bytes? %+v", issues[1])
	}
}

func TestJoinPages(t *testing.T) {
	page1 := `{"format":"sitechorus.segments.v1","batch_id":"B","source_fingerprint":"F","glossary":[],"segments":[{"key":"a","extra":1}],"next_cursor":"c1"}`
	page2 := `{"format":"sitechorus.segments.v1","batch_id":"B","source_fingerprint":"F","segments":[{"key":"b"}],"next_cursor":null}`
	raw, doc, err := Join([][]byte{[]byte(page1), []byte(page2)})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Segments) != 2 || doc.NextCursor != nil {
		t.Fatalf("joined %+v", doc)
	}
	var back map[string]any
	_ = json.Unmarshal(raw, &back)
	if back["next_cursor"] != nil || len(back["segments"].([]any)) != 2 || back["glossary"] == nil {
		t.Fatalf("joined raw %s", raw)
	}
	if !strings.Contains(string(raw), `"extra":1`) {
		t.Fatalf("unknown part fields were dropped: %s", raw)
	}
	other := `{"batch_id":"B2","source_fingerprint":"F","segments":[]}`
	if _, _, err := Join([][]byte{[]byte(page1), []byte(other)}); err == nil {
		t.Fatal("pages of two batches were joined")
	}
}

func TestStripMarkers(t *testing.T) {
	if got := StripMarkers("Water <1>early</1>.<2/> a </1/> b"); got != "Water early. a </1/> b" {
		t.Fatalf("%q", got)
	}
}

// A slug is offered only while the translation does not exist; once it
// does, a slug in the file is left out instead of refused.
func TestWithoutCreationOnly(t *testing.T) {
	str := func(s string) *string { return &s }
	entries := []Entry{{Key: "title", Hash: "h1", Text: "A"}, {Key: "slug", Hash: "h2", Text: "a"}, {Key: "blocks/1/p", Hash: "h3", Text: "B"}}
	creating := []Part{{Key: "title", Hash: str("h1")}, {Key: "slug", Hash: str("h2")}, {Key: "blocks/1/p", Hash: str("h3")}}
	if kept, dropped := WithoutCreationOnly(entries, creating); len(kept) != 3 || dropped != nil {
		t.Fatalf("while creating: %v %v", kept, dropped)
	}
	existing := []Part{{Key: "title", Hash: str("h1")}, {Key: "blocks/1/p", Hash: str("h3")}}
	kept, dropped := WithoutCreationOnly(entries, existing)
	if len(kept) != 2 || !reflect.DeepEqual(dropped, []string{"slug"}) || len(Check(kept, existing)) != 0 {
		t.Fatalf("after creating: %v %v", kept, dropped)
	}
	// Other keys the page does not have are still refused.
	if issues := Check([]Entry{{Key: "blocks/9/p", Hash: "h", Text: "x"}}, existing); len(issues) != 1 || issues[0].Code != CodeUnknownSegment {
		t.Fatalf("issues %v", issues)
	}
}
