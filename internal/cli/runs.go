package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// runEstimate is what a run would send to its source and what it may cost.
// The plugin sends items as counts ({total, create, update, skipped, …})
// and the parts kept by hand as kept; UnmarshalJSON reads both forms.
// The plugin stores it as a job in state estimated, under the same ID.
type runEstimate struct {
	ID string `json:"id"`
	// Title and Sentence are the plugin's words for people, such as
	// "\"Contact\" into Dutch with WordPress AI" and "1 page, about 310
	// words in 12 parts."; empty from plugins that send none.
	// OutsideCoverage is outside_coverage.sentence, what the estimate
	// counts that the coverage counts leave out ("Of these, about 650
	// words are in 5 site parts and 1 unpublished original, which the
	// coverage counts leave out."); empty when it counts nothing of that
	// kind. They and WorkObjects are read in UnmarshalJSON and left out of
	// the estimate the CLI's own errors carry, which keeps its documented
	// fields.
	Title           string `json:"-"`
	Sentence        string `json:"-"`
	OutsideCoverage string `json:"-"`
	Source          string `json:"source"`
	Words           int    `json:"words"`
	Segments        int    `json:"segments"`
	LockedSegments  int    `json:"locked_segments"`
	Pages           int    `json:"pages"`
	WorkObjects     int    `json:"-"`
	// Operation is what the run would do: "run", "take" or "again". It is
	// nil from sites that cannot translate again, which send none and
	// ignore again. Media and MediaItems count the images in the run and
	// their items, one per image and language.
	Operation  *string `json:"-"`
	Media      int     `json:"-"`
	MediaItems int     `json:"-"`
	// AdaptedLeftOut counts the adapted versions the selection holds,
	// which no run writes: the run leaves them to a person.
	AdaptedLeftOut int `json:"-"`
	// IndirectLeftOut is the site's sentence about translations made from
	// another translation, which a run of the original leaves out: "3 French
	// translations were made from German. Update them from their German
	// pages." It is "" when there are none.
	IndirectLeftOut string `json:"-"`
	// Note says why the run would translate nothing, in the site's
	// sentence; "" when it has work, and from sites that send none.
	Note string `json:"-"`
	// Total is the number of items the site planned at all, also those
	// that need nothing; nil when the site does not say. Like Title it
	// stays out of the estimate the CLI's own errors carry.
	Total *int `json:"-"`
	// Creates and Updates count the items that make a translation and
	// those that update one, from the counts the plugin sends.
	Creates int `json:"-"`
	Updates int `json:"-"`
	// Items is the number of items with work: pages and languages the run
	// translates or updates.
	Items     int      `json:"items"`
	Skipped   int      `json:"skipped"`
	Cost      *float64 `json:"cost"`
	Unit      *string  `json:"unit"`
	Paid      bool     `json:"paid"`
	ExpiresAt string   `json:"expires_at"`
	// Characters are the characters a source that counts them (DeepL)
	// would be sent, and Allowance what its check found left on the plan
	// (nil for a plan without a limit, or when the provider did not
	// answer). Characters is nil for every other source; MarshalJSON keeps
	// both only for a source that counts characters.
	Characters *int          `json:"-"`
	Allowance  *runAllowance `json:"-"`
}

// empty reports whether nothing matched the selection. Items says less: it
// is also 0 when every selected page is up to date, and for those the site
// starts a run that ends at once.
func (e *runEstimate) empty() bool { return e.Total != nil && *e.Total == 0 }

// nothing reports whether the site says that the run would translate
// nothing: nothing matched, or its one item is left out, whose reason the
// note gives. The site asks to show the note instead of offering to start
// the run.
func (e *runEstimate) nothing() bool { return e.empty() || e.Note != "" }

// noTexts reports whether the run only updates translations none of whose
// texts changed, such as when parts moved or an image changed: nothing is
// translated, so it costs nothing also with a paid source.
func (e *runEstimate) noTexts() bool {
	return e.Updates > 0 && e.Creates == 0 && e.MediaItems == 0 && e.Segments == 0 && e.Words == 0 &&
		(e.Cost == nil || *e.Cost == 0) && (e.Characters == nil || *e.Characters == 0)
}

// runAllowance is what was left on a provider's plan when the estimate
// was made, in its unit.
type runAllowance struct {
	Used      float64 `json:"used"`
	Limit     float64 `json:"limit"`
	Left      float64 `json:"left"`
	Unit      string  `json:"unit"`
	CheckedAt string  `json:"checked_at"`
}

// MarshalJSON writes the estimate's documented fields, and characters and
// allowance for a source that counts characters.
func (e runEstimate) MarshalJSON() ([]byte, error) {
	type plain runEstimate
	if e.Characters == nil {
		return json.Marshal(plain(e))
	}
	return json.Marshal(struct {
		plain
		Characters int           `json:"characters"`
		Allowance  *runAllowance `json:"allowance"`
	}{plain(e), *e.Characters, e.Allowance})
}

