package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

var runStatuses = map[string]bool{"missing": true, "outdated": true, "draft": true}

// againStatuses are the statuses a run that translates again selects by:
// translations that exist (any), and those up to date, outdated or drafts.
var againStatuses = map[string]bool{"any": true, "up_to_date": true, "outdated": true, "draft": true}

// translateRun is what a translate command selects.
type translateRun struct {
	selection map[string]any
	editions  []string
	source    string
	status    string
	// again translates the selected translations again; includeEdited
	// translates the parts edited by hand again too.
	again, includeEdited bool
}

// editionList reads --edition as one or more comma-separated editions.
func editionList(cmd *cobra.Command) ([]string, error) {
	raw, _ := cmd.Flags().GetString("edition")
	var out []string
	seen := map[string]bool{}
	for _, e := range strings.Split(raw, ",") {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] {
			continue
		}
		if err := checkEditionID(e); err != nil {
			return nil, err
		}
		seen[e] = true
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, usageError("Name the languages to translate into with --edition, such as --edition fr or --edition fr,en.")
	}
	return out, nil
}

// creationStatus reads --draft and --publish; "" leaves the plugin's
// default.
func creationStatus(cmd *cobra.Command) string {
	if draft, _ := cmd.Flags().GetBool("draft"); draft {
		return "draft"
	}
	if publish, _ := cmd.Flags().GetBool("publish"); publish {
		return "publish"
	}
	return ""
}

// requiredSource reads --source, which every run needs: the CLI never
// picks a source on its own.
func requiredSource(cmd *cobra.Command) (string, error) {
	src, _ := cmd.Flags().GetString("source")
	if src == "" {
		return "", usageError("Name the translation source with --source, such as --source wordpress-ai. `sitechorus sources list` shows the site's sources.")
	}
	return src, nil
}

const selectionForms = "Select the pages in one of three ways: post IDs (`sitechorus translate 41 42 --edition fr …`), a status (`--status missing`, `outdated` or `draft`, with one --edition), or everything (`--all`)."

const againForms = "Translate again with post IDs (`sitechorus translate 41 42 --edition de --again …`), or with one --edition alone for every page and post that has a version in it, narrowed with --status up_to_date, outdated or draft."

const mediaForms = "Select the images in one of two ways: image IDs (`sitechorus translate 70 71 --kind media --edition de …`), or the images with empty texts (`--status missing`, with one --edition)."

// nothingIs says what no page is when a status alone matches nothing.
var nothingIs = map[string]string{"missing": "missing", "outdated": "outdated", "draft": "only a draft"}

// whyNothing is why this selection had nothing to translate. A status on
// its own asks about all of a language's published content, so the reason
// can say what there is none of. Every other selection leaves something
// out, and the reason says only that nothing matches it.
func (run translateRun) whyNothing(view runView) string {
	filter, _ := run.selection["filter"].(map[string]any)
	status, _ := filter["status"].(string)
	if state := nothingIs[status]; state != "" && len(filter) == 2 && !run.again {
		return fmt.Sprintf("Nothing to translate: no published page, post, category or tag is %s in %s.", state, view.languages(run.editions))
	}
	return "Nothing to translate: nothing matches the selection."
}

