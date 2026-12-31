package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// syncEntry is one edition's report from GET /content/post/{id}/sync.
type syncEntry struct {
	Edition     string `json:"edition"`
	Status      string `json:"status"`
	NeedsUpdate bool   `json:"needs_update"`
	// ChangeSet lists what changed in the original. The commands count its
	// parts and leave what each says to the site's diff; Markup is what
	// changed outside the texts, which that diff does not show.
	ChangeSet struct {
		Changed []json.RawMessage       `json:"changed"`
		Added   []json.RawMessage       `json:"added"`
		Removed []json.RawMessage       `json:"removed"`
		Moved   []json.RawMessage       `json:"moved"`
		Markup  []segments.MarkupChange `json:"markup"`
	} `json:"change_set"`
	Conflicts []struct {
		Key    string `json:"key"`
		Reason string `json:"reason"`
	} `json:"conflicts"`
	PendingUpdate *struct {
		Parts int `json:"parts"`
	} `json:"pending_update"`
	Diff string `json:"diff"`
	// Baseline is SiteChorus's record of the version of the original the
	// translation matches; "null" when it has none.
	Baseline json.RawMessage `json:"baseline"`
}

// unrecorded reports whether a translation exists but SiteChorus has no
// record to compare it with (baseline: null), so no change is shown.
func (e syncEntry) unrecorded() bool {
	return string(e.Baseline) == "null" && e.Status != "" && e.Status != "missing"
}

// noTexts reports whether an update of the translation would have no text
// to translate, so that it can be carried out without a source.
func (e syncEntry) noTexts() bool {
	return len(e.ChangeSet.Changed)+len(e.ChangeSet.Added) == 0 && e.PendingUpdate == nil
}

// noBaselineLine says what baseline: null means, in the guide's words.
const noBaselineLine = "SiteChorus has no record to compare this translation with, so no change is shown. That does not mean the texts match."

// syncReport is GET /content/post/{id}/sync without an edition.
type syncReport struct {
	Editions []syncEntry `json:"editions"`
}

// syncWrite is the answer of the sync writes: the translation's status
// afterwards.
type syncWrite struct {
	DryRun  bool   `json:"dry_run"`
	Changed *bool  `json:"changed"`
	Edition string `json:"edition"`
	Status  string `json:"status"`
	Key     string `json:"key"`
	// Summary is what the plugin did and what happens next, on plugins
	// whose decisions and marks say so.
	Summary []string `json:"summary"`
}

// writeOutcome prints the plugin's own account of a write, what was done
// and then what happens next, and reports whether it had one. Plugins
// before it send no summary with real calls; the command then says what
// it says without one.
func writeOutcome(w io.Writer, r syncWrite) bool {
	return writeSaid(w, r.Summary)
}

func versionOf(language string, id int) string {
	return fmt.Sprintf("the %s version of post %d", language, id)
}

func diffCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "diff <id> [--edition <edition>]",
		Short: "Show what changed in an original since its translation",
		Long: "Show, for one language, the translation's status and what changed in the original since the translation was made: changed, added, removed and moved parts, the decisions about parts edited by hand, the site's text diff, coloured on a terminal, and what changed outside the texts, such as a link's address, an image, a code block or the layout.\n\n" +
			"An update carries the changes outside the texts over without translating anything, unless someone changed the same in the translation. When nothing else changed, the output names the command that does it. --json has them in change_set.markup, each with change (changed, added, removed or moved), what (link, code, image, layout or other) and about, what to find it by.\n\n" +
			"Without --edition it lists every language's status and counts. A pending update a translation run prepared is named with the command that applies it.",
		Examples: []string{
			"sitechorus diff 40 --edition de",
			"sitechorus diff 40",
			"sitechorus diff 40 --edition de --json",
		},
		Related:      []string{"sitechorus segments get", "sitechorus sync", "sitechorus conflicts list"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDArg(args); err != nil {
				return err
			}
			edition, _ := cmd.Flags().GetString("edition")
			if edition != "" {
				return checkEditionID(edition)
			}
			return nil
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "Only this language")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := cmd.Flags().GetString("edition")
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodGet, Route: fmt.Sprintf("/content/post/%d/sync", id)}
			if edition != "" {
				req.Query = []wpapi.Param{{Key: "edition", Value: edition}}
			}
			ctx := cmd.Context()
			resp, err := featureDo(ctx, client, featureDiff, req)
			if err != nil {
				return err
			}
			disc, _, _ := client.DiscoveryWithLogin(ctx)
			name := func(e string) string {
				if disc == nil {
					return e
				}
				return disc.EditionName(e)
			}
			color := colorOn(f)
			if edition != "" {
				return writeAnswer(f, client, resp, false, humanOf(resp.Body, func(w io.Writer, e syncEntry) {
					renderDiff(w, id, name(e.Edition), e, color)
				}))
			}
			return writeAnswer(f, client, resp, false, humanOf(resp.Body, func(w io.Writer, r syncReport) {
				renderSyncTable(w, id, r, name)
			}))
		},
	}
}