// UnmarshalJSON reads an estimate whose items are a number or the plugin's
// counts object, and whose parts kept by hand are locked_segments or kept.
func (e *runEstimate) UnmarshalJSON(data []byte) error {
	type plain runEstimate
	var v struct {
		plain
		ID              *string         `json:"id"`
		Items           json.RawMessage `json:"items"`
		Kept            *int            `json:"kept"`
		Title           string          `json:"title"`
		Sentence        string          `json:"sentence"`
		WorkObjects     int             `json:"work_objects"`
		Operation       *string         `json:"operation"`
		Media           int             `json:"media"`
		MediaItems      int             `json:"media_items"`
		AdaptedLeftOut  int             `json:"adapted_left_out"`
		IndirectLeftOut *struct {
			Sentence string `json:"sentence"`
		} `json:"indirect_left_out"`
		Note            *string       `json:"note"`
		Characters      *int          `json:"characters"`
		Allowance       *runAllowance `json:"allowance"`
		OutsideCoverage *struct {
			Sentence *string `json:"sentence"`
		} `json:"outside_coverage"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*e = runEstimate(v.plain)
	e.Title, e.Sentence, e.WorkObjects = v.Title, v.Sentence, v.WorkObjects
	e.Operation, e.Media, e.MediaItems, e.AdaptedLeftOut = v.Operation, v.Media, v.MediaItems, v.AdaptedLeftOut
	e.Characters, e.Allowance = v.Characters, v.Allowance
	if v.Note != nil {
		e.Note = *v.Note
	}
	if v.IndirectLeftOut != nil {
		e.IndirectLeftOut = v.IndirectLeftOut.Sentence
	}
	if v.OutsideCoverage != nil && v.OutsideCoverage.Sentence != nil {
		e.OutsideCoverage = *v.OutsideCoverage.Sentence
	}
	if v.ID != nil {
		e.ID = *v.ID
	}
	if e.LockedSegments == 0 && v.Kept != nil {
		e.LockedSegments = *v.Kept
	}
	if len(v.Items) == 0 || string(v.Items) == "null" {
		return nil
	}
	if err := json.Unmarshal(v.Items, &e.Items); err == nil {
		return nil
	}
	var counts struct {
		Total        *int `json:"total"`
		Create       int  `json:"create"`
		Update       int  `json:"update"`
		Skipped      int  `json:"skipped"`
		Failed       int  `json:"failed"`
		LeftOutdated int  `json:"left_outdated"`
	}
	if err := json.Unmarshal(v.Items, &counts); err != nil {
		return err
	}
	e.Creates, e.Updates = counts.Create, counts.Update
	// Skipped, failed and left-outdated items send nothing, so the items
	// with work are the rest.
	if e.Total = counts.Total; e.Total != nil {
		e.Items = max(*e.Total-counts.Skipped-counts.Failed-counts.LeftOutdated, 0)
	}
	if e.Skipped == 0 {
		e.Skipped = counts.Skipped
	}
	if e.Pages == 0 {
		e.Pages = e.WorkObjects
	}
	return nil
}

// runItem is one original and target edition of a run. ID is the item's
// own ID, never the page's: the page is in Object (and Post), with its
// Title.
type runItem struct {
	ID     string `json:"id"`
	Object struct {
		Kind string `json:"kind"`
		ID   int    `json:"id"`
	} `json:"object"`
	Post    *int    `json:"post"`
	Title   *string `json:"title"`
	Edition string  `json:"edition"`
	Status  string  `json:"status"`
	Action  string  `json:"action"`
	Note    *string `json:"note"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		// Details says more about the failure, such as reason
		// quota_exceeded when DeepL's plan has no characters left.
		Details  map[string]any  `json:"details"`
		NextStep *wpapi.NextStep `json:"next_step"`
	} `json:"error"`
}

// runJob is a run as GET /jobs/{id} returns it.
type runJob struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// Title, Summary and CostSentence are the plugin's words for people:
	// "\"Contact\" into Dutch with WordPress AI", "1 of 2 done, 1 failed."
	// and, once the run finished, "310 words." They are empty from plugins
	// that send none.
	Title          string   `json:"title"`
	Summary        string   `json:"summary"`
	CostSentence   *string  `json:"cost_sentence"`
	Operation      string   `json:"operation"`
	Key            *string  `json:"key"`
	Source         string   `json:"source"`
	SourceLabel    string   `json:"source_label"`
	Editions       []string `json:"editions"`
	CreationStatus *string  `json:"creation_status"`
	Selection      struct {
		IDs   []int `json:"ids"`
		Media any   `json:"media"`
	} `json:"selection"`
	Progress   runProgress    `json:"progress"`
	Counts     map[string]int `json:"counts"`
	Paused     *runPause      `json:"paused"`
	Estimate   *runEstimate   `json:"estimate"`
	Spent      *float64       `json:"spent"`
	Cost       *float64       `json:"cost"`
	CreatedAt  *string        `json:"created_at"`
	FinishedAt *string        `json:"finished_at"`
	ExpiresAt  *string        `json:"expires_at"`
	Items      []runItem      `json:"items"`
}

// runPause is the pause of a running run whose source cannot translate
// right now: when it tries again, and the site's sentence about it.
type runPause struct {
	NextTryAt string `json:"next_try_at"`
	Sentence  string `json:"sentence"`
}

type runProgress struct {
	Done   int `json:"done"`
	Total  int `json:"total"`
	Failed int `json:"failed"`
}

// failedItems counts a run's failed items: from progress.failed and
// counts.failed, which the plugin sends, or from the items.
func (j *runJob) failedItems() int {
	n := max(j.Progress.Failed, j.Counts["failed"])
	listed := 0
	for _, it := range j.Items {
		if it.Status == "failed" {
			listed++
		}
	}
	return max(n, listed)
}

