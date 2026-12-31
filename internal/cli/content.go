package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// translationEntry is one edition's member of a group, as the plugin
// reports it in translations and members.
type translationEntry struct {
	ID     *int    `json:"id"`
	Role   *string `json:"role"`
	Status *string `json:"status"`
	// URL is the market address of a market page; LeftBy says why a page
	// is left untranslated in the language, and MarketReason why a market
	// language does not show it, with TakenBy the page that has its
	// address there. Each is nil from plugins without markets.
	URL          *string  `json:"url"`
	LeftBy       *string  `json:"left_untranslated_by"`
	MarketReason *string  `json:"market_reason"`
	TakenBy      *takenBy `json:"taken_by"`
}

// contentItem is a post or term as GET /content lists it, for human output.
// PostStatus is WordPress's status of a post (publish, draft, pending,
// private or future), null for terms.
type contentItem struct {
	ID           int                         `json:"id"`
	Kind         string                      `json:"kind"`
	Type         string                      `json:"type"`
	Title        string                      `json:"title"`
	Edition      string                      `json:"edition"`
	PostStatus   *string                     `json:"post_status"`
	Group        *string                     `json:"group"`
	Role         *string                     `json:"role"`
	Translations map[string]translationEntry `json:"translations"`
}

// unpublished reports whether the item is a post that is not published.
func (c contentItem) unpublished() bool {
	return c.PostStatus != nil && *c.PostStatus != "publish"
}

// contentDetail is GET /content/{kind}/{id}. Members keeps the plugin's
// edition order.
type contentDetail struct {
	contentItem
	Origin      *string            `json:"origin"`
	Status      *string            `json:"status"`
	Members     orderedMembers     `json:"members"`
	Equivalents orderedEquivalents `json:"equivalents"`
}

// equivalent is the post of a language that stands for a post without
// being a version of it. Title and Status are nil when the login may not
// read it, and URL until it is published.
type equivalent struct {
	Edition string  `json:"-"`
	ID      int     `json:"id"`
	Title   *string `json:"title"`
	Status  *string `json:"status"`
	URL     *string `json:"url"`
}

// orderedEquivalents reads a post's equivalents in the order the plugin
// wrote them, its languages' order.
type orderedEquivalents []equivalent

func (m *orderedEquivalents) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		// An empty list, as PHP writes an empty map, has no equivalents.
		return nil
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var e equivalent
		if err := dec.Decode(&e); err != nil {
			return err
		}
		e.Edition = key.(string)
		*m = append(*m, e)
	}
	return nil
}

type namedEntry struct {
	Edition string
	translationEntry
}

// orderedMembers reads a JSON object of translation entries in the order
// the plugin wrote them.
type orderedMembers []namedEntry

func (m *orderedMembers) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return fmt.Errorf("members is not an object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var e translationEntry
		if err := dec.Decode(&e); err != nil {
			return err
		}
		*m = append(*m, namedEntry{Edition: key.(string), translationEntry: e})
	}
	return nil
}

func titleOf(title string) string {
	if title == "" {
		return "(no title)"
	}
	return title
}

func contentCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "content",
		Short: "See which content exists in which edition",
		Long:  "List the site's posts and terms with their edition and translation state, and show one of them with its translations.",
		Examples: []string{
			"sitechorus content list --edition de --status missing",
			"sitechorus content show 12",
		},
		Related: []string{"sitechorus translations link", "sitechorus editions list"},
	}
	cmd.AddCommand(contentListCommand(d), contentShowCommand(d))
	return cmd
}

var contentKinds = map[string]bool{"post": true, "term": true}

// contentQuery builds the GET /content filters from the flags.
func contentQuery(cmd *cobra.Command) ([]wpapi.Param, error) {
	flags := cmd.Flags()
	var query []wpapi.Param
	kind, _ := flags.GetString("kind")
	if kind != "" && !contentKinds[kind] {
		return nil, usageError("--kind must be post or term.")
	}
	add := func(key, value string) {
		if value != "" {
			query = append(query, wpapi.Param{Key: key, Value: value})
		}
	}
	for _, f := range []struct{ flag, key string }{{"edition", "edition"}, {"status", "status"}, {"kind", "kind"}} {
		v, _ := flags.GetString(f.flag)
		add(f.key, v)
	}
	typ, _ := flags.GetString("type")
	if kind == "term" {
		add("taxonomy", typ)
	} else {
		add("post_type", typ)
	}
	for _, f := range []struct{ flag, key string }{{"search", "search"}, {"modified-after", "modified_after"}} {
		v, _ := flags.GetString(f.flag)
		add(f.key, v)
	}
	sources, err := sourceEditions(cmd)
	if err != nil {
		return nil, err
	}
	add("source_edition", sources)
	return pagingQuery(cmd, query)
}

