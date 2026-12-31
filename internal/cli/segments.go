package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// Plugin codes the segments commands handle.
const (
	codeSegmentsRejected = "sitechorus_segments_rejected"
	codeSourceChanged    = "sitechorus_source_changed"
)

// defaultSegmentsPerPut is the chunk size when discovery names none.
const defaultSegmentsPerPut = 200

var onlyValues = map[string]bool{"": true, "changed": true, "missing": true, "conflicts": true}

func segmentsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "segments",
		Short: "Fetch a page's parts and apply your translations",
		Long: "Translate a page yourself: fetch the parts of its original that need translating, translate each text, and send them back. " +
			"The site then tracks the translation like any other, so later edits to the original show up as Outdated with exactly the parts that changed.\n\n" +
			"Inline markup such as a link is a numbered marker in the text (<1>…</1>, <2/>). Every translation must keep each marker of its original exactly once.",
		Examples: []string{
			"sitechorus segments get 41 --edition en --only changed --json > todo.json",
			"sitechorus segments apply 41 --edition en --file done.json",
			"sitechorus segments get 4,5,6 --edition de --out todo.json",
			"sitechorus segments apply 4,5,6 --edition de --file done.json --status publish --dry-run",
		},
		Related: []string{"sitechorus diff", "sitechorus conflicts list", "sitechorus coverage"},
	}
	cmd.AddCommand(segmentsGetCommand(d), withIdempotencyKey(segmentsApplyCommand(d)))
	return cmd
}

func segmentsRoute(id int) string { return fmt.Sprintf("/content/post/%d/segments", id) }

// fetchParts reads every page of a page's parts and joins them into one
// document. A change of the original between pages stops with the plugin's
// answer; nothing is fetched again by itself.
func fetchParts(ctx context.Context, client *wpapi.Client, ft feature, id int, edition, only string) (json.RawMessage, *segments.Document, error) {
	if err := checkFeature(ctx, client, ft); err != nil {
		return nil, nil, err
	}
	query := []wpapi.Param{{Key: "edition", Value: edition}, {Key: "limit", Value: strconv.Itoa(wpapi.MaxLimit)}}
	if only != "" {
		query = append(query, wpapi.Param{Key: "only", Value: only})
	}
	var pages [][]byte
	seen := map[string]bool{}
	for {
		resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: segmentsRoute(id), Query: query})
		if err != nil {
			return nil, nil, partsError(featureError(ctx, client, ft, err), id, edition, only)
		}
		pages = append(pages, resp.Body)
		next := wpapi.NextCursor(resp.Body)
		if next == "" {
			break
		}
		if seen[next] {
			return nil, nil, &wpapi.Error{Message: "The site sent the same page cursor twice, so sitechorus stopped reading the parts.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
		}
		seen[next] = true
		query = wpapi.SetParam(query, "cursor", next)
	}
	raw, doc, err := segments.Join(pages)
	if err != nil {
		return nil, nil, &wpapi.Error{Message: "The site's pages of parts do not fit together. Fetch them again.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse, Err: err}
	}
	return raw, doc, nil
}

// partsError adds the restart next step to a change of the original while
// the parts were fetched, when the plugin sent none.
func partsError(err error, id int, edition, only string) error {
	var e *wpapi.Error
	if errors.As(err, &e) && e.Code == codeSourceChanged && e.NextStep() == nil {
		e.Next = &wpapi.NextStep{Text: "Fetch the parts again from the first page.", CLI: getCommand(id, edition, only)}
	}
	return err
}

func getCommand(id int, edition, only string) string {
	return getManyCommand([]int{id}, []string{edition}, only)
}

// getManyCommand is segments get for originals and languages:
// "sitechorus segments get 4,5 --edition de,fr".
func getManyCommand(ids []int, editions []string, only string) string {
	cmd := fmt.Sprintf("sitechorus segments get %s --edition %s", idList(ids), strings.Join(editions, ","))
	if only != "" {
		cmd += " --only " + only
	}
	return cmd
}

// idList writes IDs as a comma list: "4,5,6".
func idList(ids []int) string {
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = strconv.Itoa(id)
	}
	return strings.Join(list, ",")
}

