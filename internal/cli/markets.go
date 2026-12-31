package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// editionMarket is a language's market details as the plugin sends them:
// the country, its currency (nil for none), the units its pages use and
// extra details by key. Data keeps each value as the site sent it, so
// numbers and true and false keep their type when the market is sent
// back.
type editionMarket struct {
	Country  string                     `json:"country"`
	Currency *string                    `json:"currency"`
	Units    string                     `json:"units"`
	Data     map[string]json.RawMessage `json:"data"`
}

// marketLine is the market in one line, such as "AT, EUR, metric units,
// 2 extra details (hotline, partner_tag)". The site sends codes, not
// names, so the line shows the codes.
func marketLine(m *editionMarket) string {
	parts := []string{m.Country}
	if m.Currency != nil && *m.Currency != "" {
		parts = append(parts, *m.Currency)
	}
	units := m.Units
	if units == "" {
		units = "metric"
	}
	parts = append(parts, units+" units")
	if len(m.Data) > 0 {
		keys := make([]string, 0, len(m.Data))
		for key := range m.Data {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		parts = append(parts, fmt.Sprintf("%s (%s)", counted(len(keys), "extra detail"), strings.Join(keys, ", ")))
	}
	return strings.Join(parts, ", ")
}

func editionsMarketCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "market",
		Short: "Set or remove a language's market details",
		Long: "A language can be a market: a language for readers in one country, such as German for Austria (de-at), with the country, its currency, the units its pages use and extra details that themes and plugins read. " +
			"Market details let the language show market pages: pages of the language it falls back to, shown at its own address where it has no version of its own (`sitechorus editions update <id> --content-policy market_pages`). " +
			"Translation sources are told that its readers live in the country.\n\n" +
			"`sitechorus editions show <id>` shows the market details. Both commands need the manage permission.",
		Examples: []string{
			"sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run",
			"sitechorus editions market clear de-ch --dry-run",
		},
		Related: []string{"sitechorus editions show", "sitechorus market-pages"},
	}
	cmd.AddCommand(withIdempotencyKey(editionsMarketSetCommand(d)), withIdempotencyKey(editionsMarketClearCommand(d)))
	return cmd
}

// marketFlags are the changes editions market set names.
type marketFlags struct {
	country, currency, units string
	countrySet, currencySet  bool
	unitsSet                 bool
	data                     map[string]json.RawMessage
	dataOrder                []string
	remove                   []string
}

var marketDataKey = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// readMarketFlags reads and checks the flags of editions market set. A
// call that names no change is a usage error.
func readMarketFlags(cmd *cobra.Command) (marketFlags, error) {
	flags := cmd.Flags()
	var mf marketFlags
	mf.country, _ = flags.GetString("country")
	mf.currency, _ = flags.GetString("currency")
	mf.units, _ = flags.GetString("units")
	mf.countrySet, mf.currencySet, mf.unitsSet = flags.Changed("country"), flags.Changed("currency"), flags.Changed("units")
	data, _ := flags.GetStringArray("data")
	mf.remove, _ = flags.GetStringArray("remove-data")
	if !mf.countrySet && !mf.currencySet && !mf.unitsSet && len(data) == 0 && len(mf.remove) == 0 {
		return mf, usageError("Name at least one change, such as --country AT, --currency EUR, --units metric, --data <key>=<text> or --remove-data <key>.")
	}
	if mf.countrySet && strings.TrimSpace(mf.country) == "" {
		return mf, usageError(`--country needs a two-letter country code, such as --country AT.`)
	}
	if mf.currencySet && strings.TrimSpace(mf.currency) == "" {
		return mf, usageError(`--currency needs a three-letter currency code, such as --currency EUR, or none for no currency.`)
	}
	if mf.unitsSet && mf.units != "metric" && mf.units != "imperial" {
		return mf, usageError("--units must be metric or imperial.")
	}
	mf.data = map[string]json.RawMessage{}
	for _, raw := range data {
		key, value, ok := strings.Cut(raw, "=")
		typed := strings.HasSuffix(key, ":")
		key = strings.TrimSuffix(key, ":")
		if !ok || !marketDataKey.MatchString(key) {
			return mf, usageError(fmt.Sprintf("%q needs the form <key>=<text> or <key>:=<JSON value>, with a key of lowercase letters, digits and underscores, such as hotline=\"+43 1 234 5678\" or vat_rate:=20.", raw))
		}
		if _, dup := mf.data[key]; dup {
			return mf, usageError(fmt.Sprintf("The extra detail %s is given more than once.", key))
		}
		if typed {
			var v any
			if err := json.Unmarshal([]byte(value), &v); err != nil {
				return mf, usageError(fmt.Sprintf("The value of %s:= is not JSON: %s. Use a number, true or false, or a text in double quotes; use %s=<text> for text.", key, value, key))
			}
			switch v.(type) {
			case string, float64, bool:
			default:
				return mf, usageError(fmt.Sprintf("The value of %s must be a text, a number, or true or false.", key))
			}
			mf.data[key] = json.RawMessage(strings.TrimSpace(value))
		} else {
			mf.data[key] = json.RawMessage(mustJSON(value))
		}
		mf.dataOrder = append(mf.dataOrder, key)
	}
	for _, key := range mf.remove {
		if !marketDataKey.MatchString(key) {
			return mf, usageError(fmt.Sprintf("%q is not the key of an extra detail. Keys are lowercase letters, digits and underscores, such as partner_tag.", key))
		}
		if _, both := mf.data[key]; both {
			return mf, usageError(fmt.Sprintf("The extra detail %s is both set with --data and removed with --remove-data. Use one of them.", key))
		}
	}
	return mf, nil
}