// translateSelection reads the arguments and selection flags of translate.
func translateSelection(cmd *cobra.Command, args []string) (translateRun, error) {
	flags := cmd.Flags()
	var run translateRun
	editions, err := editionList(cmd)
	if err != nil {
		return run, err
	}
	run.editions = editions
	if run.source, err = requiredSource(cmd); err != nil {
		return run, err
	}
	if kind, _ := flags.GetString("kind"); flags.Changed("kind") {
		if kind != "media" {
			return run, usageError(fmt.Sprintf("--kind takes only media, the texts of images, not %q. Without --kind, translate takes pages, posts, categories and tags.", kind))
		}
		return mediaSelection(cmd, args, run)
	}
	run.again, _ = flags.GetBool("again")
	run.includeEdited, _ = flags.GetBool("include-edited")
	if run.includeEdited && !run.again {
		return run, usageError("--include-edited works only with --again: it translates the parts edited by hand again too.")
	}
	status, _ := flags.GetString("status")
	all, _ := flags.GetBool("all")
	if run.again {
		switch {
		case all:
			return run, usageError("--again does not go with --all, because it translates again what one language has. " + againForms)
		case status == "missing":
			return run, usageError("--again translates translations that exist, so it does not go with --status missing. " + againForms)
		case status == "" && len(args) == 0:
			// Without IDs, translating again takes every translation of
			// the language, as --status any does.
			status = "any"
		}
	}
	forms := 0
	for _, used := range []bool{len(args) > 0, status != "", all} {
		if used {
			forms++
		}
	}
	if forms > 1 {
		return run, usageError("IDs, --status and --all cannot be combined. " + selectionForms)
	}
	var narrowing []string
	for _, name := range []string{"type", "search", "modified-after", "source-edition"} {
		if flags.Changed(name) {
			narrowing = append(narrowing, "--"+name)
		}
	}
	if forms == 0 || (status == "" && len(narrowing) > 0) {
		msg := "Name the pages to translate. "
		switch {
		case len(narrowing) == 1:
			msg = fmt.Sprintf("%s only narrows a status filter, so it needs --status. ", narrowing[0])
		case len(narrowing) > 1:
			msg = fmt.Sprintf("%s only narrow a status filter, so they need --status. ", joinAnd(narrowing...))
		}
		return run, usageError(msg + selectionForms)
	}
	run.status = creationStatus(cmd)
	switch {
	case len(args) > 0:
		ids, err := wholeIDs(args, "post")
		if err != nil {
			return run, err
		}
		run.selection = map[string]any{"ids": ids}
	case all:
		run.selection = map[string]any{"all": true}
	default:
		switch {
		case run.again && !againStatuses[status]:
			return run, usageError(fmt.Sprintf("With --again, --status must be any, up_to_date, outdated or draft, not %q.", status))
		case !run.again && againStatuses[status] && !runStatuses[status]:
			return run, usageError(fmt.Sprintf("--status %s works only with --again, which translates translations that exist again.", status))
		case !run.again && !runStatuses[status]:
			return run, usageError(fmt.Sprintf("--status must be missing, outdated or draft, not %q.", status))
		case len(editions) != 1 && run.again && !flags.Changed("status"):
			return run, usageError("Without post IDs, --again translates again what one language has, so it needs exactly one --edition.")
		case len(editions) != 1:
			return run, usageError("--status needs exactly one --edition: the language whose translations it asks about.")
		}
		filter := map[string]any{"edition": editions[0], "status": status}
		for _, f := range []struct{ flag, key string }{{"type", "post_type"}, {"search", "search"}, {"modified-after", "modified_after"}} {
			if v, _ := flags.GetString(f.flag); v != "" {
				filter[f.key] = v
			}
		}
		sources, err := sourceEditions(cmd)
		if err != nil {
			return run, err
		}
		if sources != "" {
			filter["source_edition"] = sources
		}
		run.selection = map[string]any{"filter": filter}
	}
	return run, nil
}

// mediaSelection reads the selection of translate --kind media: image IDs,
// or the images whose texts are empty in one language.
func mediaSelection(cmd *cobra.Command, args []string, run translateRun) (translateRun, error) {
	flags := cmd.Flags()
	if again, _ := flags.GetBool("again"); again {
		return run, usageError("--again does not go with --kind media: it translates pages and posts again, and an image's texts are filled only where they are empty. " + mediaForms)
	}
	if include, _ := flags.GetBool("include-edited"); include {
		return run, usageError("--include-edited does not go with --kind media: it belongs to --again, which translates pages and posts again. " + mediaForms)
	}
	if all, _ := flags.GetBool("all"); all {
		return run, usageError("--all does not go with --kind media: it selects pages, posts, categories and tags. " + mediaForms)
	}
	for _, name := range []string{"type", "search", "modified-after", "source-edition"} {
		if flags.Changed(name) {
			return run, usageError(fmt.Sprintf("--%s does not go with --kind media: it narrows pages and posts, not images. %s", name, mediaForms))
		}
	}
	status, _ := flags.GetString("status")
	switch {
	case len(args) > 0 && status != "":
		return run, usageError("Image IDs and --status cannot be combined. " + mediaForms)
	case len(args) > 0:
		ids, err := wholeIDs(args, "image")
		if err != nil {
			return run, err
		}
		run.selection = map[string]any{"media": map[string]any{"ids": ids}}
	case status == "":
		return run, usageError("Name the images whose texts to fill. " + mediaForms)
	case status != "missing":
		return run, usageError(fmt.Sprintf("With --kind media, --status takes only missing, the images with empty texts in that language, not %q.", status))
	case len(run.editions) != 1:
		return run, usageError("--status needs exactly one --edition: the language whose image texts it asks about.")
	default:
		run.selection = map[string]any{"media": map[string]any{"filter": map[string]any{"edition": run.editions[0], "status": "missing"}}}
	}
	run.status = creationStatus(cmd)
	return run, nil
}