// postIDsArg reads the IDs of the originals the segments commands work on:
// one or more, as separate arguments or comma lists, each named once.
func postIDsArg(args []string) ([]int, error) {
	if len(args) == 0 {
		return nil, usageError("Name the page by the ID of its original, such as 41, or several originals, such as 4,5,6.")
	}
	var ids []int
	seen := map[int]bool{}
	for _, arg := range args {
		for _, raw := range strings.Split(arg, ",") {
			raw = strings.TrimSpace(raw)
			id, err := strconv.Atoi(raw)
			if err != nil || id < 1 {
				return nil, usageError(fmt.Sprintf("%q is not a post ID. IDs are whole numbers from 1, such as 41 or 4,5,6.", raw))
			}
			if seen[id] {
				return nil, usageError(fmt.Sprintf("The IDs name %d twice. Name each original once.", id))
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func segmentsGetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "get <id>[,<id>...] --edition <edition>[,<edition>...]",
		Short: "Fetch the parts of a page that need translating",
		Long: "Fetch the parts of an original for one target language as one sitechorus.segments.v1 document, following every page the site sends. " +
			"<id> is the original the translation tracks; --edition is the target language.\n\n" +
			"--only changed returns what an update needs (changed and added parts, plus the parts edited by hand that need a decision), --only missing the parts never translated, and --only conflicts the decisions.\n\n" +
			"An update also carries over what needs no text: the parts the original removed or moved, and what it changed outside its texts, such as a link's address, an image, a code block or the layout. The document lists them under structure (removed, moved, markup). " +
			"It can have no parts and still hold such changes: send it back as it is, and `sitechorus segments apply` carries them out.\n\n" +
			"With --json, or with --out <file>, you get the whole document: translate each part's text, keep its key and hash, and send the document back with `sitechorus segments apply`. " +
			"With --out <file> and --json, stdout gets {file, parts, structure_changes, batch_id, source_fingerprint} instead of the document, where structure_changes counts what is under structure. Without --json or --out, a short table lists the parts. " +
			"--out replaces an existing file with that name (a symbolic link too, which it does not follow) once the new one is written in full; --out - prints the document on standard output.\n\n" +
			"Several originals and languages: name the originals as a comma list (4,5,6) or as separate arguments (4 5 6), and the languages as --edition de,fr,nl. " +
			"The command fetches each original's parts for each language in turn, the originals in the order given and each original's languages in the order given. " +
			"With --json or --out you get {\"documents\": [...]}, one document per original and language in that order, each naming its original (object) and its language (target_edition), which `sitechorus segments apply` takes as it is; " +
			"with --out <file> and --json, stdout gets {file, documents: [{source_id, target_edition, parts, structure_changes, batch_id, source_fingerprint}]}. Without --json or --out, there is one table per original and language. " +
			"When one original cannot be fetched (not found, the ID of a translation, a missing permission), the command stops with that error and writes no file.\n\n" +
			"If the original changes while the pages are fetched, the command stops with sitechorus_source_changed; fetch again.",
		Examples: []string{
			"sitechorus segments get 41 --edition en --json > todo.json",
			"sitechorus segments get 41 --edition en --only changed --out todo.json",
			"sitechorus segments get 41 --edition de,fr,nl --out todo.json",
			"sitechorus segments get 4,5,6 --edition de --out todo.json",
			"sitechorus segments get 41 --edition en",
		},
		Related:      []string{"sitechorus segments apply", "sitechorus diff"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDsArg(args); err != nil {
				return err
			}
			if _, err := partsEditions(cmd); err != nil {
				return err
			}
			if _, err := onlyFlag(cmd); err != nil {
				return err
			}
			_, err := outFlag(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The target language, or a comma list such as de,fr,nl (required)")
			cmd.Flags().String("only", "", "Only changed, missing or conflicts")
			cmd.Flags().String("out", "", outUsage)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			ids, _ := postIDsArg(args)
			editions, _ := partsEditions(cmd)
			only, _ := onlyFlag(cmd)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			out, _ := outFlag(cmd)
			if len(ids) > 1 || len(editions) > 1 {
				return getManyParts(f, ctx, client, ids, editions, only, out)
			}
			id, edition := ids[0], editions[0]
			raw, doc, err := fetchParts(ctx, client, featureParts, id, edition, only)
			if err != nil {
				return err
			}
			language := editionName(ctx, client, edition)
			meta := output.Meta{}
			setRequestIDs(&meta, client, nil)
			if out == stdoutName {
				return writeDocument(f, raw, meta)
			}
			if out != "" {
				if err := writePartsFile(out, raw); err != nil {
					return err
				}
				result := map[string]any{"file": out, "parts": len(doc.Segments), "structure_changes": carriedOf(doc.Structure), "batch_id": doc.BatchID, "source_fingerprint": doc.SourceFingerprint}
				return writeResultWithMeta(f, result, meta, func(w io.Writer) {
					fmt.Fprintf(w, "Saved %s of %q for %s to %s.\n", plural(len(doc.Segments), "part"), doc.Object.Title, language, out)
					carried := carriedOf(doc.Structure).words()
					if len(carried) == 0 {
						return
					}
					fmt.Fprintf(w, "The file also holds what an update carries over without a text: %s.\n", joinAnd(carried...))
					if carriesOnly(doc, only) {
						fmt.Fprintf(w, "%s Send the file back as it is with: sitechorus segments apply %d --edition %s --file %s\n", noTextsLine, id, edition, shellQuote(out))
					}
				})
			}
			model, err := wpapi.DecodeJSON(raw)
			if err != nil {
				return err
			}
			if err := writeResultWithMeta(f, model, meta, func(w io.Writer) { renderParts(w, doc, id, language, only) }); err != nil {
				return err
			}
			infof(f, "Get the parts as JSON with: %s --json > parts.json", getCommand(id, edition, only))
			return nil
		},
	}
}

// partsEditions reads --edition: one language, or a comma list of them, each
// named once.
func partsEditions(cmd *cobra.Command) ([]string, error) {
	raw, _ := cmd.Flags().GetString("edition")
	if raw == "" {
		return nil, usageError("Name the language with --edition, such as --edition de, or several with --edition de,fr.")
	}
	var list []string
	seen := map[string]bool{}
	for _, id := range strings.Split(raw, ",") {
		id = strings.TrimSpace(id)
		if err := checkEditionID(id); err != nil {
			return nil, err
		}
		if seen[id] {
			return nil, usageError(fmt.Sprintf("--edition names %s twice. Name each language once.", id))
		}
		seen[id] = true
		list = append(list, id)
	}
	return list, nil
}

func writePartsFile(name string, raw []byte) error {
	return replaceFile(name, append(indentJSON(raw), '\n'), 0o644, "The document")
}

// writeDocument prints a document as JSON for people too, as --out - asks.
func writeDocument(f *rungrad.Factory, raw []byte, meta output.Meta) error {
	model, err := wpapi.DecodeJSON(raw)
	if err != nil {
		return err
	}
	return writeResultWithMeta(f, model, meta, func(w io.Writer) { writeIndented(w, raw) })
}

// fetchedParts is one original's document for one language of segments
// get.
type fetchedParts struct {
	id                int
	edition, language string
	raw               json.RawMessage
	doc               *segments.Document
}

// alsoCarried is what the document holds besides its parts, in brackets
// after their count: " (plus 1 part removed)"; "" when there is nothing.
func (p fetchedParts) alsoCarried() string {
	carried := carriedOf(p.doc.Structure).words()
	if len(carried) == 0 {
		return ""
	}
	return " (plus " + joinAnd(carried...) + ")"
}

// carriesOnly reports whether a document fetched with --only has nothing
// to translate and still something an update carries over. --only missing
// and conflicts leave out changed parts, so they do not tell.
func carriesOnly(doc *segments.Document, only string) bool {
	return (only == "" || only == "changed") && !doc.NeedsTexts() && len(carriedOf(doc.Structure).words()) > 0
}

// getManyParts is segments get for several originals or languages: one
// fetch per original and language, the originals in the order given and
// each original's languages in the order given, printed or saved as
// {documents: [...]}. The first failure stops the command; nothing is
// printed or saved then.
func getManyParts(f *rungrad.Factory, ctx context.Context, client *wpapi.Client, ids []int, editions []string, only, out string) error {
	var fetched []fetchedParts
	for _, id := range ids {
		for _, edition := range editions {
			raw, doc, err := fetchParts(ctx, client, featureParts, id, edition, only)
			if err != nil {
				return err
			}
			fetched = append(fetched, fetchedParts{id: id, edition: edition, language: editionName(ctx, client, edition), raw: raw, doc: doc})
		}
	}
	docs := make([]json.RawMessage, len(fetched))
	for i, p := range fetched {
		docs[i] = p.raw
	}
	bundle, _ := json.Marshal(map[string]any{"documents": docs})
	meta := output.Meta{}
	setRequestIDs(&meta, client, nil)
	if out == stdoutName {
		return writeDocument(f, bundle, meta)
	}
	if out != "" {
		if err := writePartsFile(out, bundle); err != nil {
			return err
		}
		saved := []any{}
		for _, p := range fetched {
			saved = append(saved, map[string]any{"source_id": p.id, "target_edition": p.edition, "parts": len(p.doc.Segments), "structure_changes": carriedOf(p.doc.Structure), "batch_id": p.doc.BatchID, "source_fingerprint": p.doc.SourceFingerprint})
		}
		return writeResultWithMeta(f, map[string]any{"file": out, "documents": saved}, meta, func(w io.Writer) {
			if len(ids) == 1 {
				var counts []string
				for _, p := range fetched {
					counts = append(counts, fmt.Sprintf("%s for %s%s", plural(len(p.doc.Segments), "part"), p.language, p.alsoCarried()))
				}
				fmt.Fprintf(w, "Saved %s of %q to %s.\n", joinAnd(counts...), fetched[0].doc.Object.Title, out)
				return
			}
			fmt.Fprintf(w, "Saved %s to %s:\n", plural(len(fetched), "document"), out)
			for _, p := range fetched {
				fmt.Fprintf(w, "  %s of %q for %s%s\n", plural(len(p.doc.Segments), "part"), p.doc.Object.Title, p.language, p.alsoCarried())
			}
		})
	}
	model, err := wpapi.DecodeJSON(bundle)
	if err != nil {
		return err
	}
	if err := writeResultWithMeta(f, model, meta, func(w io.Writer) {
		for i, p := range fetched {
			if i > 0 {
				fmt.Fprintln(w)
			}
			if len(ids) > 1 {
				fmt.Fprintf(w, "Post %d in %s (%s)\n", p.id, p.language, p.edition)
			} else {
				fmt.Fprintf(w, "%s (%s)\n", p.language, p.edition)
			}
			renderParts(w, p.doc, p.id, p.language, only)
		}
	}); err != nil {
		return err
	}
	infof(f, "Get the parts as JSON with: %s --json > parts.json", getManyCommand(ids, editions, only))
	return nil
}

func onlyFlag(cmd *cobra.Command) (string, error) {
	only, _ := cmd.Flags().GetString("only")
	if !onlyValues[only] {
		return "", usageError("--only must be changed, missing or conflicts.")
	}
	return only, nil
}

// editionName is an edition's name from the discovery document read with
// the login, or its ID.
func editionName(ctx context.Context, client *wpapi.Client, id string) string {
	disc, _, err := client.DiscoveryWithLogin(ctx)
	if err != nil {
		return id
	}
	return disc.EditionName(id)
}

// renderParts shows a document for people: its parts in a table, and what
// an update carries over without a text.
func renderParts(w io.Writer, doc *segments.Document, id int, language, only string) {
	line := fmt.Sprintf("%s of %q for %s", capitalize(plural(len(doc.Segments), "part")), doc.Object.Title, language)
	if carried := carriedOf(doc.Structure).words(); len(carried) > 0 {
		line += ", plus " + joinAnd(carried...)
	}
	fmt.Fprintln(w, line+".")
	if len(doc.Segments) > 0 {
		writePartsTable(w, doc)
	}
	writeCarried(w, doc.Structure.Markup, carriesOnly(doc, only), carryCommand(id, doc.TargetEdition))
}

func writePartsTable(w io.Writer, doc *segments.Document) {
	table := output.Table{Columns: []string{"KEY", "KIND", "STATUS", "TEXT"}}
	for _, p := range doc.Segments {
		text := "(removed from the original)"
		if p.Text != nil {
			text = shorten(*p.Text, 60)
		}
		kind := p.Kind
		if kind == "" {
			kind = "-"
		}
		status := orDash(p.Status)
		if p.Locked {
			status += " (edited by hand)"
		}
		table.Rows = append(table.Rows, []string{p.Key, kind, status, text})
	}
	output.RenderTable(w, table)
}

// shorten cuts a text to n characters, ending with "…". Control characters
// go first, so none of an escape sequence's insides are left by the cut.
func shorten(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(cleanText(s)), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

func indentJSON(raw []byte) []byte {
	var buf strings.Builder
	writeIndented(&buf, raw)
	return []byte(strings.TrimRight(buf.String(), "\n"))
}

// applyResult is one answer of PUT …/segments, or the joined answer of
// several.
type applyResult struct {
	DryRun bool `json:"dry_run,omitempty"`
	// SourceID and Edition name the original and the language; the joined
	// answer of several chunks carries them as each chunk does.
	SourceID         int               `json:"source_id,omitempty"`
	Edition          string            `json:"edition,omitempty"`
	Applied          []string          `json:"applied"`
	Skipped          []json.RawMessage `json:"skipped"`
	Rejected         []json.RawMessage `json:"rejected"`
	Structure        string            `json:"structure"`
	StructureChanges json.RawMessage   `json:"structure_changes,omitempty"`
	Status           string            `json:"status,omitempty"`
	NeedsUpdate      *bool             `json:"needs_update,omitempty"`
	Translation      json.RawMessage   `json:"translation,omitempty"`
	// HTMLRemoved says what WordPress took out of a new translation, which
	// is therefore a draft; null when nothing is missing, and absent from
	// sites that do not say. The summary has its sentence.
	HTMLRemoved json.RawMessage `json:"html_removed,omitempty"`
	Summary     []string        `json:"summary,omitempty"`
	// NextStep is the site's next step as it sent it, such as the one of
	// parts that leave a new translation as a draft; null when none. The
	// joined answer keeps the first a chunk sent.
	NextStep json.RawMessage `json:"next_step"`
	Chunks   int             `json:"chunks,omitempty"`
}

// carried reads what the site carried over without a text; false when the
// answer does not say.
func (r applyResult) carried() (carriedCounts, bool) {
	var c carriedCounts
	if r.Structure != "applied" || len(r.StructureChanges) == 0 || json.Unmarshal(r.StructureChanges, &c) != nil {
		return carriedCounts{}, false
	}
	return c, true
}

// stepOf reads a next step the site sent; nil for null or none.
func stepOf(raw json.RawMessage) *successStep {
	var next *successStep
	if len(raw) == 0 || json.Unmarshal(raw, &next) != nil || next == nil || next.Text == "" && next.CLI == "" {
		return nil
	}
	return next
}

// rejectedPart is the part of a rejected entry the human output reads.
type rejectedPart struct {
	Key      string          `json:"key"`
	Code     string          `json:"code"`
	Message  string          `json:"message"`
	NextStep *wpapi.NextStep `json:"next_step"`
}

func segmentsApplyCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "apply <id>[,<id>...] --edition <edition>[,<edition>...] --file <path|->",
		Short: "Send your translated parts to the site",
		Long: "Send translated parts back to the site. The file is either the document from `sitechorus segments get` with each part's text translated, or a list of {key, hash, text} (alone or as {batch_id, source_fingerprint, segments}). " +
			"Use - to read standard input. Parts marked locked: true are left out: they need a decision (`sitechorus conflicts list`).\n\n" +
			"A list without a batch_id, such as a bare list of {key, hash, text}, is sent with the batch_id of the parts sitechorus reads just before. The site still checks each part's hash against the current original and rejects a part whose original moved on (sitechorus_source_changed), " +
			"and the same list can be sent again, such as with --status publish. A bare list works for one original and one language; for several, use the documents of `sitechorus segments get`.\n\n" +
			"Before sending anything, sitechorus reads the page's current parts and checks the whole file: every part needs a string key, hash and text, keys appear once and belong to this page, " +
			"and each part whose hash is still current keeps the original's markers and fits its max_length (counted in characters). " +
			"If anything is wrong, it lists every problem in details.errors[], sends nothing and exits 1. Parts with an older hash go to the site, which rejects them with their current hash. " +
			"The slug is offered only while the translation does not exist; once it does, a slug in the file is left out with a note, so a file can be sent again after an interrupted run.\n\n" +
			"What the original removed, moved or changed outside its texts (a link's address, an image, a code block, the layout) is carried over only when the file has the source_fingerprint of the current original, so the site never applies a change you did not fetch. " +
			"Changes outside the texts also wait until every new text of the update is there. A file whose document has no parts left still carries them out: send it back as it is.\n\n" +
			"Large pages are sent in chunks of the site's limit (200 parts unless it says otherwise); with --idempotency-key each chunk gets <key>:1, <key>:2 and so on. " +
			"The command exits 0 when anything was applied, or when there was nothing to do; rejected parts are listed with their next step. " +
			"It exits 1 with sitechorus_segments_rejected when nothing could be applied. Any other failure stops it with its usual exit code, and details.applied_before_failure lists what earlier chunks applied; running the same command again is safe.\n\n" +
			"With --json a single chunk prints the site's answer unchanged. Several chunks print one joined object: applied, skipped and rejected joined, structure, structure_changes added up, and status, needs_update and translation from the last chunk that was applied, plus chunks. " +
			"A dry run over several chunks keeps every chunk's summary and leaves out the final status, which only the real run knows.\n\n" +
			"Several languages: --edition de,fr,nl with the {\"documents\": [...]} file of `sitechorus segments get --edition de,fr,nl`. The languages must be the target_edition values of the documents, each once; otherwise nothing is sent. " +
			"Every document is checked first, then each is applied to its language exactly as a single apply is, in the order given. With --idempotency-key every request gets <key>:<edition>:<chunk>, such as <key>:de:1. " +
			"--json prints {\"results\": [{\"source_id\": 41, \"edition\": \"de\", ...the single-language result...}]}. Rejected parts are recorded in their language's result and the command goes on with the next language. " +
			"It exits 0 when every language applied a part or had nothing to apply; otherwise it exits 1 with sitechorus_segments_rejected and details.results lists every language. " +
			"Any other failure stops it at once with its usual exit code; details.applied_before_failure then lists by language what was applied, and running the same command again is safe.\n\n" +
			"Several originals: name them as a comma list (4,5,6) or as separate arguments, with the file of `sitechorus segments get 4,5,6 --edition ...`. The file must hold exactly one document for each original and language named, each once (its object and its target_edition); otherwise nothing is sent. " +
			"Each original and language is applied on its own, as several languages are, the originals in the order given: rejected parts stay in that entry's result and the next entry follows. " +
			"--json prints {\"results\": [{\"source_id\": 4, \"edition\": \"de\", ...}, ...]}, one entry per original and language. With --idempotency-key every request gets <key>:<id>:<edition>:<chunk>, such as <key>:4:de:1, " +
			"and details.applied_before_failure lists what was applied by original and language: {\"4\": {\"de\": [keys]}}.\n\n" +
			"A new translation is a draft unless --status publish is given; the site's answer then carries a next step that says so, which people see as a Next: line after each original and language.",
		Examples: []string{
			"sitechorus segments apply 41 --edition en --file done.json",
			"sitechorus segments apply 41 --edition en --file done.json --status publish --dry-run",
			"sitechorus segments apply 41 --edition de,fr,nl --file done.json --status publish --dry-run --json",
			"sitechorus segments apply 4,5,6 --edition de --file done.json --status publish --dry-run --json",
			"cat done.json | sitechorus segments apply 41 --edition en --file - --json",
		},
		Related:      []string{"sitechorus segments get", "sitechorus conflicts resolve"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDsArg(args); err != nil {
				return err
			}
			if _, err := partsEditions(cmd); err != nil {
				return err
			}
			if file, _ := cmd.Flags().GetString("file"); file == "" {
				return usageError("Name the file of translated parts with --file, or - for standard input.")
			}
			_, err := statusFlag(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The target language, or a comma list such as de,fr,nl (required)")
			cmd.Flags().String("file", "", "The translated parts: a file, or - for standard input (required)")
			cmd.Flags().String("status", "", "Publish the translation (publish) or keep it a draft (draft); default: leave it as it is")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			ids, _ := postIDsArg(args)
			editions, _ := partsEditions(cmd)
			status, _ := statusFlag(cmd)
			files, err := readPartsFiles(f, cmd, ids, editions)
			if err != nil {
				return err
			}
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			var runs []partsRun
			for i, id := range ids {
				for j, edition := range editions {
					runs = append(runs, partsRun{id: id, edition: edition, status: status, key: key, file: files[i*len(editions)+j], dryRun: f.DryRun()})
				}
			}
			if len(runs) == 1 {
				return applyParts(f, cmd.Context(), client, runs[0])
			}
			return applyManyParts(f, cmd.Context(), client, runs, len(ids) > 1)
		},
	}
}

func statusFlag(cmd *cobra.Command) (string, error) {
	status, _ := cmd.Flags().GetString("status")
	if status != "" && status != "publish" && status != "draft" {
		return "", usageError("--status must be publish or draft.")
	}
	return status, nil
}

// partsFile is a read file of parts with the problems found in it.
type partsFile struct {
	*segments.File
	issues []segments.Issue
}

// readPartsFiles reads --file and returns one file of parts per original
// and language, the originals in the order of ids and each original's
// languages in the order of editions. Several languages or originals need
// one document each, as segments get writes them; one original in one
// language takes a single document, or that same wrapper holding its one
// document.
func readPartsFiles(f *rungrad.Factory, cmd *cobra.Command, ids []int, editions []string) ([]partsFile, error) {
	name, _ := cmd.Flags().GetString("file")
	var data []byte
	var err error
	if name == "-" {
		data, err = io.ReadAll(f.Stdin)
	} else {
		data, err = os.ReadFile(name)
	}
	if err != nil {
		return nil, &wpapi.Error{Message: fmt.Sprintf("sitechorus could not read %s: %v", name, err), Exit: rungrad.ExitUsage, Code: wpapi.CodeFileError, Err: err}
	}
	docs, wrapped, err := segments.SplitDocuments(data)
	if err != nil {
		return nil, notParts()
	}
	var files []partsFile
	for _, doc := range docs {
		file, issues, err := segments.ReadFile(doc)
		if err != nil {
			return nil, notParts()
		}
		files = append(files, partsFile{File: file, issues: issues})
	}
	if len(ids) > 1 {
		return byOriginal(files, ids, editions)
	}
	if !wrapped && len(editions) == 1 {
		return files, nil
	}
	byEdition := map[string]partsFile{}
	var named []string
	for _, file := range files {
		if _, twice := byEdition[file.TargetEdition]; twice || file.TargetEdition == "" {
			return nil, editionsMismatch(editions, nil)
		}
		byEdition[file.TargetEdition] = file
		named = append(named, file.TargetEdition)
	}
	ordered := make([]partsFile, 0, len(editions))
	for _, edition := range editions {
		file, ok := byEdition[edition]
		if !ok {
			return nil, editionsMismatch(editions, named)
		}
		ordered = append(ordered, file)
	}
	if len(ordered) != len(files) {
		return nil, editionsMismatch(editions, named)
	}
	return ordered, nil
}

// entryKey names one original and language: "4:de".
func entryKey(id int, edition string) string { return fmt.Sprintf("%d:%s", id, edition) }

// byOriginal orders the documents of a file for several originals: one
// for each original and language named, each once, as the documents'
// object and target_edition name them.
func byOriginal(files []partsFile, ids []int, editions []string) ([]partsFile, error) {
	var held []map[string]any
	for _, file := range files {
		if file.SourceID == 0 || file.TargetEdition == "" {
			return nil, originalsMismatch(ids, editions, nil)
		}
		held = append(held, map[string]any{"source_id": file.SourceID, "edition": file.TargetEdition})
	}
	byKey := map[string]partsFile{}
	for _, file := range files {
		key := entryKey(file.SourceID, file.TargetEdition)
		if _, twice := byKey[key]; twice {
			return nil, originalsMismatch(ids, editions, held)
		}
		byKey[key] = file
	}
	var ordered []partsFile
	for _, id := range ids {
		for _, edition := range editions {
			file, ok := byKey[entryKey(id, edition)]
			if !ok {
				return nil, originalsMismatch(ids, editions, held)
			}
			ordered = append(ordered, file)
		}
	}
	if len(ordered) != len(files) {
		return nil, originalsMismatch(ids, editions, held)
	}
	return ordered, nil
}

// originalsMismatch refuses a file whose documents are not exactly one per
// original and language named. held lists the documents' originals and
// languages when every document names both.
func originalsMismatch(ids []int, editions []string, held []map[string]any) error {
	var named, have []string
	var expected []map[string]any
	for _, id := range ids {
		for _, edition := range editions {
			named = append(named, fmt.Sprintf("post %d in %s", id, edition))
			expected = append(expected, map[string]any{"source_id": id, "edition": edition})
		}
	}
	for _, h := range held {
		have = append(have, fmt.Sprintf("post %v in %v", h["source_id"], h["edition"]))
	}
	message := "The file needs one document per original and language, each with its object and target_edition, so nothing was sent."
	if held != nil {
		message = fmt.Sprintf("The command names %s, but the file has documents for %s, so nothing was sent.", joinAnd(named...), joinAnd(have...))
	}
	if held == nil {
		held = []map[string]any{}
	}
	return &wpapi.Error{
		Message: message,
		Exit:    rungrad.ExitUsage,
		Code:    wpapi.CodeInvalidSegments,
		Details: map[string]any{"expected": expected, "documents": held},
		Next:    &wpapi.NextStep{Text: "Name the same originals and languages as the file's documents, or fetch the file again with sitechorus segments get and the same IDs and --edition list.", CLI: getManyCommand(ids, editions, "") + " --out todo.json"},
	}
}

func notParts() error {
	return &wpapi.Error{
		Message: "The file is not a list of parts.",
		Exit:    rungrad.ExitUsage,
		Code:    wpapi.CodeInvalidSegments,
		Next:    &wpapi.NextStep{Text: "Send the document from sitechorus segments get with each text translated, or a JSON list of {key, hash, text}."},
	}
}

// editionsMismatch refuses a file whose documents are not for exactly the
// languages of --edition. named lists the documents' target_edition values
// when every document has one.
func editionsMismatch(editions, named []string) error {
	message := "The file needs one document per language of --edition, each with its target_edition, so nothing was sent."
	if named != nil {
		message = fmt.Sprintf("--edition names %s, but the file has documents for %s, so nothing was sent.", strings.Join(editions, ","), strings.Join(named, ","))
	}
	return &wpapi.Error{
		Message: message,
		Exit:    rungrad.ExitUsage,
		Code:    wpapi.CodeInvalidSegments,
		Details: map[string]any{"editions": editions, "documents": nonNilList(named)},
		Next:    &wpapi.NextStep{Text: "Name the same languages in --edition as the file's documents, or fetch the file again with sitechorus segments get and that --edition list."},
	}
}

// partsRun is one segments apply for one language.
type partsRun struct {
	id              int
	edition, status string
	key             string
	file            partsFile
	dryRun          bool
}

// preparedParts is a language's file checked against the page's current
// parts, ready to send.
type preparedParts struct {
	partsRun
	current *segments.Document
	// created are the keys of the file's parts that are not sent, because
	// only a new translation takes them.
	created []string
}

// prepareParts reads the page's current parts and checks the file against
// them. Problems stop the command before anything is sent.
func prepareParts(ctx context.Context, client *wpapi.Client, run partsRun) (preparedParts, error) {
	_, current, err := fetchParts(ctx, client, featureParts, run.id, run.edition, "")
	if err != nil {
		return preparedParts{}, err
	}
	entries, created := segments.WithoutCreationOnly(run.file.Entries, current.Segments)
	issues := append(append([]segments.Issue(nil), run.file.issues...), segments.Check(entries, current.Segments)...)
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Index < issues[j].Index })
	if len(issues) > 0 {
		return preparedParts{}, &wpapi.Error{
			Message: fmt.Sprintf("The file has %s, so nothing was sent.", plural(len(issues), "problem")),
			Exit:    rungrad.ExitUsage,
			Code:    wpapi.CodeInvalidSegments,
			Details: map[string]any{"errors": issues},
			Next:    &wpapi.NextStep{Text: "Fix every part listed in details.errors, then run the command again."},
		}
	}
	return preparedParts{partsRun: run, current: current, created: created}, nil
}

// noteLeftOut tells people which parts of the file are not sent.
func noteLeftOut(f *rungrad.Factory, p preparedParts) {
	if n := len(p.file.Locked); n > 0 {
		infof(f, "Left out %s marked locked: %s a decision. See the decisions with: sitechorus conflicts list %d --edition %s", plural(n, "part"), pronoun(n), p.id, p.edition)
	}
	if n := len(p.created); n > 0 {
		infof(f, "Left out %s: %s only set when the translation is created, and it exists now.", strings.Join(p.created, ", "), pronounIs(n))
	}
}

// without is one chunk of the file without the parts that are not sent.
func (p preparedParts) without(entries []segments.Entry) []segments.Entry {
	if len(p.created) == 0 {
		return entries
	}
	kept := []segments.Entry{}
	for _, e := range entries {
		if !contains(p.created, e.Key) {
			kept = append(kept, e)
		}
	}
	return kept
}

// partsAnswer is what the site answered to one language's parts.
type partsAnswer struct {
	results []applyResult
	joined  applyResult
	chunks  int
	// rejected reports that every chunk was refused with
	// sitechorus_segments_rejected, so nothing was applied.
	rejected       bool
	firstRejection *wpapi.Error
	// last is the answer of the last chunk the site applied.
	last    *wpapi.Response
	applied []string
}

// keyFor is the idempotency key of chunk n (from 1) of chunks.
type keyFor func(n, chunks int) (string, error)

// sendParts sends one language's parts in chunks of the site's limit. A
// chunk the site rejects as a whole is recorded and the next one is sent;
// any other failure stops at once and is returned with what was applied.
func sendParts(ctx context.Context, client *wpapi.Client, p preparedParts, key keyFor) (partsAnswer, error) {
	size := defaultSegmentsPerPut
	if disc, _, err := client.DiscoveryWithLogin(ctx); err == nil && disc.Limits.SegmentsPerPut > 0 {
		size = disc.Limits.SegmentsPerPut
	}
	// The file is cut before the parts that only a new translation takes
	// are left out, so every chunk keeps its place and its key when the
	// file is sent again.
	chunks := chunk(p.file.Entries, size)
	out := partsAnswer{chunks: len(chunks)}
	rejectedChunks := 0
	for i, entire := range chunks {
		entries := p.without(entire)
		k, err := key(i+1, len(chunks))
		if err != nil {
			return out, err
		}
		body := map[string]any{"segments": entries}
		// A file without a batch_id, such as a bare list, goes with the
		// caller's idempotency key, which a repeated call has too, or else
		// with the batch of the parts just read, which is a new one each
		// time. The site still checks each part's hash against the current
		// original.
		batch := p.file.BatchID
		if batch == "" {
			batch = p.key
		}
		if batch == "" && p.current != nil {
			batch = p.current.BatchID
		}
		if batch != "" {
			body["batch_id"] = batch
		}
		if p.file.SourceFingerprint != "" {
			body["source_fingerprint"] = p.file.SourceFingerprint
		}
		if p.status != "" {
			body["status"] = p.status
		}
		raw, _ := json.Marshal(body)
		req := wpapi.Request{Method: http.MethodPut, Route: fmt.Sprintf("/content/post/%d/translations/%s/segments", p.id, p.edition), Body: raw, DryRun: p.dryRun, IdempotencyKey: k}
		resp, err := client.Do(ctx, req)
		var e *wpapi.Error
		if len(entries) < len(entire) && errors.As(err, &e) && e.Code == codeIdempotencyConflict {
			// The key belongs to the call that created the translation, which
			// had these parts too: sent as that call sent them, the site
			// answers with its first answer. A key of any other request is
			// refused again, and nothing is applied twice.
			body["segments"] = entire
			req.Body, _ = json.Marshal(body)
			resp, err = client.Do(ctx, req)
		}
		switch {
		case errors.As(err, &e) && e.Code == codeSegmentsRejected:
			var r applyResult
			if b, merr := json.Marshal(e.Details); merr == nil {
				_ = json.Unmarshal(b, &r)
			}
			out.results = append(out.results, r)
			rejectedChunks++
			if out.firstRejection == nil {
				out.firstRejection = e
			}
			continue
		case err != nil:
			return out, featureError(ctx, client, featureParts, err)
		}
		var r applyResult
		if err := json.Unmarshal(resp.Body, &r); err != nil {
			return out, &wpapi.Error{Message: "The site's answer to the parts has an unexpected shape.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
		}
		r.DryRun = p.dryRun
		out.applied = append(out.applied, r.Applied...)
		out.results = append(out.results, r)
		out.last = resp
	}
	out.joined = joinResults(out.results, p.dryRun)
	out.joined.SourceID, out.joined.Edition = p.id, p.edition
	out.rejected = rejectedChunks == len(chunks)
	return out, nil
}

// singleKey keeps a single-language apply's keys: the plain key for one
// chunk, <key>:1, <key>:2 for several.
func singleKey(key string) keyFor {
	return func(n, chunks int) (string, error) {
		if chunks == 1 {
			return key, nil
		}
		return derivedKey(key, n)
	}
}

// languageKey is the key of chunk n of one language in a multi-language
// apply: <key>:<edition>:<n>, also for a language sent in one chunk.
func languageKey(key, edition string) keyFor {
	return func(n, _ int) (string, error) {
		if key == "" {
			return "", nil
		}
		derived := fmt.Sprintf("%s:%s:%d", key, edition, n)
		return derived, wpapi.CheckIdempotencyKey(derived)
	}
}

// originalKey is the key of chunk n of one original and language in an
// apply of several originals: <key>:<id>:<edition>:<n>, so no two writes
// share a key.
func originalKey(key string, id int, edition string) keyFor {
	return func(n, _ int) (string, error) {
		if key == "" {
			return "", nil
		}
		derived := fmt.Sprintf("%s:%d:%s:%d", key, id, edition, n)
		return derived, wpapi.CheckIdempotencyKey(derived)
	}
}

// rejectedError is the error of a language whose parts were all rejected:
// the site's own refusal for one chunk, a joined one for several.
func (sent partsAnswer) rejectedError() *wpapi.Error {
	if sent.chunks == 1 {
		return sent.firstRejection
	}
	return &wpapi.Error{
		Message:   fmt.Sprintf("None of the parts could be applied (%s rejected).", plural(len(sent.joined.Rejected), "part")),
		Exit:      rungrad.ExitUsage,
		Code:      codeSegmentsRejected,
		Status:    sent.firstRejection.Status,
		Details:   map[string]any{"applied": []string{}, "skipped": sent.joined.Skipped, "rejected": sent.joined.Rejected, "structure": sent.joined.Structure},
		Next:      sent.firstRejection.NextStep(),
		RequestID: sent.firstRejection.RequestID,
	}
}

// model is one language's result as --json prints it: the site's answer
// unchanged for one chunk, the joined object for several, and the
// rejection's details when nothing was applied.
func (sent partsAnswer) model() (any, error) {
	switch {
	case sent.rejected:
		data, _ := json.Marshal(sent.rejectedError().Details)
		return wpapi.DecodeJSON(data)
	case sent.chunks == 1:
		return wpapi.DecodeJSON(sent.last.Body)
	}
	data, _ := json.Marshal(sent.joined)
	return wpapi.DecodeJSON(data)
}

func (p preparedParts) view(ctx context.Context, client *wpapi.Client, multi bool) applyView {
	return applyView{id: p.id, edition: p.edition, title: p.current.Object.Title, language: editionName(ctx, client, p.edition), multi: multi}
}

func applyParts(f *rungrad.Factory, ctx context.Context, client *wpapi.Client, run partsRun) error {
	p, err := prepareParts(ctx, client, run)
	if err != nil {
		return err
	}
	noteLeftOut(f, p)
	sent, err := sendParts(ctx, client, p, singleKey(run.key))
	if err != nil {
		var e *wpapi.Error
		if len(sent.results) > 0 && errors.As(err, &e) {
			addDetail(e, "applied_before_failure", nonNilList(sent.applied))
		}
		return err
	}
	view := p.view(ctx, client, sent.chunks > 1)
	if sent.rejected {
		var lines strings.Builder
		view.renderRejected(&lines, sent.joined)
		if text := strings.TrimRight(lines.String(), "\n"); text != "" {
			infof(f, "%s", text)
		}
		return sent.rejectedError()
	}
	if sent.chunks == 1 {
		// The plugin's own answer, unchanged; people get the summary and the
		// rejected parts with their next steps.
		if err := writeAnswer(f, client, sent.last, false, func(w io.Writer) { view.render(w, sent.results[0]) }); err != nil {
			return err
		}
		if run.dryRun {
			infof(f, "Nothing was changed.")
		}
		return nil
	}
	model, err := sent.model()
	if err != nil {
		return err
	}
	meta := output.Meta{}
	setRequestIDs(&meta, client, nil)
	if err := writeResultWithMeta(f, model, meta, func(w io.Writer) { view.render(w, sent.joined) }); err != nil {
		return err
	}
	if run.dryRun {
		infof(f, "Nothing was changed.")
	}
	return nil
}

// applyManyParts is segments apply for several languages or originals:
// every document is checked first, then each original and language is
// applied as a single apply is. Rejected parts are recorded in that
// entry's result and the next entry follows; any other failure stops at
// once, with what was applied so far by language, and with several
// originals by original and language.
func applyManyParts(f *rungrad.Factory, ctx context.Context, client *wpapi.Client, runs []partsRun, severalOriginals bool) error {
	var prepared []preparedParts
	for _, run := range runs {
		p, err := prepareParts(ctx, client, run)
		if err != nil {
			var e *wpapi.Error
			if errors.As(err, &e) && e.Code == wpapi.CodeInvalidSegments {
				problems := strings.TrimPrefix(e.Message, "The file has ")
				if severalOriginals {
					e.Message = fmt.Sprintf("The document for post %d in %s has %s", run.id, run.edition, problems)
					addDetail(e, "source_id", run.id)
				} else {
					e.Message = fmt.Sprintf("The %s document has %s", run.edition, problems)
				}
				addDetail(e, "edition", run.edition)
			}
			return err
		}
		prepared = append(prepared, p)
	}
	results := []any{}
	applied := map[string][]string{}
	appliedByOriginal := map[string]map[string][]string{}
	var lines strings.Builder
	var rejected []string
	var rejectedEntries []map[string]any
	for i, p := range prepared {
		noteLeftOut(f, p)
		keys := languageKey(p.key, p.edition)
		if severalOriginals {
			keys = originalKey(p.key, p.id, p.edition)
		}
		sent, err := sendParts(ctx, client, p, keys)
		applied[p.edition] = nonNilList(sent.applied)
		id := strconv.Itoa(p.id)
		if appliedByOriginal[id] == nil {
			appliedByOriginal[id] = map[string][]string{}
		}
		appliedByOriginal[id][p.edition] = nonNilList(sent.applied)
		if err != nil {
			var e *wpapi.Error
			if errors.As(err, &e) && severalOriginals {
				addDetail(e, "applied_before_failure", appliedByOriginal)
			} else if errors.As(err, &e) {
				addDetail(e, "applied_before_failure", applied)
			}
			return err
		}
		model, err := sent.model()
		if err != nil {
			return err
		}
		result := map[string]any{}
		if m, ok := model.(map[string]any); ok {
			result = m
		}
		result["source_id"], result["edition"] = p.id, p.edition
		results = append(results, result)
		view := p.view(ctx, client, sent.chunks > 1)
		if i > 0 {
			lines.WriteString("\n")
		}
		if severalOriginals {
			fmt.Fprintf(&lines, "%q in %s (%s):\n", view.title, view.language, p.edition)
		} else {
			fmt.Fprintf(&lines, "%s (%s):\n", view.language, p.edition)
		}
		if sent.rejected {
			rejected = append(rejected, p.edition)
			rejectedEntries = append(rejectedEntries, map[string]any{"source_id": p.id, "edition": p.edition})
			fmt.Fprintf(&lines, "Nothing applied to %q in %s.\n", view.title, view.language)
			view.renderRejected(&lines, sent.joined)
			continue
		}
		view.render(&lines, sent.joined)
	}
	text := lines.String()
	if len(rejected) > 0 && severalOriginals {
		infof(f, "%s", strings.TrimRight(text, "\n"))
		var named []string
		for _, entry := range rejectedEntries {
			named = append(named, fmt.Sprintf("post %v in %v", entry["source_id"], entry["edition"]))
		}
		return &wpapi.Error{
			Message: fmt.Sprintf("No part could be applied to %s. details.results has the result of every original and language.", joinAnd(named...)),
			Exit:    rungrad.ExitUsage,
			Code:    codeSegmentsRejected,
			Details: map[string]any{"results": results, "rejected_entries": rejectedEntries},
			Next:    &wpapi.NextStep{Text: "Fetch the parts of those originals and languages again, translate them and apply them; the others are already applied."},
		}
	}
	if len(rejected) > 0 {
		infof(f, "%s", strings.TrimRight(text, "\n"))
		return &wpapi.Error{
			Message: fmt.Sprintf("No part could be applied in %s. details.results has the result of every language.", strings.Join(rejected, ", ")),
			Exit:    rungrad.ExitUsage,
			Code:    codeSegmentsRejected,
			Details: map[string]any{"results": results, "rejected_editions": rejected},
			Next:    &wpapi.NextStep{Text: "Fetch the parts of those languages again, translate them and apply them; the other languages are already applied."},
		}
	}
	meta := output.Meta{}
	setRequestIDs(&meta, client, nil)
	if err := writeResultWithMeta(f, map[string]any{"results": results}, meta, func(w io.Writer) { fmt.Fprint(w, text) }); err != nil {
		return err
	}
	if runs[0].dryRun {
		infof(f, "Nothing was changed.")
	}
	return nil
}

func pronounIs(n int) string {
	if n == 1 {
		return "it is"
	}
	return "they are"
}

func pronoun(n int) string {
	if n == 1 {
		return "it needs"
	}
	return "they need"
}

func chunk(entries []segments.Entry, size int) [][]segments.Entry {
	if len(entries) == 0 {
		return [][]segments.Entry{{}}
	}
	var out [][]segments.Entry
	for len(entries) > size {
		out = append(out, entries[:size])
		entries = entries[size:]
	}
	return append(out, entries)
}

// joinResults joins chunk results: the lists add up, structure is applied
// when any chunk applied it and otherwise the first chunk's value, the
// counts of what was carried over without a text are put together by
// carriedCounts.join, the final status comes from the last chunk the site
// applied, what WordPress took out from the last chunk that says it, and
// the next step is the first one a chunk sent. A dry run
// keeps every chunk's summary and no final status.
func joinResults(results []applyResult, dryRun bool) applyResult {
	out := applyResult{Applied: []string{}, Skipped: []json.RawMessage{}, Rejected: []json.RawMessage{}, Chunks: len(results), DryRun: dryRun}
	var carried carriedCounts
	for i, r := range results {
		if out.NextStep == nil && stepOf(r.NextStep) != nil {
			out.NextStep = r.NextStep
		}
		out.Applied = append(out.Applied, r.Applied...)
		out.Skipped = append(out.Skipped, r.Skipped...)
		out.Rejected = append(out.Rejected, r.Rejected...)
		out.Summary = append(out.Summary, r.Summary...)
		if i == 0 || r.Structure == "applied" && out.Structure != "applied" {
			out.Structure = r.Structure
		}
		if counts, ok := r.carried(); ok {
			carried = carried.join(counts, dryRun)
			out.StructureChanges, _ = json.Marshal(carried)
		}
		if !dryRun && r.Status != "" {
			out.Status, out.NeedsUpdate, out.Translation = r.Status, r.NeedsUpdate, r.Translation
		}
		// What is missing is the state after the chunk, so the last one says it.
		if len(r.HTMLRemoved) > 0 {
			out.HTMLRemoved = r.HTMLRemoved
		}
	}
	return out
}

// addDetail adds one field to an error's details, keeping the details the
// error already has.
func addDetail(e *wpapi.Error, key string, value any) {
	switch d := e.Details.(type) {
	case map[string]any:
		d[key] = value
	case nil:
		e.Details = map[string]any{key: value}
	default:
		e.Details = map[string]any{"details": d, key: value}
	}
}

func nonNilList(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// applyView renders the result of segments apply for people.
type applyView struct {
	id              int
	edition         string
	title, language string
	multi           bool
}

var statusWords = map[string]string{
	"up_to_date":       "up to date",
	"outdated":         "outdated",
	"missing":          "missing",
	"draft":            "draft",
	"unknown_baseline": "not checked yet",
}

func statusWord(s string) string {
	if w, ok := statusWords[s]; ok {
		return w
	}
	if s == "" {
		return "-"
	}
	return s
}

// render prints the result of one original and language: the dry run's
// summary or what was done, the rejected parts, and the site's next step,
// such as the one for a new translation left as a draft.
func (v applyView) render(w io.Writer, r applyResult) {
	defer writeNextStep(w, stepOf(r.NextStep))
	if r.DryRun {
		if len(r.Summary) > 0 {
			writeSummary(w, r.Summary)
		} else {
			fmt.Fprintf(w, "Would apply %s to %q in %s.\n", plural(len(r.Applied), "part"), v.title, v.language)
		}
		if v.multi {
			fmt.Fprintln(w, "The final status is known only after the real run.")
		}
		v.renderRejected(w, r)
		return
	}
	// The plugin says in its own words what the real call did, a page sent
	// in chunks chunk by chunk. Its sentences do not say whether the
	// translation is now up to date, so the status follows them.
	if writeSaid(w, r.Summary) {
		if r.Status != "" {
			fmt.Fprintf(w, "Status: %s.\n", statusWord(r.Status))
		}
		v.renderRejected(w, r)
		return
	}
	// An older plugin sends no summary on the real call; the CLI says what
	// was updated in its own words.
	changes, _ := r.carried()
	var done []string
	if n := len(r.Applied); n > 0 {
		done = append(done, plural(n, "part")+" changed")
	}
	if n := len(r.Skipped); n > 0 {
		done = append(done, fmt.Sprintf("%d kept (edited by hand)", n))
	}
	if changes.Removed > 0 {
		done = append(done, fmt.Sprintf("%d removed", changes.Removed))
	}
	if changes.Moved > 0 {
		done = append(done, fmt.Sprintf("%d moved", changes.Moved))
	}
	status := ""
	if r.Status != "" {
		status = " Status: " + statusWord(r.Status) + "."
	}
	if len(done) == 0 {
		fmt.Fprintf(w, "Nothing to update in %q in %s.%s\n", v.title, v.language, status)
	} else {
		fmt.Fprintf(w, "Updated %q in %s: %s.%s\n", v.title, v.language, strings.Join(done, ", "), status)
	}
	v.renderRejected(w, r)
}

func (v applyView) renderRejected(w io.Writer, r applyResult) {
	for _, raw := range r.Rejected {
		var p rejectedPart
		_ = json.Unmarshal(raw, &p)
		line := fmt.Sprintf("Not applied: %s (%s)", p.Key, p.Code)
		if p.Message != "" {
			line += ". " + p.Message
		} else {
			line += "."
		}
		fmt.Fprintln(w, line)
		next := p.NextStep
		if next == nil {
			next = partNextStep(p.Code, v.id, v.edition, p.Key)
		}
		if next != nil {
			fmt.Fprintf(w, "  Next: %s\n", next.Line())
		}
	}
	switch r.Structure {
	case "pending":
		fmt.Fprintln(w, "What was removed, moved or changed outside the texts was not applied, because the file has no source_fingerprint.")
	case "stale":
		fmt.Fprintln(w, "What was removed, moved or changed outside the texts was not applied, because the original changed since you fetched its parts.")
	default:
		return
	}
	fmt.Fprintf(w, "  Next: %s --only changed --json\n", getCommand(v.id, v.edition, ""))
}

// partNextStep is the next step for a rejected part when the site sent
// none.
func partNextStep(code string, id int, edition, key string) *wpapi.NextStep {
	get := getCommand(id, edition, "")
	switch code {
	case codeSourceChanged:
		return &wpapi.NextStep{Text: "Fetch the changed parts again and apply them with their new hashes.", CLI: get + " --only changed --json"}
	case "sitechorus_target_changed":
		return &wpapi.NextStep{Text: "The translation changed since you fetched it. Fetch the parts again.", CLI: get + " --only changed --json"}
	case "sitechorus_unknown_segment", "sitechorus_segment_not_found":
		return &wpapi.NextStep{Text: "Fetch the parts again and use their keys.", CLI: get + " --json"}
	case "sitechorus_segment_locked":
		return &wpapi.NextStep{Text: "This part was edited by hand. Resolve it instead of overwriting it.", CLI: fmt.Sprintf("sitechorus conflicts resolve %d --edition %s --part %s --keep", id, edition, key)}
	case segments.CodePlaceholderMismatch:
		return &wpapi.NextStep{Text: "Keep every <n>…</n> marker from the original in the translation."}
	case segments.CodeTextTooLong:
		return &wpapi.NextStep{Text: "Shorten the text to the part's max_length."}
	}
	return nil
}
