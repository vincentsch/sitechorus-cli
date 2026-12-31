package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// coverageRow is one row of GET /coverage.
type coverageRow struct {
	Edition          string `json:"edition"`
	Kind             string `json:"kind"`
	Type             string `json:"type"`
	Total            int    `json:"total"`
	UpToDate         int    `json:"up_to_date"`
	Outdated         int    `json:"outdated"`
	Missing          int    `json:"missing"`
	Draft            int    `json:"draft"`
	UnknownBaseline  int    `json:"unknown_baseline"`
	Conflicts        int    `json:"conflicts"`
	WordsToTranslate int    `json:"words_to_translate"`
	// MarketPages counts the pages a market language shows from its
	// fallback language; the column shows only when a row counts some.
	MarketPages int `json:"market_pages"`
}

// kindNames are the coverage kinds as people read them.
var kindNames = map[string]string{"post": "pages and posts", "term": "categories and tags"}

// coverageCounted is what the coverage rows count, as the site says it.
type coverageCounted struct {
	Sentence string `json:"sentence"`
}

func coverageCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "coverage [--by type] [--edition <edition>]",
		Short: "Show how much of the site is translated",
		Long: "Show how many originals are up to date, outdated, missing, drafts, not checked yet and waiting for a decision in each language, and how many words are left to translate. " +
			"Pages and posts are counted apart from categories and tags: each language has a row for each kind (KIND), and --by type has one row per post type and taxonomy instead. " +
			"Under the table, the site says in a sentence what the rows count: published originals of the types it names, without site parts such as templates and menus. " +
			"Adding a language's rows together loses the split. " +
			"A language that shows market pages, the pages of its fallback language at its own addresses, gets a MARKET PAGES column with their number; they add nothing to the words to translate. " +
			"Below, a second table counts the images per language besides the main one: those with a text in the main language (alt text, caption, title or description), and those of them whose texts have no counterpart in the language yet. " +
			"`sitechorus translate --kind media --edition <id> --status missing` fills them.\n\n" +
			"--json passes the site's answer through: {by, items, counted, media}, one item per language and kind (kind is post or term), counted with the post_types, the taxonomies and the sentence, and media with one {edition, images, missing} per language besides the main one (absent when the site's SiteChorus does not count images). " +
			"--edition keeps only that language's rows and images; the JSON keeps the site's shape with only those.",
		Examples: []string{
			"sitechorus coverage",
			"sitechorus coverage --by type --edition de",
			"sitechorus coverage --json",
		},
		Related:      []string{"sitechorus status", "sitechorus content list"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			if by, _ := cmd.Flags().GetString("by"); by != "edition" && by != "type" {
				return usageError("--by must be edition or type.")
			}
			if edition, _ := cmd.Flags().GetString("edition"); edition != "" {
				return checkEditionID(edition)
			}
			return nil
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("by", "edition", "One row per edition, or per edition and content type (type)")
			cmd.Flags().String("edition", "", "Only this language's rows")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			by, _ := cmd.Flags().GetString("by")
			edition, _ := cmd.Flags().GetString("edition")
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			resp, err := featureDo(ctx, client, featureCoverage, wpapi.Request{Method: http.MethodGet, Route: "/coverage", Query: []wpapi.Param{{Key: "by", Value: by}}})
			if err != nil {
				return err
			}
			model, err := wpapi.DecodeJSON(resp.Body)
			if err != nil {
				return err
			}
			report, _ := model.(map[string]any)
			items, _ := report["items"].([]any)
			if report == nil || (items == nil && report["items"] != nil) {
				return &wpapi.Error{Message: "The site's coverage answer has an unexpected shape.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
			}
			media, _ := report["media"].([]any)
			if edition != "" {
				kept := []any{}
				for _, item := range items {
					if row, _ := item.(map[string]any); row["edition"] == edition {
						kept = append(kept, item)
					}
				}
				report["items"] = kept
				if media != nil {
					keptMedia := []any{}
					for _, item := range media {
						if row, _ := item.(map[string]any); row["edition"] == edition {
							keptMedia = append(keptMedia, item)
						}
					}
					report["media"], media = keptMedia, keptMedia
				}
			}
			var rows []coverageRow
			data, _ := json.Marshal(report["items"])
			_ = json.Unmarshal(data, &rows)
			var counted coverageCounted
			data, _ = json.Marshal(report["counted"])
			_ = json.Unmarshal(data, &counted)
			meta := output.Meta{}
			setRequestIDs(&meta, client, resp)
			return writeResultWithMeta(f, report, meta, func(w io.Writer) {
				renderCoverage(w, rows, by == "type")
				if counted.Sentence != "" {
					fmt.Fprintln(w, counted.Sentence)
				}
				renderMediaCoverage(w, media)
			})
		},
	}
}

