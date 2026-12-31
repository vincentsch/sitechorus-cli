package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"
	"golang.org/x/term"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// sourceView is one source as GET /sources lists it.
type sourceView struct {
	ID       string          `json:"id"`
	Label    string          `json:"label"`
	Ready    *bool           `json:"ready"`
	Reason   *string         `json:"reason"`
	NextStep *sourceNextStep `json:"next_step"`
	Paid     bool            `json:"paid"`
	Unit     *string         `json:"unit"`
	Usage    struct {
		Month    string   `json:"month"`
		Spent    float64  `json:"spent"`
		Reserved float64  `json:"reserved"`
		Cap      *float64 `json:"cap"`
	} `json:"usage"`
	// MonthlyCap is where plugins before the cap moved into usage sent it.
	MonthlyCap *float64 `json:"monthly_cap"`
	// Quality is UnSpar's quality; nil for other sources.
	Quality    *string     `json:"quality"`
	AutoUpdate *autoUpdate `json:"auto_update"`
	// Capabilities says what the source can do; Media is whether it fills
	// the texts of images. Nil from plugins that send none.
	Capabilities *struct {
		Media *bool `json:"media"`
	} `json:"capabilities"`
	// Key, PlanUsage and Notes are DeepL's: its saved key without the key
	// itself, what was left on its plan at the last check (nil before
	// one), and per language which translation notes it follows.
	Key       *sourceKey   `json:"key"`
	PlanUsage *planUsage   `json:"plan_usage"`
	Notes     orderedNotes `json:"notes"`
}

// sourceKey is the saved key of a source that takes one, such as DeepL's:
// whether one is saved, its last four characters, its plan (free or paid)
// and when it was saved. The key itself never comes back.
type sourceKey struct {
	Saved    bool    `json:"saved"`
	EndsWith *string `json:"ends_with"`
	Plan     *string `json:"plan"`
	State    string  `json:"state"`
	SavedAt  *string `json:"saved_at"`
}

// planUsage is what was used and is left on a provider's plan at its last
// check, in its unit; Limit and Left are nil for a plan without a limit.
type planUsage struct {
	Used      float64  `json:"used"`
	Limit     *float64 `json:"limit"`
	Left      *float64 `json:"left"`
	Unit      string   `json:"unit"`
	CheckedAt *string  `json:"checked_at"`
}

// sourceNote is one language's sentence of which translation notes a
// source follows.
type sourceNote struct {
	Edition  string
	Sentence string
}

// orderedNotes reads a source's notes per language in the order the
// plugin wrote them.
type orderedNotes []sourceNote

func (n *orderedNotes) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		// Null, or a form the CLI does not know: no notes.
		return nil
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var note struct {
			Sentence string `json:"sentence"`
		}
		if err := dec.Decode(&note); err != nil {
			return err
		}
		*n = append(*n, sourceNote{Edition: fmt.Sprint(key), Sentence: note.Sentence})
	}
	return nil
}

// imageTexts is whether a source fills the texts of images: "yes", "no",
// or "" when the site does not say.
func (s sourceView) imageTexts() string {
	if s.Capabilities == nil || s.Capabilities.Media == nil {
		return ""
	}
	if *s.Capabilities.Media {
		return "yes"
	}
	return "no"
}

// autoUpdate is a source's automatic updates: on, since when and for
// whom.
type autoUpdate struct {
	On bool `json:"on"`
	By *struct {
		ID   int     `json:"id"`
		Name *string `json:"name"`
	} `json:"by"`
	Since *string `json:"since"`
}

// autoUpdateWords is a source's automatic updates for people: "on since
// 2026-11-12 (Lena Hartmann)" or "off".
func autoUpdateWords(a *autoUpdate) string {
	if a == nil || !a.On {
		return "off"
	}
	words := "on"
	if a.Since != nil && *a.Since != "" {
		since := *a.Since
		if t, err := time.Parse(time.RFC3339, since); err == nil {
			since = t.UTC().Format("2006-01-02")
		}
		words += " since " + since
	}
	if a.By != nil && a.By.Name != nil && *a.By.Name != "" {
		words += " (" + *a.By.Name + ")"
	}
	return words
}

// sourceNextStep is a source's next step. The plugin sends it as a
// sentence; an object with text and cli is read as well.
type sourceNextStep struct{ wpapi.NextStep }