// wholeIDs reads IDs given as arguments, such as post or image IDs.
func wholeIDs(args []string, what string) ([]int, error) {
	ids := make([]int, 0, len(args))
	for _, a := range args {
		id, err := strconv.Atoi(a)
		if err != nil || id < 1 {
			return nil, usageError(fmt.Sprintf("%q is not %s %s ID. IDs are whole numbers from 1.", a, article(what), what))
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// article is "a" or "an" before a word.
func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}

// addCreationFlags gives a run its --draft and --publish flags.
func addCreationFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("draft", false, "Create new translations as drafts")
	cmd.Flags().Bool("publish", false, "Publish new translations (the site's default for sources that translate)")
	cmd.MarkFlagsMutuallyExclusive("draft", "publish")
}

const moneyHelp = "A source may cost money: WordPress AI spends the site's own AI key, DeepL counts characters against the site's DeepL plan, and others charge credits. Every run first gets an estimate (pages, words, parts, the characters for DeepL, and the cost when the source names one), and the run starts only after a confirmation:\n\n" +
	"- A free source starts at once, and so does every source for an update none of whose texts changed, which costs nothing.\n" +
	"- A paid source asks on a terminal, or needs --yes. Under --no-prompt, --json or without a terminal it stops with exit 1 and starts nothing.\n" +
	"- --dry-run shows the estimate and the command that starts the run. When the site kept the estimate (for one hour: every estimate of `translate` and `jobs retry`, and a paid source's dry run of one page), that command carries --confirm-estimate <id> --yes and starts exactly that run. A dry run queues no work and changes no content.\n" +
	"- --confirm-estimate <id> starts exactly that estimate and never makes a new one. It still needs --yes or a yes at the question. Repeating it with the same --idempotency-key reports the run already started, so a retry after a network error is safe.\n" +
	"- When there is nothing to translate, because nothing matches the selection, the page needs no update, or everything a confirmed estimate covered was done since, no run starts. The command says so, asks nothing and exits 0, also with --wait.\n\n" +
	"The command returns at once with the run's ID. --wait follows the run to its end, also while it is paused because its source cannot translate right now, and exits 1 when items failed, the run was stopped or the --timeout passed (default 30m)."

// imagesHelp says how runs fill the texts of images.
const imagesHelp = "Images: a run that translates pages and posts with a source that can fill image texts (IMAGE TEXTS in `sitechorus sources list`) also fills the empty alt text, caption, title and description of the images those pages show, as items of their own in the same estimate. " +
	"It never changes a text that is already stored. " +
	"To fill the texts of images on their own, add --kind media with image IDs, or with --status missing and one --edition for the images whose texts are empty in that language; --all, --type, --search, --modified-after, --source-edition and --again do not go with it. " +
	"A source that cannot fill image texts is refused (sitechorus_media_unsupported). The estimate's sentences name the images and their words, and its outside_coverage the words that coverage does not count."

// againHelp says what translating again does and keeps.
const againHelp = "Translating again: --again translates translations that exist again, every part anew with today's translation notes and glossary, as an update. " +
	"Parts edited by hand stay as they are unless --include-edited is given (they are then translated again and lose their lock). A part removed by hand never comes back, an address never changes, and the language's update rule decides how the new texts are written. " +
	"With post IDs it translates those pages and posts again; without IDs it takes every page and post that has a version in the one --edition (--status any), and --status up_to_date, outdated or draft, --type, --search, --modified-after and --source-edition narrow it. " +
	"The offer to translate a language again in Needs attention selects the same way: `--edition de --again --source-edition en` translates again the German versions of English originals. " +
	"Translations not checked yet, categories and tags, and pages without a version are skipped with a note. By hand (manual) cannot translate again (sitechorus_again_unsupported).\n\n" +
	"The run starts only when the site's estimate says that it translates again (operation \"again\"): a site whose SiteChorus cannot translate again yet ends with cli_feature_unavailable (exit 5), and an estimate made without --again cannot be confirmed with it (exit 1). " +
	"A run takes at most 500 pairs of a page and a language. For more, list the candidates with `sitechorus content list --edition de --status any --kind post --all --json`, take the IDs whose translations.de.status is up_to_date, outdated or draft, and start runs of at most 500 IDs, each with its own estimate and confirmation."

// largeRunHelp says how a large run behaves: one run however large, and
// the limits that narrow it.
const largeRunHelp = "A large run stays one run: one estimate, one confirmation, one cost and one progress in `sitechorus jobs wait`, however many requests it sends to UnSpar. " +
	"Its estimate can take a few minutes; sitechorus waits up to 5 minutes for it and sends it only once. " +
	"A page too large for UnSpar is left out, with a note in the estimate's left_out. " +
	"A request UnSpar refuses while the run works fails its items and charges nothing; `sitechorus jobs retry` estimates them again.\n\n" +
	"One run takes at most 500 pairs of a page and a language. The site refuses a larger selection before anything is priced (sitechorus_selection_too_large): " +
	"narrow it with --type, --search, --modified-after or post IDs, or split it into several runs, each with its own estimate."

func translateCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "translate [<id>...] --edition <edition>[,<edition>] --source <source> [--status <status>|--all] [--kind media] [--again [--include-edited]]",
		Short: "Translate many pages in the background with a source",
		Long: "Start a translation run: the site translates the selected pages into each --edition with the --source, in the background.\n\n" +
			"Select the pages with post IDs, with --status missing, outdated or draft (and exactly one --edition, the target language; --type, --search, --modified-after and --source-edition narrow the list as in `sitechorus content list`), or with --all. " +
			"--status takes published originals only; post IDs and --all take unpublished ones too. " +
			"--draft or --publish sets the status of new translations; without them the site's default applies.\n\n" + imagesHelp + "\n\n" + againHelp + "\n\n" + moneyHelp + "\n\n" + largeRunHelp,
		Examples: []string{
			"sitechorus translate --edition fr --status missing --source wordpress-ai --dry-run",
			"sitechorus translate --edition fr --status missing --source wordpress-ai --confirm-estimate 01JD5A3C9X0000000000000000 --yes --idempotency-key translate-fr-missing",
			"sitechorus translate 41 42 --edition fr --source manual --wait",
			"sitechorus translate --all --edition fr,en --source wordpress-ai --yes --wait --json",
			"sitechorus translate --kind media --edition de --status missing --source wordpress-ai --dry-run",
			"sitechorus translate 41 42 --edition de --source wordpress-ai --again --dry-run --json",
			"sitechorus translate --edition de --status outdated --source unspar --again --include-edited --dry-run",
		},
		Related:      []string{"sitechorus jobs wait", "sitechorus sources list", "sitechorus segments get"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := translateSelection(cmd, args); err != nil {
				return err
			}
			_, err := readRunFlags(cmd, false)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("edition", "", "The languages to translate into, comma-separated (required)")
			cmd.Flags().String("source", "", "The translation source, such as wordpress-ai (required)")
			cmd.Flags().String("status", "", "Pages whose translation into --edition is missing, outdated or draft; with --again also any or up_to_date. Takes published originals only, and leaves out site parts, such as templates and menus, unless --type names one")
			cmd.Flags().Bool("all", false, "Every page, post, category and tag, also site parts and unpublished originals, which coverage leaves out")
			cmd.Flags().String("type", "", "With --status: only this post type")
			cmd.Flags().String("search", "", "With --status: only pages whose title contains this text")
			cmd.Flags().String("modified-after", "", "With --status: only pages changed after this time (ISO 8601)")
			cmd.Flags().String("source-edition", "", "With --status: only pages whose original is in these languages, comma-separated")
			cmd.Flags().String("kind", "", "media: fill the empty texts of images, selected by image IDs or --status missing")
			cmd.Flags().Bool("again", false, "Translate translations that exist again, keeping the parts edited by hand")
			cmd.Flags().Bool("include-edited", false, "With --again: translate the parts edited by hand again too")
			addCreationFlags(cmd)
			addRunFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			run, _ := translateSelection(cmd, args)
			body := map[string]any{"selection": run.selection, "editions": run.editions, "source": run.source}
			if run.status != "" {
				body["status"] = run.status
			}
			if run.again {
				body["again"] = true
				if run.includeEdited {
					body["include_edited"] = true
				}
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			return startRun(f, cmd, d, client, runRequest{
				route: "/jobs", body: body, estimateRoute: "/jobs/estimate", estimateBody: body, verb: "Translate", again: run.again,
				nothing: run.whyNothing,
				smaller: "Ask for a smaller selection, such as one --type or --modified-after, which answers sooner.",
				repeat:  repeatCommand(cmd, args, "edition", "kind", "status", "all", "type", "search", "modified-after", "source-edition", "source", "again", "include-edited", "draft", "publish"),
			})
		},
	}
}

func jobsCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "jobs",
		Short: "Follow, stop and retry translation runs",
		Long:  "A run (job) translates pages in the background with a source. List the runs, show one with its items, wait for one to end, stop it, start a new run for its failed items, or remove its row from the site's Needs attention list.",
		Examples: []string{
			"sitechorus jobs list --status running",
			"sitechorus jobs wait 01JD5A3C9X0000000000000000",
		},
		Related: []string{"sitechorus translate", "sitechorus sources list"},
	}
	cmd.AddCommand(jobsListCommand(d), jobsShowCommand(d), jobsWaitCommand(d), jobsCancelCommand(d), withIdempotencyKey(jobsRetryCommand(d)), jobsDismissCommand(d))
	return cmd
}

// jobStatuses are the states jobs list filters by. Estimates are not
// runs, so the site never lists them.
var jobStatuses = map[string]bool{"queued": true, "running": true, "done": true, "cancelled": true, "failed": true}

func jobsListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list [--status <status>]",
		Short: "List translation runs, newest first",
		Long: "List the runs of this login, newest first, with their state and progress. --status is queued, running, done, cancelled or failed. " +
			"--status failed also lists finished runs where some items failed; they are done, and their progress says how many failed. " +
			"Estimates are not runs and are never listed; `sitechorus jobs show <id>` shows one.",
		Examples: []string{
			"sitechorus jobs list",
			"sitechorus jobs list --status running --json",
		},
		Related:      []string{"sitechorus jobs show", "sitechorus jobs wait"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			if status, _ := cmd.Flags().GetString("status"); status != "" && !jobStatuses[status] {
				return usageError(fmt.Sprintf("--status must be queued, running, done, cancelled or failed, not %q.", status))
			}
			_, err := pagingQuery(cmd, nil)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("status", "", "Only runs in this state")
			addPagingFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			var query []wpapi.Param
			if status, _ := cmd.Flags().GetString("status"); status != "" {
				query = append(query, wpapi.Param{Key: "status", Value: status})
			}
			query, _ = pagingQuery(cmd, query)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if err := checkFeature(ctx, client, featureJobs); err != nil {
				return err
			}
			view := newRunView(ctx, client)
			render := func(w io.Writer, page listPage[runJob]) { renderJobsTable(w, view, page.Items) }
			req := wpapi.Request{Method: http.MethodGet, Route: "/jobs", Query: query}
			if all, _ := cmd.Flags().GetBool("all"); all {
				list, err := client.All(ctx, req)
				if err != nil {
					return featureError(ctx, client, featureJobs, err)
				}
				return writeList(f, client, list, humanOf(mustJSON(list), render))
			}
			resp, err := client.Do(ctx, req)
			if err != nil {
				return featureError(ctx, client, featureJobs, err)
			}
			return writeAnswer(f, client, resp, false, humanOf(resp.Body, render))
		},
	}
}