// planUsedUpStep is the next step of a run whose failed items all failed
// because the provider's plan had no characters left (DeepL,
// details.reason quota_exceeded) or the account had no credits left
// (UnSpar, sitechorus_insufficient_credits): the items' own sentence,
// then the retry command, with no command to run at once, because a retry
// fails again until the plan has characters or the account has credits.
// Nil for every other run, and when the run lists no failed items.
func (j *runJob) planUsedUpStep() *wpapi.NextStep {
	var quota, credits int
	text, message, purchase := "", "", ""
	for _, it := range j.Items {
		if it.Status != "failed" {
			continue
		}
		switch {
		case it.Error == nil:
			return nil
		case it.Error.Details["reason"] == "quota_exceeded":
			quota++
			if text == "" && it.Error.NextStep != nil {
				text = it.Error.NextStep.Text
			}
		case it.Error.Code == "sitechorus_insufficient_credits":
			credits++
			if message == "" {
				message = it.Error.Message
			}
			if url, _ := it.Error.Details["purchase_url"].(string); purchase == "" && url != "" {
				purchase = url
			}
		default:
			return nil
		}
	}
	switch {
	case quota > 0 && credits == 0:
		if text == "" {
			text = "Retry the failed items when your plan has characters again, or change your plan in your DeepL account."
		}
	case credits > 0 && quota == 0:
		text = "Buy UnSpar credits, then retry the failed items."
		if message != "" {
			text = message + " " + text
		}
		if purchase != "" {
			text += " UnSpar sells them at " + purchase + "."
		}
	default:
		return nil
	}
	return &wpapi.NextStep{Text: text + " Then run: sitechorus jobs retry " + j.ID}
}

// hasImages reports whether the estimate counts images, whose items the
// CLI then counts as items rather than pages.
func (e *runEstimate) hasImages() bool {
	return e != nil && (e.Media > 0 || e.MediaItems > 0)
}

// hasImages reports whether a run includes images: its estimate counts
// them, it selected images, or an item is one.
func (j *runJob) hasImages() bool {
	if j.Estimate.hasImages() || j.Selection.Media != nil {
		return true
	}
	for _, it := range j.Items {
		if it.Object.Kind == "media" {
			return true
		}
	}
	return false
}

// unitNoun is what the CLI counts a run in: pages, or items once the run
// includes images.
func unitNoun(images bool) string {
	if images {
		return "item"
	}
	return "page"
}

// estimateAnswer reads the plugin's answer to POST /jobs/estimate, the
// estimate itself, and the run it describes from the request body. It
// returns nils when the answer is no estimate.
func estimateAnswer(answer []byte, request map[string]any) (*runEstimate, *runJob) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(answer, &fields) != nil || fields["words"] == nil {
		return nil, nil
	}
	est := &runEstimate{}
	if json.Unmarshal(answer, est) != nil {
		return nil, nil
	}
	return est, requestedRun(request)
}

// requestedRun is the run a request asks for, as far as the request says:
// its source and languages. A dry run answers its estimate without a run
// (job: null), so the CLI describes the run from what it asked for.
func requestedRun(request map[string]any) *runJob {
	job := &runJob{}
	job.Source, _ = request["source"].(string)
	job.Editions, _ = request["editions"].([]string)
	if edition, ok := request["edition"].(string); ok && len(job.Editions) == 0 {
		job.Editions = []string{edition}
	}
	if key, ok := request["key"].(string); ok && request["resolution"] == "take" {
		job.Key = &key
	}
	return job
}

// runAnswer is the answer of a request that estimates or starts a run.
// Summary is a dry run's sentences for people, as the plugin writes them.
// Changed is false, and Note says why, when the site had nothing to do.
type runAnswer struct {
	DryRun   bool         `json:"dry_run"`
	Changed  *bool        `json:"changed"`
	Job      *runJob      `json:"job"`
	Estimate *runEstimate `json:"estimate"`
	Note     string       `json:"note"`
	Summary  []string     `json:"summary"`
}

// nothingToDo reports whether the site says that there is nothing to do: it
// started no run, and it says itself that nothing changed, or for a dry run
// would change. An answer without a run that does not say so is a broken
// one.
func (a runAnswer) nothingToDo() bool { return a.Job == nil && a.Changed != nil && !*a.Changed }

func jobRoute(id string) string { return "/jobs/" + id }

var jobIDPattern = regexp.MustCompile(`^[0-9A-Za-z]{1,64}$`)

// checkJobID checks the form of a run or estimate ID.
func checkJobID(id string) error {
	if !jobIDPattern.MatchString(id) {
		return usageError(fmt.Sprintf("%q is not a run ID. Run IDs are letters and digits, such as 01JD5A3C9X0000000000000000.", id))
	}
	return nil
}

func jobIDArg(args []string) (string, error) {
	if len(args) != 1 {
		return "", usageError("Name the run by its ID, such as 01JD5A3C9X0000000000000000.")
	}
	return args[0], checkJobID(args[0])
}

// thousands formats a number with thousands separators.
func thousands(n int) string {
	if n < 0 {
		return "-" + thousands(-n)
	}
	s := fmt.Sprint(n)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// amountOf formats an amount in a source's unit, such as "24 credits".
func amountOf(n float64, unit string) string {
	value := fmt.Sprint(n)
	if n == math.Trunc(n) {
		value = thousands(int(n))
	}
	if unit == "" {
		return value
	}
	if n == 1 {
		unit = strings.TrimSuffix(unit, "s")
	}
	return value + " " + unit
}

// counted is "1 part" or "1,410 parts".
func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return thousands(n) + " " + noun + "s"
}

func unitOf(est *runEstimate) string {
	if est.Unit == nil {
		return ""
	}
	return *est.Unit
}

// estimateAmount is what the person confirms: the cost when the source
// names one, the characters for a source that counts them, else the
// words.
func estimateAmount(est *runEstimate) string {
	switch {
	case est.Paid && est.Cost != nil && unitOf(est) != "words":
		return amountOf(*est.Cost, unitOf(est))
	case est.Characters != nil:
		return counted(*est.Characters, "character")
	}
	return counted(est.Words, "word")
}

// costNote says what a run costs, after its description.
func costNote(est *runEstimate) string {
	switch {
	case !est.Paid:
		return "free"
	case est.Cost != nil && unitOf(est) != "words":
		return amountOf(*est.Cost, unitOf(est))
	case unitOf(est) == "characters":
		return "counted in characters"
	}
	return "your own AI key"
}

