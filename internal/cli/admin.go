package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

func equivalentsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "equivalents",
		Short: "Set which post stands for a page in another language",
		Long: "A page can have an equivalent in another language: a post written for that language that stands for it there without being a version of it, " +
			"such as an Austrian imprint for the German one. The language switcher leads to it where the page has neither a version nor a market page in that language; the language links for search engines never name it. " +
			"`sitechorus content show <id>` lists a post's equivalents with their titles.",
		Examples: []string{"sitechorus equivalents set 41 de-at=123 --dry-run", "sitechorus equivalents set 41 de-at=none --dry-run"},
		Related:  []string{"sitechorus content show"},
	}
	cmd.AddCommand(withIdempotencyKey(equivalentsSetCommand(d)))
	return cmd
}

// equivalentsBody reads equivalents set's arguments: the post ID, then
// <language>=<post id|none> pairs; none removes the equivalent, as null.
func equivalentsBody(args []string) (int, map[string]any, error) {
	if len(args) < 2 {
		return 0, nil, usageError("Name the post and at least one equivalent, such as `sitechorus equivalents set 41 de-at=123`.")
	}
	id, err := postIDArg(args[:1])
	if err != nil {
		return 0, nil, err
	}
	body := map[string]any{}
	for _, raw := range args[1:] {
		edition, post, ok := strings.Cut(raw, "=")
		if !ok {
			return 0, nil, usageError(fmt.Sprintf("%q needs the form <language>=<post id>, such as de-at=123, or <language>=none to remove the equivalent.", raw))
		}
		if err := checkEditionID(edition); err != nil {
			return 0, nil, err
		}
		if _, dup := body[edition]; dup {
			return 0, nil, usageError(fmt.Sprintf("The language %s is given more than once.", edition))
		}
		if post == "none" {
			body[edition] = nil
			continue
		}
		n, convErr := strconv.Atoi(post)
		if convErr != nil || n < 1 {
			return 0, nil, usageError(fmt.Sprintf("%q needs the form <language>=<post id>, such as de-at=123, or <language>=none to remove the equivalent.", raw))
		}
		body[edition] = n
	}
	return id, body, nil
}

// equivalentsSet is the answer of PUT /content/{kind}/{id}/equivalents.
type equivalentsSet struct {
	DryRun     bool `json:"dry_run"`
	LinkedBack []struct {
		Object struct {
			Kind string `json:"kind"`
			ID   int    `json:"id"`
		} `json:"object"`
		Edition string `json:"edition"`
	} `json:"linked_back"`
}

func equivalentsSetCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "set <id> <language>=<post id|none>...",
		Short: "Set the equivalents of a post",
		Long: "Set, for each named language, the post that stands for this post there; <language>=none removes the equivalent. Languages you do not name stay as they are. " +
			"An equivalent is a post written in that language, not a version of this post. " +
			"A post that has no equivalent in this post's language gets this post as its own, so the two lead to each other.\n\n" +
			"--dry-run prints the site's sentences and changes nothing; the real call prints what it did, with the posts that now lead back. " +
			"--json prints the site's answer: {action, dry_run, changed, object, equivalents, linked_back, summary}. A post or language that does not exist exits 5.",
		Examples:     []string{"sitechorus equivalents set 41 de-at=123", "sitechorus equivalents set 41 de-at=123 de-ch=124 --dry-run", "sitechorus equivalents set 41 de-at=none --dry-run"},
		Related:      []string{"sitechorus content show"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, _, err := equivalentsBody(args)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, body, _ := equivalentsBody(args)
			var pairs []string
			for edition, post := range body {
				if post == nil {
					pairs = append(pairs, edition+": none")
					continue
				}
				pairs = append(pairs, fmt.Sprintf("%s: post %v", edition, post))
			}
			sort.Strings(pairs)
			what := fmt.Sprintf("the equivalents of post %d (%s)", id, strings.Join(pairs, ", "))
			req := wpapi.Request{Method: http.MethodPut, Route: contentRoute("post", id) + "/equivalents", Body: mustJSON(body)}
			own := sentence("Set "+what+".", "Would set "+what+".")
			return featureWrite(f, cmd, d, featureEquivalents, req, func(body []byte, dryRun bool) func(io.Writer) {
				return func(w io.Writer) {
					if writeSaid(w, summaryOf(body)) {
						return
					}
					own(body, dryRun)(w)
					var r equivalentsSet
					if json.Unmarshal(body, &r) == nil {
						for _, back := range r.LinkedBack {
							fmt.Fprintf(w, "%s %d now has post %d as its equivalent.\n", capitalize(back.Object.Kind), back.Object.ID, id)
						}
					}
				}
			})
		},
	}
}

func seoCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "seo",
		Short: "Check what search engines see of each language",
		Long: "Check the site's languages as search engines see them: what they may get wrong, from the site's last check (check), and a new check now (check-again), " +
			"where the links in a language's pages lead (links), which images of a language's pages lack an alt text or an image version in it (images), " +
			"and which titles several of a language's pages share (titles).",
		Examples: []string{"sitechorus seo check", "sitechorus seo check-again --wait", "sitechorus seo links --edition de", "sitechorus seo images --edition de", "sitechorus seo titles --edition de"},
		Related:  []string{"sitechorus status", "sitechorus media"},
	}
	cmd.AddCommand(seoCheckCommand(d), withIdempotencyKey(seoCheckAgainCommand(d)), seoLinksCommand(d), seoImagesCommand(d), seoTitlesCommand(d))
	return cmd
}

// seoLinks is GET /seo/links: where the links to the site's own pages in
// a language's published pages and posts lead.
type seoLinks struct {
	Edition        string `json:"edition"`
	Links          int    `json:"links"`
	OwnLanguage    int    `json:"own_language"`
	Mapped         int    `json:"mapped"`
	OtherLanguage  int    `json:"other_language"`
	OtherAddresses int    `json:"other_addresses"`
	NotChecked     int    `json:"not_checked"`
	Sentence       string `json:"sentence"`
	// Index says whether the link index behind the counts is complete;
	// while it is building, the counts are too low, also when they are 0.
	Index *struct {
		State string `json:"state"`
	} `json:"index"`
}

func seoLinksCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "links --edition <edition>",
		Short: "Show where the links in a language's pages lead",
		Long: "Count the links to pages of this site in a language's published pages and posts (their content, excerpts and translated custom fields), and where they lead: " +
			"to pages in the language itself, to pages in another language that have a version in it, to pages without such a version, to other addresses of the site (such as archives or files), and links not checked yet. " +
			"A link to a page that has a version in the language leads its visitors to that version when the page is served; the stored text keeps the address as it was written. " +
			"So the parts you fetch and send keep the original's addresses: never change a link in a translation to point to a translated page.\n\n" +
			"It only reads; nothing changes. --json prints the site's answer: {edition, links, own_language, mapped, other_language, other_addresses, not_checked, sentence}. " +
			"A language that does not exist exits 5.",
		Examples:     []string{"sitechorus seo links --edition de", "sitechorus seo links --edition de --json"},
		Related:      []string{"sitechorus seo images", "sitechorus seo check"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := requiredEdition(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language whose pages are checked (required)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			edition, _ := cmd.Flags().GetString("edition")
			req := wpapi.Request{Method: http.MethodGet, Route: "/seo/links", Query: []wpapi.Param{{Key: "edition", Value: edition}}}
			return featureRead(f, cmd, d, featureLinks, req, func(body []byte) func(io.Writer) {
				return humanOf(body, renderSEOLinks)
			})
		},
	}
}