// apply changes a language's market details as the flags name them, and
// returns the whole market to send. current is nil for a language without
// market details, which needs a country. An extra detail to remove that is
// not there changes nothing: a repeated call has the body of the first one
// then, so the site can answer it from its idempotency key.
func (mf marketFlags) apply(name string, current *editionMarket) (map[string]any, error) {
	if current == nil && !mf.countrySet {
		return nil, usageError(fmt.Sprintf("%s has no market details yet, so name its country with --country, such as --country AT.", name))
	}
	market := editionMarket{Units: "metric", Data: map[string]json.RawMessage{}}
	if current != nil {
		market = *current
		market.Data = map[string]json.RawMessage{}
		for key, value := range current.Data {
			market.Data[key] = value
		}
		if market.Units == "" {
			market.Units = "metric"
		}
	}
	if mf.countrySet {
		market.Country = strings.ToUpper(strings.TrimSpace(mf.country))
	}
	if mf.currencySet {
		if strings.EqualFold(strings.TrimSpace(mf.currency), "none") {
			market.Currency = nil
		} else {
			code := strings.ToUpper(strings.TrimSpace(mf.currency))
			market.Currency = &code
		}
	}
	if mf.unitsSet {
		market.Units = mf.units
	}
	for _, key := range mf.remove {
		delete(market.Data, key)
	}
	for _, key := range mf.dataOrder {
		market.Data[key] = mf.data[key]
	}
	var currency any
	if market.Currency != nil {
		currency = *market.Currency
	}
	return map[string]any{"country": market.Country, "currency": currency, "units": market.Units, "data": market.Data}, nil
}

// absent lists the keys of --remove-data that a language's market details
// do not have.
func (mf marketFlags) absent(current *editionMarket) []string {
	var keys []string
	for _, key := range mf.remove {
		if current != nil {
			if _, ok := current.Data[key]; ok {
				continue
			}
		}
		keys = append(keys, key)
	}
	return keys
}

func editionsMarketSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <id> [--country <code>] [--currency <code>|none] [--units metric|imperial] [--data <key>=<text>]... [--data <key>:=<JSON value>]... [--remove-data <key>]...",
		Short: "Set a language's market details",
		Long: "Set the market details of a language: --country (a two-letter country code, such as AT), --currency (a three-letter currency code, such as EUR, or none), --units (metric or imperial) and extra details that themes and plugins read. " +
			"--data <key>=<text> sets an extra detail to a text, --data <key>:=<JSON value> to a number or true or false, such as --data vat_rate:=20, and --remove-data <key> removes one, or does nothing when there is none with that key; each can be given more than once. " +
			"Keys are lowercase letters, digits and underscores.\n\n" +
			"The command reads the language and sends its whole market with your changes; what you do not name stays as it is. " +
			"A language without market details needs --country. A country that differs from the region of the language's tag is allowed, and the site's sentence says so.\n\n" +
			"--dry-run prints the site's sentence of what the language would get, such as \"German (Austria) gets market details: Austria, Euro, metric units, and 2 extra details.\", and changes nothing. " +
			"The real call prints what it has now. --json prints the site's answer: {action, dry_run, changed, fields, edition, before, summary}. " +
			"It needs the manage permission; a language that does not exist exits 5.",
		Examples: []string{
			"sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run",
			"sitechorus editions market set de-at --data hotline=\"+43 1 234 5678\" --dry-run",
			"sitechorus editions market set de-at --data vat_rate:=20 --remove-data partner_tag --dry-run",
		},
		Related:      []string{"sitechorus editions show", "sitechorus editions market clear", "sitechorus editions update"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := editionIDArg(cmd, args); err != nil {
				return err
			}
			_, err := readMarketFlags(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("country", "", "Two-letter country code, such as AT")
			cmd.Flags().String("currency", "", "Three-letter currency code, such as EUR, or none")
			cmd.Flags().String("units", "", "Units the language's pages use: metric or imperial")
			cmd.Flags().StringArray("data", nil, "Set an extra detail: <key>=<text>, or <key>:=<JSON value> for a number or true or false")
			cmd.Flags().StringArray("remove-data", nil, "Remove the extra detail with this key")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			mf, _ := readMarketFlags(cmd)
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if err := checkFeature(ctx, client, featureMarkets); err != nil {
				return err
			}
			resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: "/editions/" + args[0]})
			if err != nil {
				return err
			}
			var e struct {
				Name   string         `json:"name"`
				Market *editionMarket `json:"market"`
			}
			if err := json.Unmarshal(resp.Body, &e); err != nil {
				return unexpectedAnswer("language")
			}
			body, err := mf.apply(e.Name, e.Market)
			if err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodPut, Route: "/editions/" + args[0] + "/market", Body: mustJSON(body), DryRun: f.DryRun(), IdempotencyKey: key}
			resp, err = featureDo(ctx, client, featureMarkets, req)
			if err != nil {
				return err
			}
			what := "the market details of " + e.Name
			if err := writeAnswer(f, client, resp, req.DryRun, siteSentence("Set "+what+".", "Would set "+what+".")(resp.Body, req.DryRun)); err != nil {
				return err
			}
			if resp.Replayed {
				// The first call removed them.
				return nil
			}
			for _, key := range mf.absent(e.Market) {
				infof(f, "%s has no extra detail called %s, so there is nothing to remove.", e.Name, key)
			}
			return nil
		},
	}
}

func editionsMarketClearCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "clear <id>",
		Short: "Remove a language's market details",
		Long: "Remove the market details of a language, so it is a plain language again: themes and plugins get no market details for it, and translation sources are no longer told about its country. " +
			"While the language shows market pages the site refuses this (sitechorus_market_required): choose another content policy first with `sitechorus editions update <id> --content-policy hide` or `fallback`.\n\n" +
			"--dry-run prints the site's sentence and changes nothing; the real call prints what it did. A language without market details answers that it has none, and exits 0. " +
			"--json prints the site's answer: {action, dry_run, changed, fields, edition, before, summary}. It needs the manage permission; a language that does not exist exits 5.",
		Examples:     []string{"sitechorus editions market clear de-ch --dry-run", "sitechorus editions market clear de-ch --json"},
		Related:      []string{"sitechorus editions market set", "sitechorus editions update"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         editionIDArg,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			if err := checkFeature(cmd.Context(), client, featureMarkets); err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodDelete, Route: "/editions/" + args[0] + "/market"}
			return marketRequiredStep(featureWrite(f, cmd, d, featureMarkets, req, siteSentence("Removed the market details.", "Would remove the market details.")))
		},
	}
}

// marketRequiredStep names the command in the next step of the site's
// refusal to separate market pages from market details, which the site
// words for its API: another content policy before the details can go, or
// the details before the policy can come.
func marketRequiredStep(err error) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != "sitechorus_market_required" || e.Next != nil && e.Next.CLI != "" {
		return err
	}
	details, _ := e.Details.(map[string]any)
	id, _ := details["edition"].(string)
	if checkEditionID(id) != nil {
		return err
	}
	next := wpapi.NextStep{}
	if e.Next != nil {
		next = *e.Next
	}
	if details["field"] == "content_policy" {
		next.Text = fmt.Sprintf("Give the language market details first, then run sitechorus editions update %s --content-policy market_pages again.", id)
		next.CLI = fmt.Sprintf("sitechorus editions market set %s --country <code>", id)
		next.API = map[string]string{"method": http.MethodPut, "path": "/editions/" + id + "/market"}
	} else {
		next.Text = "Choose another content policy first: fallback shows the original where a page has no version, hide leaves the page out."
		next.CLI = fmt.Sprintf("sitechorus editions update %s --content-policy fallback", id)
	}
	e.Next = &next
	return err
}

func marketPagesCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "market-pages",
		Short: "Leave pages out of a market language, or show them there again",
		Long: "A language with market details that shows market pages (content policy market_pages) shows the chosen kinds of pages of the language it falls back to at its own address, with its own details, where it has no version of its own. " +
			"Those are its market pages. List them with `sitechorus content list --edition <id> --status market_page`; `sitechorus content show <id>` says why a page is not shown in a market language.",
		Examples: []string{
			"sitechorus content list --edition de-at --status market_page",
			"sitechorus market-pages leave-out 41 --edition de-at --dry-run",
			"sitechorus market-pages leave-out 41 --edition de-at --undo --dry-run",
		},
		Related: []string{"sitechorus content list", "sitechorus editions market set", "sitechorus settings set market_page_post_types"},
	}
	cmd.AddCommand(withIdempotencyKey(marketPagesLeaveOutCommand(d)))
	return cmd
}

func marketPagesLeaveOutCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "leave-out <id> --edition <edition> [--undo]",
		Short: "Leave an original out of a market language",
		Long: "Leave an original page or post, and with it its versions, out of a market language: the language then shows no market page of it, and the page's address there leads to its own address. " +
			"--undo shows it there again. Name the original, not one of its versions. The mark can be set before the language shows market pages.\n\n" +
			"Where another published page already has the address it would get there, the site refuses --undo (sitechorus_slug_taken) and names that page: link the two, or change the address of one of them.\n\n" +
			"--dry-run prints the site's sentence of what visitors would get, such as \"/at/impressum/ would lead to /impressum/.\", and changes nothing; the real call prints what visitors get now. " +
			"--json prints the site's answer: {action, dry_run, changed, object, edition, shown, status, left_untranslated_by, market_reason, taken_by, url, summary}.",
		Examples: []string{
			"sitechorus market-pages leave-out 41 --edition de-at --dry-run",
			"sitechorus market-pages leave-out 41 --edition de-at --undo --json",
		},
		Related:      []string{"sitechorus content list", "sitechorus content show"},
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
			cmd.Flags().String("edition", "", "The market language (required)")
			cmd.Flags().Bool("undo", false, "Show the page in the market language again")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := postIDArg(args)
			edition, _ := requiredEdition(cmd)
			undo, _ := cmd.Flags().GetBool("undo")
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			if err := checkFeature(cmd.Context(), client, featureMarketPages); err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodPost, Route: contentRoute("post", id) + "/market-page", Body: mustJSON(map[string]any{"edition": edition, "shown": undo})}
			done, dry := fmt.Sprintf("Left post %d out of %s.", id, edition), fmt.Sprintf("Would leave post %d out of %s.", id, edition)
			if undo {
				done, dry = fmt.Sprintf("Post %d is shown in %s again.", id, edition), fmt.Sprintf("Would show post %d in %s again.", id, edition)
			}
			return featureWrite(f, cmd, d, featureMarketPages, req, siteSentence(done, dry))
		},
	}
}

// roleArgs are the roles set-role takes, and what each sends.
var roleArgs = map[string]any{"translation": "translation", "adaptation": "adaptation", "market_only": "market_only", "none": nil}

func setRoleCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set-role <id> <translation|adaptation|market_only|none>",
		Short: "Make a version an adapted version, or keep a post only in its own language",
		Long: "Change the role of a page or post:\n\n" +
			"  adaptation   A version becomes an adapted version: a version written for its language's readers, such as German (Austria), that no run or automatic update writes. Changes of the page it was made from still show on What changed (`sitechorus diff`).\n" +
			"  translation  An adapted version becomes a translation again, which runs and automatic updates update; parts edited by hand stay as they are.\n" +
			"  market_only  A post without versions is kept only in its own language: no language gets a version or a market page of it, and runs leave it out.\n" +
			"  none         Takes market_only back.\n\n" +
			"A version made from another post can be an adapted version or a translation; only a post without versions can be kept in its own language, so unlink its versions first. " +
			"Categories, tags and other terms have no roles. The site refuses what does not fit, with its reason.\n\n" +
			"--dry-run prints the site's sentence and changes nothing; the real call prints what it did. " +
			"--json prints the site's answer: {action, dry_run, changed, object, edition, role, previous_role, status, summary}.",
		Examples: []string{
			"sitechorus set-role 98 adaptation --dry-run",
			"sitechorus set-role 98 translation --dry-run",
			"sitechorus set-role 120 market_only --dry-run",
			"sitechorus set-role 120 none --json",
		},
		Related:      []string{"sitechorus content show", "sitechorus translations add", "sitechorus diff"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, _, err := roleArguments(args)
			return err
		},
		Configure: addIdempotencyFlag,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, role, _ := roleArguments(args)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			if err := checkFeature(cmd.Context(), client, featureRoles); err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodPost, Route: contentRoute("post", id) + "/role", Body: mustJSON(map[string]any{"role": roleArgs[role]})}
			what := fmt.Sprintf("the role of post %d to %s", id, role)
			return featureWrite(f, cmd, d, featureRoles, req, siteSentence("Set "+what+".", "Would set "+what+"."))
		},
	}
}

