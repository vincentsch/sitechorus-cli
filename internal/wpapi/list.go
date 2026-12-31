package wpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// MaxLimit is the largest page size the plugin accepts.
const MaxLimit = 200

// CheckLimit validates a --limit value.
func CheckLimit(limit int) error {
	if limit < 1 || limit > MaxLimit {
		return UsageError("", "--limit must be between 1 and "+strconv.Itoa(MaxLimit)+".")
	}
	return nil
}

// List is every item of a list, joined across pages. It keeps the first
// page's other top-level fields, such as a list's counts, so the joined
// list has the shape of one page; its next_cursor is null.
type List struct {
	Items []json.RawMessage `json:"items"`
	// NextCursor is always nil once every page is fetched.
	NextCursor *string `json:"next_cursor"`
	// Fields are the first page's other top-level fields, in the order the
	// site sent them.
	Fields []Field `json:"-"`
	// Attempts and Waits add up all page requests.
	Attempts int             `json:"-"`
	Waits    []time.Duration `json:"-"`
	Pages    int             `json:"-"`
}

// Field is one top-level field of an answer, kept as the site sent it.
type Field struct {
	Key   string
	Value json.RawMessage
}

// MarshalJSON writes the joined list in the first page's field order:
// items, next_cursor (null) and the page's other fields.
func (l List) MarshalJSON() ([]byte, error) {
	items := l.Items
	if items == nil {
		items = []json.RawMessage{}
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	cursorJSON, _ := json.Marshal(l.NextCursor)
	var buf bytes.Buffer
	buf.WriteByte('{')
	write := func(key string, value []byte) {
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		k, _ := json.Marshal(key)
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(value)
	}
	wroteItems, wroteCursor := false, false
	for _, f := range l.Fields {
		switch f.Key {
		case "items":
			write("items", itemsJSON)
			wroteItems = true
		case "next_cursor":
			write("next_cursor", cursorJSON)
			wroteCursor = true
		default:
			write(f.Key, f.Value)
		}
	}
	if !wroteItems {
		write("items", itemsJSON)
	}
	if !wroteCursor {
		write("next_cursor", cursorJSON)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

type page struct {
	Items      *[]json.RawMessage `json:"items"`
	NextCursor *string            `json:"next_cursor"`
}

// topFields reads the top-level fields of a JSON object in order.
func topFields(body []byte) []Field {
	dec := json.NewDecoder(bytes.NewReader(body))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var out []Field
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil
		}
		key, _ := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil
		}
		out = append(out, Field{Key: key, Value: value})
	}
	return out
}

// All fetches a list route page by page, following next_cursor, and joins
// the items. The joined list keeps the first page's other top-level
// fields. It refuses routes that do not answer with a list.
func (c *Client) All(ctx context.Context, req Request) (*List, error) {
	out := &List{Items: []json.RawMessage{}}
	seen := map[string]bool{}
	for {
		resp, err := c.Do(ctx, req)
		if err != nil {
			return nil, err
		}
		out.Attempts += resp.Attempts
		out.Waits = append(out.Waits, resp.Waits...)
		out.Pages++
		var p page
		if err := json.Unmarshal(resp.Body, &p); err != nil || p.Items == nil {
			return nil, &Error{Message: "This route does not answer with a list, so --all cannot be used.", Exit: exitUsage, Code: CodeNotAList}
		}
		if out.Pages == 1 {
			out.Fields = topFields(resp.Body)
		}
		out.Items = append(out.Items, *p.Items...)
		if p.NextCursor == nil || *p.NextCursor == "" {
			return out, nil
		}
		if seen[*p.NextCursor] {
			return nil, &Error{Message: "The site sent the same page cursor twice, so sitechorus stopped reading the list.", Exit: exitAPI, Code: CodeInvalidResponse}
		}
		seen[*p.NextCursor] = true
		req.Query = SetParam(req.Query, "cursor", *p.NextCursor)
	}
}

// NextCursor reads next_cursor from a list answer, or "".
func NextCursor(body []byte) string {
	var p page
	if json.Unmarshal(body, &p) != nil || p.NextCursor == nil {
		return ""
	}
	return *p.NextCursor
}