// renderSEOLinks shows the link counts and the site's sentence. While the
// index is still being built, the sentence comes first and says so, and
// the counts are only those found so far.
func renderSEOLinks(w io.Writer, l seoLinks) {
	building := l.Index != nil && l.Index.State == "building"
	if building && l.Sentence != "" {
		fmt.Fprintln(w, l.Sentence)
	}
	column := "COUNT"
	if building {
		column = "FOUND SO FAR"
	}
	table := output.Table{Columns: []string{"LINKS", column}, Rows: [][]string{
		{"In all", count(l.Links)},
		{"To pages in this language", count(l.OwnLanguage)},
		{"To pages with a version in it", count(l.Mapped)},
		{"To pages without a version in it", count(l.OtherLanguage)},
		{"To other addresses", count(l.OtherAddresses)},
		{"Not checked yet", count(l.NotChecked)},
	}}
	rightAlign(&table, 1)
	output.RenderTable(w, table)
	if !building && l.Sentence != "" {
		fmt.Fprintln(w, l.Sentence)
	}
}

// seoImage is one image of GET /seo/images with something missing.
type seoImage struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	Alt            string `json:"alt"`
	Version        *int   `json:"version"`
	VersionMissing bool   `json:"version_missing"`
}

// seoImages is one page of GET /seo/images, or every page with --all.
type seoImages struct {
	listPage[seoImage]
	Edition        string `json:"edition"`
	Images         int    `json:"images"`
	AltMissing     int    `json:"alt_missing"`
	VersionMissing int    `json:"version_missing"`
	Sentence       string `json:"sentence"`
}

// altStates name an image's alt text in a language for people.
var altStates = map[string]string{
	"translated":    "in this language",
	"main_language": "only in the main language",
	"none":          "none",
}

func seoImagesCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "images --edition <edition> [--limit <n>] [--cursor <cursor>] [--all]",
		Short: "List the images of a language's pages that lack an alt text or a version",
		Long: "Check the images a language's own published pages and posts show: which have no alt text in the language, and which have an image version in another language but not in this one. " +
			"It counts every image, and lists only the images with something missing, by ID: the state of the alt text (in this language, only in the main language, or none) and of the version. " +
			"SiteChorus cannot see words inside an image, so a missing version is the gap it can name; whether an image needs one is the person's call.\n\n" +
			"It checks alt texts and versions only, so its counts can differ from the images that need texts in `sitechorus status` and `sitechorus coverage`, which count every text of an image (alt text, caption, title and description). " +
			"Fill missing texts with `sitechorus translate --kind media`, and set a version with `sitechorus media set-version`.\n\n" +
			"It only reads; nothing changes. --json keeps the site's shape: {edition, images, alt_missing, version_missing, sentence, items: [{id, title, alt, version, version_missing}], next_cursor}. " +
			"--all reads every page, joins their items, keeps the counts and the sentence, and ends with next_cursor null. A language that does not exist exits 5.",
		Examples: []string{
			"sitechorus seo images --edition de",
			"sitechorus seo images --edition de --all --json",
		},
		Related:      []string{"sitechorus seo links", "sitechorus media versions", "sitechorus translate"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := requiredEdition(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language whose pages are checked (required)")
			addPagingFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			edition, _ := cmd.Flags().GetString("edition")
			req, err := listRequest(cmd, "/seo/images", []wpapi.Param{{Key: "edition", Value: edition}})
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if all, _ := cmd.Flags().GetBool("all"); all {
				list, err := client.All(ctx, req)
				if err != nil {
					return featureError(ctx, client, featureImages, err)
				}
				return writeList(f, client, list, humanOf(mustJSON(list), renderSEOImages))
			}
			resp, err := featureDo(ctx, client, featureImages, req)
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, false, humanOf(resp.Body, renderSEOImages))
		},
	}
}

// renderSEOImages shows the site's sentence and a table of the images
// with something missing.
func renderSEOImages(w io.Writer, page seoImages) {
	if page.Sentence != "" {
		fmt.Fprintln(w, page.Sentence)
	}
	if len(page.Items) == 0 {
		return
	}
	table := output.Table{Columns: []string{"ID", "TITLE", "ALT TEXT", "VERSION"}}
	for _, img := range page.Items {
		alt, ok := altStates[img.Alt]
		if !ok {
			alt = img.Alt
		}
		version := "-"
		switch {
		case img.Version != nil:
			version = fmt.Sprintf("image %d", *img.Version)
		case img.VersionMissing:
			version = "missing: other languages have one"
		}
		table.Rows = append(table.Rows, []string{strconv.Itoa(img.ID), img.Title, alt, version})
	}
	output.RenderTable(w, table)
}