// UnmarshalJSON reads a sentence or a next-step object.
func (n *sourceNextStep) UnmarshalJSON(data []byte) error {
	var text string
	if json.Unmarshal(data, &text) == nil {
		n.NextStep = wpapi.NextStep{Text: text}
		return nil
	}
	return json.Unmarshal(data, &n.NextStep)
}

// monthlyCap is the source's monthly cap, nil for none: usage.cap, or
// monthly_cap from older plugins.
func (s sourceView) monthlyCap() *float64 {
	if s.Usage.Cap != nil {
		return s.Usage.Cap
	}
	return s.MonthlyCap
}

func (s sourceView) unit() string {
	if s.Unit == nil {
		return ""
	}
	return *s.Unit
}

// readinessReasons say in plain words why a source is not ready.
var readinessReasons = map[string]string{
	"not_checked":       "not checked yet",
	"needs_wordpress_7": "needs WordPress 7.0 or newer",
	"ai_disabled":       "AI is switched off in WordPress",
	"no_ai_provider":    "WordPress has no AI provider for text",
	"not_configured":    "not set up yet",
	"not_connected":     "not connected",
	"connection_ended":  "the connection to UnSpar ended",
	"other_site":        "the connection belongs to another site address",
	"no_key":            "no key saved",
	"key_unreadable":    "the saved key can no longer be read",
	"key_refused":       "DeepL no longer accepts the saved key",
	"ai_unavailable":    "WordPress AI is not available on this site",
}

func reasonWords(reason *string) string {
	if reason == nil || *reason == "" {
		return ""
	}
	if words, ok := readinessReasons[*reason]; ok {
		return words
	}
	return strings.ReplaceAll(*reason, "_", " ")
}

// readyWord is a source's ready state for people.
func readyWord(s sourceView) string {
	switch {
	case s.Ready == nil:
		return "not checked yet"
	case *s.Ready:
		return "yes"
	case reasonWords(s.Reason) != "":
		return "no: " + reasonWords(s.Reason)
	}
	return "no"
}

func sourcesCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "sources",
		Short: "See and set up the site's translation sources",
		Long: "A source is what translates: by hand (manual), a coding agent (agent), WordPress AI (with the AI provider the site set up in WordPress), DeepL (with the site's own DeepL key, counted in characters) and UnSpar (paid in credits). " +
			"Some cost money. A source with automatic updates on updates the translations it made by itself a few minutes after their original changes. " +
			"List them with their ready state, this month's use and automatic updates, change a monthly cap or setting, or check that a source works.",
		Examples: []string{"sitechorus sources list", "sitechorus sources set wordpress-ai --cap 50000"},
		Related:  []string{"sitechorus translate", "sitechorus jobs list"},
	}
	cmd.AddCommand(sourcesListCommand(d), sourcesShowCommand(d), withIdempotencyKey(sourcesSetCommand(d)), withIdempotencyKey(sourcesTestCommand(d)))
	return cmd
}

// readSources reads GET /sources.
func readSources(f *rungrad.Factory, cmd *cobra.Command, d deps) (*wpapi.Client, *wpapi.Response, []json.RawMessage, error) {
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return nil, nil, nil, err
	}
	resp, err := featureDo(cmd.Context(), client, featureSources, wpapi.Request{Method: http.MethodGet, Route: "/sources"})
	if err != nil {
		return nil, nil, nil, err
	}
	var page struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(resp.Body, &page); err != nil {
		return nil, nil, nil, unexpectedAnswer("list of sources")
	}
	return client, resp, page.Items, nil
}

func sourcesListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list",
		Short: "List the translation sources",
		Long: "List each source with its label, whether it is ready (and why not, in plain words), whether it costs money, " +
			"what it used this month, what running jobs have reserved, its monthly cap, whether it updates its translations by itself (automatic updates), " +
			"and whether it fills the empty texts of images (IMAGE TEXTS; capabilities.media in --json), which runs with --kind media need.",
		Examples:     []string{"sitechorus sources list", "sitechorus sources list --json"},
		Related:      []string{"sitechorus sources show", "sitechorus sources test"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, resp, _, err := readSources(f, cmd, d)
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, false, humanOf(resp.Body, func(w io.Writer, page listPage[sourceView]) {
				table := output.Table{Columns: []string{"ID", "LABEL", "READY", "COSTS MONEY", "USED THIS MONTH", "RESERVED", "CAP", "AUTOMATIC UPDATES", "IMAGE TEXTS"}, Empty: "The site has no translation sources."}
				for _, s := range page.Items {
					paid, used, reserved, limit := "no", "-", "-", "-"
					if s.Paid {
						paid = "yes"
						used, reserved = amountOf(s.Usage.Spent, s.unit()), amountOf(s.Usage.Reserved, s.unit())
						if cap := s.monthlyCap(); cap != nil {
							limit = amountOf(*cap, s.unit())
						}
					}
					table.Rows = append(table.Rows, []string{s.ID, s.Label, readyWord(s), paid, used, reserved, limit, autoUpdateWords(s.AutoUpdate), orDash(ptr(s.imageTexts()))})
				}
				rightAlign(&table, 4, 5, 6)
				output.RenderTable(w, table)
			}))
		},
	}
}

// sourceID is the form of a source's ID, as the site takes it. DeepL's key
// without the :fx of a Free key has that form too; deeplKey tells it apart.
var (
	sourceID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	deeplKey = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

// sourceIDArg is the source a command names. What is no ID, such as the
// label DeepL, is refused before any request and not repeated, because it
// may also be a key typed in the ID's place.
func sourceIDArg(args []string) (string, error) {
	if len(args) == 1 && sourceID.MatchString(args[0]) && !deeplKey.MatchString(args[0]) {
		return args[0], nil
	}
	e := wpapi.UsageError("", "Name the source by its ID, such as deepl or wordpress-ai. `sitechorus sources list` shows them.")
	if len(args) == 1 {
		e.Next = listSources()
	}
	return "", e
}

// listSources is the next step of a source the site does not have.
func listSources() *wpapi.NextStep {
	return &wpapi.NextStep{Text: "List the sources and use one of their IDs.", CLI: "sitechorus sources list"}
}

func sourceNotFound(id string) error {
	return &wpapi.Error{
		Message: fmt.Sprintf("The site has no translation source with the ID %q.", id),
		Exit:    rungrad.ExitNotFound,
		Code:    "cli_source_not_found",
		Details: map[string]any{"source": id},
		Next:    listSources(),
	}
}

func sourcesShowCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "show <id>",
		Short: "Show one translation source",
		Long: "Show one source as `sitechorus sources list` reads it: ready state with the next step when it is not ready, cost, this month's use, cap, automatic updates, whether it fills the empty texts of images, and settings. Settings that hold secrets are only named, never shown.\n\n" +
			"For DeepL it also shows the saved key (its last four characters, never the key), what was left on the DeepL plan at the last check, and per language which of the translation notes DeepL follows.",
		Examples:     []string{"sitechorus sources show wordpress-ai", "sitechorus sources show deepl", "sitechorus sources show wordpress-ai --json"},
		Related:      []string{"sitechorus sources set", "sitechorus sources test"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := sourceIDArg(args)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := sourceIDArg(args)
			client, _, items, err := readSources(f, cmd, d)
			if err != nil {
				return err
			}
			for _, raw := range items {
				var s sourceView
				if json.Unmarshal(raw, &s) != nil || s.ID != id {
					continue
				}
				model, err := wpapi.DecodeJSON(raw)
				if err != nil {
					return err
				}
				meta := output.Meta{}
				setRequestIDs(&meta, client, nil)
				return writeResultWithMeta(f, model, meta, func(w io.Writer) { renderSource(w, s) })
			}
			return sourceNotFound(id)
		},
	}
}