func renderJobsTable(w io.Writer, view runView, jobs []runJob) {
	table := output.Table{Columns: []string{"ID", "STATE", "RUN", "PROGRESS", "CREATED"}, Empty: "No runs yet. Start one with sitechorus translate."}
	for i := range jobs {
		j := &jobs[i]
		created := "-"
		if j.CreatedAt != nil {
			created = shortTime(*j.CreatedAt)
		}
		progress := j.Summary
		if progress == "" {
			progress = fmt.Sprintf("%d of %d", j.Progress.Done, j.Progress.Total)
		}
		table.Rows = append(table.Rows, []string{j.ID, jobStateWord(j.Status), view.title(j, j.Estimate), progress, created})
	}
	output.RenderTable(w, table)
}

func jobStateWord(status string) string {
	switch status {
	case "estimated":
		return "estimate"
	case "queued":
		return "waiting"
	case "cancelled":
		return "stopped"
	}
	return status
}

func itemStateWord(status string) string {
	switch status {
	case "kept_for_decision":
		return "kept for a decision"
	case "left_outdated":
		return "left outdated"
	case "pending_update":
		return "update waiting"
	case "cancelled":
		return "stopped"
	}
	return status
}

// progressing is a running run in a few words: "translating 48 pages into
// French", or "translating 52 items into French" once it includes images.
func (v runView) progressing(job *runJob) string {
	verb := "translating"
	if job.Source == "manual" {
		verb = "copying"
	}
	what := counted(job.Progress.Total, unitNoun(job.hasImages()))
	if job.Key != nil && *job.Key != "" {
		what = "part " + *job.Key
	}
	return fmt.Sprintf("%s %s into %s", verb, what, v.languages(job.Editions))
}

// itemLabel names an item's page: its kind and title, such as
// `post "Contact"` or `image "Garden tools"`, or its kind and ID from
// object when the site sends no title. The item's own ID is never the
// page.
func itemLabel(it runItem) string {
	kind := it.Object.Kind
	switch kind {
	case "":
		kind = "post"
	case "media":
		kind = "image"
	}
	if it.Title != nil && *it.Title != "" {
		return fmt.Sprintf("%s %q", kind, *it.Title)
	}
	id := it.Object.ID
	if id == 0 && it.Post != nil {
		id = *it.Post
	}
	if id == 0 {
		// The site names no page the login may not read.
		return fmt.Sprintf("%s %s you may not see", article(kind), kind)
	}
	return fmt.Sprintf("%s %d", kind, id)
}

func itemNote(it runItem) string {
	if it.Error != nil && it.Error.Message != "" {
		return it.Error.Message
	}
	if it.Note != nil {
		return *it.Note
	}
	return ""
}