// sourceEditions reads --source-edition: the languages of the originals,
// comma-separated, as the site's source_edition filter takes them.
func sourceEditions(cmd *cobra.Command) (string, error) {
	raw, _ := cmd.Flags().GetString("source-edition")
	var ids []string
	for _, id := range strings.Split(raw, ",") {
		id = strings.TrimSpace(id)
		if id == "" || slices.Contains(ids, id) {
			continue
		}
		if err := checkEditionID(id); err != nil {
			return "", err
		}
		ids = append(ids, id)
	}
	if cmd.Flags().Changed("source-edition") && len(ids) == 0 {
		return "", usageError("Name the languages of the originals with --source-edition, such as --source-edition en or --source-edition de,en.")
	}
	return strings.Join(ids, ","), nil
}

func contentListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list",
		Short: "List posts and terms with their translation state",
		Long: "List the site's posts and terms of translated types: posts first, then terms, each by ID.\n\n" +
			"--edition alone lists the content whose own language is that edition: `--edition de` lists the German posts and terms.\n\n" +
			"--edition with --status answers a different question. Here --edition names the target language: the list shows the originals (and content that is not linked yet) whose translation into that edition has the status missing, outdated, draft, unknown_baseline (Not checked yet), up_to_date, left_untranslated or market_page. --status any lists every original not written in that language, whatever the status of its version there, and the unlinked items written in the language itself. `--edition de --status missing` lists everything that has no German translation yet. A --status always needs --edition.\n\n" +
			"--status market_page lists the pages a market language shows from its fallback language, with the address each has there.\n\n" +
			"--kind is post or term. --type narrows to a post type, or with --kind term to a taxonomy. --modified-after (ISO 8601) applies to posts only. --source-edition keeps the content whose original is in one of the named languages, such as en or de,en.\n\n" +
			"People see a table with each item's POST STATUS, WordPress's status of a post (publish, draft, pending, private or future; - for terms), which --json has in post_status. " +
			"Runs selected with --status translate published originals only, so with --status a sentence after the table says how many of the listed originals are not published; post IDs or `sitechorus translate --all` include them.",
		Examples: []string{
			"sitechorus content list --edition de --status missing",
			"sitechorus content list --edition de",
			"sitechorus content list --kind term --type category --json",
			"sitechorus content list --search bread --all --json",
			"sitechorus content list --edition de-at --status market_page --all --json",
		},
		Related:      []string{"sitechorus content show", "sitechorus translations link"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := contentQuery(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "Content in this edition; with --status, the target edition of the translations")
			cmd.Flags().String("status", "", "Originals by the status of their translation into --edition: missing, outdated, draft, unknown_baseline (Not checked yet), up_to_date, left_untranslated, market_page or any")
			cmd.Flags().String("kind", "", "Only posts (post) or only terms (term)")
			cmd.Flags().String("type", "", "Only this post type, or this taxonomy with --kind term")
			cmd.Flags().String("search", "", "Only content whose title or name contains this text")
			cmd.Flags().String("modified-after", "", "Only posts changed after this time (ISO 8601)")
			cmd.Flags().String("source-edition", "", "Only content whose original is in these languages, comma-separated")
			addPagingFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			query, _ := contentQuery(cmd)
			edition, _ := cmd.Flags().GetString("edition")
			status, _ := cmd.Flags().GetString("status")
			req := wpapi.Request{Method: http.MethodGet, Route: "/content", Query: query}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			return readListWith(f, cmd, client, req, func(w io.Writer, items []contentItem) {
				table := output.Table{Columns: []string{"ID", "KIND", "TYPE", "TITLE", "EDITION", "POST STATUS"}, Empty: "No content matches."}
				if status != "" {
					table.Columns = append(table.Columns, "STATUS")
					table.Empty = fmt.Sprintf("No content has the status %s in %s.", status, edition)
				}
				unpublished := 0
				for _, item := range items {
					row := []string{strconv.Itoa(item.ID), item.Kind, item.Type, titleOf(item.Title), item.Edition, orDash(item.PostStatus)}
					if status != "" {
						own := item.Edition
						if entry := item.Translations[edition]; entry.LeftBy != nil && *entry.LeftBy == "market_only" {
							own = editionName(ctx, client, item.Edition)
						}
						row = append(row, marketStatus(item.Translations[edition], own))
					}
					table.Rows = append(table.Rows, row)
					if item.unpublished() {
						unpublished++
					}
				}
				output.RenderTable(w, table)
				if status != "" && unpublished > 0 {
					fmt.Fprintln(w, unpublishedOriginals(unpublished, len(items)))
				}
			})
		},
	}
}