func renderSource(w io.Writer, s sourceView) {
	line := func(label, value string) { fmt.Fprintf(w, "%-19s%s\n", label+":", value) }
	fmt.Fprintf(w, "%s (%s)\n", s.Label, s.ID)
	line("Ready", readyWord(s))
	if s.NextStep != nil && (s.Ready == nil || !*s.Ready) && s.NextStep.Line() != "" {
		line("Next", s.NextStep.Line())
	}
	if s.Key != nil {
		line("Key", keyWords(s))
	}
	if s.PlanUsage != nil {
		line("Plan", planWords(s.PlanUsage))
	}
	if !s.Paid {
		line("Costs money", "no")
	} else {
		cost := "yes, counted in " + s.unit()
		if s.unit() == "words" {
			cost = "yes, it uses the site's own AI key (counted in words)"
		}
		line("Costs money", cost)
		line("Used this month", fmt.Sprintf("%s, %s reserved by running jobs", amountOf(s.Usage.Spent, s.unit()), amountOf(s.Usage.Reserved, s.unit())))
		limit := "none"
		if cap := s.monthlyCap(); cap != nil {
			limit = amountOf(*cap, s.unit())
		}
		line("Monthly cap", limit)
	}
	if s.Quality != nil && *s.Quality != "" {
		line("Quality", *s.Quality)
	}
	line("Automatic updates", autoUpdateWords(s.AutoUpdate))
	switch s.imageTexts() {
	case "yes":
		line("Image texts", "yes, it fills the empty texts of images")
	case "no":
		line("Image texts", "no, it does not fill the texts of images")
	}
	for i, note := range s.Notes {
		if i == 0 {
			line("Notes", note.Sentence)
			continue
		}
		fmt.Fprintf(w, "%-19s%s\n", "", note.Sentence)
	}
}

// keyWords is a saved key for people: "ending in 3f9a (DeepL API Free),
// saved 2026-11-07 09:00 UTC", or "none".
func keyWords(s sourceView) string {
	if !s.Key.Saved {
		return "none"
	}
	words := "saved"
	if s.Key.EndsWith != nil && *s.Key.EndsWith != "" {
		words = "ending in " + *s.Key.EndsWith
	}
	if s.Key.Plan != nil && *s.Key.Plan == "free" {
		words += fmt.Sprintf(" (%s API Free)", s.Label)
	}
	if s.Key.SavedAt != nil && *s.Key.SavedAt != "" {
		words += ", saved " + shortTime(*s.Key.SavedAt)
	}
	return words
}

// planWords is what was left on a plan at its last check: "480,000 of
// 500,000 characters left, checked 2026-11-07 09:00 UTC", or "no
// character limit".
func planWords(p *planUsage) string {
	if p.Limit == nil || p.Left == nil {
		return fmt.Sprintf("no %s limit", strings.TrimSuffix(p.Unit, "s"))
	}
	words := fmt.Sprintf("%s of %s left", thousands(int(*p.Left)), amountOf(*p.Limit, p.Unit))
	if p.CheckedAt != nil && *p.CheckedAt != "" {
		words += ", checked " + shortTime(*p.CheckedAt)
	}
	return words
}

// sourceChange is the plugin's answer to PATCH /sources/{id}: whether
// anything changed, or on a dry run would change, and the source as it is
// or would be.
type sourceChange struct {
	DryRun  bool       `json:"dry_run"`
	Changed bool       `json:"changed"`
	Source  sourceView `json:"source"`
	// Fields names the settings that changed, and Summary says it in the
	// site's words, on the dry run and the real call; plugins before them
	// send neither.
	Fields  *[]string `json:"fields"`
	Summary []string  `json:"summary"`
}

// sourceRequest is what sources set sends: the body, and what the person
// asked for, which its line names.
type sourceRequest struct {
	body map[string]any
	// secret is the field --secret reads from standard input; removeKey is
	// --remove-key.
	secret    string
	removeKey bool
	// settings are the other fields in the order they were given: the cap
	// first, then each --set.
	settings []string
}

// settingName is the form of a source setting's name. No key has it, so a
// key given where --secret takes a name is told apart.
var settingName = regexp.MustCompile(`^[a-z][a-z_]*$`)

// isAPIKey reports whether a field of a source holds its key.
func isAPIKey(field string) bool { return strings.EqualFold(strings.TrimSpace(field), "api_key") }

// keyOnCommandLine refuses a key given with --set, in place of the name
// --secret takes, or in a raw request to the source, before anything is
// sent and without repeating the value.
func keyOnCommandLine(id string) error {
	message := fmt.Sprintf("A key never goes on the command line. Pass it on standard input: sitechorus sources set %[1]s --secret api_key < %[1]s-key.txt.", id)
	if id == "deepl" {
		message += " To remove DeepL's key, use --remove-key."
	}
	e := wpapi.UsageError("", message)
	e.Next = &wpapi.NextStep{Text: "Pass the key on standard input.", CLI: fmt.Sprintf("sitechorus sources set %s --secret api_key", id)}
	return e
}