// roleArguments reads set-role's post ID and role.
func roleArguments(args []string) (int, string, error) {
	if len(args) != 2 {
		return 0, "", usageError("Name the post and its new role, such as `sitechorus set-role 98 adaptation`.")
	}
	id, err := postIDArg(args[:1])
	if err != nil {
		return 0, "", err
	}
	if _, ok := roleArgs[args[1]]; !ok {
		return 0, "", usageError(fmt.Sprintf("%q is not a role. Use translation, adaptation, market_only or none.", args[1]))
	}
	return id, args[1], nil
}

// roleWords name a role for people.
var roleWords = map[string]string{
	"original":    "original",
	"translation": "translation",
	"adaptation":  "adapted version",
	"market_only": "kept only in its own language",
}

// roleWord is a role for people: its words, or the role itself when the
// site sends one the CLI does not know.
func roleWord(role *string) string {
	if role == nil || *role == "" {
		return "-"
	}
	if words, ok := roleWords[*role]; ok {
		return words
	}
	return *role
}

// marketReasonWords say why a market language does not show a page.
var marketReasonWords = map[string]string{
	"type":     "its kind is not shown there",
	"left_out": "it was left out",
	"address":  "another page has its address",
	"empty":    "the archive lists nothing there yet",
}

// takenBy is the page or term that has a market page's address.
type takenBy struct {
	Kind    string `json:"kind"`
	ID      int    `json:"id"`
	Edition string `json:"edition"`
	Title   string `json:"title"`
}

// marketReason is why a market language does not show a page, in words:
// "another page has its address: "Impressum" (post 77)".
func marketReason(reason *string, by *takenBy) string {
	if reason == nil {
		return ""
	}
	words, ok := marketReasonWords[*reason]
	if !ok {
		words = *reason
	}
	if *reason == "address" && by != nil {
		words += fmt.Sprintf(": %q (%s %s)", by.Title, by.Kind, strconv.Itoa(by.ID))
	}
	return words
}

// leftOutWords say why a page is left untranslated in a language, for
// lists: "left out of the market", "kept only in German". own names the
// page's own language; "" says "its own language".
func leftOutWords(by *string, own string) string {
	if by == nil {
		return ""
	}
	switch *by {
	case "market":
		return "left out of the market"
	case "market_only":
		if own == "" {
			own = "its own language"
		}
		return "kept only in " + own
	case "item":
		return "left untranslated here"
	case "type":
		return "its kind is kept in its own language"
	}
	return *by
}

// marketStatus is a page's status in a language, with the market address
// of a market page and why a page is left untranslated.
func marketStatus(e translationEntry, own string) string {
	status := orDash(e.Status)
	switch {
	case e.Status == nil:
	case *e.Status == "market_page" && e.URL != nil:
		status += " at " + *e.URL
	case *e.Status == "left_untranslated" && e.LeftBy != nil && *e.LeftBy == "market" && e.MarketReason != nil && marketListWords[*e.MarketReason] != "":
		status += " (" + marketListWords[*e.MarketReason] + ")"
	case *e.Status == "left_untranslated" && e.LeftBy != nil:
		status += " (" + leftOutWords(e.LeftBy, own) + ")"
	}
	return status
}

// marketListWords say in a list why a language that shows market pages
// does not show a page, by its market_reason.
var marketListWords = map[string]string{
	"type":     "its kind is not shown in the market",
	"left_out": "left out of the market",
	"address":  "another page has its address in the market",
	"empty":    "its archive lists nothing in the market yet",
}

// renderEquivalents lists a post's equivalents: the post of each language
// that stands for it without being a version of it.
func renderEquivalents(w io.Writer, equivalents orderedEquivalents) {
	if len(equivalents) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Equivalents:")
	for _, eq := range equivalents {
		title := "(a post you may not read)"
		if eq.Title != nil {
			title = fmt.Sprintf("%q", titleOf(*eq.Title))
		}
		line := fmt.Sprintf("  %s: post %d %s", eq.Edition, eq.ID, title)
		if eq.Status != nil {
			line += ", " + *eq.Status
		}
		if eq.URL != nil {
			line += ", " + *eq.URL
		}
		fmt.Fprintln(w, line)
	}
}