// unpublishedOriginals says how many of the originals a list with --status
// shows are not published, and that runs selected with --status leave
// them out, while post IDs and translate --all take them.
func unpublishedOriginals(unpublished, listed int) string {
	switch {
	case listed == 1:
		return "This original is not published. Runs with --status leave it out; its post ID or translate --all include it."
	case unpublished == 1:
		return fmt.Sprintf("1 of these %s originals is not published. Runs with --status leave it out; its post ID or translate --all include it.", thousands(listed))
	}
	return fmt.Sprintf("%s of these %s originals are not published. Runs with --status leave them out; post IDs or translate --all include them.", thousands(unpublished), thousands(listed))
}

// objectArgs reads "<kind> <id>", or "<id>" for a post when kind is
// optional.
func objectArgs(args []string, kindOptional bool) (string, int, error) {
	kind, rawID := "post", ""
	switch {
	case len(args) == 1 && kindOptional:
		rawID = args[0]
	case len(args) == 2:
		kind, rawID = args[0], args[1]
	default:
		return "", 0, usageError("Name the content as <post|term> <id>.")
	}
	if !contentKinds[kind] {
		return "", 0, usageError(fmt.Sprintf("%q is not a kind of content. Use post or term.", kind))
	}
	id, err := strconv.Atoi(rawID)
	if err != nil || id < 1 {
		return "", 0, usageError(fmt.Sprintf("%q is not a %s ID. IDs are whole numbers from 1.", rawID, kind))
	}
	return kind, id, nil
}

func contentRoute(kind string, id int) string { return fmt.Sprintf("/content/%s/%d", kind, id) }

func contentShowCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "show [post|term] <id>",
		Short: "Show a post or term with its translations",
		Long: "Show a post or term: its title, edition, role (original or translation), translation group, origin and status, and one line per edition with its member and status. With only an ID it shows a post.\n\n" +
			"An ID that does not exist exits 5.",
		Examples:     []string{"sitechorus content show 12", "sitechorus content show term 5 --json"},
		Related:      []string{"sitechorus content list", "sitechorus translations unlink"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.RangeArgs(1, 2)(cmd, args); err != nil {
				return err
			}
			_, _, err := objectArgs(args, true)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			kind, id, _ := objectArgs(args, true)
			req := wpapi.Request{Method: http.MethodGet, Route: contentRoute(kind, id)}
			return readOne(f, cmd, d, req, renderContentDetail)
		},
	}
}

func renderContentDetail(w io.Writer, c contentDetail) {
	role := "not linked"
	if c.Role != nil {
		role = roleWord(c.Role)
	}
	group := "none"
	if c.Group != nil {
		group = *c.Group
	}
	fmt.Fprintf(w, "%s %d: %s\n", capitalize(c.Kind), c.ID, titleOf(c.Title))
	fmt.Fprintf(w, "Type: %s\n", c.Type)
	fmt.Fprintf(w, "Edition: %s\n", c.Edition)
	fmt.Fprintf(w, "Role: %s\n", role)
	fmt.Fprintf(w, "Group: %s\n", group)
	fmt.Fprintf(w, "Origin: %s\n", orDash(c.Origin))
	fmt.Fprintf(w, "Status: %s\n", orDash(c.Status))
	fmt.Fprintln(w)
	table := output.Table{Columns: []string{"EDITION", "ID", "ROLE", "STATUS"}}
	for _, m := range c.Members {
		id := "-"
		if m.ID != nil {
			id = strconv.Itoa(*m.ID)
		}
		status := marketStatus(m.translationEntry, "")
		if reason := marketReason(m.MarketReason, m.TakenBy); reason != "" {
			status = orDash(m.Status) + " (not shown: " + reason + ")"
		}
		table.Rows = append(table.Rows, []string{m.Edition, id, roleWord(m.Role), status})
	}
	output.RenderTable(w, table)
	renderEquivalents(w, c.Equivalents)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