// seoTitlePage is one page that uses a shared title, with the original of
// its translation group; Original is nil for a page that is an original
// itself or has none. The original's title is nil when the reader may
// not see that original.
type seoTitlePage struct {
	ID       int    `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Original *struct {
		ID    int     `json:"id"`
		Title *string `json:"title"`
	} `json:"original"`
}

// seoTitle is one title that more than one page of a language uses.
type seoTitle struct {
	Title           string         `json:"title"`
	OriginalsDiffer bool           `json:"originals_differ"`
	Pages           []seoTitlePage `json:"pages"`
}

// seoTitles is one page of GET /seo/titles, or every page with --all.
type seoTitles struct {
	listPage[seoTitle]
	Edition  string `json:"edition"`
	Titles   int    `json:"titles"`
	Pages    int    `json:"pages"`
	Sentence string `json:"sentence"`
}

func seoTitlesCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "titles --edition <edition> [--limit <n>] [--cursor <cursor>] [--all]",
		Short: "List the titles several of a language's pages share",
		Long: "Find the titles that more than one of a language's own published pages and posts use: for the main language its originals, for the others their translations and the posts written in them. " +
			"Search engines may take such pages for duplicates. Titles are compared trimmed and, on WordPress's usual database settings, without regard to case. " +
			"Each title shows how many pages use it and whether the originals differ: yes when at least two of its pages come from originals with different titles, so a translation lost a difference. " +
			"Under each title come its pages, by ID and type, with the title of their original, or no original for a page that is an original itself or has none. " +
			"An original the login may not read keeps its ID and has no title (null in --json); it shows as (from an original you may not read).\n\n" +
			"It only reads; nothing changes. Change a title by translating the page again or editing it in WordPress. " +
			"--json keeps the site's shape: {edition, titles, pages, sentence, items: [{title, originals_differ, pages: [{id, type, title, url, original}]}], next_cursor}. " +
			"--all reads every page, joins their items, keeps the counts and the sentence, and ends with next_cursor null. A language that does not exist exits 5.",
		Examples: []string{
			"sitechorus seo titles --edition de",
			"sitechorus seo titles --edition de --all --json",
		},
		Related:      []string{"sitechorus seo check", "sitechorus content show"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := requiredEdition(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The language whose pages are compared (required)")
			addPagingFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			edition, _ := cmd.Flags().GetString("edition")
			req, err := listRequest(cmd, "/seo/titles", []wpapi.Param{{Key: "edition", Value: edition}})
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if all, _ := cmd.Flags().GetBool("all"); all {
				list, err := client.All(ctx, req)
				if err != nil {
					return featureError(ctx, client, featureTitles, err)
				}
				return writeList(f, client, list, humanOf(mustJSON(list), renderSEOTitles))
			}
			resp, err := featureDo(ctx, client, featureTitles, req)
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, false, humanOf(resp.Body, renderSEOTitles))
		},
	}
}

// renderSEOTitles shows the site's sentence, then each shared title with
// how many pages use it and whether their originals differ, and under it
// its pages with their originals.
func renderSEOTitles(w io.Writer, page seoTitles) {
	if page.Sentence != "" {
		fmt.Fprintln(w, page.Sentence)
	}
	if len(page.Items) == 0 {
		return
	}
	titleWidth, countWidth, idWidth, typeWidth := len("TITLE"), len("PAGES"), 0, 0
	for _, t := range page.Items {
		titleWidth = max(titleWidth, utf8.RuneCountInString(t.Title))
		countWidth = max(countWidth, len(strconv.Itoa(len(t.Pages))))
		for _, p := range t.Pages {
			idWidth = max(idWidth, len(strconv.Itoa(p.ID)))
			typeWidth = max(typeWidth, utf8.RuneCountInString(p.Type))
		}
	}
	fmt.Fprintf(w, "%-*s  %-*s  %s\n", titleWidth, "TITLE", countWidth, "PAGES", "ORIGINALS DIFFER")
	for _, t := range page.Items {
		differ := "no"
		if t.OriginalsDiffer {
			differ = "yes"
		}
		fmt.Fprintf(w, "%-*s  %-*d  %s\n", titleWidth, t.Title, countWidth, len(t.Pages), differ)
		for _, p := range t.Pages {
			original := "no original"
			switch {
			case p.Original != nil && p.Original.Title == nil:
				original = "(from an original you may not read)"
			case p.Original != nil:
				original = `original: "` + *p.Original.Title + `"`
			}
			fmt.Fprintf(w, "  %-*d  %-*s  %s\n", idWidth, p.ID, typeWidth, p.Type, original)
		}
	}
}

// seoFindingItem is one page, term or image a finding names.
type seoFindingItem struct {
	Kind  string `json:"kind"`
	ID    int    `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

// seoFinding is one finding of GET /seo/check.
type seoFinding struct {
	Severity string           `json:"severity"`
	Edition  *string          `json:"edition"`
	Message  string           `json:"message"`
	Items    []seoFindingItem `json:"items"`
	NextStep *wpapi.NextStep  `json:"next_step"`
}

// seoCheckView is the SEO check as GET /seo/check answers it, and as
// POST /seo/check reports it: whether one is queued or running, and the
// last finished result.
type seoCheckView struct {
	Changed  bool   `json:"changed"`
	Status   string `json:"status"`
	Sentence string `json:"sentence"`
	Progress *struct {
		Done  int `json:"done"`
		Total int `json:"total"`
	} `json:"progress"`
	Findings *[]seoFinding   `json:"findings"`
	NextStep *wpapi.NextStep `json:"next_step"`
}

// seoKinds are the severities of findings in the words of the plugin's
// screen.
var seoKinds = map[string]string{"error": "A problem", "warning": "Worth a look", "notice": "Good to know"}

// codeSEOCheckFailed marks a followed SEO check that ended without a new
// result: it stopped before it was done, or has any other status that is
// neither done nor at work.
const codeSEOCheckFailed = "cli_seo_check_failed"

// codeSEOCheckIncomplete marks a followed SEO check that did not finish
// while sitechorus waited: the timeout passed, or Ctrl-C ended the
// waiting. The check keeps running on the site.
const codeSEOCheckIncomplete = "cli_seo_check_incomplete"

const seoCheckHelp = "Each finding has a kind, in the words of the site's screen: a problem (search engines get something wrong now), worth a look (they likely do, or a part of the site is left out) or good to know (often on purpose, such as a language that is still hidden). " +
	"It names its language, or the whole site, says what was found, lists the pages, terms or images it is about (at most 20), and gives one next step: a sitechorus command, a command for the server's command line (On the server: wp …) or a page in wp-admin (In wp-admin: <address>)."

func seoCheckCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "check",
		Short: "Show what search engines may get wrong",
		Long: "Show the site's last SEO check: what search engines may get wrong about its languages, from what SiteChorus, WordPress and the active SEO plugin store. " +
			"It prints the site's sentence first, such as \"Checked today at 09:14: 2 problems, 3 to look at.\", then each finding with its next step. " +
			"Before the first check it prints only \"SiteChorus has not checked this site yet.\", which does not mean that nothing is wrong. " +
			"While a check is queued or running, and after one stopped before it was done, it shows the findings of the check before.\n\n" +
			seoCheckHelp + "\n\n" +
			"It only reads; nothing changes, and no check starts. The site checks once a day by itself; `sitechorus seo check-again` starts a check now, such as after a repair, and --wait follows it. " +
			"--json prints the site's answer: {status, checked_at, started_at, progress, sentence, counts, findings, next_step}; findings is null before the first check.",
		Examples:     []string{"sitechorus seo check", "sitechorus seo check --json", "sitechorus seo check-again --wait"},
		Related:      []string{"sitechorus seo check-again", "sitechorus status"},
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
			resp, err := featureDo(ctx, client, featureSEO, wpapi.Request{Method: http.MethodGet, Route: "/seo/check"})
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, false, renderSEOCheck(ctx, client, resp.Body, true))
		},
	}
}