// addCoverageRow adds one GET /coverage row to an edition's total. The
// site sends one row per edition and kind (posts, then terms); status shows
// one row per edition with their counts added up, without kind and type.
func addCoverageRow(total, row map[string]any) map[string]any {
	if total == nil {
		total = map[string]any{}
	}
	for key, value := range row {
		switch v := value.(type) {
		case float64:
			sum, _ := total[key].(float64)
			total[key] = sum + v
		default:
			if key != "kind" && key != "type" {
				total[key] = v
			}
		}
	}
	return total
}

// kindName is a coverage row's kind as people read it, or "-" when the
// site sends none.
func kindName(kind string) string {
	if name, ok := kindNames[kind]; ok {
		return name
	}
	if kind == "" {
		return "-"
	}
	return kind
}

// renderCoverage prints the coverage rows: by language with a KIND column
// when the site sends the kind of each row, or by type with the TYPE
// column, which names each type already.
func renderCoverage(w io.Writer, rows []coverageRow, byType bool) {
	byKind, market := false, false
	for _, r := range rows {
		byKind = byKind || r.Kind != ""
		market = market || r.MarketPages > 0
	}
	columns := []string{"LANGUAGE"}
	switch {
	case byType:
		columns = append(columns, "TYPE")
	case byKind:
		columns = append(columns, "KIND")
	}
	first := len(columns)
	columns = append(columns, "UP TO DATE", "OUTDATED", "MISSING")
	if market {
		columns = append(columns, "MARKET PAGES")
	}
	columns = append(columns, "DRAFT", "NOT CHECKED YET", "NEEDS A DECISION", "WORDS TO TRANSLATE")
	table := output.Table{Columns: columns, Empty: "There is nothing to translate yet."}
	for _, r := range rows {
		row := []string{r.Edition}
		switch {
		case byType:
			row = append(row, r.Type)
		case byKind:
			row = append(row, kindName(r.Kind))
		}
		row = append(row, count(r.UpToDate), count(r.Outdated), count(r.Missing))
		if market {
			row = append(row, count(r.MarketPages))
		}
		row = append(row, count(r.Draft), count(r.UnknownBaseline), count(r.Conflicts), count(r.WordsToTranslate))
		table.Rows = append(table.Rows, row)
	}
	var numeric []int
	for c := first; c < len(columns); c++ {
		numeric = append(numeric, c)
	}
	rightAlign(&table, numeric...)
	output.RenderTable(w, table)
}

// renderMediaCoverage prints the images per language: those with texts in
// the main language and those that need texts in the language. Nothing is
// printed when the site counts no images.
func renderMediaCoverage(w io.Writer, media []any) {
	if len(media) == 0 {
		return
	}
	table := output.Table{Columns: []string{"LANGUAGE", "IMAGES", "NEED TEXTS"}}
	for _, raw := range media {
		row, _ := raw.(map[string]any)
		edition, _ := row["edition"].(string)
		table.Rows = append(table.Rows, []string{edition, jsonCount(row["images"]), jsonCount(row["missing"])})
	}
	rightAlign(&table, 1, 2)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Images with texts in the main language (alt text, caption, title or description):")
	output.RenderTable(w, table)
}

// jsonCount is a count from decoded JSON for a table, or "-" when the
// site sends none.
func jsonCount(v any) string {
	switch n := v.(type) {
	case float64:
		return count(int(n))
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return count(int(i))
		}
	}
	return "-"
}

// siteStatus is the --json result of status.
type siteStatus struct {
	CLI struct {
		Version string `json:"version"`
	} `json:"cli"`
	Site struct {
		Name          string  `json:"name"`
		URL           string  `json:"url"`
		PluginVersion string  `json:"plugin_version"`
		Guide         *string `json:"guide"`
	} `json:"site"`
	Login struct {
		User             string   `json:"user"`
		Scopes           []string `json:"scopes"`
		Profile          *string  `json:"profile"`
		CredentialSource string   `json:"credential_source"`
	} `json:"login"`
	CoverageAvailable bool `json:"coverage_available"`
	// CoverageCounted is what the coverage counts, as GET /coverage says
	// it (counted); nil when the site sends none.
	CoverageCounted any              `json:"coverage_counted"`
	Editions        []map[string]any `json:"editions"`
	// Attention is the site's Needs attention list as GET /status sends
	// it, or nil when the site's SiteChorus has no GET /status or the
	// login may not read it; AttentionNote then says which, for people.
	Attention     any    `json:"attention"`
	AttentionNote string `json:"-"`
}

func statusCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "status",
		Short: "Show where the site stands",
		Long: "Show where you stand in one call: the version of sitechorus, the site (name, address, SiteChorus version, the address of its guide), who you are logged in as with which permissions and through which saved site, and one row per language with its state, address, update rule, content policy and coverage: up to date, outdated, missing, drafts and words to translate. " +
			"Hidden languages appear when your login may see them. It exits 3 when there is no login.\n\n" +
			"On a site whose SiteChorus has no coverage yet, status still works: it lists the languages without counts, says \"Coverage needs a newer SiteChorus.\" and exits 0.\n\n" +
			"Pages and posts are counted apart from categories and tags: a language has a line for each kind (KIND), and the site's sentence under the table says what is counted. " +
			"Under it, each language where new pages and posts are translated by themselves says so in the site's sentence, and each language with images that need texts says how many. " +
			"Then comes what needs a person, under \"Needs attention:\", one sentence per row of the site's list: runs with failed items, decisions, languages whose notes changed since their pages were translated and more. " +
			"Nothing is printed when the list is empty. When the site's SiteChorus cannot show the list yet, or the login may not read it, status says so in one line and answers the rest.\n\n" +
			"--json prints this stable shape:\n\n" +
			"  {\n" +
			"    \"cli\": {\"version\"},\n" +
			"    \"site\": {\"name\", \"url\", \"plugin_version\", \"guide\"},\n" +
			"    \"login\": {\"user\", \"scopes\": [...], \"profile\", \"credential_source\"},\n" +
			"    \"coverage_available\": true,\n" +
			"    \"coverage_counted\": {\"post_types\", \"taxonomies\", \"sentence\"},\n" +
			"    \"editions\": [{...the discovery document's edition fields..., \"update_rule\", \"update_rule_text\",\n" +
			"      \"content_policy\", \"content_policy_text\", \"auto_translate_new\": {\"on\", \"source\", \"by\", \"since\", \"sentence\"},\n" +
			"      \"images_missing\",\n" +
			"      \"coverage\": {...the counts added up over pages, posts, categories and tags..., \"posts\": {...}, \"terms\": {...}}}],\n" +
			"    \"attention\": [{\"kind\", \"sentence\", \"object\", \"edition\", \"action\", \"secondary\"}]\n" +
			"  }\n\n" +
			"An edition's coverage holds its counts added up over both kinds, and posts and terms: the site's coverage row for pages and posts and the one for categories and tags, or null when the site sends none. " +
			"Adding them up loses the split, so tell people about pages and posts apart from categories and tags. " +
			"coverage_counted is what the coverage counts, as the site's coverage says it (counted), or null when the site sends none.\n\n" +
			"site.guide is the address of the site's guide (`sitechorus guide` prints it), or null when the site's SiteChorus has none. " +
			"login.profile is the saved site's name, the one --site takes; it is null when the site is named only by its address, as with SITECHORUS_SITE_URL and SITECHORUS_TOKEN. " +
			"login.credential_source is stored for a saved login and environment for the token in SITECHORUS_TOKEN. " +
			"update_rule is what happens when a translation source updates a page in that language (publish, draft or flag_only), and update_rule_text says it in a sentence; update_rule_text is null when the site's SiteChorus does not send it. " +
			"content_policy is what the language's pages show where a page, post, category or tag has no version in it (such as hide or fallback), and content_policy_text says it in a sentence; content_policy_text is null when the site's SiteChorus does not send it. " +
			"auto_translate_new says whether new pages and posts of the main language are translated into the language by themselves a few minutes after they are published, as GET /editions sends it (null when the site's SiteChorus does not send it); no command turns it on or off, the person does that on the language's page in WordPress. " +
			"images_missing counts the images whose texts in the main language (alt text, caption, title or description) have no counterpart in the language, from the media list of the site's coverage; it is null for the main language and when the site sends no images. " +
			"`sitechorus seo images` checks only alt texts and image versions of the images a language's pages show, so its counts can differ.\n\n" +
			"attention is the site's Needs attention list as it sends it: kind (such as outdated, decision, run_failed_items or notes_changed), sentence, object, edition, action and, where there is one, secondary. " +
			"It is [] when nothing needs attention and null when the site's SiteChorus cannot show the list or the login may not read it. " +
			"Follow a row's action only when the person asks for it, and dismiss a row (sitechorus jobs dismiss, sitechorus editions dismiss-offer) only when the person says so.\n\n" +
			"Without coverage, coverage_available is false, coverage_counted is null and each edition's coverage is null.",
		Examples:     []string{"sitechorus status", "sitechorus status --json"},
		Related:      []string{"sitechorus guide", "sitechorus coverage", "sitechorus whoami"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			disc, discBody, err := client.DiscoveryWithLogin(ctx)
			if err != nil {
				return err
			}
			resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: "/me"})
			if err != nil {
				return err
			}
			var me meAnswer
			_ = json.Unmarshal(resp.Body, &me)
			login, _ := f.Credential().Extra.(siteLogin)
			result := siteStatus{CoverageAvailable: true}
			result.CLI.Version = d.about().Version
			result.Site.Name, result.Site.URL, result.Site.PluginVersion = disc.Name, disc.URL, disc.PluginVersion
			result.Site.Guide = optional(disc.API.Guide)
			result.Login.User, result.Login.Scopes = me.DisplayName, me.Authentication.Scopes
			result.Login.Profile, result.Login.CredentialSource = optional(login.Profile), login.Source
			if result.Login.Scopes == nil {
				result.Login.Scopes = []string{}
			}
			rules, err := editionRules(ctx, client)
			if err != nil {
				return err
			}
			rows := map[string]map[string]any{}
			kinds := map[string]map[string]any{}
			// images holds the images that need texts per language; nil
			// when the site's coverage sends no media list.
			var images map[string]any
			var e *wpapi.Error
			// A site whose discovery switches coverage off is not asked.
			if on, known := disc.Feature(featureCoverage.flag); known && !on {
				err = featureUnavailable(disc.PluginVersion, featureCoverage, "")
			} else {
				resp, err = client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: "/coverage", Query: []wpapi.Param{{Key: "by", Value: "edition"}}})
			}
			switch {
			case errors.As(err, &e) && e.Code == wpapi.CodeFeatureUnavailable:
				result.CoverageAvailable = false
			case err == nil:
				var report struct {
					Items   []map[string]any `json:"items"`
					Counted map[string]any   `json:"counted"`
					Media   []struct {
						Edition string `json:"edition"`
						Missing any    `json:"missing"`
					} `json:"media"`
				}
				_ = json.Unmarshal(resp.Body, &report)
				if report.Media != nil {
					images = map[string]any{}
					for _, m := range report.Media {
						images[m.Edition] = m.Missing
					}
				}
				for _, row := range report.Items {
					id, ok := row["edition"].(string)
					if !ok {
						continue
					}
					rows[id] = addCoverageRow(rows[id], row)
					if kinds[id] == nil {
						kinds[id] = map[string]any{"posts": nil, "terms": nil}
					}
					switch row["kind"] {
					case "post":
						kinds[id]["posts"] = row
					case "term":
						kinds[id]["terms"] = row
					}
				}
				if report.Counted != nil {
					result.CoverageCounted = report.Counted
				}
			case errors.As(featureError(ctx, client, featureCoverage, err), &e) && e.Code == wpapi.CodeFeatureUnavailable:
				result.CoverageAvailable = false
			default:
				return err
			}
			result.Attention, result.AttentionNote, err = readAttention(ctx, client)
			if err != nil {
				return err
			}
			var listed struct {
				Editions []map[string]any `json:"editions"`
			}
			_ = json.Unmarshal(discBody, &listed)
			result.Editions = []map[string]any{}
			for _, edition := range listed.Editions {
				id, _ := edition["id"].(string)
				rule := rules[id]
				edition["update_rule"], edition["update_rule_text"] = optional(rule.UpdateRule), optional(rule.UpdateRuleText)
				edition["content_policy"], edition["content_policy_text"] = optional(rule.ContentPolicy), optional(rule.ContentPolicyText)
				edition["auto_translate_new"], edition["images_missing"] = rule.AutoTranslateNew, images[id]
				if row, ok := rows[id]; ok {
					row["posts"], row["terms"] = kinds[id]["posts"], kinds[id]["terms"]
					edition["coverage"] = row
				} else {
					edition["coverage"] = nil
				}
				result.Editions = append(result.Editions, edition)
			}
			data, _ := json.Marshal(result)
			model, err := wpapi.DecodeJSON(data)
			if err != nil {
				return err
			}
			meta := output.Meta{}
			setRequestIDs(&meta, client, nil)
			return writeResultWithMeta(f, model, meta, func(w io.Writer) { renderStatus(w, result, disc) })
		},
	}
}

