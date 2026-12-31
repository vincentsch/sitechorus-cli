package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// The commands in this file call routes the plugin has planned but may not
// have built yet. Each sends exactly the request the plugin's notes or the
// CLI's recorded proposals describe, passes the answer through with
// --json, and says plainly when the site cannot do it yet.

func stringsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "strings",
		Short: "List and set the texts of the theme and plugins",
		Long: "Strings are the texts your theme and plugins show, such as button labels, translated per language so a visitor never meets an English button on a German page. " +
			"Content lives in `sitechorus content`; the site title and tagline in `sitechorus site-texts`.",
		Examples: []string{
			"sitechorus strings list --edition de --status untranslated",
			"sitechorus strings list --edition de --context button",
			"sitechorus strings set 101 --edition de --text Weiterlesen",
		},
		Related: []string{"sitechorus site-texts get", "sitechorus menus list"},
	}
	cmd.AddCommand(stringsListCommand(d), withIdempotencyKey(stringsSetCommand(d)), withIdempotencyKey(stringsScanCommand(d)))
	return cmd
}

var stringStatuses = map[string]bool{"untranslated": true, "translated": true, "all": true}

func stringsQuery(cmd *cobra.Command) ([]wpapi.Param, error) {
	var query []wpapi.Param
	for _, name := range []string{"edition", "status", "domain", "search", "context"} {
		value, _ := cmd.Flags().GetString(name)
		if value == "" {
			continue
		}
		switch {
		case name == "edition":
			if err := checkEditionID(value); err != nil {
				return nil, err
			}
		case name == "status" && !stringStatuses[value]:
			return nil, usageError("--status must be untranslated, translated or all.")
		}
		query = append(query, wpapi.Param{Key: name, Value: value})
	}
	return pagingQuery(cmd, query)
}

// stringFields says what the fields of a text mean that tell texts apart
// and that a translation must follow: context, plural and forms.
const stringFields = "context is the text's gettext context, which says what it is, such as \"Button text\". " +
	"plural is the plural original of a text with plural forms, such as \"%s posts\" next to \"%s post\", and null for other texts. " +
	"forms is how many texts its translation has: 1, or the number of plural forms of the language, such as 2 for German and English."

func stringsListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list [--edition <id>] [--status untranslated|translated|all] [--domain <domain>] [--search <text>] [--context <words>]",
		Short: "List the theme and plugin texts",
		Long: "List the texts of the active theme and plugins that the last scan found, each with its fields as the site sends them, and its translation in one language. " +
			"--edition names the language (default: the site's first language after the main one); --status (untranslated, translated or all) filters by its translation. " +
			"--domain is the theme or plugin, --search looks in the texts, and --context looks in their context, both without regard to case: `--context button` finds the button texts.\n\n" +
			stringFields + " A text whose forms is above 1 is set with one `--plural` per form (`sitechorus strings set`).\n\n" +
			"shown_to_visitors says whether visitors see the text on the site's pages, as the last scan decided. It is false for theme.json labels (palette, gradient, font size and style variation names), " +
			"pattern titles and descriptions, and the text of patterns no template or template part uses; those show only in the editors.\n\n" +
			"Texts are listed only after a scan. Before the first scan, and while a scan still runs, the site's answer carries a next step that says so: " +
			"people see it as Next: and Run: lines, and --json has it in next_step. --json prints the site's answer: {items, next_cursor, edition, counts, files, next_step}, where counts follow the filters; with --all the items of every page, with the first page's other fields.",
		Examples: []string{
			"sitechorus strings list --edition de --status untranslated",
			"sitechorus strings list --edition de --context button --json",
			"sitechorus strings list --domain contact-form --json",
			"sitechorus strings list --edition de --all --json",
		},
		Related:      []string{"sitechorus strings set", "sitechorus strings scan"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := stringsQuery(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language whose translations you mean")
			cmd.Flags().String("status", "", "untranslated, translated or all")
			cmd.Flags().String("domain", "", "Only texts of this theme or plugin")
			cmd.Flags().String("search", "", "Only texts containing this")
			cmd.Flags().String("context", "", "Only texts whose context contains these words, such as button")
			addPagingFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			query, _ := stringsQuery(cmd)
			req := wpapi.Request{Method: http.MethodGet, Route: "/strings", Query: query}
			return featureList(f, cmd, d, featureStrings, req, writeStrings)
		},
	}
}

// writeStrings prints the listed texts, then the list's next step, which
// before the first scan or while one runs takes the place of "No texts
// match.".
func writeStrings(w io.Writer, page listPage[json.RawMessage]) {
	if len(page.Items) == 0 && page.NextStep == nil {
		fmt.Fprintln(w, "No texts match.")
		return
	}
	if len(page.Items) > 0 {
		writeItems("")(w, page)
		if page.NextStep != nil {
			fmt.Fprintln(w)
		}
	}
	writeNextStep(w, page.NextStep)
}

func stringsSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <id> --edition <id> (--text <text> | --plural <text>...)",
		Short: "Store the translation of one text",
		Long: "Store the text you give as the translation of one theme or plugin text in one language. It translates nothing itself; " +
			"`sitechorus strings list` shows the IDs and the texts.\n\n" +
			"Give the translation with --text, or for a text with plural forms with --plural once per form, in the language's order of forms: a text whose forms is above 1 needs exactly that many. " +
			stringFields + " " +
			"The site refuses a --text for a text with plural forms, and the error's next step names --plural that many times; it refuses a wrong number of forms too.\n\n" +
			"People see the site's own account of the change, such as whether visitors of the language see the text yet. " +
			"--json prints the site's answer: {action, dry_run, changed, string, files, summary}.",
		Examples: []string{
			"sitechorus strings set 101 --edition de --text Weiterlesen",
			"sitechorus strings set 101 --edition de --text Weiterlesen --dry-run",
			"sitechorus strings set 105 --edition de --plural \"%s Kommentar\" --plural \"%s Kommentare\"",
		},
		Related:      []string{"sitechorus strings list"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, _, _, err := stringsSetArgs(cmd, args)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the translation")
			cmd.Flags().String("text", "", "The translated text")
			cmd.Flags().StringArray("plural", nil, "One translated text per plural form, in the language's order (repeatable)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, edition, body, _ := stringsSetArgs(cmd, args)
			req := wpapi.Request{
				Method: http.MethodPut,
				Route:  "/strings/" + url.PathEscape(id) + "/translations/" + edition,
				Body:   mustJSON(body),
			}
			err := featureWrite(f, cmd, d, featureStrings, req, siteSentence(
				fmt.Sprintf("Saved the %s text of string %s.", edition, id),
				fmt.Sprintf("Would save the %s text of string %s.", edition, id)))
			if _, isText := body["text"]; isText {
				return pluralStep(err, id, edition)
			}
			return err
		},
	}
}

// stringsSetArgs reads strings set's arguments: the text's ID, the
// language, and the body with exactly one of text and plural.
func stringsSetArgs(cmd *cobra.Command, args []string) (string, string, map[string]any, error) {
	if len(args) != 1 {
		return "", "", nil, usageError("Name the text by its ID. `sitechorus strings list` shows them.")
	}
	if err := checkOpaqueID(args[0], "text", "sitechorus strings list"); err != nil {
		return "", "", nil, err
	}
	edition, err := requiredEdition(cmd)
	if err != nil {
		return "", "", nil, err
	}
	plural, _ := cmd.Flags().GetStringArray("plural")
	text, _ := cmd.Flags().GetString("text")
	switch hasText := cmd.Flags().Changed("text"); {
	case hasText && len(plural) > 0:
		return "", "", nil, usageError("Give either --text, or --plural once per plural form, not both.")
	case len(plural) > 0:
		return args[0], edition, map[string]any{"plural": plural}, nil
	case !hasText:
		return "", "", nil, usageError("Give the translated text with --text, or with --plural once per plural form for a text with plural forms.")
	case text == "":
		return "", "", nil, usageError("Give the translated text with --text.")
	}
	return args[0], edition, map[string]any{"text": text}, nil
}

// codeInvalidParameter is the site's refusal of a parameter, which names
// the parameters to fix in its details.
const codeInvalidParameter = "sitechorus_invalid_parameter"

// pluralStep gives the site's refusal of a --text for a text with plural
// forms (400 sitechorus_invalid_parameter with details.forms) the CLI's
// own next step: the same command with one --plural per form. The site's
// message and exit code stay, and so does every other error.
func pluralStep(err error, id, edition string) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadRequest || e.Code != codeInvalidParameter {
		return err
	}
	details, _ := e.Details.(map[string]any)
	forms, ok := details["forms"].(float64)
	if !ok || forms < 1 || forms != float64(int(forms)) {
		return err
	}
	docs := ""
	if e.Next != nil {
		docs = e.Next.Docs
	}
	e.Next = &wpapi.NextStep{
		Text: "Give one text per plural form.",
		CLI:  fmt.Sprintf("sitechorus strings set %s --edition %s%s", id, edition, strings.Repeat(` --plural "<text>"`, int(forms))),
		Docs: docs,
	}
	return e
}

// codeScanIncomplete marks a followed strings scan that did not finish
// while sitechorus waited: the timeout passed, or Ctrl-C ended the waiting.
const codeScanIncomplete = "cli_scan_incomplete"