// statusOr is the site's sentence about a check or a scan, or its status
// when the site sent no sentence.
func statusOr(sentence, status string) string {
	return orWord(sentence, "Status: "+status+".")
}

// renderSEOCheck shows the site's sentence, then, after a check that
// stopped and unless an error is to say it, its next step, and then each
// finding of the last finished check. Before the first check there are
// none, and the sentence says so.
func renderSEOCheck(ctx context.Context, client *wpapi.Client, body []byte, nextStep bool) func(io.Writer) {
	return func(w io.Writer) {
		var check seoCheckView
		if json.Unmarshal(body, &check) != nil || check.Status == "" {
			writeFields(w, body, "")
			return
		}
		fmt.Fprintln(w, statusOr(check.Sentence, check.Status))
		if nextStep && check.Status == "failed" && check.NextStep != nil {
			for _, line := range check.NextStep.Lines() {
				fmt.Fprintln(w, line)
			}
		}
		if check.Findings == nil {
			return
		}
		for _, finding := range *check.Findings {
			fmt.Fprintln(w)
			writeSEOFinding(w, finding, func(id string) string { return editionName(ctx, client, id) })
		}
	}
}

// writeSEOFinding shows one finding: its kind and language, its message,
// the titles of what it is about, and its next step.
func writeSEOFinding(w io.Writer, finding seoFinding, name func(string) string) {
	kind, ok := seoKinds[finding.Severity]
	if !ok {
		kind = capitalize(finding.Severity)
	}
	about := "the whole site"
	if finding.Edition != nil && *finding.Edition != "" {
		about = name(*finding.Edition)
	}
	fmt.Fprintf(w, "%s, for %s:\n", kind, about)
	fmt.Fprintln(w, "  "+finding.Message)
	for _, item := range finding.Items {
		fmt.Fprintf(w, "  - %q (%s %d)\n", item.Title, orWord(item.Type, item.Kind), item.ID)
	}
	if finding.NextStep != nil {
		for _, line := range finding.NextStep.Lines() {
			fmt.Fprintln(w, "  "+line)
		}
	}
}

func seoCheckAgainCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "check-again [--wait [--timeout <duration>]]",
		Short: "Start a new SEO check, such as after a repair",
		Long: "Ask the site to check now what search engines may get wrong about its languages. The check runs in the background on the site; it costs nothing, asks no translation source and changes no content or setting. " +
			"While a check is queued or running, it goes on instead of starting again (changed: false).\n\n" +
			"Without --wait the command returns at once and prints the site's sentence; `sitechorus seo check` shows the result later. " +
			"With --wait it reads the check every two seconds until it is done, prints the site's sentence on standard error each time it changes, and then shows the result as `sitechorus seo check` does. " +
			"--json prints the site's answer, and with --wait the last read of the check: {status, checked_at, started_at, progress, sentence, counts, findings, next_step}. " +
			"--progress writes one JSON event per change on standard error instead: {\"event\": \"progress\", \"of\": \"seo_check\", \"status\", \"done\", \"total\"}. A dry run does not wait.\n\n" +
			"--wait exits 0 only when the check is done. It exits 1 with cli_seo_check_failed when the check stops before that or has no result, with the site's next step, and with cli_seo_check_incomplete when the --timeout passes (default 30m) or Ctrl-C stops the waiting; the check goes on, and `sitechorus seo check` shows it. " +
			"While WordPress's background tasks are not ready, the site refuses the check (sitechorus_seo_check_unavailable, exit 1); its next step is a command for the server, which a person with access to it runs: On the server: wp sitechorus seo check --again.",
		Examples: []string{
			"sitechorus seo check-again --dry-run",
			"sitechorus seo check-again --wait",
			"sitechorus seo check-again --wait --json",
		},
		Related:      []string{"sitechorus seo check"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := seoCheckFlags(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().Bool("wait", false, "Follow the check until it is done; exit 1 if it stops or the --timeout passes first")
			addWaitFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			rf, _ := seoCheckFlags(cmd)
			req := wpapi.Request{Method: http.MethodPost, Route: "/seo/check"}
			if !rf.wait || f.DryRun() {
				return featureWrite(f, cmd, d, featureSEOCheckAgain, req, func(body []byte, _ bool) func(w io.Writer) { return humanOf(body, renderSEOCheckStarted) })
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
			resp, err := featureDo(ctx, client, featureSEOCheckAgain, req)
			if err != nil {
				return err
			}
			var started seoCheckView
			if json.Unmarshal(resp.Body, &started) != nil || started.Status == "" {
				return unexpectedAnswer("seo check-again")
			}
			return followSEOCheck(f, ctx, d, client, rf)
		},
	}
}