// editionRule is an edition's update rule, content policy and automatic
// translation of new pages and posts as GET /editions reports them.
type editionRule struct {
	ID                string `json:"id"`
	UpdateRule        string `json:"update_rule"`
	UpdateRuleText    string `json:"update_rule_text"`
	ContentPolicy     string `json:"content_policy"`
	ContentPolicyText string `json:"content_policy_text"`
	// AutoTranslateNew is the site's auto_translate_new as it sends it,
	// or nil when its SiteChorus sends none.
	AutoTranslateNew any `json:"auto_translate_new"`
}

// autoTranslateSentence is the sentence of a language's automatic
// translation of new pages and posts while it is on, or "".
func autoTranslateSentence(auto any) string {
	m, _ := auto.(map[string]any)
	if on, _ := m["on"].(bool); !on {
		return ""
	}
	sentence, _ := m["sentence"].(string)
	return sentence
}

// readAttention reads the site's Needs attention list from GET /status.
// When the site's SiteChorus has no GET /status, or the login may not read
// it, the list is nil and the note says why in one line; other errors stop
// the caller.
func readAttention(ctx context.Context, client *wpapi.Client) (any, string, error) {
	resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: "/status"})
	var e *wpapi.Error
	switch {
	case err == nil:
	case errors.As(featureError(ctx, client, featureAttention, err), &e) && e.Code == wpapi.CodeFeatureUnavailable:
		return nil, "Needs attention: this site's SiteChorus cannot show it yet.", nil
	case errors.As(err, &e) && e.Exit == rungrad.ExitForbidden:
		return nil, "Needs attention: this login may not read it.", nil
	default:
		return nil, "", err
	}
	model, err := wpapi.DecodeJSON(resp.Body)
	if err != nil {
		return nil, "", err
	}
	report, _ := model.(map[string]any)
	rows, _ := report["attention"].([]any)
	if rows == nil {
		rows = []any{}
	}
	return rows, "", nil
}

