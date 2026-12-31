package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// field is one top-level field of a JSON object, in the order the plugin
// sent it.
type field struct {
	key   string
	value json.RawMessage
}

// objectFields reads the top-level fields of a JSON object in order; ok is
// false when raw is not an object.
func objectFields(raw []byte) ([]field, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var out []field
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, _ := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		out = append(out, field{key, value})
	}
	return out, true
}

// plainValue is a JSON value in a listing: text and numbers as they are, a
// list of plain values joined with commas, "-" for null, and anything else
// as compact JSON.
func plainValue(raw json.RawMessage) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return string(raw)
	}
	switch x := v.(type) {
	case nil:
		return "-"
	case string:
		if x == "" {
			return "-"
		}
		return x
	case json.Number:
		return x.String()
	case bool:
		return fmt.Sprint(x)
	case []any:
		var parts []string
		for _, item := range x {
			switch item.(type) {
			case string, json.Number, bool:
				parts = append(parts, fmt.Sprint(item))
			default:
				return compactJSON(raw)
			}
		}
		if len(parts) == 0 {
			return "-"
		}
		return strings.Join(parts, ", ")
	}
	return compactJSON(raw)
}

func compactJSON(raw []byte) string {
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return string(raw)
	}
	return buf.String()
}

// writeFields prints the top-level fields of a JSON object as a key and
// value listing. Anything that is not an object is printed as JSON.
func writeFields(w io.Writer, raw []byte, indent string) {
	fields, ok := objectFields(raw)
	if !ok {
		writeIndented(w, raw)
		return
	}
	width := 0
	for _, f := range fields {
		width = max(width, len(f.key))
	}
	for _, f := range fields {
		fmt.Fprintf(w, "%s%-*s  %s\n", indent, width+1, f.key+":", plainValue(f.value))
	}
}

// writeItems prints each item of a list answer as a key and value listing,
// with an empty line between items.
func writeItems(empty string) func(io.Writer, listPage[json.RawMessage]) {
	return func(w io.Writer, page listPage[json.RawMessage]) {
		if len(page.Items) == 0 {
			fmt.Fprintln(w, empty)
			return
		}
		for i, item := range page.Items {
			if i > 0 {
				fmt.Fprintln(w)
			}
			writeFields(w, item, "")
		}
	}
}

// fieldsOf shows an answer as a key and value listing.
func fieldsOf(body []byte) func(io.Writer) {
	return func(w io.Writer) { writeFields(w, body, "") }
}

// featureRead sends one read for a feature and prints the answer through
// human, which gets the answer's body.
func featureRead(f *rungrad.Factory, cmd *cobra.Command, d deps, ft feature, req wpapi.Request, human func([]byte) func(io.Writer)) error {
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	resp, err := featureDo(cmd.Context(), client, ft, req)
	if err != nil {
		return err
	}
	return writeAnswer(f, client, resp, false, human(resp.Body))
}

// featureList reads one page of a feature's list, or every page with
// --all, and prints the items through render.
func featureList[T any](f *rungrad.Factory, cmd *cobra.Command, d deps, ft feature, req wpapi.Request, render func(io.Writer, listPage[T])) error {
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	if err := checkFeature(ctx, client, ft); err != nil {
		return err
	}
	if all, _ := cmd.Flags().GetBool("all"); all {
		list, err := client.All(ctx, req)
		if err != nil {
			return featureError(ctx, client, ft, err)
		}
		return writeList(f, client, list, humanOf(mustJSON(list), render))
	}
	resp, err := client.Do(ctx, req)
	if err != nil {
		return featureError(ctx, client, ft, err)
	}
	return writeAnswer(f, client, resp, false, humanOf(resp.Body, render))
}

// featureWrite sends one write for a feature, as the plugin's dry run
// under --dry-run, with the chosen idempotency key, and prints the
// plugin's report through human, which gets the report and whether it was
// a dry run. A dry run that carries the plugin's summary shows the summary.
func featureWrite(f *rungrad.Factory, cmd *cobra.Command, d deps, ft feature, req wpapi.Request, human func(body []byte, dryRun bool) func(io.Writer)) error {
	key, err := idempotencyKey(cmd)
	if err != nil {
		return err
	}
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	req.DryRun = f.DryRun()
	req.IdempotencyKey = key
	resp, err := featureDo(cmd.Context(), client, ft, req)
	if err != nil {
		return err
	}
	return writeAnswer(f, client, resp, req.DryRun, human(resp.Body, req.DryRun))
}

// sentence prints one sentence: done for a change, dry for a dry run.
func sentence(done, dry string) func([]byte, bool) func(io.Writer) {
	return func(_ []byte, dryRun bool) func(io.Writer) {
		return func(w io.Writer) {
			if dryRun {
				fmt.Fprintln(w, dry)
				return
			}
			fmt.Fprintln(w, done)
		}
	}
}

// siteSentence prints the site's summary when its answer has one, and for
// a site that sends none, done for a change or dry for a dry run.
func siteSentence(done, dry string) func([]byte, bool) func(io.Writer) {
	own := sentence(done, dry)
	return func(body []byte, dryRun bool) func(io.Writer) {
		fallback := own(body, dryRun)
		return func(w io.Writer) {
			if !writeSaid(w, summaryOf(body)) {
				fallback(w)
			}
		}
	}
}

// listRequest is a GET of a list with the paging flags in its query.
func listRequest(cmd *cobra.Command, route string, query []wpapi.Param) (wpapi.Request, error) {
	query, err := pagingQuery(cmd, query)
	if err != nil {
		return wpapi.Request{}, err
	}
	return wpapi.Request{Method: http.MethodGet, Route: route, Query: query}, nil
}

// checkOpaqueID checks an ID that goes into a route as it is.
func checkOpaqueID(id, what, list string) error {
	if id == "" || strings.ContainsAny(id, "/?#% ") {
		return usageError(fmt.Sprintf("%q is not a %s ID. `%s` shows them.", id, what, list))
	}
	return nil
}
