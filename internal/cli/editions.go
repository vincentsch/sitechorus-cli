package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// editionView is an edition as the plugin returns it, for human output.
type editionView struct {
	ID              string         `json:"id"`
	Language        string         `json:"language"`
	Locale          string         `json:"locale"`
	Name            string         `json:"name"`
	NativeName      string         `json:"native_name"`
	Direction       string         `json:"direction"`
	Address         editionAddress `json:"address"`
	FallbackEdition *string        `json:"fallback_edition"`
	State           string         `json:"state"`
	Order           int            `json:"order"`
	Main            bool           `json:"main"`
	// AutoTranslateNew is whether new pages and posts of the main language
	// are translated into the edition by themselves; nil when the site's
	// SiteChorus does not send it.
	AutoTranslateNew any `json:"auto_translate_new"`
	// TranslatorLines are the English lines every translation source gets
	// for the edition, from its translation notes.
	TranslatorLines []string `json:"translator_lines"`
	// Market is the edition's market details; nil for a plain language and
	// from plugins without markets.
	Market *editionMarket `json:"market"`
}

func (e editionView) label() string { return fmt.Sprintf("%s (%s)", e.Name, e.ID) }

type editionAddress struct {
	Mode   string `json:"mode"`
	Prefix string `json:"prefix"`
	Domain string `json:"domain"`
}

func (a editionAddress) String() string {
	switch a.Mode {
	case "root":
		return "/ (the site's own address)"
	case "prefix":
		return "/" + a.Prefix + "/"
	case "domain":
		return a.Domain
	}
	return a.Mode
}

// editionChange is the plugin's report for update, launch and hide.
type editionChange struct {
	Action  string      `json:"action"`
	DryRun  bool        `json:"dry_run"`
	Changed bool        `json:"changed"`
	Fields  []string    `json:"fields"`
	Edition editionView `json:"edition"`
	// Summary says what a launch or a hide did, made of its facts'
	// sentences, on plugins that send it on the real call.
	Summary []string `json:"summary"`
}

type editionCreated struct {
	DryRun  bool        `json:"dry_run"`
	Edition editionView `json:"edition"`
}

type editionsReordered struct {
	DryRun   bool     `json:"dry_run"`
	Changed  bool     `json:"changed"`
	Editions []string `json:"editions"`
}

// movedObject is one entry of a delete's moved, trashed or deleted_terms
// list: the object with its type and title, null when the login may not
// read it.
type movedObject struct {
	Kind      string  `json:"kind"`
	ID        int     `json:"id"`
	Type      string  `json:"type"`
	Title     *string `json:"title"`
	LeftGroup bool    `json:"left_group"`
	// NewSlug is the slug a site part, such as a template part, gets in the
	// other language when its own is taken there; "" when it keeps it.
	NewSlug string `json:"new_slug"`
}

type editionDeleted struct {
	DryRun     bool          `json:"dry_run"`
	Edition    editionView   `json:"edition"`
	ReassignTo *string       `json:"reassign_to"`
	Moved      []movedObject `json:"moved"`
	Trashed    []movedObject `json:"trashed"`
	Deleted    []movedObject `json:"deleted_terms"`
	Content    struct {
		Posts int `json:"posts"`
		Terms int `json:"terms"`
	} `json:"content"`
}

var editionIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// checkEditionID refuses IDs that cannot name an edition, before they go
// into a request path.
func checkEditionID(id string) error {
	if !editionIDPattern.MatchString(id) {
		return usageError(fmt.Sprintf("%q is not an edition ID. Edition IDs use lowercase letters, digits and dashes, such as de or pt-br.", id))
	}
	return nil
}

func editionIDArg(cmd *cobra.Command, args []string) error {
	if err := cobra.ExactArgs(1)(cmd, args); err != nil {
		return err
	}
	return checkEditionID(args[0])
}

func editionsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "editions",
		Short: "Add, change and remove the site's languages",
		Long: "An edition is one language version of the site, such as German or English. The main edition is the site's original language; it is always live and cannot be deleted.\n\n" +
			"New editions start hidden. Launch one when its content is ready.",
		Examples: []string{
			"sitechorus editions list",
			"sitechorus editions create de --language de --locale de_DE --name German",
			"sitechorus editions launch de",
		},
		Related: []string{"sitechorus content list", "sitechorus translations link"},
	}
	cmd.AddCommand(
		editionsListCommand(d),
		editionsShowCommand(d),
		withIdempotencyKey(editionsCreateCommand(d)),
		withIdempotencyKey(editionsUpdateCommand(d)),
		withIdempotencyKey(editionsStateCommand(d, "launch")),
		withIdempotencyKey(editionsStateCommand(d, "hide")),
		withIdempotencyKey(editionsReorderCommand(d)),
		withIdempotencyKey(editionsDeleteCommand(d)),
		editionsDismissOfferCommand(d),
		editionsMarketCommand(d),
	)
	return cmd
}

func editionsDismissOfferCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "dismiss-offer <id>",
		Short: "Say \"Not now\" to the offer to translate a language again",
		Long: "When a saved change of a language's translation notes or glossary entries changes what its translation sources get, the site offers to translate its pages again (notes_changed in Needs attention, `sitechorus status`). " +
			"This says \"Not now\" to that offer for everyone; the language's pages stay as they are. A run that translates the language again (`sitechorus translate --again`) removes the offer too. " +
			"Dismiss it only when the person says so.\n\n" +
			"--dry-run says what would happen. Both calls print the site's sentence; a language without an offer answers \"Nothing to dismiss.\" and exits 0. " +
			"--json prints the site's answer: {action, dry_run, changed, edition, summary}. A language that does not exist exits 5.",
		Examples: []string{
			"sitechorus editions dismiss-offer de --dry-run",
			"sitechorus editions dismiss-offer de --json",
		},
		Related:      []string{"sitechorus status", "sitechorus translate"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         editionIDArg,
		Configure:    addIdempotencyFlag,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			req := wpapi.Request{Method: http.MethodPost, Route: "/editions/" + args[0] + "/dismiss-offer"}
			return featureWrite(f, cmd, d, featureDismissOffer, req, saidOr("Dismissed the offer to translate the language again.", "Nothing to dismiss."))
		},
	}
}

func editionsListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:          "list",
		Short:        "List the site's editions",
		Long:         "List the editions in their display order with their ID, language, name, state (live or hidden), the main edition (marked with *) and their position.",
		Examples:     []string{"sitechorus editions list", "sitechorus editions list --json"},
		Related:      []string{"sitechorus editions show", "sitechorus editions reorder"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := pagingQuery(cmd, nil)
			return err
		},
		Configure: addPagingFlags,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			query, _ := pagingQuery(cmd, nil)
			req := wpapi.Request{Method: http.MethodGet, Route: "/editions", Query: query}
			return readList(f, cmd, d, req, func(w io.Writer, items []editionView) {
				table := output.Table{Columns: []string{"ID", "LANGUAGE", "NAME", "STATE", "MAIN", "ORDER"}, Empty: "No editions yet."}
				// The market column shows only when a language has market
				// details, so the table of a site without markets stays as
				// it is.
				markets := slices.ContainsFunc(items, func(e editionView) bool { return e.Market != nil })
				if markets {
					table.Columns = append(table.Columns, "MARKET")
				}
				for _, e := range items {
					main := ""
					if e.Main {
						main = "*"
					}
					row := []string{e.ID, e.Language, e.Name, e.State, main, fmt.Sprint(e.Order)}
					if markets {
						market := "-"
						if e.Market != nil {
							market = marketLine(e.Market)
						}
						row = append(row, market)
					}
					table.Rows = append(table.Rows, row)
				}
				output.RenderTable(w, table)
			})
		},
	}
}

func editionsShowCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "show <id>",
		Short: "Show one edition",
		Long: "Show an edition's language, locale, names, text direction, address, state, fallback and position. An ID that does not exist exits 5.\n\n" +
			"Where new pages and posts of the main language are translated into the edition by themselves, it says so in the site's sentence (auto_translate_new); the person turns that on or off on the language's page in WordPress. " +
			"It also prints the translator lines: the exact English lines every translation source gets for the edition, made from its translation notes (form of address, where the readers live, measurements, facts that hold in one country, instructions). " +
			"Follow them when you translate the edition's parts yourself. Change the reader choices with `sitechorus settings set translation_notes --edition <id>`. " +
			"--json passes the site's answer through, with auto_translate_new and translator_lines.",
		Examples:     []string{"sitechorus editions show de", "sitechorus editions show de --json"},
		Related:      []string{"sitechorus editions list", "sitechorus editions update"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         editionIDArg,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			req := wpapi.Request{Method: http.MethodGet, Route: "/editions/" + args[0]}
			return readOne(f, cmd, d, req, func(w io.Writer, e editionView) {
				main := "no"
				if e.Main {
					main = "yes"
				}
				fallback := "none"
				if e.FallbackEdition != nil {
					fallback = *e.FallbackEdition
				}
				fmt.Fprintf(w, "ID: %s\n", e.ID)
				fmt.Fprintf(w, "Name: %s\n", e.Name)
				fmt.Fprintf(w, "Native name: %s\n", e.NativeName)
				fmt.Fprintf(w, "Language: %s\n", e.Language)
				fmt.Fprintf(w, "Locale: %s\n", e.Locale)
				fmt.Fprintf(w, "Direction: %s\n", e.Direction)
				fmt.Fprintf(w, "Address: %s\n", e.Address)
				fmt.Fprintf(w, "State: %s\n", e.State)
				fmt.Fprintf(w, "Main: %s\n", main)
				fmt.Fprintf(w, "Fallback: %s\n", fallback)
				if e.Market != nil {
					fmt.Fprintf(w, "Market: %s\n", marketLine(e.Market))
				}
				fmt.Fprintf(w, "Order: %d\n", e.Order)
				if sentence := autoTranslateSentence(e.AutoTranslateNew); sentence != "" {
					fmt.Fprintf(w, "New pages and posts: %s\n", sentence)
				}
				renderTranslatorLines(w, e.TranslatorLines)
			})
		},
	}
}

// renderTranslatorLines prints the lines every translation source gets
// for a language, or that it gets none.
func renderTranslatorLines(w io.Writer, lines []string) {
	if lines == nil {
		return
	}
	if len(lines) == 0 {
		fmt.Fprintln(w, "Translator lines: none. The language has no translation notes.")
		return
	}
	fmt.Fprintln(w, "Translator lines:")
	for _, line := range lines {
		fmt.Fprintf(w, "  %s\n", line)
	}
}

// addEditionFlags adds the edition field flags. --root exists only on
// update, because a new edition is never the main one.
func addEditionFlags(cmd *cobra.Command, create bool) {
	cmd.Flags().String("language", "", "Language tag (BCP 47), such as de or pt-BR")
	cmd.Flags().String("locale", "", "WordPress locale, such as de_DE")
	cmd.Flags().String("name", "", "Name of the edition, such as German")
	cmd.Flags().String("native-name", "", "Name in the language itself, such as Deutsch")
	cmd.Flags().String("direction", "", "Text direction: ltr or rtl")
	cmd.Flags().String("prefix", "", "Serve the edition under this path prefix, such as de for /de/")
	cmd.Flags().String("domain", "", "Serve the edition on this domain, such as de.example.com")
	if !create {
		cmd.Flags().Bool("root", false, "Serve the edition at the site's own address (main edition only)")
		cmd.Flags().String("content-policy", "", "What the edition shows where a page has no version in it: hide, fallback or market_pages")
	}
	cmd.Flags().String("fallback-edition", "", "Edition to show when content is missing; --fallback-edition= clears it")
}

// contentPolicies are the values of --content-policy.
var contentPolicies = []string{"hide", "fallback", "market_pages"}