// colorOn reports whether human output may use colour: on a terminal,
// without --no-color and NO_COLOR.
func colorOn(f *rungrad.Factory) bool {
	mode := f.TerminalMode()
	if !mode.ANSI || !mode.Color {
		return false
	}
	lookup := f.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	_, noColor := lookup("NO_COLOR")
	return !noColor
}

func changeCounts(e syncEntry) []string {
	var out []string
	if n := len(e.ChangeSet.Changed); n > 0 {
		out = append(out, plural(n, "part")+" changed")
	}
	if n := len(e.ChangeSet.Added); n > 0 {
		out = append(out, fmt.Sprintf("%d added", n))
	}
	if n := len(e.ChangeSet.Removed); n > 0 {
		out = append(out, fmt.Sprintf("%d removed", n))
	}
	if n := len(e.ChangeSet.Moved); n > 0 {
		out = append(out, fmt.Sprintf("%d moved", n))
	}
	if n := len(e.ChangeSet.Markup); n > 0 {
		out = append(out, outsideWords(n))
	}
	if n := len(e.Conflicts); n == 1 {
		out = append(out, "1 needs a decision")
	} else if n > 1 {
		out = append(out, fmt.Sprintf("%d need a decision", n))
	}
	return out
}

func renderDiff(w io.Writer, id int, language string, e syncEntry, color bool) {
	header := fmt.Sprintf("%s version of post %d: %s", language, id, statusWord(e.Status))
	if counts := changeCounts(e); len(counts) > 0 {
		header += ", " + strings.Join(counts, ", ")
	}
	fmt.Fprintln(w, header+".")
	if e.unrecorded() {
		fmt.Fprintln(w, noBaselineLine)
	}
	if e.Diff != "" {
		fmt.Fprintln(w)
		for _, line := range strings.Split(strings.TrimRight(e.Diff, "\n"), "\n") {
			painted(w, diffColor(line, color), line)
		}
	}
	if len(e.ChangeSet.Markup) > 0 {
		fmt.Fprintln(w)
		writeCarried(w, e.ChangeSet.Markup, e.noTexts(), carryCommand(id, e.Edition))
	}
	if e.PendingUpdate != nil {
		fmt.Fprintf(w, "\nA pending update is waiting. Apply it with: sitechorus sync %d --edition %s --apply-pending\n", id, e.Edition)
	}
	if len(e.Conflicts) > 0 {
		fmt.Fprintf(w, "See the decisions with: sitechorus conflicts list %d --edition %s\n", id, e.Edition)
	}
}

// diffColor is the colour of one line of a diff as painted takes it, and
// empty without colour.
func diffColor(line string, color bool) string {
	switch {
	case !color:
		return ""
	case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
		return "1"
	case strings.HasPrefix(line, "@@"):
		return "36"
	case strings.HasPrefix(line, "+"):
		return "32"
	case strings.HasPrefix(line, "-"):
		return "31"
	}
	return ""
}