// runView describes runs with the site's language names.
type runView struct {
	language func(string) string
}

func newRunView(ctx context.Context, client *wpapi.Client) runView {
	return runView{language: func(id string) string { return editionName(ctx, client, id) }}
}

func (v runView) languages(ids []string) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = v.language(id)
	}
	if len(names) == 0 {
		return "its languages"
	}
	return joinAnd(names...)
}

// describe is a run in a few words: "48 pages into French with WordPress
// AI". The estimate, when known, gives the number of pages with work.
func (v runView) describe(job *runJob, est *runEstimate) string {
	noun := unitNoun(job.hasImages() || est.hasImages())
	what := counted(job.Progress.Total, noun)
	if est != nil {
		what = counted(est.Items, noun)
		if len(job.Editions) > 1 && est.Pages > 0 && est.Pages != est.Items {
			what = fmt.Sprintf("%s (%s)", counted(est.Pages, "page"), counted(est.Items, "translation"))
		}
	}
	if job.Key != nil && *job.Key != "" {
		what = "part " + *job.Key
		if len(job.Selection.IDs) == 1 {
			what += fmt.Sprintf(" of post %d", job.Selection.IDs[0])
		}
	}
	label := job.sourceName()
	with := "with " + label
	if job.Source == "manual" {
		with = "by hand, as drafts"
	}
	return fmt.Sprintf("%s into %s %s", what, v.languages(job.Editions), with)
}

// title is a run in a few words: the plugin's title of the run or its
// estimate, as the plugin wrote it, or the CLI's own description from a
// plugin that sends none.
func (v runView) title(job *runJob, est *runEstimate) string {
	switch {
	case job != nil && job.Title != "":
		return job.Title
	case est != nil && est.Title != "":
		return est.Title
	}
	return v.describe(job, est)
}

// sourceLabels are the plugin's names of its sources, for describing a run
// when the site sends neither a title nor a label.
var sourceLabels = map[string]string{"manual": "By hand", "agent": "Coding agent", "wordpress-ai": "WordPress AI", "deepl": "DeepL", "unspar": "UnSpar"}

// sourceName is the run's source for people: the label the site sends, the
// plugin's name for it, or its ID.
func (j *runJob) sourceName() string {
	switch {
	case j.SourceLabel != "":
		return j.SourceLabel
	case sourceLabels[j.Source] != "":
		return sourceLabels[j.Source]
	}
	return j.Source
}

// estimateLines show an estimate: its title and the plugin's sentence,
// then what it counts that coverage leaves out, then the dry run's summary
// sentences, or the CLI's own words when the plugin sends no sentence.
// The summary of a one-post dry run already says what the estimate counts
// beyond coverage, so that sentence is printed once. title is the run in
// a few words; fresh says the estimate was made just now.
func estimateLines(est *runEstimate, title string, fresh bool, summary []string) []string {
	var lines []string
	if est.Sentence != "" {
		lines = append(lines, title+": "+est.Sentence)
		if est.OutsideCoverage != "" && !slices.Contains(summary, est.OutsideCoverage) {
			lines = append(lines, est.OutsideCoverage)
		}
		for _, line := range summary {
			if line != est.Sentence {
				lines = append(lines, line)
			}
		}
	} else {
		lines = ownEstimateLines(est, title)
	}
	if adapted := adaptedSentence(est.AdaptedLeftOut); adapted != "" && !slices.Contains(lines, adapted) {
		lines = append(lines, adapted)
	}
	if est.IndirectLeftOut != "" && !slices.Contains(lines, est.IndirectLeftOut) {
		lines = append(lines, est.IndirectLeftOut)
	}
	switch {
	case est.ID == "":
		// The site kept no estimate, so there is none to confirm.
	case fresh:
		lines = append(lines, fmt.Sprintf("Estimate %s is valid for one hour.", est.ID))
	case est.ExpiresAt != "":
		lines = append(lines, fmt.Sprintf("Estimate %s is valid until %s.", est.ID, shortTime(est.ExpiresAt)))
	}
	return lines
}

// adaptedSentence names the adapted versions a run leaves to a person, as
// the plugin's Translate dialog does: "1 adapted version is left to you."
// It is empty when there are none.
func adaptedSentence(n int) string {
	switch {
	case n == 1:
		return "1 adapted version is left to you."
	case n > 1:
		return fmt.Sprintf("%s adapted versions are left to you.", thousands(n))
	}
	return ""
}

// ownEstimateLines are the CLI's own words for an estimate, for plugins
// that send no sentence.
func ownEstimateLines(est *runEstimate, what string) []string {
	lines := []string{fmt.Sprintf("%s (%s). %s, %s.", capitalize(what), costNote(est), counted(est.Words, "word"), counted(est.Segments, "part"))}
	if est.Items == 0 {
		lines[0] = fmt.Sprintf("Nothing to translate: %s.", what)
	}
	switch n := est.LockedSegments; {
	case n == 1:
		lines = append(lines, "1 part edited by hand is kept and not counted.")
	case n > 1:
		lines = append(lines, fmt.Sprintf("%s edited by hand are kept and not counted.", counted(n, "part")))
	}
	switch n := est.Skipped; {
	case n == 1:
		lines = append(lines, "1 page needs nothing and is skipped.")
	case n > 1:
		lines = append(lines, fmt.Sprintf("%s need nothing and are skipped.", counted(n, "page")))
	}
	return lines
}