// editionBody builds the JSON fields of an edition create or update from
// the flags that were given.
func editionBody(cmd *cobra.Command, create bool) (map[string]any, error) {
	flags := cmd.Flags()
	body := map[string]any{}
	for _, f := range []struct{ flag, field string }{
		{"language", "language"}, {"locale", "locale"}, {"name", "name"}, {"native-name", "native_name"},
	} {
		if flags.Changed(f.flag) {
			body[f.field], _ = flags.GetString(f.flag)
		}
	}
	if create {
		for _, required := range []string{"language", "locale", "name"} {
			if v, _ := flags.GetString(required); strings.TrimSpace(v) == "" {
				return nil, usageError(fmt.Sprintf("A new edition needs --%s.", required))
			}
		}
	}
	if flags.Changed("direction") {
		dir, _ := flags.GetString("direction")
		if dir != "ltr" && dir != "rtl" {
			return nil, usageError("--direction must be ltr or rtl.")
		}
		body["direction"] = dir
	}
	var addresses []string
	for _, flag := range []string{"prefix", "domain", "root"} {
		if flags.Lookup(flag) != nil && flags.Changed(flag) {
			addresses = append(addresses, "--"+flag)
		}
	}
	switch {
	case len(addresses) > 1:
		if create {
			return nil, usageError("Use only one of --prefix and --domain.")
		}
		return nil, usageError("Use only one of --prefix, --domain and --root.")
	case flags.Changed("prefix"):
		prefix, _ := flags.GetString("prefix")
		body["address"] = map[string]any{"mode": "prefix", "prefix": prefix}
	case flags.Changed("domain"):
		domain, _ := flags.GetString("domain")
		body["address"] = map[string]any{"mode": "domain", "domain": domain}
	case flags.Lookup("root") != nil && flags.Changed("root"):
		if root, _ := flags.GetBool("root"); root {
			body["address"] = map[string]any{"mode": "root"}
		}
	}
	if flags.Changed("fallback-edition") {
		fallback, _ := flags.GetString("fallback-edition")
		if fallback == "" {
			body["fallback_edition"] = nil
		} else {
			body["fallback_edition"] = fallback
		}
	}
	if flags.Lookup("content-policy") != nil && flags.Changed("content-policy") {
		policy, _ := flags.GetString("content-policy")
		if !slices.Contains(contentPolicies, policy) {
			return nil, usageError("--content-policy must be hide, fallback or market_pages.")
		}
		body["content_policy"] = policy
	}
	if !create && len(body) == 0 {
		return nil, usageError("Name at least one change, such as --name or --prefix.")
	}
	return body, nil
}

func editionsCreateCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "create <id>",
		Short: "Add an edition",
		Long: "Add an edition. --language, --locale and --name are required. New editions start hidden; launch them with `sitechorus editions launch <id>`.\n\n" +
			"The ID is lowercase letters and digits with at least one letter, optionally joined by hyphens, and at most 20 characters, such as de or de-at; all, none and default are reserved. " +
			"The site checks it and explains a refusal (sitechorus_invalid_edition_id). " +
			"Without --prefix or --domain the edition is served at the prefix of its ID, for example /de/. Whether a prefix or domain is allowed is up to the site, which explains a refusal.",
		Examples: []string{
			"sitechorus editions create de --language de --locale de_DE --name German",
			"sitechorus editions create fr --language fr --locale fr_FR --name French --native-name Français --dry-run",
			"sitechorus editions create pt-br --language pt-BR --locale pt_BR --name \"Portuguese (Brazil)\" --prefix br --fallback-edition pt",
		},
		Related:      []string{"sitechorus editions launch", "sitechorus editions update"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			_, err := editionBody(cmd, true)
			return err
		},
		Configure: func(cmd *cobra.Command) { addEditionFlags(cmd, true) },
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			body, _ := editionBody(cmd, true)
			body["id"] = args[0]
			raw, _ := json.Marshal(body)
			req := wpapi.Request{Method: http.MethodPost, Route: "/editions", Body: raw}
			return sendWrite(f, cmd, d, req, func(w io.Writer, r editionCreated) {
				e := r.Edition
				switch {
				case r.DryRun:
					fmt.Fprintf(w, "Would create %s at %s. It would be hidden until you launch it.\n", e.label(), e.Address)
				case e.State == "hidden":
					fmt.Fprintf(w, "Created %s. It is hidden until you launch it.\n", e.label())
				default:
					fmt.Fprintf(w, "Created %s.\n", e.label())
				}
			})
		},
	}
}

func editionsUpdateCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "update <id>",
		Short: "Change an edition",
		Long: "Change an edition's fields. Only the flags you give are sent; everything else stays as it is. The ID never changes.\n\n" +
			"--prefix, --domain and --root set the address and exclude each other. --fallback-edition= with an empty value removes the fallback.\n\n" +
			"--content-policy says what the language's pages show where a page has no version in it: hide (\"Leave it out\", the default: its lists and menus show only its own pages), " +
			"fallback (the version in its fallback language, or else in the main language, which search engines are asked not to index), " +
			"or market_pages, only for a language with market details (`sitechorus editions market set`): the chosen kinds of pages of the language it falls back to, at its own address and with its own details, which search engines index there. " +
			"Choose the kinds with `sitechorus settings set market_page_post_types`. A change of the policy changes what visitors see, so show its dry run to the person first; " +
			"`sitechorus status` says the policy of each language in a sentence (content_policy_text).\n\n" +
			"Where the readers of a language live, how measurements are given and how facts that hold in one country are handled are part of its translation notes, not of the edition: " +
			"set them with `sitechorus settings set translation_notes --edition <id>`, such as `sitechorus settings set translation_notes --edition de --readers Austria --dry-run`. " +
			"The words of the language's addresses are set with `sitechorus settings set bases --edition <id>`.",
		Examples: []string{
			"sitechorus editions update de --name Deutsch --dry-run",
			"sitechorus editions update de --prefix deutsch",
			"sitechorus editions update de-at --fallback-edition=",
			"sitechorus editions update de-at --content-policy market_pages --dry-run",
			"sitechorus settings set translation_notes --edition de --readers Austria --dry-run",
		},
		Related:      []string{"sitechorus editions show", "sitechorus editions create"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := editionIDArg(cmd, args); err != nil {
				return err
			}
			_, err := editionBody(cmd, false)
			return err
		},
		Configure: func(cmd *cobra.Command) { addEditionFlags(cmd, false) },
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			body, _ := editionBody(cmd, false)
			raw, _ := json.Marshal(body)
			req := wpapi.Request{Method: http.MethodPatch, Route: "/editions/" + args[0], Body: raw}
			return marketRequiredStep(sendWrite(f, cmd, d, req, func(w io.Writer, r editionChange) {
				fields := strings.ReplaceAll(strings.Join(r.Fields, ", "), "_", " ")
				switch {
				case !r.Changed:
					fmt.Fprintln(w, "Nothing to change.")
				case r.DryRun:
					fmt.Fprintf(w, "Would update %s: %s.\n", r.Edition.label(), fields)
				default:
					fmt.Fprintf(w, "Updated %s: %s.\n", r.Edition.label(), fields)
				}
			}))
		},
	}
}

func editionsStateCommand(d deps, action string) *rungrad.Command {
	state, short, long := "live", "Make an edition live", "Make an edition live: it becomes visible at its address, in the language links and the sitemap, and in the language switcher wherever the site shows one, so visitors and search engines find it.\n\n"+
		"The dry run says what visitors will see, the launch what they can see now, in the site's own sentences; --json has them in facts and summary."
	if action == "hide" {
		state, short, long = "hidden", "Hide an edition", "Hide an edition. Hiding gives visitors a 404 on its pages and takes it out of the language switcher, the language links and the sitemap, and search engines drop its pages over time. "+
			"The translations stay. Hiding is not a harmless undo of launching. The main edition is always live and cannot be hidden.\n\n"+
			"The dry run and the hide say how many pages and posts are public in the language now, in the site's own sentences; --json has them in facts and summary."
	}
	other := map[string]string{"launch": "hide", "hide": "launch"}[action]
	return &rungrad.Command{
		Use:          action + " <id>",
		Short:        short,
		Long:         long,
		Examples:     []string{"sitechorus editions " + action + " de", "sitechorus editions " + action + " de --dry-run"},
		Related:      []string{"sitechorus editions " + other, "sitechorus editions list"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         editionIDArg,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			req := wpapi.Request{Method: http.MethodPost, Route: "/editions/" + args[0] + "/" + action}
			return sendWrite(f, cmd, d, req, func(w io.Writer, r editionChange) {
				// The plugin's own words of the real call first; the CLI's
				// sentences for a plugin that sends none.
				if !r.DryRun && writeSaid(w, r.Summary) {
					return
				}
				switch {
				case !r.Changed:
					fmt.Fprintf(w, "%s is already %s.\n", r.Edition.label(), state)
				case r.DryRun && action == "launch":
					fmt.Fprintf(w, "Would make %s live.\n", r.Edition.label())
				case r.DryRun:
					fmt.Fprintf(w, "Would hide %s.\n", r.Edition.label())
				default:
					fmt.Fprintf(w, "%s is now %s.\n", r.Edition.label(), state)
				}
			})
		},
	}
}

func editionsReorderCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "reorder <id>...",
		Short: "Put the editions in a new order",
		Long: "Put the editions in the order given, for language switchers and lists. Name every edition exactly once.\n\n" +
			"When the list is incomplete, the site refuses it and names the current editions.",
		Examples:     []string{"sitechorus editions reorder en fr de", "sitechorus editions reorder en de fr --dry-run"},
		Related:      []string{"sitechorus editions list"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.MinimumNArgs(1),
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			raw, _ := json.Marshal(map[string]any{"editions": args})
			req := wpapi.Request{Method: http.MethodPost, Route: "/editions/reorder", Body: raw}
			err := sendWrite(f, cmd, d, req, func(w io.Writer, r editionsReordered) {
				order := strings.Join(r.Editions, ", ")
				switch {
				case !r.Changed:
					fmt.Fprintln(w, "The editions are already in this order.")
				case r.DryRun:
					fmt.Fprintf(w, "Would change the order to: %s.\n", order)
				default:
					fmt.Fprintf(w, "New order: %s.\n", order)
				}
			})
			return withHint(err, "sitechorus_invalid_order", func(details map[string]any) string {
				current, _ := details["editions"].([]any)
				if len(current) == 0 {
					return ""
				}
				ids := make([]string, len(current))
				for i, id := range current {
					ids[i] = fmt.Sprint(id)
				}
				return "The site's editions are: " + strings.Join(ids, ", ") + "."
			})
		},
	}
}

func editionsDeleteCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "delete <id>",
		Short: "Delete an edition",
		Long: "Delete an edition. If it still has content, choose what happens to it: --reassign-to <id> moves its posts and terms to another edition, and --delete-content moves its posts to the trash and deletes its terms. The main edition, and an edition another one falls back to, cannot be deleted.\n\n" +
			"sitechorus first asks the site what would happen, shows that, and asks before it deletes. Without a terminal, with --json or with --no-prompt it needs --confirm. --dry-run only shows what would happen.",
		Examples: []string{
			"sitechorus editions delete fr --reassign-to en --dry-run",
			"sitechorus editions delete fr --reassign-to en",
			"sitechorus editions delete fr --delete-content --confirm --json",
		},
		Related:      []string{"sitechorus editions hide", "sitechorus content list"},
		OutputModes:  machineModes,
		Destructive:  true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := editionIDArg(cmd, args); err != nil {
				return err
			}
			_, err := deleteQuery(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("reassign-to", "", "Move the edition's posts and terms to this edition")
			cmd.Flags().Bool("delete-content", false, "Move the edition's posts to the trash and delete its terms")
			addConfirmFlag(cmd, "Delete without asking")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id := args[0]
			query, _ := deleteQuery(cmd)
			retry := "sitechorus " + strings.Join(append([]string{"editions", "delete", id}, deleteFlags(cmd)...), " ")
			if err := requireConfirmation(f, cmd, "Deleting an edition", retry); err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			target := ""
			if reassign, _ := cmd.Flags().GetString("reassign-to"); reassign != "" {
				target = editionName(cmd.Context(), client, reassign)
			}
			call := destructiveCall[editionDeleted]{
				req:    wpapi.Request{Method: http.MethodDelete, Route: "/editions/" + id, Query: query},
				action: "delete the edition",
				target: func(r editionDeleted) string { return r.Edition.label() },
				listed: func(w io.Writer, r editionDeleted) { listDeleted(w, r, target) },
			}
			err = runDestructive(f, cmd, client, call, func(w io.Writer, r editionDeleted) { renderEditionDeleted(w, r, target) })
			return withHint(err, "sitechorus_edition_has_content", func(map[string]any) string {
				return "Add --reassign-to <edition> to move the content, or --delete-content to remove it. Check with --dry-run first."
			})
		},
	}
}

func deleteQuery(cmd *cobra.Command) ([]wpapi.Param, error) {
	reassign, _ := cmd.Flags().GetString("reassign-to")
	deleteContent, _ := cmd.Flags().GetBool("delete-content")
	var query []wpapi.Param
	switch {
	case reassign != "" && deleteContent:
		return nil, usageError("Use either --reassign-to or --delete-content, not both.")
	case reassign != "":
		query = append(query, wpapi.Param{Key: "reassign_to", Value: reassign})
	case deleteContent:
		query = append(query, wpapi.Param{Key: "delete_content", Value: "true"})
	}
	return query, nil
}