// renderRunResult is the summary of a run for people: one sentence with
// the counts, the cost, and a line for each item that needs attention.
func renderRunResult(w io.Writer, view runView, job *runJob) {
	if job.Summary != "" {
		line := view.title(job, job.Estimate) + ": " + job.Summary
		if job.CostSentence != nil && *job.CostSentence != "" {
			line += " " + *job.CostSentence
		}
		fmt.Fprintln(w, line)
		renderAttention(w, view, job)
		return
	}
	counts := map[string]int{}
	for _, it := range job.Items {
		counts[it.Status]++
	}
	head := map[string]string{"done": "Done", "cancelled": "Stopped", "failed": "Failed", "queued": "Waiting to start", "running": "Still running", "estimated": "Not started"}[job.Status]
	if head == "" {
		head = capitalize(job.Status)
	}
	verb := "translated"
	if job.Source == "manual" {
		verb = "copied as drafts"
	}
	var parts []string
	add := func(n int, text string) {
		if n == 0 {
			return
		}
		if len(parts) == 0 {
			parts = append(parts, counted(n, "page")+" "+text)
		} else {
			parts = append(parts, fmt.Sprintf("%d %s", n, text))
		}
	}
	add(counts["done"], verb)
	add(counts["kept_for_decision"], "updated with parts kept for your decision")
	add(counts["pending_update"], "with an update waiting")
	add(counts["left_outdated"], "left outdated")
	add(counts["skipped"], "skipped")
	add(counts["failed"], "failed")
	add(counts["cancelled"], "stopped")
	add(counts["waiting"]+counts["running"], "not done yet")
	if len(parts) == 0 {
		parts = []string{"nothing to translate"}
	}
	fmt.Fprintf(w, "%s: %s.\n", head, strings.Join(parts, ", "))
	if job.Cost != nil && job.Estimate != nil && unitOf(job.Estimate) != "words" && *job.Cost > 0 {
		fmt.Fprintf(w, "Charged %s.\n", amountOf(*job.Cost, unitOf(job.Estimate)))
	} else if job.Spent != nil && *job.Spent > 0 && job.Estimate != nil && unitOf(job.Estimate) == "words" {
		fmt.Fprintf(w, "Sent %s to %s.\n", amountOf(*job.Spent, "words"), job.sourceName())
	}
	renderAttention(w, view, job)
}

// renderAttention prints a line for each item that needs attention: failed
// ones, waiting updates and parts kept for a decision.
func renderAttention(w io.Writer, view runView, job *runJob) {
	for _, it := range job.Items {
		switch it.Status {
		case "failed", "pending_update", "kept_for_decision":
			fmt.Fprintf(w, "  %s into %s: %s\n", itemLabel(it), view.language(it.Edition), itemNote(it))
		}
	}
}

func jobsShowCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "show <id>",
		Short: "Show a run with its items",
		Long: "Show a run: what it translates, its state and progress, and each item with its page, language, result and note or error. " +
			"An item that fills the texts of an image shows as the image with its title (object.kind \"media\" and post null in --json). " +
			"For an estimate that was not started, it shows the estimate.",
		Examples: []string{
			"sitechorus jobs show 01JD5A3C9X0000000000000000",
			"sitechorus jobs show 01JD5A3C9X0000000000000000 --json",
		},
		Related:      []string{"sitechorus jobs wait", "sitechorus jobs retry"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := jobIDArg(args)
			return err
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := jobIDArg(args)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			resp, err := featureDo(ctx, client, featureJobs, wpapi.Request{Method: http.MethodGet, Route: jobRoute(id)})
			if err != nil {
				return err
			}
			view := newRunView(ctx, client)
			return writeAnswer(f, client, resp, false, humanOf(resp.Body, func(w io.Writer, j runJob) { renderJob(w, view, &j) }))
		},
	}
}