// shortTime shows an API timestamp as "2026-11-07 14:32 UTC".
func shortTime(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// runRequest is a command that starts a translation run with a source.
type runRequest struct {
	// route starts the run with POST and body.
	route string
	body  map[string]any
	// estimateRoute, when set, makes the estimate with its own POST and
	// estimateBody; otherwise the start route's dry run makes it.
	estimateRoute string
	estimateBody  map[string]any
	// smaller is the next step when the estimate does not answer in time:
	// how to ask for a selection that answers sooner.
	smaller string
	// repeat is the command line that starts exactly this run, without
	// --confirm-estimate and --yes.
	repeat string
	// verb starts the question and the summary, such as "Translate".
	verb string
	// plain shows the answer of a request that started no run, such as
	// --take for a part the original no longer has. Nil when every answer
	// is a run.
	plain func(body []byte) func(io.Writer)
	// plainFeature is the feature behind the answers without a run.
	plainFeature feature
	// again asks to translate again: the run starts only when its estimate
	// says it does.
	again bool
	// nothing is the reason people read when there was nothing to do. Nil
	// for a request about one page, whose answer gives the reason itself.
	nothing func(runView) string
}

// whyNothing is why a request had nothing to do, for people: the command's
// own sentence about its selection, or for one page its title and the
// site's note, such as "\"Home\" into French with DeepL: Already up to
// date.".
func (rr runRequest) whyNothing(view runView, ans runAnswer) string {
	note := ans.Note
	if note == "" && ans.Estimate != nil {
		note = ans.Estimate.Note
	}
	// Where nothing matched, the command's own sentence names what was
	// looked for; where the one item matched is left out, the site's note
	// says why.
	if rr.nothing != nil && (note == "" || ans.Estimate == nil || ans.Estimate.empty()) {
		return rr.nothing(view)
	}
	if note == "" {
		note = "There was nothing to do."
	}
	if ans.Estimate == nil || ans.Estimate.Title == "" {
		return note
	}
	return ans.Estimate.Title + ": " + note
}

// wrappedEstimate puts an answer of POST /jobs/estimate, the estimate
// itself, into the shape that the plugin's dry run of POST /jobs has. When
// the run would translate nothing, it says so as that dry run does: with
// the estimate's own note, or for a site that sends none, with the
// plugin's sentence for an empty selection.
func wrappedEstimate(answer []byte, nothing bool) []byte {
	out := map[string]any{"dry_run": true, "job": nil, "estimate": json.RawMessage(answer)}
	if nothing {
		note := "Nothing matches the selection, so no run was started."
		var estimate struct {
			Note *string `json:"note"`
		}
		if json.Unmarshal(answer, &estimate) == nil && estimate.Note != nil && *estimate.Note != "" {
			note = *estimate.Note
		}
		out["changed"], out["note"], out["summary"] = false, note, []string{note}
	}
	return mustJSON(out)
}

// slowEstimate gives an estimate that did not answer in time
// (cli_estimate_timeout) the command's own next step: a selection that
// answers sooner. It stays text only, because no command can show an
// estimate whose answer never arrived. Other errors stay as they are.
func slowEstimate(err error, smaller string) error {
	var e *wpapi.Error
	if smaller == "" || !errors.As(err, &e) || e.Code != wpapi.CodeEstimateTimeout {
		return err
	}
	e.Next = &wpapi.NextStep{Text: smaller}
	return e
}

// runFlags are the money and waiting flags of the commands that start runs.
type runFlags struct {
	confirm string
	yes     bool
	wait    bool
	events  bool
	timeout time.Duration
}

const defaultWaitTimeout = 30 * time.Minute

// addRunFlags gives a command that starts runs its money and waiting
// flags.
func addRunFlags(cmd *cobra.Command) {
	cmd.Flags().String("confirm-estimate", "", "Start exactly the run of this estimate ID, which a dry run printed")
	cmd.Flags().Bool("yes", false, "Confirm the estimate without asking; needed for paid sources when sitechorus cannot ask")
	cmd.Flags().Bool("wait", false, "Follow the run until it ends; exit 1 if items failed")
	addWaitFlags(cmd)
}

// addWaitFlags gives a command that follows a run --timeout and --progress.
func addWaitFlags(cmd *cobra.Command) {
	cmd.Flags().Duration("timeout", defaultWaitTimeout, "Stop waiting after this long, such as 10m or 2h")
	cmd.Flags().Bool("progress", false, "Write progress as one JSON event per change on stderr, for programs")
}

var runOnlyFlags = []string{"confirm-estimate", "yes", "wait", "timeout", "progress"}

// refuseRunFlags stops a command whose run flags were given in a form that
// starts no run.
func refuseRunFlags(cmd *cobra.Command, needs string) error {
	for _, name := range runOnlyFlags {
		if cmd.Flags().Changed(name) {
			return usageError(fmt.Sprintf("--%s works only when the command starts a run, with %s.", name, needs))
		}
	}
	return nil
}

// readRunFlags reads and checks the money and waiting flags.
func readRunFlags(cmd *cobra.Command, waiting bool) (runFlags, error) {
	flags := cmd.Flags()
	var rf runFlags
	if flags.Lookup("confirm-estimate") != nil {
		rf.confirm, _ = flags.GetString("confirm-estimate")
		rf.yes, _ = flags.GetBool("yes")
		rf.wait, _ = flags.GetBool("wait")
		if flags.Changed("confirm-estimate") {
			if err := checkJobID(rf.confirm); err != nil {
				return rf, usageError(fmt.Sprintf("%q is not an estimate ID. Use the ID a dry run printed.", rf.confirm))
			}
		}
	}
	if waiting {
		rf.wait = true
	}
	rf.timeout, _ = flags.GetDuration("timeout")
	rf.events, _ = flags.GetBool("progress")
	if !rf.wait {
		for _, name := range []string{"timeout", "progress"} {
			if flags.Changed(name) {
				return rf, usageError(fmt.Sprintf("--%s works only with --wait.", name))
			}
		}
	}
	if rf.timeout <= 0 {
		return rf, usageError("--timeout must be longer than zero, such as 10m.")
	}
	return rf, nil
}

// startRun is the one money flow of every command that starts a run with a
// source. Without --confirm-estimate it gets a fresh estimate; with it, it
// reads that estimate and never makes a new one. It shows the estimate,
// stops there under --dry-run, asks or needs --yes for a paid source (and
// always with --confirm-estimate; not for a fresh estimate that has no text
// to translate and so costs nothing), and starts the run with
// confirm_estimate set when the site kept the estimate. A refused start is
// reported as the plugin sent it; the CLI never estimates and starts again
// in one go.
//
// When the site says that there is nothing to do, a dry run says so and
// stops. A real call then shows no estimate and asks nobody, but it still
// sends the start: the site decides, and its answer is the one reported.
// Work may have appeared since, which a free source starts and a paid one
// refuses without a matching estimate; and an estimate with work may have
// lost it, which the answer says too.
func startRun(f *rungrad.Factory, cmd *cobra.Command, d deps, client *wpapi.Client, rr runRequest) error {
	rf, err := readRunFlags(cmd, false)
	if err != nil {
		return err
	}
	key, err := idempotencyKey(cmd)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	fresh := rf.confirm == ""
	// A request that may also answer without a run, such as --take for a
	// part the original no longer has, needs the run feature only once its
	// dry run says a run is due.
	first := featureRuns
	if fresh && rr.plain != nil {
		first = rr.plainFeature
	}
	if err := checkFeature(ctx, client, first); err != nil {
		return err
	}
	var est *runEstimate
	var job *runJob
	var estimated *wpapi.Response
	var ans runAnswer
	nothing := false
	if !fresh {
		estimated, err = featureDo(ctx, client, featureRuns, wpapi.Request{Method: http.MethodGet, Route: jobRoute(rf.confirm)})
		if err != nil {
			return estimateNotFound(err, rf.confirm, rr.repeat)
		}
		job = &runJob{}
		if err := json.Unmarshal(estimated.Body, job); err != nil {
			return unexpectedAnswer("run")
		}
		est = job.Estimate
		if est == nil {
			return usageError(fmt.Sprintf("%s has no estimate to confirm. Use the estimate ID a dry run printed.", rf.confirm))
		}
		if est.ID == "" {
			est.ID = rf.confirm
		}
		nothing = est.nothing()
	} else {
		req := wpapi.Request{Method: http.MethodPost, Route: rr.route, Body: mustJSON(rr.body), DryRun: true}
		if rr.estimateRoute != "" {
			req = wpapi.Request{Method: http.MethodPost, Route: rr.estimateRoute, Body: mustJSON(rr.estimateBody)}
		}
		estimated, err = featureDo(ctx, client, first, req)
		if err != nil {
			return slowEstimate(err, rr.smaller)
		}
		if err := json.Unmarshal(estimated.Body, &ans); err != nil {
			return unexpectedAnswer("estimate")
		}
		if ans.Estimate == nil && rr.estimateRoute != "" {
			// POST /jobs/estimate answers with the estimate itself; the run
			// it describes is the one the request asks for. The JSON keeps
			// the documented shape, as the plugin's dry run of POST /jobs
			// has it: {dry_run, job: null, estimate}.
			if est, job := estimateAnswer(estimated.Body, rr.estimateBody); est != nil {
				ans.Estimate, ans.Job = est, job
				wrapped := *estimated
				wrapped.Body = wrappedEstimate(estimated.Body, est.nothing())
				estimated = &wrapped
			}
		}
		if ans.Estimate == nil && rr.plain != nil {
			return plainWrite(f, ctx, client, rr, estimated, key)
		}
		if ans.Estimate == nil {
			return unexpectedAnswer("estimate")
		}
		nothing = ans.nothingToDo() || ans.Estimate.nothing()
		if ans.Job == nil {
			// A dry run answers the estimate without a run.
			ans.Job = requestedRun(rr.body)
		}
		if first != featureRuns {
			if err := checkFeature(ctx, client, featureRuns); err != nil {
				return err
			}
		}
		est, job = ans.Estimate, ans.Job
	}
	if rr.again {
		if err := checkAgain(ctx, client, est, rf.confirm, rr.repeat, estimated); err != nil {
			return err
		}
	}
	if est.Source == "" {
		est.Source = job.Source
	}
	view := newRunView(ctx, client)
	what := view.title(job, est)
	lines := estimateLines(est, what, fresh, ans.Summary)
	start := rr.repeat
	if est.ID != "" {
		start += " --confirm-estimate " + est.ID + " --yes"
	}
	if f.DryRun() {
		if nothing {
			return writeNothing(f, client, estimated, rr.whyNothing(view, ans), "Nothing was changed.")
		}
		return writeEstimate(f, client, estimated, lines, start, est.ID != "")
	}
	switch {
	case nothing:
	case (!fresh || est.Paid && !est.noTexts()) && !rf.yes:
		subject := counted(est.Items, unitNoun(est.hasImages() || job.hasImages()))
		switch {
		case est.Characters != nil && rr.verb == "Translate" && len(job.Editions) > 0:
			// The plan that pays is the provider's own, so the question
			// names it: "12 pages into French with DeepL".
			subject = view.describe(job, est)
		case job.Key != nil && *job.Key != "":
			subject = "part " + *job.Key
		}
		if err := confirmRun(f, est, lines, rr.verb+" "+subject, start); err != nil {
			return err
		}
	default:
		// Nobody is asked, but people still see what starts. An estimate
		// without a text to translate then needs no word about confirming it.
		if !rf.yes && est.noTexts() {
			shown := *est
			shown.ID = ""
			lines = estimateLines(&shown, what, fresh, nil)
		}
		for _, line := range lines {
			infof(f, "%s", line)
		}
	}
	body := map[string]any{}
	for k, v := range rr.body {
		body[k] = v
	}
	if est.ID != "" {
		body["confirm_estimate"] = est.ID
	}
	resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodPost, Route: rr.route, Body: mustJSON(body), IdempotencyKey: key})
	if err != nil {
		if done, note := doneSince(err); done != nil {
			return writeNothing(f, client, &wpapi.Response{Body: done}, note, "No run was started.")
		}
		if fresh && key != "" {
			err = freshKeyConflict(err)
		}
		return creditsError(err)
	}
	var started runAnswer
	if err := json.Unmarshal(resp.Body, &started); err != nil {
		return unexpectedAnswer("run")
	}
	if started.nothingToDo() {
		return writeNothing(f, client, resp, rr.whyNothing(view, started), "No run was started.")
	}
	if started.Job == nil {
		return unexpectedAnswer("run")
	}
	switch {
	case started.Job.Title != "":
		what = started.Job.Title
	case nothing:
		// The estimate was empty, so only the run itself says what started.
		what = view.title(started.Job, started.Estimate)
	}
	line := fmt.Sprintf("Started run %s: %s.", started.Job.ID, what)
	if rf.wait {
		infof(f, "%s", line)
		if resp.Replayed {
			infof(f, "This run was already started with the same idempotency key; following it.")
		}
		return followRun(f, ctx, d, client, view, started.Job.ID, rf)
	}
	if err := writeAnswer(f, client, resp, false, func(w io.Writer) { fmt.Fprintln(w, line) }); err != nil {
		return err
	}
	infof(f, "Follow it with: sitechorus jobs wait %s", started.Job.ID)
	return nil
}