func renderSyncTable(w io.Writer, id int, r syncReport, name func(string) string) {
	table := output.Table{Columns: []string{"LANGUAGE", "STATUS", "CHANGED", "ADDED", "REMOVED", "MOVED", "NEEDS A DECISION"}, Empty: fmt.Sprintf("Post %d has no other languages.", id)}
	// Changes outside the texts are rare, so they get a column only when a
	// language has some.
	outside := slices.ContainsFunc(r.Editions, func(e syncEntry) bool { return len(e.ChangeSet.Markup) > 0 })
	numbers := []int{2, 3, 4, 5, 6}
	if outside {
		table.Columns = slices.Insert(table.Columns, 6, "OUTSIDE THE TEXTS")
		numbers = append(numbers, 7)
	}
	var pending, unrecorded []string
	for _, e := range r.Editions {
		row := []string{
			e.Edition, statusWord(e.Status), count(len(e.ChangeSet.Changed)), count(len(e.ChangeSet.Added)),
			count(len(e.ChangeSet.Removed)), count(len(e.ChangeSet.Moved)), count(len(e.Conflicts)),
		}
		if outside {
			row = slices.Insert(row, 6, count(len(e.ChangeSet.Markup)))
		}
		table.Rows = append(table.Rows, row)
		if e.PendingUpdate != nil {
			pending = append(pending, fmt.Sprintf("A pending update for %s is waiting. Apply it with: sitechorus sync %d --edition %s --apply-pending", name(e.Edition), id, e.Edition))
		}
		if e.unrecorded() {
			unrecorded = append(unrecorded, name(e.Edition))
		}
	}
	rightAlign(&table, numbers...)
	output.RenderTable(w, table)
	for _, line := range pending {
		fmt.Fprintln(w, line)
	}
	if len(unrecorded) > 0 {
		fmt.Fprintf(w, "SiteChorus has no record to compare the %s %s with, so no change is shown. That does not mean the texts match.\n", joinAnd(unrecorded...), map[bool]string{true: "translation", false: "translations"}[len(unrecorded) == 1])
	}
}

// count formats a number for a table: thousands separators, and - for
// zero.
func count(n int) string {
	if n == 0 {
		return "-"
	}
	s := strconv.Itoa(n)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// rightAlign pads the cells of the given columns on the left, so numbers
// line up at the right edge of their column, under the header's end.
func rightAlign(t *output.Table, cols ...int) {
	for _, c := range cols {
		width := len([]rune(t.Columns[c]))
		for _, row := range t.Rows {
			width = max(width, len([]rune(row[c])))
		}
		for _, row := range t.Rows {
			row[c] = strings.Repeat(" ", width-len([]rune(row[c]))) + row[c]
		}
	}
}

func syncCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "sync <id> --edition <edition> --update|--apply-pending|--discard-pending",
		Short: "Update a translation now, or apply or drop a pending update",
		Long: "--update translates what changed in the original into the translation now, as a run of one page with a source. Without --source the site uses the source that last updated the translation, and asks for one when that was a person or an agent.\n\n" +
			"It also carries over what the original removed, moved or changed outside its texts, such as a link's address, an image or the layout. When nothing else changed (`sitechorus diff` says so), nothing has to be translated, so the update costs nothing and needs neither a source nor a confirmation.\n\n" + moneyHelp + "\n\n" +
			"A translation run may also prepare an update without applying it, when the language's update rule keeps published translations unchanged. " +
			"Apply that pending update with --apply-pending, or drop it with --discard-pending. `sitechorus diff` shows when one is waiting.",
		Examples: []string{
			"sitechorus sync 44 --edition de --update --dry-run",
			"sitechorus sync 44 --edition de --update --source wordpress-ai --yes --wait",
			"sitechorus sync 44 --edition de --apply-pending",
			"sitechorus sync 44 --edition de --discard-pending --dry-run",
		},
		Related:      []string{"sitechorus diff", "sitechorus mark-up-to-date", "sitechorus jobs wait"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDArg(args); err != nil {
				return err
			}
			if _, err := requiredEdition(cmd); err != nil {
				return err
			}
			mode, err := syncMode(cmd)
			if err != nil {
				return err
			}
			if mode != "update" {
				if cmd.Flags().Changed("source") {
					return usageError("--source works only with --update.")
				}
				return refuseRunFlags(cmd, "--update")
			}
			_, err = readRunFlags(cmd, false)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the translation (required)")
			cmd.Flags().Bool("update", false, "Translate what changed in the original now, with a source")
			cmd.Flags().String("source", "", "With --update: the source to use (default: the one that last updated the translation)")
			cmd.Flags().Bool("apply-pending", false, "Apply the pending update")
			cmd.Flags().Bool("discard-pending", false, "Drop the pending update")
			addRunFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := requiredEdition(cmd)
			mode, _ := syncMode(cmd)
			route := fmt.Sprintf("/content/post/%d/sync", id)
			if mode == "update" {
				body := map[string]any{"edition": edition}
				if src, _ := cmd.Flags().GetString("source"); src != "" {
					body["source"] = src
				}
				client, _, err := siteClient(f, cmd, d)
				if err != nil {
					return err
				}
				return startRun(f, cmd, d, client, runRequest{
					route: route, body: body, verb: "Update",
					repeat: repeatCommand(cmd, args, "edition", "update", "source"),
				})
			}
			body := map[string]any{"edition": edition, "pending": mode}
			return syncWriteCall(f, cmd, d, featureSync, route, body, nil, func(w io.Writer, r syncWrite, language string) {
				if mode == "apply" {
					fmt.Fprintf(w, "Applied the pending update to %s. Status: %s.\n", versionOf(language, id), statusWord(r.Status))
				} else {
					fmt.Fprintf(w, "Dropped the pending update of %s. Status: %s.\n", versionOf(language, id), statusWord(r.Status))
				}
			})
		},
	}
}