// renderJob shows a run for people: its title, state and progress in the
// plugin's words, what it came to, and a table of its items by page. An
// estimate shows as not started, with its expiry.
func renderJob(w io.Writer, view runView, job *runJob) {
	if job.Status == "estimated" && job.Estimate != nil {
		if job.Estimate.ExpiresAt == "" && job.ExpiresAt != nil {
			job.Estimate.ExpiresAt = *job.ExpiresAt
		}
		fmt.Fprintf(w, "%s is an estimate that was not started.\n", job.ID)
		for _, line := range estimateLines(job.Estimate, view.title(job, job.Estimate), false, nil) {
			fmt.Fprintln(w, line)
		}
		fmt.Fprintln(w, "Start it with the command that made the estimate, adding --confirm-estimate "+job.ID+" --yes.")
		return
	}
	fmt.Fprintf(w, "Run %s: %s.\n", job.ID, view.title(job, job.Estimate))
	progress := job.Summary
	if progress == "" {
		progress = fmt.Sprintf("%d of %d done.", job.Progress.Done, job.Progress.Total)
	}
	state := fmt.Sprintf("State: %s. %s", jobStateWord(job.Status), progress)
	if job.CreatedAt != nil {
		state += " Created " + shortTime(*job.CreatedAt) + "."
	}
	fmt.Fprintln(w, state)
	if job.Paused != nil && job.Paused.Sentence != "" && !finalRun(job.Status) {
		fmt.Fprintln(w, job.Paused.Sentence)
	}
	if job.CostSentence != nil && *job.CostSentence != "" {
		fmt.Fprintln(w, "Used: "+*job.CostSentence)
	}
	first := "PAGE"
	if job.hasImages() {
		first = "ITEM"
	}
	table := output.Table{Columns: []string{first, "LANGUAGE", "RESULT", "NOTE"}, Empty: "The run has no items."}
	for _, it := range job.Items {
		table.Rows = append(table.Rows, []string{itemLabel(it), view.language(it.Edition), itemStateWord(it.Status), orDash(ptr(itemNote(it)))})
	}
	fmt.Fprintln(w)
	output.RenderTable(w, table)
	if step := job.planUsedUpStep(); step != nil {
		fmt.Fprintf(w, "\n%s\n", step.Text)
	} else if job.failedItems() > 0 {
		fmt.Fprintf(w, "\nRetry the failed items with: sitechorus jobs retry %s\n", job.ID)
	}
}

func ptr(s string) *string { return &s }

func jobsWaitCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "wait <id> [--timeout <duration>] [--progress]",
		Short: "Follow a run until it ends",
		Long: "Read the run every two seconds, or as often as the site asks, until it ends, and print the final run. " +
			"Progress goes to stderr: one line that rewrites itself on a terminal, or with --progress one JSON event per change ({\"event\": \"progress\", \"job\": …, \"done\": 12, \"total\": 48}) for programs.\n\n" +
			"A run whose source cannot translate right now is paused: it stays running and goes on by itself when the source works again. The waiting goes on too. The site's sentence about the pause goes to stderr once for each next try ({\"event\": \"paused\", \"job\": …, \"next_try_at\": …, \"sentence\": …} with --progress), and the run is read less often, but at least once a minute. When the --timeout passes during a pause, the error adds that sentence.\n\n" +
			"Exit 0 means the run is done without failed items. Exit 1 with code cli_run_incomplete means items failed, the run was stopped, or the --timeout (default 30m) passed. Retry failed items with `sitechorus jobs retry`; when they failed because the DeepL plan ran out or UnSpar had no credits left, wait until the plan has characters again or credits are bought first. Ctrl-C stops only the waiting, never the run.",
		Examples: []string{
			"sitechorus jobs wait 01JD5A3C9X0000000000000000",
			"sitechorus jobs wait 01JD5A3C9X0000000000000000 --timeout 2h --progress --json",
		},
		Related:      []string{"sitechorus jobs show", "sitechorus jobs retry"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := jobIDArg(args); err != nil {
				return err
			}
			_, err := readRunFlags(cmd, true)
			return err
		},
		Configure: addWaitFlags,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := jobIDArg(args)
			rf, _ := readRunFlags(cmd, true)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if err := checkFeature(ctx, client, featureJobs); err != nil {
				return err
			}
			return followRun(f, ctx, d, client, newRunView(ctx, client), id, rf)
		},
	}
}

// cancelResult is the plugin's answer to POST /jobs/{id}/cancel.
type cancelResult struct {
	DryRun    bool   `json:"dry_run"`
	Changed   bool   `json:"changed"`
	Cancelled int    `json:"cancelled"`
	Job       runJob `json:"job"`
}

func jobsCancelCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "cancel <id>",
		Short: "Stop a run",
		Long: "Stop every item of the run that has not started. The item being translated finishes, and items already done stay, so nothing is lost and it does not ask first. " +
			"Parts that were not sent are not charged. --dry-run says how many items would stop.",
		Examples: []string{
			"sitechorus jobs cancel 01JD5A3C9X0000000000000000 --dry-run",
			"sitechorus jobs cancel 01JD5A3C9X0000000000000000 --json",
		},
		Related:      []string{"sitechorus jobs show", "sitechorus jobs retry"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := jobIDArg(args)
			return err
		},
		Configure: addIdempotencyFlag,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := jobIDArg(args)
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			req := wpapi.Request{Method: http.MethodPost, Route: jobRoute(id) + "/cancel", DryRun: f.DryRun(), IdempotencyKey: key}
			resp, err := featureDo(cmd.Context(), client, featureJobs, req)
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, req.DryRun, humanOf(resp.Body, func(w io.Writer, r cancelResult) {
				switch {
				case !r.Changed:
					fmt.Fprintf(w, "Run %s has already finished (%s). Nothing to stop.\n", id, jobStateWord(r.Job.Status))
				case r.DryRun:
					fmt.Fprintf(w, "Would stop %s of run %s. Items already done stay.\n", counted(r.Cancelled, "item"), id)
				default:
					fmt.Fprintf(w, "Stopped run %s: %s stopped. Items already done stay.\n", id, counted(r.Cancelled, "item"))
				}
			}))
		},
	}
}

func jobsDismissCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "dismiss <id>",
		Short: "Remove a run's row from Needs attention",
		Long: "Remove a run that stopped or has failed items from the site's Needs attention list (`sitechorus status`), for everyone who manages the site. " +
			"The run, its items and `sitechorus jobs retry` stay as they are; a run's row also goes by itself once its failed items are in order. " +
			"Dismiss a row only when the person says so.\n\n" +
			"--dry-run says what would happen. Both calls print the site's sentence; a run without a row answers \"Nothing to dismiss.\" and exits 0. " +
			"--json prints the site's answer: {action, dry_run, changed, job, summary}. A run that does not exist exits 5.",
		Examples: []string{
			"sitechorus jobs dismiss 01JD5A3C9X0000000000000000 --dry-run",
			"sitechorus jobs dismiss 01JD5A3C9X0000000000000000 --json",
		},
		Related:      []string{"sitechorus status", "sitechorus jobs retry"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := jobIDArg(args)
			return err
		},
		Configure: addIdempotencyFlag,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := jobIDArg(args)
			req := wpapi.Request{Method: http.MethodPost, Route: jobRoute(id) + "/dismiss"}
			return featureWrite(f, cmd, d, featureDismissRun, req, saidOr("Dismissed the run's row.", "Nothing to dismiss."))
		},
	}
}

// saidOr prints what the site's answer says it did (its summary), or
// for a site that sends none, done when something changed and same when
// nothing did.
func saidOr(done, same string) func([]byte, bool) func(io.Writer) {
	return func(body []byte, dryRun bool) func(io.Writer) {
		return func(w io.Writer) {
			if writeSaid(w, summaryOf(body)) {
				return
			}
			var report struct {
				Changed bool `json:"changed"`
			}
			_ = json.Unmarshal(body, &report)
			if report.Changed {
				fmt.Fprintln(w, done)
				return
			}
			fmt.Fprintln(w, same)
		}
	}
}

func jobsRetryCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "retry <id> [--source <source>] [--draft|--publish]",
		Short: "Start a new run for the failed items of a run",
		Long: "Start a new run for exactly the failed items of a run, with the same source and status for new translations unless --source, --draft or --publish change them. Items that succeeded are never repeated, and the old run stays as it was. " +
			"A run without failed items needs no retry.\n\n" + moneyHelp,
		Examples: []string{
			"sitechorus jobs retry 01JD5A3C9X0000000000000000 --dry-run",
			"sitechorus jobs retry 01JD5A3C9X0000000000000000 --yes --wait",
		},
		Related:      []string{"sitechorus jobs show", "sitechorus translate"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if _, err := jobIDArg(args); err != nil {
				return err
			}
			_, err := readRunFlags(cmd, false)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("source", "", "Use this source instead of the run's")
			addCreationFlags(cmd)
			addRunFlags(cmd)
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id, _ := jobIDArg(args)
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			resp, err := featureDo(cmd.Context(), client, featureJobs, wpapi.Request{Method: http.MethodGet, Route: jobRoute(id)})
			if err != nil {
				return err
			}
			var old runJob
			if err := json.Unmarshal(resp.Body, &old); err != nil {
				return unexpectedAnswer("run")
			}
			if old.failedItems() == 0 {
				return writeResult(f, map[string]any{"job": id, "failed": 0, "started": false}, func(w io.Writer) {
					fmt.Fprintf(w, "Run %s has no failed items.\n", id)
				})
			}
			src, _ := cmd.Flags().GetString("source")
			if src == "" {
				src = old.Source
			}
			status := creationStatus(cmd)
			if status == "" && old.CreationStatus != nil {
				status = *old.CreationStatus
			}
			body := map[string]any{"selection": map[string]any{"job_items_failed_of": id}, "source": src}
			if status != "" {
				body["status"] = status
			}
			return startRun(f, cmd, d, client, runRequest{
				route: "/jobs", body: body, estimateRoute: "/jobs/estimate", estimateBody: body, verb: "Translate",
				nothing: func(runView) string {
					return fmt.Sprintf("Nothing to retry: the failed items of run %s need nothing more.", id)
				},
				smaller: fmt.Sprintf("Retry fewer items at a time: translate some of the failed pages by their post IDs with sitechorus translate, which answers sooner. sitechorus jobs show %s lists them.", id),
				repeat:  repeatCommand(cmd, args, "source", "draft", "publish"),
			})
		},
	}
}