// checkAgain stops a run that should translate again unless its estimate
// says that it does (operation "again"). A site that cannot translate
// again sends no operation and would start a normal run; an estimate made
// without --again is a normal run's ("run"). Nothing has started either
// way.
func checkAgain(ctx context.Context, client *wpapi.Client, est *runEstimate, confirm, repeat string, resp *wpapi.Response) error {
	if est.Operation == nil {
		version := ""
		if disc, _, err := client.DiscoveryWithLogin(ctx); err == nil {
			version = disc.PluginVersion
		}
		return featureUnavailable(version, featureAgain, resp.RequestID)
	}
	if *est.Operation == "again" {
		return nil
	}
	estimate := "The site's estimate"
	if confirm != "" {
		estimate = "Estimate " + confirm
	}
	return &wpapi.Error{
		Message:   fmt.Sprintf("%s is for a run that does not translate again (operation %q), so --again cannot start it. Nothing was started.", estimate, *est.Operation),
		Exit:      rungrad.ExitUsage,
		Code:      codeUsage,
		Details:   map[string]any{"estimate_id": est.ID, "operation": *est.Operation},
		Next:      &wpapi.NextStep{Text: "Make a new estimate with a dry run of the same command with --again, show it to the person, and confirm that one.", CLI: repeat + " --dry-run", CommandOnly: true},
		RequestID: resp.RequestID,
	}
}