// codeScanFailed marks a followed strings scan that is neither at work nor
// done, so it collected no texts.
const codeScanFailed = "cli_scan_failed"

// stringScan is the strings scan as GET /strings/scan answers it, and as
// POST /strings/scan reports it under scan.
type stringScan struct {
	Status   string `json:"status"`
	Sentence string `json:"sentence"`
	Progress struct {
		Done  int `json:"done"`
		Total int `json:"total"`
	} `json:"progress"`
}

// scanBusy reports whether a scan is still collecting texts.
func scanBusy(status string) bool { return status == "queued" || status == "running" }

// scanStarted is the answer of POST /strings/scan.
type scanStarted struct {
	DryRun  bool       `json:"dry_run"`
	Changed bool       `json:"changed"`
	Scan    stringScan `json:"scan"`
}

func stringsScanCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "scan [--wait [--timeout <duration>]]",
		Short: "Collect the texts of the theme and plugins",
		Long: "Ask the site to read its active theme and plugins, and the texts the site added, and collect the texts they show, so `sitechorus strings list` lists them. " +
			"The scan runs in the background on the site, and it needs the manage scope. A scan that is already running keeps going instead of starting again (changed: false).\n\n" +
			"Without --wait the command returns at once; --json prints the site's answer, {action, dry_run, changed, scan}, where scan is the scan's status. " +
			"With --wait it follows the scan until it is done and prints the site's sentence, such as \"Found 252 texts.\"; --json then prints the final status of the scan: {status, sentence, progress, found, from_packs, started_at, finished_at}. " +
			"--wait exits 0 only when the scan is done, and 1 with cli_scan_failed when it ends without a result. It also exits 1 when the --timeout passes (default 30m) or Ctrl-C stops the waiting; the scan goes on, and `sitechorus strings list` says while it still runs. A dry run does not wait.",
		Examples: []string{
			"sitechorus strings scan --wait",
			"sitechorus strings scan --wait --json",
			"sitechorus strings scan --dry-run",
		},
		Related:      []string{"sitechorus strings list"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, _, err := scanFlags(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().Bool("wait", false, "Follow the scan until it is done; exit 1 if the --timeout passes first")
			cmd.Flags().Duration("timeout", defaultWaitTimeout, "Stop waiting after this long, such as 10m")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			wait, timeout, _ := scanFlags(cmd)
			req := wpapi.Request{Method: http.MethodPost, Route: "/strings/scan"}
			if !wait || f.DryRun() {
				return featureWrite(f, cmd, d, featureStrings, req, func(body []byte, _ bool) func(w io.Writer) { return humanOf(body, renderScanStarted) })
			}
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			req.IdempotencyKey = key
			ctx := cmd.Context()
			resp, err := featureDo(ctx, client, featureStrings, req)
			if err != nil {
				return err
			}
			var started scanStarted
			if json.Unmarshal(resp.Body, &started) != nil || started.Scan.Status == "" {
				return unexpectedAnswer("strings scan")
			}
			return followScan(f, ctx, d, client, timeout)
		},
	}
}

// scanFlags reads --wait and its --timeout.
func scanFlags(cmd *cobra.Command) (bool, time.Duration, error) {
	wait, _ := cmd.Flags().GetBool("wait")
	timeout, _ := cmd.Flags().GetDuration("timeout")
	if !wait && cmd.Flags().Changed("timeout") {
		return false, 0, usageError("--timeout works only with --wait.")
	}
	if timeout <= 0 {
		return false, 0, usageError("--timeout must be longer than zero, such as 10m.")
	}
	return wait, timeout, nil
}

// renderScanStarted says that a scan started in the background, or that
// none did because one is queued or running, with the site's sentence
// about it.
func renderScanStarted(w io.Writer, r scanStarted) {
	if r.Changed {
		fmt.Fprintln(w, "Started a scan of the theme and plugin texts. It runs in the background.")
	} else {
		fmt.Fprintln(w, "A scan of the theme and plugin texts is already under way, so no new one was started.")
	}
	if r.Scan.Sentence != "" {
		fmt.Fprintln(w, r.Scan.Sentence)
	}
	fmt.Fprintln(w, "See the texts with: sitechorus strings list (it says while the scan still runs)")
}