// deleteFlags repeats the content flags for the --confirm hint.
func deleteFlags(cmd *cobra.Command) []string {
	if reassign, _ := cmd.Flags().GetString("reassign-to"); reassign != "" {
		return []string{"--reassign-to", reassign}
	}
	if deleteContent, _ := cmd.Flags().GetBool("delete-content"); deleteContent {
		return []string{"--delete-content"}
	}
	return nil
}

// renderEditionDeleted says in the CLI's own words what deleting an
// edition does or did, then lists the items by title. target is the name
// of the language the content moves to.
func renderEditionDeleted(w io.Writer, r editionDeleted, target string) {
	would := func(dry, done string) string {
		if r.DryRun {
			return dry
		}
		return done
	}
	fmt.Fprintf(w, "%s %s.\n", would("Would delete", "Deleted"), r.Edition.label())
	if r.Content.Posts+r.Content.Terms == 0 {
		fmt.Fprintln(w, would("It has no content.", "It had no content."))
		return
	}
	defer listDeleted(w, r, target)
	if target == "" && r.ReassignTo != nil {
		target = *r.ReassignTo
	}
	if len(r.Moved) > 0 {
		fmt.Fprintf(w, "%s %s to %s.\n", would("Would move", "Moved"), countObjects(r.Moved), target)
		left := 0
		for _, m := range r.Moved {
			if m.LeftGroup {
				left++
			}
		}
		if left > 0 {
			fmt.Fprintf(w, "%d %s a translation group that already %s a member in %s.\n", left, would("would first leave", "first left"), would("has", "had"), target)
		}
	}
	if len(r.Trashed) > 0 {
		fmt.Fprintf(w, "%s %s to the trash.\n", would("Would move", "Moved"), plural(len(r.Trashed), "post"))
	}
	if len(r.Deleted) > 0 {
		fmt.Fprintf(w, "%s %s.\n", would("Would delete", "Deleted"), plural(len(r.Deleted), "term"))
	}
}

// listedMax is the most items a list of a delete names; --json has all.
const listedMax = 20

// listDeleted names the items a delete moves, trashes and deletes, one
// list each, by type and title, worded as a dry run or as done. The
// plugin's summary only counts them. target is the name of the language
// the moved items go to.
func listDeleted(w io.Writer, r editionDeleted, target string) {
	if target == "" && r.ReassignTo != nil {
		target = *r.ReassignTo
	}
	for _, list := range []struct {
		dry, done string
		items     []movedObject
	}{
		{"Would move to " + target + ":", "Moved to " + target + ":", r.Moved},
		{"Would move to the trash:", "Moved to the trash:", r.Trashed},
		{"Would delete:", "Deleted:", r.Deleted},
	} {
		if len(list.items) == 0 {
			continue
		}
		heading := list.done
		if r.DryRun {
			heading = list.dry
		}
		fmt.Fprintln(w, heading)
		width := 0
		for _, item := range list.items {
			width = max(width, len([]rune(item.typeName())))
		}
		for i, item := range list.items {
			if i == listedMax {
				fmt.Fprintf(w, "  … and %d more; --json lists them all.\n", len(list.items)-listedMax)
				break
			}
			name := fmt.Sprintf("ID %d", item.ID)
			if item.Title != nil {
				name = *item.Title
			}
			if item.NewSlug != "" {
				name += fmt.Sprintf(" (new slug: %s)", item.NewSlug)
			}
			fmt.Fprintf(w, "  %-*s  %s\n", width, item.typeName(), name)
		}
	}
}

// typeName is an item's post type or taxonomy, or its kind when the site
// sends no type.
func (o movedObject) typeName() string {
	if o.Type != "" {
		return o.Type
	}
	return o.Kind
}

// countObjects counts posts and terms: "3 posts and 1 term".
func countObjects(objects []movedObject) string {
	posts, terms := 0, 0
	for _, o := range objects {
		if o.Kind == "term" {
			terms++
		} else {
			posts++
		}
	}
	var postPart, termPart string
	if posts > 0 {
		postPart = plural(posts, "post")
	}
	if terms > 0 {
		termPart = plural(terms, "term")
	}
	return joinAnd(postPart, termPart)
}