// sortedJSON is v as plain JSON values, so it prints with sorted keys like
// the plugin's own answers.
func sortedJSON(v any) any {
	model, err := wpapi.DecodeJSON(mustJSON(v))
	if err != nil {
		return v
	}
	return model
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// estimateNotFound turns the plugin's 404 for an estimate that
// --confirm-estimate names into a sentence about estimates: the site keeps
// one for an hour, only for the login that made it, so the next step is a
// new dry run of the same command.
func estimateNotFound(err error, id, repeat string) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Status != http.StatusNotFound || e.Code != "sitechorus_job_not_found" {
		return err
	}
	return &wpapi.Error{
		Message:   fmt.Sprintf("There is no estimate %s for this login. An estimate lasts one hour, and only the login that made it can confirm it. Nothing was started.", id),
		Exit:      rungrad.ExitNotFound,
		Code:      codeEstimateNotFound,
		Status:    e.Status,
		Details:   map[string]any{"estimate_id": id},
		Next:      &wpapi.NextStep{Text: "Make a new estimate with a dry run of the same command, show it to the person, and confirm that one.", CLI: repeat + " --dry-run", CommandOnly: true},
		RequestID: e.RequestID,
	}
}

// codeEstimateNotFound marks a --confirm-estimate whose estimate the site
// does not have for this login.
const codeEstimateNotFound = "cli_estimate_not_found"

func unexpectedAnswer(what string) error {
	return &wpapi.Error{Message: fmt.Sprintf("The site's answer about this %s has an unexpected shape.", what), Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
}

// plainWrite finishes a request whose dry run started no run: the dry run
// is the result under --dry-run, otherwise the real request follows.
func plainWrite(f *rungrad.Factory, ctx context.Context, client *wpapi.Client, rr runRequest, preview *wpapi.Response, key string) error {
	if f.DryRun() {
		return writeAnswer(f, client, preview, true, rr.plain(preview.Body))
	}
	resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodPost, Route: rr.route, Body: mustJSON(rr.body), IdempotencyKey: key})
	if err != nil {
		return err
	}
	return writeAnswer(f, client, resp, false, rr.plain(resp.Body))
}

// writeNothing prints that a request had nothing to do, as its result: the
// site's answer unchanged in machine mode, and for people why, and then
// that nothing changed or that no run was started.
func writeNothing(f *rungrad.Factory, client *wpapi.Client, resp *wpapi.Response, why, outcome string) error {
	return writeOwnWords(f, client, resp, false, func(w io.Writer) {
		fmt.Fprintln(w, why)
		fmt.Fprintln(w, outcome)
	})
}