// followScan follows the strings scan by reading GET /strings/scan until
// it is neither queued nor running, and prints its last status: the site's
// sentence for people, the status unchanged with --json. Only done is a
// success: every other end exits 1 with cli_scan_failed. When the timeout
// passes or Ctrl-C ends the waiting, it exits 1 with cli_scan_incomplete;
// the scan goes on.
func followScan(f *rungrad.Factory, ctx context.Context, d deps, client *wpapi.Client, timeout time.Duration) error {
	fl := follower{
		route: "/strings/scan", kind: "scan", timeout: timeout,
		read: func(body []byte) (pollState, error) {
			var scan stringScan
			if err := json.Unmarshal(body, &scan); err != nil || scan.Status == "" {
				return pollState{}, unexpectedAnswer("strings scan")
			}
			return pollState{State: scan.Status, Done: scan.Progress.Done, Total: scan.Progress.Total, Final: !scanBusy(scan.Status), Line: scan.Sentence}, nil
		},
	}
	resp, state, end, err := follow(f, ctx, d, client, fl)
	if err != nil {
		return featureError(ctx, client, featureStrings, err)
	}
	if resp != nil {
		if err := writeAnswer(f, client, resp, false, humanOf(resp.Body, func(w io.Writer, scan stringScan) { fmt.Fprintln(w, statusOr(scan.Sentence, scan.Status)) })); err != nil {
			return err
		}
	}
	check := &wpapi.NextStep{Text: "Check later with the list of texts; its next step says while a scan still runs.", CLI: "sitechorus strings list"}
	details := map[string]any{"status": state.State}
	switch {
	case end == followTimedOut:
		details["reason"] = "timeout"
		return &wpapi.Error{Message: fmt.Sprintf("The scan has not finished after %s. It goes on in the background.", readableDuration(timeout)), Exit: rungrad.ExitUsage, Code: codeScanIncomplete, Details: details, Next: check}
	case end == followInterrupted:
		details["reason"] = "interrupted"
		return &wpapi.Error{Message: "Stopped waiting. The scan goes on in the background.", Exit: rungrad.ExitUsage, Code: codeScanIncomplete, Details: details, Next: check}
	case state.State == "done":
		return nil
	}
	return &wpapi.Error{
		Message: fmt.Sprintf("The scan has no result. The site gives its status as %q.", state.State),
		Exit:    rungrad.ExitUsage, Code: codeScanFailed, Details: details,
		Next: &wpapi.NextStep{Text: "Scan again.", CLI: "sitechorus strings scan --wait"},
	}
}

func menusCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "menus",
		Short: "List, translate and set the texts of navigation menus",
		Long: "List the site's classic navigation menus, make a main menu's version in another language, and set the texts of a version that are still the main menu's. " +
			"A version's untranslated lists its labels (title), descriptions and title attributes (attr_title) that are still the same as in the main menu; `sitechorus menus texts set` sets them.",
		Examples: []string{"sitechorus menus list", "sitechorus menus translate 5 --edition de", "sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --dry-run"},
		Related:  []string{"sitechorus switcher place", "sitechorus strings list"},
	}
	cmd.AddCommand(menusListCommand(d), withIdempotencyKey(menusTranslateCommand(d)), menusTextsCommand(d))
	return cmd
}

// menuText is one text of a menu version that is still the main menu's:
// the item's ID, the field (title, description or attr_title) and the
// text.
type menuText struct {
	Item  int    `json:"item"`
	Field string `json:"field"`
	Text  string `json:"text"`
}

// siteMenu is a menu as GET /menus lists it. Untranslated is nil for a
// main menu, and for a version from a plugin that does not send it yet.
type siteMenu struct {
	ID           int             `json:"id"`
	Name         string          `json:"name"`
	Edition      string          `json:"edition"`
	Of           *int            `json:"of"`
	Versions     json.RawMessage `json:"versions"`
	Untranslated *[]menuText     `json:"untranslated"`
}

func menusListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list",
		Short: "List the menus, their versions and the texts still in the main language",
		Long: "List the site's classic navigation menus: each main menu with its version in every other language, and each version with its language and its main menu. " +
			"The list is not paged.\n\n" +
			"A version's untranslated lists its texts that are still the same as in the main menu: labels (title), descriptions (description) and title attributes (attr_title), each with the version's item ID. " +
			"A text that is the same in both languages, such as \"FAQ\", stays listed. Set them with `sitechorus menus texts set`.\n\n" +
			"People see a table with ID, NAME, LANGUAGE, VERSION OF, VERSIONS and UNTRANSLATED (how many of a version's texts are still the main menu's), then each version's untranslated texts with their item ID, field and text. " +
			"--json prints the site's answer: {menus: [{id, name, items, locations, edition, of, versions, untranslated}]}.",
		Examples:     []string{"sitechorus menus list", "sitechorus menus list --json"},
		Related:      []string{"sitechorus menus translate", "sitechorus menus texts set"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			return featureRead(f, cmd, d, featureMenus, wpapi.Request{Method: http.MethodGet, Route: "/menus"}, menusHuman)
		},
	}
}