// sourceBody builds the PATCH /sources/{id} body from --cap, --set and
// --remove-key, each setting at the top of the body as the plugin takes
// it; the secret is added in Run. A key given with --set is refused before
// any request.
func sourceBody(cmd *cobra.Command, id string) (sourceRequest, error) {
	req := sourceRequest{body: map[string]any{}}
	req.secret, _ = cmd.Flags().GetString("secret")
	req.removeKey, _ = cmd.Flags().GetBool("remove-key")
	sets, _ := cmd.Flags().GetStringArray("set")
	switch {
	case req.secret != "" && !settingName.MatchString(req.secret):
		return req, keyOnCommandLine(id)
	case req.removeKey && req.secret == "api_key":
		return req, usageError("Use --secret api_key to save a key, or --remove-key to remove it, not both.")
	case req.removeKey && (cmd.Flags().Changed("cap") || len(sets) > 0 || req.secret != ""):
		return req, usageError("Use --remove-key on its own. Change other settings in a separate call.")
	}
	if cmd.Flags().Changed("cap") {
		raw, _ := cmd.Flags().GetString("cap")
		if raw == "none" {
			req.body["monthly_cap"] = nil
		} else {
			n, err := strconv.Atoi(strings.ReplaceAll(raw, ",", ""))
			if err != nil || n < 0 {
				// What was given may be a key, so it is not repeated.
				return req, usageError("--cap must be a whole number in the source's unit, such as 50000, or none for no cap.")
			}
			req.body["monthly_cap"] = n
		}
		req.settings = append(req.settings, "monthly_cap")
	}
	for _, raw := range sets {
		key, value, typed, err := parseField(raw)
		if err == nil && isAPIKey(key) {
			return req, keyOnCommandLine(id)
		}
		if err != nil || !settingName.MatchString(key) {
			// What was given, also the name, may be a key, so it is neither
			// sent nor repeated.
			return req, usageError("--set needs the form <field>=<value>, such as quality=standard. A key goes on standard input, with --secret api_key.")
		}
		if _, dup := req.body[key]; dup {
			if key == "monthly_cap" {
				return req, usageError("The monthly cap is given with --cap and --set. Use --cap.")
			}
			return req, usageError(fmt.Sprintf("The setting %s is given more than once.", key))
		}
		req.settings = append(req.settings, key)
		if !typed {
			req.body[key] = value
			continue
		}
		v, err := decodeValue([]byte(value))
		if err != nil {
			return req, usageError(fmt.Sprintf("The value of %s is not valid JSON. Use key=value for text.", key))
		}
		req.body[key] = v
	}
	if _, dup := req.body[req.secret]; dup && req.secret != "" {
		return req, usageError(fmt.Sprintf("The setting %s is given with --set and --secret.", req.secret))
	}
	if req.removeKey {
		req.body["api_key"] = nil
	}
	if len(req.body) == 0 && req.secret == "" {
		return req, usageError("Name what to change with --cap, --set, --secret or --remove-key.")
	}
	return req, nil
}

// readSecret reads a secret setting from standard input: without echo on a
// terminal, unless --no-prompt is given, otherwise the whole input without
// its final line break.
func readSecret(f *rungrad.Factory, field string) (string, error) {
	var value string
	if file, ok := f.Stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if f.Flags.NoPrompt {
			return "", usageError(fmt.Sprintf("With --no-prompt, %[1]s is not asked for. Pass it on standard input, such as --secret %[1]s < key.txt.", field))
		}
		tell(f, fmt.Sprintf("Value for %s (not shown): ", field))
		raw, err := term.ReadPassword(int(file.Fd()))
		tell(f, "\n")
		if err != nil {
			return "", usageError("The value could not be read.")
		}
		value = string(raw)
	} else {
		raw, err := io.ReadAll(f.Stdin)
		if err != nil {
			return "", usageError("The value could not be read from standard input.")
		}
		value = string(bytes.TrimRight(raw, "\r\n"))
	}
	if strings.TrimSpace(value) == "" {
		return "", usageError(fmt.Sprintf("The value for %[1]s is empty. Pass it on standard input, such as --secret %[1]s < key.txt.", field))
	}
	return value, nil
}

func sourcesSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <id> [--cap <n>|none] [--set <field>=<value>]... [--secret <field>] [--remove-key]",
		Short: "Change a source's monthly cap, settings or key",
		Long: "Change a source's monthly cap, in the source's unit (words for WordPress AI, which runs with the site's own AI provider and reports no price; characters for DeepL, which counts them against the site's DeepL plan; credits for UnSpar), or `none` for no cap. A run that would pass the cap does not start.\n\n" +
			"--set field=value changes a setting (field:=JSON for numbers and other JSON values), such as UnSpar's quality=economy|standard, or auto_update:=true to let the source update its translations by itself.\n\n" +
			"--secret api_key reads a key from standard input without showing it: DeepL's API key, Free (ending in :fx) or paid, or UnSpar's team API key. " +
			"The key never appears in the output, an error or the activity log. With --dry-run the site checks only the key's form and contacts nobody; without it, DeepL checks the key first, and the site saves it only when DeepL accepts it. " +
			"A key never goes on the command line: --set api_key=… is refused before anything is sent. " +
			"--remove-key, used on its own, removes DeepL's key from the site; the glossaries SiteChorus made in your DeepL account and the translations already in the site stay. UnSpar is disconnected in the site instead.\n\n" +
			"People see the site's sentences, one per setting that changed or on a dry run would change, such as \"Would save the DeepL key ending in 3f9a.\" or \"Set the monthly cap of DeepL to 100,000 characters.\"; --json prints the site's answer, whose fields names those settings.",
		Examples: []string{
			"sitechorus sources set wordpress-ai --cap 50000",
			"sitechorus sources set wordpress-ai --cap none --dry-run",
			"sitechorus sources set deepl --secret api_key --dry-run < deepl-key.txt",
			"sitechorus sources set deepl --secret api_key < deepl-key.txt",
			"sitechorus sources set deepl --cap 100000",
			"sitechorus sources set deepl --remove-key --dry-run",
			"sitechorus sources set unspar --set quality=standard",
			"sitechorus sources set unspar --secret api_key < unspar-key.txt",
		},
		Related:      []string{"sitechorus sources show", "sitechorus sources test"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			id, err := sourceIDArg(args)
			if err != nil {
				return err
			}
			_, err = sourceBody(cmd, id)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("cap", "", "Monthly cap in the source's unit, or none")
			cmd.Flags().StringArray("set", nil, "A setting as field=value, or field:=JSON (repeatable)")
			cmd.Flags().String("secret", "", "Read this secret setting, such as api_key, from standard input")
			cmd.Flags().Bool("remove-key", false, "Remove DeepL's key from the site")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := sourceIDArg(args)
			sent, _ := sourceBody(cmd, id)
			if sent.secret != "" {
				value, err := readSecret(f, sent.secret)
				if err != nil {
					return err
				}
				f.RegisterSecret(value)
				sent.body[sent.secret] = value
			}
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodPatch, Route: "/sources/" + id, Body: mustJSON(sent.body), DryRun: f.DryRun(), IdempotencyKey: key}
			resp, err := featureDo(cmd.Context(), client, featureSources, req)
			if err != nil {
				return err
			}
			var answer sourceChange
			_ = json.Unmarshal(resp.Body, &answer)
			answer.DryRun = answer.DryRun || req.DryRun
			if answer.Source.Label == "" {
				answer.Source.Label = id
			}
			return writeOwnWords(f, client, resp, req.DryRun, func(w io.Writer) {
				lines := answer.Summary
				if answer.Fields == nil || len(lines) == 0 {
					lines = sourceChangeLines(sent, answer)
				}
				for _, line := range lines {
					fmt.Fprintln(w, line)
				}
			})
		},
	}
}