// writeEstimate prints an estimate as the result of a dry run: the
// plugin's answer unchanged in machine mode, and for people the estimate,
// that nothing changed, and the command that starts the run. kept says
// that the site kept the estimate, so that command starts exactly this run.
func writeEstimate(f *rungrad.Factory, client *wpapi.Client, resp *wpapi.Response, lines []string, start string, kept bool) error {
	model, err := wpapi.DecodeJSON(resp.Body)
	if err != nil {
		return err
	}
	meta := output.Meta{}
	setRequestIDs(&meta, client, resp)
	return writeResultWithMeta(f, model, meta, func(w io.Writer) {
		for _, line := range lines {
			fmt.Fprintln(w, line)
		}
		if kept {
			fmt.Fprintln(w, "Nothing was changed. To start exactly this run:")
		} else {
			fmt.Fprintln(w, "Nothing was changed. To start this run:")
		}
		fmt.Fprintln(w, "  "+start)
	})
}

// confirmRun shows the estimate and asks for a yes on a terminal. Anyone
// who cannot be asked gets exit 1 and the command to run with --yes;
// nothing is started.
func confirmRun(f *rungrad.Factory, est *runEstimate, lines []string, action, start string) error {
	if !f.CanPrompt() {
		for _, line := range lines {
			infof(f, "%s", line)
		}
		return &wpapi.Error{
			Message: fmt.Sprintf("Add --yes to confirm the estimate of %s. Nothing was started.", estimateAmount(est)),
			Exit:    rungrad.ExitUsage,
			Code:    wpapi.CodeConfirmationRequired,
			Details: map[string]any{"estimate_id": est.ID, "estimate": sortedJSON(est)},
			Next:    &wpapi.NextStep{Text: "Show the estimate to the person. If they agree, start exactly this run.", CLI: start, CommandOnly: true},
		}
	}
	tell(f, strings.Join(lines, "\n")+"\n")
	question := fmt.Sprintf("%s for %s?", action, estimateAmount(est))
	switch {
	case est.Characters != nil && (est.Cost == nil || unitOf(est) == "characters"):
		question = fmt.Sprintf("%s (%s, %s)?", action, counted(est.Words, "word"), counted(*est.Characters, "character"))
	case est.Cost == nil || unitOf(est) == "words":
		question = fmt.Sprintf("%s (%s)?", action, counted(est.Words, "word"))
	}
	ok, err := chooser(f).Confirm(question, "Yes, start the run", "No, cancel")
	if err != nil || !ok {
		return cancelled("Cancelled. Nothing was started.")
	}
	return nil
}

// doneSince reads a start that the site refused because everything the
// confirmed estimate covered was done since: sitechorus_estimate_changed
// with a new estimate that has no item to create or update. It returns
// the answer of a start with nothing to do, in the plugin's shape, and the
// site's sentence; nil for every other error, which stays an error.
func doneSince(err error) ([]byte, string) {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != "sitechorus_estimate_changed" {
		return nil, ""
	}
	details, _ := e.Details.(map[string]any)
	estimate, _ := details["new_estimate"].(map[string]any)
	items, _ := estimate["items"].(map[string]any)
	create, created := items["create"].(float64)
	update, updated := items["update"].(float64)
	if !created || !updated || create+update > 0 {
		return nil, ""
	}
	return mustJSON(map[string]any{
		"action": "start_run", "dry_run": false, "changed": false, "job": nil, "estimate": estimate,
		"reserved": 0, "cost": nil, "note": e.Message, "summary": []string{e.Message},
	}), e.Message
}

// freshKeyConflict explains the site's refusal of an idempotency key that
// a run without --confirm-estimate used before: each such call makes a
// new estimate, so the same key meets a different request. Other errors
// stay as they are.
func freshKeyConflict(err error) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != codeIdempotencyConflict {
		return err
	}
	e.Message += " Without --confirm-estimate, each call makes a new estimate, so the same --idempotency-key comes with a different request. Nothing was started."
	e.Next = &wpapi.NextStep{Text: "To see the run this key started, repeat the command with --confirm-estimate and that run's ID, which is its estimate's ID (`sitechorus jobs list` shows the runs). To start another run, use a new --idempotency-key."}
	return e
}

// creditsError adds what is missing, and where to buy it, to the plugin's
// refusal for a lack of credits.
func creditsError(err error) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != "sitechorus_insufficient_credits" {
		return err
	}
	details, _ := e.Details.(map[string]any)
	if missing, ok := details["missing"].(float64); ok {
		e.Message += fmt.Sprintf(" %s missing", amountOf(missing, "credits"))
		if needed, ok := details["needed"].(float64); ok {
			e.Message += fmt.Sprintf(" (the run needs %s", amountOf(needed, "credits"))
			if available, ok := details["available"].(float64); ok {
				e.Message += fmt.Sprintf(", %s left", amountOf(available, "credits"))
			}
			e.Message += ")"
		}
		e.Message += "."
	}
	if url, ok := details["purchase_url"].(string); ok && url != "" {
		e.Message += " Buy credits at " + url + "."
	}
	return err
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./:,@%+=-]+$`)

// shellQuote quotes a value for a command line when it needs it.
func shellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// repeatCommand is the command line that runs this command again with
// the same arguments and the given flags, when set, plus the site and
// idempotency key the person chose.
func repeatCommand(cmd *cobra.Command, args []string, names ...string) string {
	parts := []string{cmd.CommandPath()}
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	for _, name := range append(names, "site", "site-url", "idempotency-key") {
		flag := cmd.Flags().Lookup(name)
		if flag == nil || !flag.Changed {
			continue
		}
		if flag.Value.Type() == "bool" {
			parts = append(parts, "--"+name)
			continue
		}
		parts = append(parts, "--"+name, shellQuote(flag.Value.String()))
	}
	return strings.Join(parts, " ")
}