// editionRules reads every edition's update rule, content policy and
// automatic translation. Discovery does not carry them.
func editionRules(ctx context.Context, client *wpapi.Client) (map[string]editionRule, error) {
	list, err := client.All(ctx, wpapi.Request{Method: http.MethodGet, Route: "/editions", Query: []wpapi.Param{{Key: "limit", Value: strconv.Itoa(wpapi.MaxLimit)}}})
	if err != nil {
		return nil, err
	}
	rules := map[string]editionRule{}
	for _, item := range list.Items {
		var r editionRule
		if json.Unmarshal(item, &r) == nil && r.ID != "" {
			rules[r.ID] = r
		}
	}
	return rules, nil
}

// statusCoverage is an edition's coverage in status: the counts added up,
// and the site's rows of each kind.
type statusCoverage struct {
	coverageRow
	Posts *coverageRow `json:"posts"`
	Terms *coverageRow `json:"terms"`
}

func renderStatus(w io.Writer, s siteStatus, disc *wpapi.Discovery) {
	site := s.Site.URL
	if s.Site.Name != "" {
		site = fmt.Sprintf("%s (%s)", s.Site.Name, s.Site.URL)
	}
	fmt.Fprintf(w, "%s · SiteChorus %s · logged in as %s (%s)\n", site, s.Site.PluginVersion, s.Login.User, strings.Join(s.Login.Scopes, ", "))
	coverage := map[string]statusCoverage{}
	byKind := false
	for _, edition := range s.Editions {
		if edition["coverage"] == nil {
			continue
		}
		var c statusCoverage
		data, _ := json.Marshal(edition["coverage"])
		_ = json.Unmarshal(data, &c)
		id, _ := edition["id"].(string)
		coverage[id] = c
		byKind = byKind || c.Posts != nil || c.Terms != nil
	}
	columns := []string{"LANGUAGE", "STATE", "ADDRESS"}
	if s.CoverageAvailable && byKind {
		columns = append(columns, "KIND")
	}
	first := len(columns)
	if s.CoverageAvailable {
		columns = append(columns, "UP TO DATE", "OUTDATED", "MISSING", "DRAFT", "NOT CHECKED YET", "WORDS TO TRANSLATE")
	}
	table := output.Table{Columns: columns, Empty: "The site has no languages yet."}
	counts := func(c coverageRow) []string {
		return []string{count(c.UpToDate), count(c.Outdated), count(c.Missing), count(c.Draft), count(c.UnknownBaseline), count(c.WordsToTranslate)}
	}
	for _, e := range disc.Editions {
		label := e.ID
		if e.Main {
			label += " (main)"
		}
		row := []string{label, e.State, addressOf(s.Site.URL, e.URL)}
		c := coverage[e.ID]
		switch {
		case !s.CoverageAvailable:
		// The main language holds the originals: it has no translations
		// to count, so its line shows dashes, as coverage does.
		case e.Main || !byKind:
			if e.Main {
				c = statusCoverage{}
			}
			if byKind {
				row = append(row, "")
			}
			row = append(row, counts(c.coverageRow)...)
		default:
			// Pages and posts, and categories and tags on a line of their
			// own when the site sends them, so they are never added up.
			lines := 0
			for _, kind := range []*coverageRow{c.Posts, c.Terms} {
				if kind == nil {
					continue
				}
				if lines > 0 {
					table.Rows = append(table.Rows, row)
					row = []string{"", "", ""}
				}
				row = append(row, kindName(kind.Kind))
				row = append(row, counts(*kind)...)
				lines++
			}
			if lines == 0 {
				row = append(row, "-")
				row = append(row, counts(c.coverageRow)...)
			}
		}
		table.Rows = append(table.Rows, row)
	}
	if s.CoverageAvailable {
		var numeric []int
		for c := first; c < len(columns); c++ {
			numeric = append(numeric, c)
		}
		rightAlign(&table, numeric...)
	}
	output.RenderTable(w, table)
	if !s.CoverageAvailable {
		fmt.Fprintln(w, "Coverage needs a newer SiteChorus.")
	}
	if counted, ok := s.CoverageCounted.(map[string]any); ok {
		if sentence, _ := counted["sentence"].(string); sentence != "" {
			fmt.Fprintln(w, sentence)
		}
	}
	for _, edition := range s.Editions {
		if sentence := autoTranslateSentence(edition["auto_translate_new"]); sentence != "" {
			fmt.Fprintln(w, sentence)
		}
		if n, _ := edition["images_missing"].(float64); n > 0 {
			name, _ := edition["name"].(string)
			if name == "" {
				name, _ = edition["id"].(string)
			}
			fmt.Fprintf(w, "%s %s texts in %s.\n", counted(int(n), "image"), map[bool]string{true: "needs", false: "need"}[n == 1], name)
		}
	}
	renderNeedsAttention(w, s.Attention)
	if s.AttentionNote != "" {
		fmt.Fprintln(w, s.AttentionNote)
	}
	if s.Login.Profile != nil {
		fmt.Fprintf(w, "sitechorus %s · saved site %s\n", s.CLI.Version, *s.Login.Profile)
	} else {
		fmt.Fprintf(w, "sitechorus %s · the site is not saved; it is named by its address\n", s.CLI.Version)
	}
}

// renderNeedsAttention prints the site's Needs attention list, one
// sentence per row under a heading, or nothing when the list is empty.
func renderNeedsAttention(w io.Writer, attention any) {
	rows, _ := attention.([]any)
	var lines []string
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		if sentence, _ := row["sentence"].(string); sentence != "" {
			lines = append(lines, sentence)
		}
	}
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(w, "Needs attention:")
	for _, line := range lines {
		fmt.Fprintln(w, "  "+line)
	}
}

// addressOf is an edition's address relative to the site, such as /en/,
// or the full address when it is on another host.
func addressOf(site, address string) string {
	s, err1 := url.Parse(site)
	a, err2 := url.Parse(address)
	if err1 != nil || err2 != nil || !strings.EqualFold(s.Host, a.Host) {
		return address
	}
	path := strings.TrimPrefix(a.Path, strings.TrimRight(s.Path, "/"))
	if path == "" {
		path = "/"
	}
	return path
}