// sourceChangeLines say what sources set did, or on a dry run would do,
// built from what it sent and the answer's changed and source, for a
// plugin that sends no fields and no sentence of its own for a source's
// settings.
//
// The answer has one changed for the whole request, and saving a key always
// makes it true. So the settings sent together with a key are listed as
// they are now, without claiming that they changed.
func sourceChangeLines(sent sourceRequest, r sourceChange) []string {
	label := r.Source.Label
	var lines []string
	showsKey := r.Source.Key != nil
	switch {
	case sent.removeKey && !r.Changed:
		lines = append(lines, fmt.Sprintf("No %s key is saved, so there is nothing to remove.", label))
	case sent.removeKey:
		verb := "Removed"
		if r.DryRun {
			verb = "Would remove"
		}
		lines = append(lines, fmt.Sprintf("%[1]s the %[2]s key. Glossaries SiteChorus made in your %[2]s account and translations already in the site stay.", verb, label))
	case sent.secret == "api_key" && showsKey && r.DryRun:
		lines = append(lines, fmt.Sprintf("Would save the %[1]s key. %[1]s checks it when you save it without --dry-run.", label))
	case sent.secret == "api_key" && showsKey:
		lines = append(lines, keySavedLine(r.Source))
	}
	updated, has := "Updated", "now has"
	if r.DryRun {
		updated, has = "Would update", "would have"
	}
	changes := sent.settings
	if sent.secret != "" {
		changes = nil
		if sent.secret != "api_key" || !showsKey {
			changes = []string{sent.secret}
		}
	}
	switch {
	case len(changes) == 0:
	case !r.Changed:
		lines = append(lines, fmt.Sprintf("Nothing to change for %s.", label))
	default:
		lines = append(lines, fmt.Sprintf("%s %s: %s.", updated, label, settingWords(changes, r.Source)))
	}
	if sent.secret != "" && len(sent.settings) > 0 {
		lines = append(lines, fmt.Sprintf("%s %s: %s.", label, has, settingWords(sent.settings, r.Source)))
	}
	return lines
}

// settingWords are a source's settings and their values in words, such as
// "monthly cap 100,000 characters, automatic updates off".
func settingWords(fields []string, s sourceView) string {
	var words []string
	for _, field := range fields {
		switch {
		case field == "monthly_cap" && s.monthlyCap() == nil:
			words = append(words, "no monthly cap")
		case field == "monthly_cap":
			words = append(words, "monthly cap "+amountOf(*s.monthlyCap(), s.unit()))
		case field == "auto_update":
			words = append(words, "automatic updates "+autoUpdateWords(s.AutoUpdate))
		case field == "quality" && s.Quality != nil:
			words = append(words, "quality "+*s.Quality)
		default:
			words = append(words, field+" set")
		}
	}
	return strings.Join(words, ", ")
}

// keySavedLine says that a key was saved, with its last four characters,
// a Free plan, and what was left on the plan when the site checked the
// key: "Saved the DeepL key ending in 3f9a (DeepL API Free). 480,000 of
// 500,000 characters left on the plan."
func keySavedLine(s sourceView) string {
	line := fmt.Sprintf("Saved the %s key", s.Label)
	if s.Key.EndsWith != nil && *s.Key.EndsWith != "" {
		line += " ending in " + *s.Key.EndsWith
	}
	if s.Key.Plan != nil && *s.Key.Plan == "free" {
		line += fmt.Sprintf(" (%s API Free)", s.Label)
	}
	line += "."
	switch p := s.PlanUsage; {
	case p == nil:
	case p.Limit == nil || p.Left == nil:
		line += fmt.Sprintf(" Your %s plan has no %s limit.", s.Label, strings.TrimSuffix(p.Unit, "s"))
	default:
		line += fmt.Sprintf(" %s of %s left on the plan.", thousands(int(*p.Left)), amountOf(*p.Limit, p.Unit))
	}
	return line
}

// checkNote says, before a real check, that it reaches the source's
// provider: with a tiny prompt for WordPress AI, the one source whose
// check sends one. By hand and the coding agent have no provider.
func checkNote(id string) string {
	switch id {
	case "wordpress-ai":
		return fmt.Sprintf("Checking %s: this makes a real call to its provider with a tiny prompt.", id)
	case "manual", "agent":
		return fmt.Sprintf("Checking %s.", id)
	}
	return fmt.Sprintf("Checking %s: this makes a real call to its provider.", id)
}