// menusHuman shows the menus as a table, then each version's texts that
// are still the main menu's. An answer in another shape is shown field by
// field.
func menusHuman(body []byte) func(io.Writer) {
	var answer struct {
		Menus *[]siteMenu `json:"menus"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Menus == nil {
		return fieldsOf(body)
	}
	return func(w io.Writer) {
		menus := *answer.Menus
		table := output.Table{Columns: []string{"ID", "NAME", "LANGUAGE", "VERSION OF", "VERSIONS", "UNTRANSLATED"}, Empty: "The site has no menus."}
		for _, m := range menus {
			of, untranslated := "-", "-"
			if m.Of != nil {
				of = strconv.Itoa(*m.Of)
			}
			if m.Of != nil && m.Untranslated != nil {
				untranslated = strconv.Itoa(len(*m.Untranslated))
			}
			table.Rows = append(table.Rows, []string{strconv.Itoa(m.ID), m.Name, m.Edition, of, menuVersions(m.Versions), untranslated})
		}
		output.RenderTable(w, table)
		for _, m := range menus {
			if m.Untranslated != nil && len(*m.Untranslated) > 0 {
				fmt.Fprintln(w)
				writeMenuTexts(w, m.ID, *m.Untranslated)
			}
		}
	}
}

// menuVersions lists a main menu's versions as "de 7, fr 12", in the
// site's order, leaving out the languages without one; "-" when it has
// none or is a version itself.
func menuVersions(raw json.RawMessage) string {
	fields, _ := objectFields(raw)
	var parts []string
	for _, f := range fields {
		var id *int
		if json.Unmarshal(f.value, &id) == nil && id != nil {
			parts = append(parts, fmt.Sprintf("%s %d", f.key, *id))
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

// writeMenuTexts prints a version's texts that are still the main menu's,
// one per line with the item's ID, the field and the text.
func writeMenuTexts(w io.Writer, menu int, texts []menuText) {
	fmt.Fprintf(w, "Texts of menu %d still the same as in its main menu:\n", menu)
	itemWidth, fieldWidth := 0, 0
	for _, t := range texts {
		itemWidth = max(itemWidth, len(strconv.Itoa(t.Item)))
		fieldWidth = max(fieldWidth, len(t.Field))
	}
	for _, t := range texts {
		fmt.Fprintf(w, "  item %-*d  %-*s  %s\n", itemWidth, t.Item, fieldWidth, t.Field, t.Text)
	}
}

// menuIDArg reads a menu ID: a whole number from 1.
func menuIDArg(raw string) (int, error) {
	id, err := strconv.Atoi(raw)
	if err != nil || id < 1 {
		return 0, usageError(fmt.Sprintf("%q is not a menu ID. `sitechorus menus list` shows them.", raw))
	}
	return id, nil
}

// menuTranslated is the part of POST /menus/{id}/translations that people
// see after a real call: the new version and its texts that are still the
// main menu's.
type menuTranslated struct {
	Menu struct {
		ID *int `json:"id"`
	} `json:"menu"`
	Items struct {
		Untranslated []menuText `json:"untranslated"`
	} `json:"items"`
}

func menusTranslateCommand(d deps) *rungrad.Command {
	args := func(cmd *cobra.Command, args []string) (int, string, error) {
		if len(args) != 1 {
			return 0, "", usageError("Name the menu by its ID. `sitechorus menus list` shows them.")
		}
		id, err := menuIDArg(args[0])
		if err != nil {
			return 0, "", err
		}
		edition, err := requiredEdition(cmd)
		return id, edition, err
	}
	return &rungrad.Command{
		Use:   "translate <id> --edition <id>",
		Short: "Make a menu's version in another language",
		Long: "Ask the site to make the version of a main navigation menu in another language. Its items point to the translations of their pages, posts and terms; items without one are left off. " +
			"Labels, descriptions and title attributes are copied as they are.\n\n" +
			"After the real call, people also see the texts that are still the same as in the main menu, with the version's item IDs, and the site's next step with the command that sets them, `sitechorus menus texts set`. " +
			"A dry run names those texts in its summary. --json prints the site's report, where items.untranslated lists the texts (on a dry run with the main menu's item IDs).",
		Examples:     []string{"sitechorus menus translate 5 --edition de --dry-run", "sitechorus menus translate 5 --edition de"},
		Related:      []string{"sitechorus menus list", "sitechorus menus texts set", "sitechorus switcher place"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, a []string) error {
			_, _, err := args(cmd, a)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the new version")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, a []string) error {
			id, edition, _ := args(cmd, a)
			req := wpapi.Request{Method: http.MethodPost, Route: fmt.Sprintf("/menus/%d/translations", id), Body: mustJSON(map[string]any{"edition": edition})}
			return featureWrite(f, cmd, d, featureMenus, req, func(body []byte, dryRun bool) func(io.Writer) {
				done := sentence(fmt.Sprintf("Translated menu %d into %s.", id, edition), fmt.Sprintf("Would translate menu %d into %s.", id, edition))(body, dryRun)
				var made menuTranslated
				if dryRun || json.Unmarshal(body, &made) != nil || made.Menu.ID == nil || len(made.Items.Untranslated) == 0 {
					return done
				}
				return func(w io.Writer) {
					done(w)
					writeMenuTexts(w, *made.Menu.ID, made.Items.Untranslated)
					next := nextStepOf(body)
					if next == nil {
						next = &successStep{}
					}
					if next.CLI == "" {
						next.CLI = fmt.Sprintf("sitechorus menus texts set %d --edition %s --set <item>.<field>=<text>", id, edition)
					}
					writeNextStep(w, next)
				}
			})
		},
	}
}

func menusTextsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:      "texts",
		Short:    "Set the texts of a menu's version",
		Long:     "Set the labels, descriptions and title attributes of a menu's version in another language, such as those that are still the same as in the main menu.",
		Examples: []string{"sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --dry-run"},
		Related:  []string{"sitechorus menus list"},
	}
	cmd.AddCommand(withIdempotencyKey(menusTextsSetCommand(d)))
	return cmd
}

// menuTextFields are the texts of a menu item that menus texts set sets.
var menuTextFields = map[string]bool{"title": true, "description": true, "attr_title": true}

// menuSet matches one --set of menus texts set: <item>.<field>=<text>.
var menuSet = regexp.MustCompile(`^([0-9]+)\.([a-z_]+)=(.*)$`)

// menuTextsItem is one item of PUT /menus/{id}/texts/{edition}: its ID and
// the texts to change; a text left out stays as it is.
type menuTextsItem struct {
	Item        int     `json:"item"`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	AttrTitle   *string `json:"attr_title,omitempty"`
}

// menuTextsBody reads menus texts set's arguments: the menu, the language
// and each --set <item>.<field>=<text>, as one entry per item in the order
// the items were first given.
func menuTextsBody(cmd *cobra.Command, args []string) (int, string, []*menuTextsItem, error) {
	if len(args) != 1 {
		return 0, "", nil, usageError("Name the menu by its ID, the main menu or its version. `sitechorus menus list` shows them.")
	}
	id, err := menuIDArg(args[0])
	if err != nil {
		return 0, "", nil, err
	}
	edition, err := requiredEdition(cmd)
	if err != nil {
		return 0, "", nil, err
	}
	sets, _ := cmd.Flags().GetStringArray("set")
	if len(sets) == 0 {
		return 0, "", nil, usageError("Give at least one text with --set <item>.<field>=<text>, such as --set 812.title='Notfallkarte erstellen'.")
	}
	var items []*menuTextsItem
	byID := map[int]*menuTextsItem{}
	given := map[string]bool{}
	for _, raw := range sets {
		m := menuSet.FindStringSubmatch(raw)
		item := 0
		if m != nil {
			item, _ = strconv.Atoi(m[1])
		}
		if m == nil || item < 1 || !menuTextFields[m[2]] {
			return 0, "", nil, usageError(fmt.Sprintf("--set %q needs the form <item>.<field>=<text>, where <field> is title, description or attr_title, such as 812.title='Notfallkarte erstellen'.", raw))
		}
		key := m[1] + "." + m[2]
		if given[key] {
			return 0, "", nil, usageError(fmt.Sprintf("The %s of item %d is given more than once.", m[2], item))
		}
		given[key] = true
		entry := byID[item]
		if entry == nil {
			entry = &menuTextsItem{Item: item}
			byID[item] = entry
			items = append(items, entry)
		}
		text := m[3]
		switch m[2] {
		case "title":
			entry.Title = &text
		case "description":
			entry.Description = &text
		default:
			entry.AttrTitle = &text
		}
	}
	return id, edition, items, nil
}

func menusTextsSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <id> --edition <id> --set <item>.<field>=<text>...",
		Short: "Set texts of a menu's version in one language",
		Long: "Set the labels, descriptions and title attributes of items of a menu's version in one language. <id> is the main menu or its version, and --edition the version's language.\n\n" +
			"Each --set names an item by its ID in the version, a field and the new text: <field> is title (the label), description or attr_title (the title attribute). " +
			"The item IDs come from untranslated in `sitechorus menus list --json`, or from the answer of `sitechorus menus translate`. " +
			"A text you do not give stays as it is. An empty title makes the item of a page show the page's title; a custom link needs a label.\n\n" +
			"Run it with --dry-run first. The site refuses the whole request when an item is not the version's, an item is sent twice or there are more than 200 items, and changes nothing; " +
			"a missing menu, language or version exits 5. People see the site's summary; --json prints its answer: {action, dry_run, changed, menu, summary}, where menu is the version as `sitechorus menus list` shows it.",
		Examples: []string{
			"sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --dry-run",
			"sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --set 815.description='Hilfe und Kontakt'",
		},
		Related:      []string{"sitechorus menus list", "sitechorus menus translate"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, _, _, err := menuTextsBody(cmd, args)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language of the version")
			cmd.Flags().StringArray("set", nil, "An item's text as <item>.<field>=<text>, where <field> is title, description or attr_title (repeatable)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, edition, items, _ := menuTextsBody(cmd, args)
			req := wpapi.Request{Method: http.MethodPut, Route: fmt.Sprintf("/menus/%d/texts/%s", id, edition), Body: mustJSON(map[string]any{"items": items})}
			err := featureWrite(f, cmd, d, featureMenuTexts, req, siteSentence(
				fmt.Sprintf("Set the texts of menu %d in %s.", id, edition),
				fmt.Sprintf("Would set the texts of menu %d in %s.", id, edition)))
			return withProblems(err)
		},
	}
}

// withProblems shows people the problems of a site's refusal that its
// message does not already say, from details.errors, one line each with
// its field, such as "items[1].item: Item 98 is not …", under the message.
// The plugin's message names the first problem, so a refusal with one
// problem shows as it came. The refusal itself stays as the site sent it,
// message included, so --json prints it unchanged.
func withProblems(err error) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != codeInvalidParameter {
		return err
	}
	details, _ := e.Details.(map[string]any)
	list, _ := details["errors"].([]any)
	for _, item := range list {
		problem, _ := item.(map[string]any)
		field, _ := problem["field"].(string)
		message, _ := problem["message"].(string)
		switch {
		case message == "" || message == e.Message:
		case field == "":
			e.Lines = append(e.Lines, message)
		default:
			e.Lines = append(e.Lines, field+": "+message)
		}
	}
	return err
}

func siteTextsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "site-texts",
		Short: "Show and set the site title, tagline and other site texts per language",
		Long:  "Site texts are the site title (blogname), the tagline (blogdescription) and other options the site registers, translated per language.",
		Examples: []string{
			"sitechorus site-texts get",
			"sitechorus site-texts set de --set blogname='Birkenhof Gartenbau' --set blogdescription='Alles für den Garten'",
		},
		Related: []string{"sitechorus strings list"},
	}
	cmd.AddCommand(siteTextsGetCommand(d), withIdempotencyKey(siteTextsSetCommand(d)))
	return cmd
}

func siteTextsGetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:          "get",
		Short:        "Show the site texts",
		Long:         "Show the site texts as the site sends them: the options it covers and their texts per language.",
		Examples:     []string{"sitechorus site-texts get", "sitechorus site-texts get --json"},
		Related:      []string{"sitechorus site-texts set"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			return featureRead(f, cmd, d, featureSiteTexts, wpapi.Request{Method: http.MethodGet, Route: "/site-texts"}, siteTextsHuman)
		},
	}
}

// siteTextsAnswer is GET /site-texts: each text with its key, label, the
// main language's text and every other language's own text.
type siteTextsAnswer struct {
	MainEdition string `json:"main_edition"`
	Texts       []struct {
		Key      string             `json:"key"`
		Label    string             `json:"label"`
		Main     *string            `json:"main"`
		Editions map[string]*string `json:"editions"`
	} `json:"texts"`
}

// siteTextsHuman shows the site texts as a table, one row per text and one
// column per language; "-" where a language shows the main text. An answer
// in another shape is shown field by field.
func siteTextsHuman(body []byte) func(io.Writer) {
	var answer siteTextsAnswer
	if json.Unmarshal(body, &answer) != nil || answer.MainEdition == "" {
		return fieldsOf(body)
	}
	return func(w io.Writer) {
		seen := map[string]bool{}
		var editions []string
		for _, text := range answer.Texts {
			for id := range text.Editions {
				if !seen[id] {
					seen[id] = true
					editions = append(editions, id)
				}
			}
		}
		sort.Strings(editions)
		table := output.Table{Columns: append([]string{"KEY", "TEXT", strings.ToUpper(answer.MainEdition) + " (MAIN)"}, upper(editions)...), Empty: "The site has no site texts."}
		for _, text := range answer.Texts {
			row := []string{text.Key, text.Label, orDash(text.Main)}
			for _, id := range editions {
				row = append(row, orDash(text.Editions[id]))
			}
			table.Rows = append(table.Rows, row)
		}
		output.RenderTable(w, table)
	}
}

func upper(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = strings.ToUpper(s)
	}
	return out
}

// siteTextsBody reads site-texts set's arguments: the edition and each
// --set option=text.
func siteTextsBody(cmd *cobra.Command, args []string) (string, map[string]any, error) {
	if len(args) != 1 {
		return "", nil, usageError("Name the language, such as `sitechorus site-texts set de --set blogname='Mein Garten'`.")
	}
	if err := checkEditionID(args[0]); err != nil {
		return "", nil, err
	}
	sets, _ := cmd.Flags().GetStringArray("set")
	if len(sets) == 0 {
		return "", nil, usageError("Give at least one text with --set <option>=<text>, such as --set blogname='Mein Garten'.")
	}
	body := map[string]any{}
	for _, raw := range sets {
		option, text, ok := strings.Cut(raw, "=")
		if !ok || option == "" {
			return "", nil, usageError(fmt.Sprintf("--set %q needs the form <option>=<text>, such as blogname='Mein Garten'.", raw))
		}
		if _, dup := body[option]; dup {
			return "", nil, usageError(fmt.Sprintf("The option %s is given more than once.", option))
		}
		body[option] = text
	}
	return args[0], body, nil
}

func siteTextsSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <edition> --set <option>=<text>...",
		Short: "Set site texts in one language",
		Long: "Set the texts of site options in one language, such as the site title (blogname) and the tagline (blogdescription). " +
			"Options you do not give stay as they are.",
		Examples: []string{
			"sitechorus site-texts set de --set blogname='Birkenhof Gartenbau'",
			"sitechorus site-texts set de --set blogname='Birkenhof Gartenbau' --set blogdescription='Alles für den Garten' --dry-run",
		},
		Related:      []string{"sitechorus site-texts get"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, _, err := siteTextsBody(cmd, args)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().StringArray("set", nil, "An option and its text as option=text (repeatable)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			edition, body, _ := siteTextsBody(cmd, args)
			var options []string
			for option := range body {
				options = append(options, option)
			}
			sort.Strings(options)
			// The plugin takes the texts inside "texts" and refuses a bare
			// object of keys with a message that names the shape.
			req := wpapi.Request{Method: http.MethodPut, Route: "/site-texts/" + edition, Body: mustJSON(map[string]any{"texts": body})}
			what := fmt.Sprintf("%s in %s: %s", plural(len(options), "site text"), edition, joinAnd(options...))
			return featureWrite(f, cmd, d, featureSiteTexts, req, sentence("Saved "+what+".", "Would save "+what+"."))
		},
	}
}

func switcherCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:      "switcher",
		Short:    "Place the language switcher",
		Long:     "The language switcher lets visitors change the language. Place it in the site header or in a navigation menu.",
		Examples: []string{"sitechorus switcher place header", "sitechorus switcher place menu --menu 5"},
		Related:  []string{"sitechorus menus list"},
	}
	cmd.AddCommand(withIdempotencyKey(switcherPlaceCommand(d)))
	return cmd
}

func switcherBody(cmd *cobra.Command, args []string) (map[string]any, error) {
	if len(args) != 1 || (args[0] != "header" && args[0] != "menu") {
		return nil, usageError("Place the switcher in the header or in a menu: `sitechorus switcher place header` or `sitechorus switcher place menu --menu <id>`.")
	}
	body := map[string]any{"placement": args[0]}
	if cmd.Flags().Changed("menu") {
		if args[0] != "menu" {
			return nil, usageError("--menu goes only with `switcher place menu`.")
		}
		raw, _ := cmd.Flags().GetString("menu")
		id, err := menuIDArg(raw)
		if err != nil {
			return nil, err
		}
		body["menu_id"] = id
	}
	return body, nil
}

func switcherPlaceCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "place header|menu [--menu <id>]",
		Short: "Place the language switcher in the header or a menu",
		Long:  "Place the language switcher in the site header, or in a navigation menu. --menu names the menu by its ID; without it the site chooses.",
		Examples: []string{
			"sitechorus switcher place header",
			"sitechorus switcher place menu --menu 5 --dry-run",
		},
		Related:      []string{"sitechorus menus list"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := switcherBody(cmd, args)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("menu", "", "The menu's ID, with menu")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			body, _ := switcherBody(cmd, args)
			where := "the header"
			if args[0] == "menu" {
				where = "a menu"
				if id, ok := body["menu_id"]; ok {
					where = fmt.Sprintf("menu %v", id)
				}
			}
			req := wpapi.Request{Method: http.MethodPost, Route: "/switcher/placements", Body: mustJSON(body)}
			return featureWrite(f, cmd, d, featureSwitcher, req, sentence(
				"Placed the language switcher in "+where+".",
				"Would place the language switcher in "+where+"."))
		},
	}
}