// syncMode reads which sync to do: update, apply or discard.
func syncMode(cmd *cobra.Command) (string, error) {
	var chosen []string
	for _, m := range []struct{ flag, mode string }{{"update", "update"}, {"apply-pending", "apply"}, {"discard-pending", "discard"}} {
		if on, _ := cmd.Flags().GetBool(m.flag); on {
			chosen = append(chosen, m.mode)
		}
	}
	if len(chosen) != 1 {
		return "", usageError("Add exactly one of --update, --apply-pending and --discard-pending.")
	}
	return chosen[0], nil
}

// syncWriteCall sends one of the sync writes and prints the site's report:
// its summary, or render for a plugin that sends none. listed, when set,
// follows on both paths, after the dry run's summary and after the real
// call's account, as the lines of a destructive call's list do.
func syncWriteCall(f *rungrad.Factory, cmd *cobra.Command, d deps, ft feature, route string, body map[string]any, listed func(io.Writer, []byte), render func(io.Writer, syncWrite, string)) error {
	key, err := idempotencyKey(cmd)
	if err != nil {
		return err
	}
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(body)
	req := wpapi.Request{Method: http.MethodPost, Route: route, Body: raw, DryRun: f.DryRun(), IdempotencyKey: key}
	ctx := cmd.Context()
	resp, err := featureDo(ctx, client, ft, req)
	if err != nil {
		return err
	}
	language := editionName(ctx, client, fmt.Sprint(body["edition"]))
	human := humanOf(resp.Body, func(w io.Writer, r syncWrite) { render(w, r, language) })
	if req.DryRun {
		human = summaryOr(resp.Body, human)
	}
	if listed != nil {
		report := human
		human = func(w io.Writer) {
			report(w)
			listed(w, resp.Body)
		}
	}
	return writeOwnWords(f, client, resp, req.DryRun, human)
}

// sameAsOriginal is same_as_original of a mark's answer: how many of the
// translation's parts still have the original's text, and the first of
// them.
type sameAsOriginal struct {
	Count int `json:"count"`
	Parts []struct {
		Key  string `json:"key"`
		Text string `json:"text"`
	} `json:"parts"`
}