// sourceTest is the plugin's answer to POST /sources/{id}/test.
type sourceTest struct {
	DryRun   bool            `json:"dry_run"`
	Source   string          `json:"-"`
	Label    string          `json:"label"`
	Ready    *bool           `json:"ready"`
	Reason   *string         `json:"reason"`
	Message  string          `json:"message"`
	NextStep *sourceNextStep `json:"next_step"`
}

// UnmarshalJSON reads both forms of the answer: the plugin's, with ok and
// the source as an object (its label, ready state, reason and next step),
// and a flat one with the source's ID.
func (t *sourceTest) UnmarshalJSON(data []byte) error {
	type plain sourceTest
	var v struct {
		plain
		OK      *bool           `json:"ok"`
		Message *string         `json:"message"`
		Source  json.RawMessage `json:"source"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*t = sourceTest(v.plain)
	if v.Message != nil {
		t.Message = *v.Message
	}
	var id string
	if json.Unmarshal(v.Source, &id) == nil {
		t.Source = id
	} else {
		var src sourceView
		if json.Unmarshal(v.Source, &src) == nil {
			t.Source, t.Label, t.Reason, t.NextStep = src.ID, src.Label, src.Reason, src.NextStep
			if t.Ready == nil {
				t.Ready = src.Ready
			}
		}
	}
	if v.OK != nil {
		t.Ready = v.OK
	}
	return nil
}

func sourcesTestCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "test <id>",
		Short: "Check that a source works",
		Long: "Check a source with a real call to its provider, and print what the site says. The site keeps the result as the source's ready state. " +
			"WordPress AI runs the text-generation check and sends a tiny prompt, which a paid AI provider may count. " +
			"DeepL reads the plan's use and its languages with the saved key, which uses no characters. UnSpar reads its account. " +
			"This is the one call that reaches a provider without an estimate, so it says so first.\n\n" +
			"--dry-run asks the site what it would do and makes no provider call. The command exits 1 with code cli_source_not_ready when the source does not work, with the site's next step.",
		Examples: []string{
			"sitechorus sources test wordpress-ai --dry-run",
			"sitechorus sources test wordpress-ai",
			"sitechorus sources test deepl",
		},
		Related:      []string{"sitechorus sources list", "sitechorus translate"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := sourceIDArg(args)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := sourceIDArg(args)
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if err := checkFeature(ctx, client, featureSources); err != nil {
				return err
			}
			if !f.DryRun() {
				infof(f, "%s", checkNote(id))
			}
			req := wpapi.Request{Method: http.MethodPost, Route: "/sources/" + id + "/test", DryRun: f.DryRun(), IdempotencyKey: key}
			resp, err := featureDo(ctx, client, featureSources, req)
			if err != nil {
				return err
			}
			var result sourceTest
			_ = json.Unmarshal(resp.Body, &result)
			label := result.Label
			if label == "" {
				label = id
			}
			next := &wpapi.NextStep{Text: "See why with sitechorus sources show.", CLI: "sitechorus sources show " + id}
			if result.NextStep != nil && result.NextStep.Line() != "" {
				next = &result.NextStep.NextStep
			}
			err = writeAnswer(f, client, resp, req.DryRun, func(w io.Writer) {
				switch {
				case result.DryRun && id == "wordpress-ai":
					fmt.Fprintf(w, "Would check %s with a tiny prompt.\n", label)
				case result.DryRun:
					fmt.Fprintf(w, "Would check %s.\n", label)
				case result.Ready != nil && *result.Ready && result.Message != "":
					fmt.Fprintln(w, result.Message)
				case result.Ready != nil && *result.Ready:
					fmt.Fprintf(w, "%s works.\n", label)
				case result.Message != "" && result.Message == next.Text:
					// The plugin's message for a source that is not ready is
					// its next step, which the error below shows.
				case result.Message != "":
					fmt.Fprintln(w, result.Message)
				default:
					fmt.Fprintf(w, "%s is not ready.\n", label)
				}
			})
			if err != nil || req.DryRun || (result.Ready != nil && *result.Ready) {
				return err
			}
			message := fmt.Sprintf("%s is not ready", label)
			if words := reasonWords(result.Reason); words != "" {
				message += ": " + words
			}
			return &wpapi.Error{Message: message + ".", Exit: rungrad.ExitUsage, Code: "cli_source_not_ready", Details: map[string]any{"source": id, "reason": result.Reason}, Next: next}
		},
	}
}