// seoCheckFlags reads --wait with its --timeout and --progress.
func seoCheckFlags(cmd *cobra.Command) (runFlags, error) {
	rf := runFlags{}
	rf.wait, _ = cmd.Flags().GetBool("wait")
	rf.timeout, _ = cmd.Flags().GetDuration("timeout")
	rf.events, _ = cmd.Flags().GetBool("progress")
	if !rf.wait {
		for _, name := range []string{"timeout", "progress"} {
			if cmd.Flags().Changed(name) {
				return rf, usageError(fmt.Sprintf("--%s works only with --wait.", name))
			}
		}
	}
	if rf.timeout <= 0 {
		return rf, usageError("--timeout must be longer than zero, such as 10m.")
	}
	return rf, nil
}

// renderSEOCheckStarted says that a check started in the background, or
// that none did because one is queued or running, with the site's sentence
// about it.
func renderSEOCheckStarted(w io.Writer, r seoCheckView) {
	if r.Changed {
		fmt.Fprintln(w, "Started a new SEO check. It runs in the background.")
	} else {
		fmt.Fprintln(w, "A check is already under way, so no new one was started.")
	}
	if r.Sentence != "" {
		fmt.Fprintln(w, r.Sentence)
	}
	fmt.Fprintln(w, "See the result with: sitechorus seo check")
}

// followSEOCheck follows the SEO check by reading GET /seo/check until it
// is neither queued nor running, and prints its last read as `seo check`
// does. Only done is a success: every other end exits 1 with
// cli_seo_check_failed, also a status this version does not know. When the
// timeout passes or Ctrl-C ends the waiting, it exits 1 with
// cli_seo_check_incomplete; the check goes on.
func followSEOCheck(f *rungrad.Factory, ctx context.Context, d deps, client *wpapi.Client, rf runFlags) error {
	// The site sends no progress once the check has ended, so the last
	// event keeps the counts of the read before: all of them when it is
	// done.
	var done, total int
	fl := follower{
		route: "/seo/check", kind: "seo_check", timeout: rf.timeout, events: rf.events,
		read: func(body []byte) (pollState, error) {
			var check seoCheckView
			if err := json.Unmarshal(body, &check); err != nil || check.Status == "" {
				return pollState{}, unexpectedAnswer("seo check")
			}
			state := pollState{State: check.Status, Final: check.Status != "queued" && check.Status != "running"}
			if !state.Final {
				// The result starts with the last sentence, so only the
				// sentences of a check at work are progress.
				state.Line = check.Sentence
			}
			switch {
			case check.Progress != nil:
				done, total = check.Progress.Done, check.Progress.Total
			case check.Status == "done":
				done = total
			}
			state.Done, state.Total = done, total
			return state, nil
		},
	}
	resp, state, end, err := follow(f, ctx, d, client, fl)
	if err != nil {
		return featureError(ctx, client, featureSEO, err)
	}
	var check seoCheckView
	if resp != nil {
		_ = json.Unmarshal(resp.Body, &check)
		if err := writeAnswer(f, client, resp, false, renderSEOCheck(ctx, client, resp.Body, false)); err != nil {
			return err
		}
	}
	again := &wpapi.NextStep{Text: "See how the check goes; it moves on each time it is read.", CLI: "sitechorus seo check"}
	details := map[string]any{"status": state.State}
	switch {
	case end == followTimedOut:
		details["reason"] = "timeout"
		return &wpapi.Error{Message: fmt.Sprintf("The SEO check has not finished after %s. It keeps running on the site.", readableDuration(rf.timeout)), Exit: rungrad.ExitUsage, Code: codeSEOCheckIncomplete, Details: details, Next: again}
	case end == followInterrupted:
		details["reason"] = "interrupted"
		return &wpapi.Error{Message: "Stopped waiting. The SEO check keeps running on the site.", Exit: rungrad.ExitUsage, Code: codeSEOCheckIncomplete, Details: details, Next: again}
	case state.State == "done":
		return nil
	}
	// The site's sentence is on stdout already, so the error has a short
	// message of its own.
	message := "The SEO check did not finish."
	if state.State != "failed" {
		message = fmt.Sprintf("The SEO check has no result. The site gives its status as %q.", state.State)
	}
	next := check.NextStep
	if next == nil {
		next = &wpapi.NextStep{Text: "Check again.", CLI: "sitechorus seo check-again --wait"}
	}
	return &wpapi.Error{Message: message, Exit: rungrad.ExitUsage, Code: codeSEOCheckFailed, Details: details, Next: next}
}

func exportCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "export [--out <file>]",
		Short: "Write what SiteChorus knows about the site's content as JSON",
		Long: "Write what SiteChorus knows about the site's content as one JSON document: the languages, which pages are translations of each other and where they came from, the choices you made, translated texts and settings. " +
			"Keys, passwords, tokens, connected tools and anything about people are never in it, and the pages, menus and images themselves are in WordPress's own export.\n\n" +
			"It needs the manage permission and changes nothing. The document goes to standard output, or to the file named with --out. Only you can read that file; on Windows it has the permissions of its folder. " +
			"An existing file with that name is replaced once the new one is written in full, so a full disk or a stopped command leaves it as it was. A symbolic link is replaced, not followed. --out - means standard output.\n\n" +
			"Keep the file outside a folder that visitors of a website can reach: the export also names pages that are not published.\n\n" +
			"With --out <file> and --json, the result is {\"file\": <path>, \"bytes\": <size>}.",
		Examples:     []string{"sitechorus export --out sitechorus-export.json", "sitechorus export > sitechorus-export.json"},
		Related:      []string{"sitechorus settings get"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := outFlag(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("out", "", outUsage)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			out, _ := outFlag(cmd)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			resp, err := featureDo(cmd.Context(), client, featureExport, wpapi.Request{Method: http.MethodGet, Route: "/export"})
			if err != nil {
				return exportRefusal(err)
			}
			if out == "" || out == stdoutName {
				return writeAnswer(f, client, resp, false, func(w io.Writer) { writeIndented(w, resp.Body) })
			}
			data := resp.Body
			if len(data) == 0 || data[len(data)-1] != '\n' {
				data = append(append([]byte{}, data...), '\n')
			}
			if err := replaceFile(out, data, 0o600, "The export"); err != nil {
				return err
			}
			meta := output.Meta{}
			setRequestIDs(&meta, client, resp)
			return writeResultWithMeta(f, map[string]any{"file": out, "bytes": len(data)}, meta, func(w io.Writer) {
				fmt.Fprintf(w, "Wrote the export to %s (%s).\n", out, counted(len(data), "byte"))
			})
		},
	}
}

// exportRefusal says that the export needs the manage permission when the
// login does not have it.
func exportRefusal(err error) error {
	var e *wpapi.Error
	if errors.As(err, &e) && e.Exit == rungrad.ExitForbidden {
		e.Message = "Exporting needs the manage permission, which this login does not have. " + e.Message
	}
	return err
}