// writeSameAsOriginal lists, after a mark's summary, the parts that still
// have the original's text: each with its key and its text, shortened
// when it is long, "and N more" past the ones the site lists, and the
// command that shows them next to the original. An answer without such
// parts, or from a plugin before them, adds nothing.
func writeSameAsOriginal(w io.Writer, body []byte, id int, edition string) {
	var answer struct {
		Same *sameAsOriginal `json:"same_as_original"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Same == nil || answer.Same.Count < 1 || len(answer.Same.Parts) == 0 {
		return
	}
	same := answer.Same
	if len(same.Parts) < same.Count {
		fmt.Fprintf(w, "Parts that still have the original's text (%d of %s):\n", len(same.Parts), thousands(same.Count))
	} else {
		fmt.Fprintf(w, "Parts that still have the original's text (%d):\n", same.Count)
	}
	width := 0
	for _, p := range same.Parts {
		width = max(width, len(p.Key))
	}
	for _, p := range same.Parts {
		fmt.Fprintf(w, "  %-*s  %s\n", width, p.Key, shorten(p.Text, 70))
	}
	if more := same.Count - len(same.Parts); more > 0 {
		fmt.Fprintf(w, "  and %s more\n", thousands(more))
	}
	writeNextStep(w, &successStep{
		Text: "Compare these parts with the original, translate them and send them back with segments apply.",
		CLI:  fmt.Sprintf("sitechorus segments get %d --edition %s", id, edition),
	})
}

func markUpToDateCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "mark-up-to-date <id> --edition <edition>",
		Short: "Mark a translation as up to date",
		Long: "Tell the site that the translation in --edition matches its original as it is now, for example after checking it by hand. " +
			"Every part of the original is accepted against the translation's current text, and the text itself does not change. It works for every status except missing, including Not checked yet.\n\n" +
			"It does not stop the tracking: when the original changes later, the translation shows as outdated again, with the parts that changed. Use it only for a translation the person says is right.\n\n" +
			"Run it with --dry-run first: the dry run also counts the translation's parts that still have the original's text, such as list items nobody translated, and lists them with their keys. " +
			"The mark goes ahead all the same and does not change them; `sitechorus segments get <id> --edition <edition>` shows them next to the original, so they can be translated and sent back with segments apply.\n\n" +
			"The output is the site's own account: those parts first when there are any, what was recorded, then what happens when the original changes. " +
			"--json prints the site's answer, with recorded (the version of the original the translation now matches), next_change and same_as_original (how many parts still have the original's text, and up to 20 of them).",
		Examples: []string{
			"sitechorus mark-up-to-date 12 --edition de --dry-run",
			"sitechorus mark-up-to-date 12 --edition de",
			"sitechorus mark-up-to-date 12 --edition de --dry-run --json",
		},
		Related:      []string{"sitechorus diff", "sitechorus content show"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDArg(args); err != nil {
				return err
			}
			_, err := requiredEdition(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the translation (required)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := requiredEdition(cmd)
			body := map[string]any{"edition": edition}
			listed := func(w io.Writer, body []byte) { writeSameAsOriginal(w, body, id, edition) }
			return syncWriteCall(f, cmd, d, featureMarkCurrent, fmt.Sprintf("/content/post/%d/mark-up-to-date", id), body, listed, func(w io.Writer, r syncWrite, language string) {
				if writeOutcome(w, r) {
					return
				}
				if r.Changed != nil && !*r.Changed {
					fmt.Fprintf(w, "%s was already up to date.\n", capitalize(versionOf(language, id)))
					return
				}
				fmt.Fprintf(w, "Marked %s as up to date. Status: %s.\n", versionOf(language, id), statusWord(r.Status))
			})
		},
	}
}

func conflictsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "conflicts",
		Short: "Settle decisions about parts edited by hand",
		Long: "A decision is a part of a translation that someone edited by hand and whose original has changed since, or was removed. " +
			"Updates never overwrite such a part; settle it by keeping the hand-edited text, writing new text, or removing a part the original no longer has.",
		Examples: []string{
			"sitechorus conflicts list 40 --edition de",
			"sitechorus conflicts resolve 40 --edition de --part blocks/3/p --keep",
		},
		Related: []string{"sitechorus diff", "sitechorus segments get"},
	}
	cmd.AddCommand(conflictsListCommand(d), withIdempotencyKey(conflictsResolveCommand(d)))
	return cmd
}

func conflictsListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list <id> --edition <edition>",
		Short: "List the decisions of a translation",
		Long: "List each decision of the translation in --edition: the part's key, what the original said before and says now, and the hand-edited text. " +
			"With --json it prints the parts as a sitechorus.segments.v1 document (the parts with status conflict, each with its reason and change).",
		Examples: []string{
			"sitechorus conflicts list 40 --edition de",
			"sitechorus conflicts list 40 --edition de --json",
		},
		Related:      []string{"sitechorus conflicts resolve", "sitechorus diff"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDArg(args); err != nil {
				return err
			}
			_, err := requiredEdition(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the translation (required)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := requiredEdition(cmd)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			raw, doc, err := fetchParts(ctx, client, featureDecisions, id, edition, "conflicts")
			if err != nil {
				return err
			}
			model, err := wpapi.DecodeJSON(raw)
			if err != nil {
				return err
			}
			language := editionName(ctx, client, edition)
			meta := output.Meta{}
			setRequestIDs(&meta, client, nil)
			return writeResultWithMeta(f, model, meta, func(w io.Writer) {
				if len(doc.Segments) == 0 {
					fmt.Fprintf(w, "No decisions are waiting for %s.\n", versionOf(language, id))
					return
				}
				fmt.Fprintf(w, "%s for %s:\n", capitalize(plural(len(doc.Segments), "decision")), versionOf(language, id))
				for _, p := range doc.Segments {
					reason := "changed in the original"
					if p.Reason != nil && *p.Reason == "removed_in_original" {
						reason = "removed from the original"
					}
					fmt.Fprintf(w, "\n%s (%s)\n", p.Key, reason)
					if p.Change != nil {
						fmt.Fprintf(w, "  Original before: %s\n", orDash(p.Change.Before))
						fmt.Fprintf(w, "  Original now:    %s\n", orNone(p.Change.After, "(removed)"))
					}
					fmt.Fprintf(w, "  Edited by hand:  %s\n", orDash(p.ExistingTranslation))
				}
				first := doc.Segments[0].Key
				fmt.Fprintf(w, "\nKeep a hand edit with: sitechorus conflicts resolve %d --edition %s --part %s --keep\n", id, edition, first)
			})
		},
	}
}

func orNone(s *string, none string) string {
	if s == nil {
		return none
	}
	return *s
}

func conflictsResolveCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "resolve <id> --edition <edition> --part <key> --keep|--text <text>|--text-file <file>|--take",
		Short: "Settle one decision",
		Long: "Settle the decision about one part of the translation in --edition:\n\n" +
			"--keep keeps the hand-edited text and accepts the original as it is now; for a part removed from the original, the text stays in the translation and is no longer tracked.\n\n" +
			"--text (or --text-file, - for standard input) saves new text for the part, keeping the original's markers.\n\n" +
			"--take replaces the part with a fresh translation from a source, as a run of one part; the hand-edited text stays until the new text is applied. Without --source the site uses the source that last updated the translation. " +
			"For a part the original no longer has, --take removes it from the translation, with no source and no estimate.\n\n" +
			"--keep and --text leave the part locked as edited by hand, so no update replaces it; when the original changes this part again, it needs a decision again. " +
			"The output is the site's own account of what was done and what the next change of the original does to the part. " +
			"The answer, the dry run included, also says where the translation then stands, in its summary and in status, needs_update and conflicts; a --take that starts a run answers with its estimate and its run instead. " +
			"--json prints the site's answer, with part_state, locked and next_change.\n\n" + moneyHelp,
		Examples: []string{
			"sitechorus conflicts resolve 40 --edition de --part blocks/3/p --keep",
			"sitechorus conflicts resolve 40 --edition de --part blocks/3/p --text 'Gib jeder Pflanze täglich zwei Liter.'",
			"sitechorus conflicts resolve 40 --edition de --part blocks/3/p --take --source wordpress-ai --dry-run",
			"sitechorus conflicts resolve 40 --edition de --part blocks/9/p --take",
		},
		Related:      []string{"sitechorus conflicts list", "sitechorus diff"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := postIDArg(args); err != nil {
				return err
			}
			if _, err := requiredEdition(cmd); err != nil {
				return err
			}
			if part, _ := cmd.Flags().GetString("part"); part == "" {
				return usageError("Name the part with --part, such as --part blocks/3/p.")
			}
			resolution, err := resolutionFlag(cmd)
			if err != nil {
				return err
			}
			if resolution != "take" {
				if cmd.Flags().Changed("source") {
					return usageError("--source works only with --take.")
				}
				return refuseRunFlags(cmd, "--take")
			}
			_, err = readRunFlags(cmd, false)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the translation (required)")
			cmd.Flags().String("part", "", "The key of the part (required)")
			cmd.Flags().Bool("keep", false, "Keep the hand-edited text")
			cmd.Flags().String("text", "", "Save this new text for the part")
			cmd.Flags().String("text-file", "", "Save the text in this file, or - for standard input")
			cmd.Flags().Bool("take", false, "Replace the part with a fresh translation; removes a part the original no longer has")
			cmd.Flags().String("source", "", "With --take: the source to use (default: the one that last updated the translation)")
			addRunFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := requiredEdition(cmd)
			part, _ := cmd.Flags().GetString("part")
			resolution, _ := resolutionFlag(cmd)
			body := map[string]any{"edition": edition, "key": part, "resolution": resolution}
			if resolution == "text" {
				text, err := resolutionText(f, cmd)
				if err != nil {
					return err
				}
				body["text"] = text
			}
			route := fmt.Sprintf("/content/post/%d/conflicts", id)
			render := func(w io.Writer, r syncWrite, language string) {
				if writeOutcome(w, r) {
					return
				}
				switch {
				case resolution == "keep" && r.DryRun:
					fmt.Fprintf(w, "Would keep your hand-edited text in %s for part %s.\n", language, part)
				case resolution == "keep":
					fmt.Fprintf(w, "Kept your hand-edited text in %s for part %s. Status: %s.\n", language, part, statusWord(r.Status))
				case resolution == "text" && r.DryRun:
					fmt.Fprintf(w, "Would save the new text in %s for part %s.\n", language, part)
				case resolution == "text":
					fmt.Fprintf(w, "Saved the new text in %s for part %s. Status: %s.\n", language, part, statusWord(r.Status))
				case r.DryRun:
					fmt.Fprintf(w, "Would remove part %s from %s.\n", part, versionOf(language, id))
				default:
					fmt.Fprintf(w, "Removed part %s from %s. Status: %s.\n", part, versionOf(language, id), statusWord(r.Status))
				}
			}
			if resolution != "take" {
				return syncWriteCall(f, cmd, d, featureDecisions, route, body, nil, render)
			}
			if src, _ := cmd.Flags().GetString("source"); src != "" {
				body["source"] = src
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			language := editionName(cmd.Context(), client, edition)
			return startRun(f, cmd, d, client, runRequest{
				route: route, body: body, verb: "Translate",
				repeat:       repeatCommand(cmd, args, "edition", "part", "take", "source"),
				plainFeature: featureDecisions,
				plain: func(raw []byte) func(io.Writer) {
					return humanOf(raw, func(w io.Writer, r syncWrite) { render(w, r, language) })
				},
			})
		},
	}
}

func resolutionFlag(cmd *cobra.Command) (string, error) {
	var chosen []string
	if keep, _ := cmd.Flags().GetBool("keep"); keep {
		chosen = append(chosen, "keep")
	}
	if cmd.Flags().Changed("text") || cmd.Flags().Changed("text-file") {
		chosen = append(chosen, "text")
	}
	if cmd.Flags().Changed("text") && cmd.Flags().Changed("text-file") {
		chosen = append(chosen, "text")
	}
	if take, _ := cmd.Flags().GetBool("take"); take {
		chosen = append(chosen, "take")
	}
	if len(chosen) != 1 {
		return "", usageError("Add exactly one of --keep, --text, --text-file and --take.")
	}
	return chosen[0], nil
}

func resolutionText(f *rungrad.Factory, cmd *cobra.Command) (string, error) {
	if cmd.Flags().Changed("text") {
		text, _ := cmd.Flags().GetString("text")
		return text, nil
	}
	name, _ := cmd.Flags().GetString("text-file")
	var data []byte
	var err error
	if name == "-" {
		data, err = io.ReadAll(f.Stdin)
	} else {
		data, err = os.ReadFile(name)
	}
	if err != nil {
		return "", &wpapi.Error{Message: fmt.Sprintf("sitechorus could not read %s: %v", name, err), Exit: rungrad.ExitUsage, Code: wpapi.CodeFileError, Err: err}
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r"), nil
}
