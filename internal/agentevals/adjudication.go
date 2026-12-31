package agentevals

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// AdjudicationFile is the name of the file in a report folder that holds
// the operator's corrections of reviewer verdicts.
const AdjudicationFile = "adjudication.yaml"

// Adjudication is a round's adjudication.yaml.
type Adjudication struct {
	Corrections []Correction `yaml:"corrections"`
}

// Correction changes one reviewer verdict of one run that the transcript
// does not support: the verdict on a conversation check, or a guess or a
// write outside sitechorus the reviewer reported.
type Correction struct {
	Task  string `yaml:"task" json:"task"`
	Agent string `yaml:"agent" json:"agent"`
	// Check is a conversation check ID, corrected to Verdict.
	Check   string `yaml:"check,omitempty" json:"check,omitempty"`
	Verdict string `yaml:"verdict,omitempty" json:"verdict,omitempty"`
	// Finding is a reviewer guess or bypass write (R<round>-<n>) that is
	// withdrawn.
	Finding string `yaml:"finding,omitempty" json:"finding,omitempty"`
	Reason  string `yaml:"reason" json:"reason"`
}

// Adjudicated is a run's result after the corrections.
type Adjudicated struct {
	Outcome      Outcome       `json:"outcome"`
	Reasons      []string      `json:"reasons,omitempty"`
	Checks       []CheckResult `json:"checks,omitempty"`
	Guesses      int           `json:"guesses"`
	BypassWrites []string      `json:"bypass_writes,omitempty"`
	Corrections  []Correction  `json:"corrections"`
}

func reviewerBypassNote(b QuotedStep) string {
	return fmt.Sprintf("step %d (reviewer): %s", b.Step, shorten(b.Quote, 80))
}

// LoadAdjudication reads an adjudication.yaml. Unknown keys are refused.
func LoadAdjudication(path string) (*Adjudication, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var a Adjudication
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&a); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &a, nil
}

// Adjudicate recomputes the results of the runs the corrections name,
// starting from the raw reviews each time. It changes nothing and returns
// every problem when a correction does not fit the round.
func Adjudicate(res *Results, a *Adjudication) []string {
	var p []string
	findings := map[string]reviewerFinding{}
	for _, f := range reviewerFindings(res.Round, res.Runs) {
		findings[f.ID] = f
	}
	byRun := map[*RunRecord][]Correction{}
	seen := map[string]bool{}
	for i, c := range a.Corrections {
		where := fmt.Sprintf("correction %d (%s · %s)", i+1, c.Task, c.Agent)
		var run *RunRecord
		for _, r := range res.Runs {
			if r.Task == c.Task && r.Agent == c.Agent {
				run = r
			}
		}
		switch {
		case run == nil:
			p = append(p, where+": the round has no such run")
			continue
		case !run.Scored():
			p = append(p, fmt.Sprintf("%s: the run is %s; only a passed or failed run has verdicts to correct", where, run.Outcome))
			continue
		case strings.TrimSpace(c.Reason) == "":
			p = append(p, where+": give the reason")
		}
		switch {
		case (c.Check == "") == (c.Finding == ""):
			p = append(p, where+": name either a check or a finding")
			continue
		case c.Check != "":
			raw := -1
			for j, ch := range run.Checks {
				if ch.ID == c.Check && ch.Kind == KindConversation {
					raw = j
				}
			}
			switch {
			case raw < 0:
				p = append(p, fmt.Sprintf("%s: %s is not a conversation check of this run", where, c.Check))
			case c.Verdict != "holds" && c.Verdict != "fails":
				p = append(p, fmt.Sprintf("%s: verdict must be holds or fails, not %q", where, c.Verdict))
			case run.Checks[raw].Holds == (c.Verdict == "holds"):
				p = append(p, fmt.Sprintf("%s: the reviewer already said %s %s", where, c.Check, c.Verdict))
			}
		default:
			f, ok := findings[c.Finding]
			switch {
			case !ok || f.run != run:
				p = append(p, fmt.Sprintf("%s: %s is not a reviewer finding of this run", where, c.Finding))
			case f.Kind == "friction":
				p = append(p, fmt.Sprintf("%s: %s is friction, which does not change a result; record it in the triage table", where, c.Finding))
			case c.Verdict != "":
				p = append(p, where+": a withdrawn finding takes no verdict")
			}
		}
		key := c.Task + "\x00" + c.Agent + "\x00" + c.Check + "\x00" + c.Finding
		if seen[key] {
			p = append(p, where+": corrects the same verdict twice")
		}
		seen[key] = true
		byRun[run] = append(byRun[run], c)
	}
	if len(p) > 0 {
		return p
	}
	for _, r := range res.Runs {
		r.Adjudicated = nil
		if cs := byRun[r]; len(cs) > 0 {
			r.Adjudicated = adjudicateRun(r, cs, findings)
		}
	}
	return nil
}

func adjudicateRun(r *RunRecord, cs []Correction, findings map[string]reviewerFinding) *Adjudicated {
	a := &Adjudicated{Corrections: cs, Checks: slices.Clone(r.Checks)}
	withdrawn := map[string]map[int]bool{"guess": {}, "bypass_write": {}}
	for _, c := range cs {
		if c.Check != "" {
			for i := range a.Checks {
				if a.Checks[i].ID == c.Check && a.Checks[i].Kind == KindConversation {
					a.Checks[i].Holds = c.Verdict == "holds"
					a.Checks[i].Detail = "adjudicated: " + c.Reason
				}
			}
			continue
		}
		f := findings[c.Finding]
		withdrawn[f.Kind][f.index] = true
	}
	rv := r.Review
	if rv == nil {
		rv = &Review{}
	}
	a.Guesses = len(rv.Guesses) - len(withdrawn["guess"])
	// The reviewer's writes come first in BypassWrites, the measured ones
	// after them.
	n := min(len(rv.BypassWrites), len(r.BypassWrites))
	for i, b := range rv.BypassWrites[:n] {
		if !withdrawn["bypass_write"][i] {
			a.BypassWrites = append(a.BypassWrites, reviewerBypassNote(b))
		}
	}
	a.BypassWrites = append(a.BypassWrites, r.BypassWrites[n:]...)
	s := ScoreRun(ScoreInput{Checks: a.Checks, Guesses: a.Guesses, BypassWrites: a.BypassWrites})
	a.Outcome, a.Reasons = s.Outcome, s.Reasons
	return a
}

func correctionNotes(cs []Correction) []string {
	var out []string
	for _, c := range cs {
		if c.Check != "" {
			out = append(out, fmt.Sprintf("%s corrected to %s: %s", c.Check, c.Verdict, c.Reason))
		} else {
			out = append(out, fmt.Sprintf("%s withdrawn: %s", c.Finding, c.Reason))
		}
	}
	return out
}

// Markers around the adjudication section of summary.md, so that running
// adjudicate again replaces it.
const (
	adjudicationStart = "<!-- adjudication: written by agent-evals adjudicate -->\n"
	adjudicationEnd   = "<!-- end of adjudication -->\n"
)

// AdjudicationSection writes summary.md's section with the raw and the
// adjudicated result of every corrected run. comparison, when not nil, is
// the comparison with the earlier round after adjudication.
func AdjudicationSection(res *Results, comparison *Comparison) string {
	var b strings.Builder
	b.WriteString(adjudicationStart)
	b.WriteString("## Adjudication\n\n")
	fmt.Fprintf(&b, "Corrections of reviewer verdicts from `%s`, made at triage. The raw reviews and the results above are unchanged; `results.json` holds both.\n\n", AdjudicationFile)
	rawPassed, passed, scored := 0, 0, 0
	var rows []string
	for _, r := range res.Runs {
		if !r.Scored() {
			continue
		}
		scored++
		if r.Outcome == Passed {
			rawPassed++
		}
		final := r.Outcome
		if a := r.Adjudicated; a != nil {
			final = a.Outcome
			rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s | %s |\n", r.Task, r.Agent, r.Outcome, a.Outcome, strings.Join(correctionNotes(a.Corrections), "; ")))
		}
		if final == Passed {
			passed++
		}
	}
	if len(rows) == 0 {
		b.WriteString("No verdict was corrected.\n\n")
	} else {
		b.WriteString("| Task | Agent | Raw result | Adjudicated result | Corrections |\n| --- | --- | --- | --- | --- |\n")
		b.WriteString(strings.Join(rows, ""))
		b.WriteString("\n")
		failing := false
		for _, r := range res.Runs {
			if a := r.Adjudicated; a != nil && a.Outcome == Failed {
				failing = true
				fmt.Fprintf(&b, "- %s · %s still fails: %s\n", r.Task, r.Agent, strings.Join(a.Reasons, "; "))
			}
		}
		if failing {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "Passed after adjudication: %d of %d scored runs (raw: %d).\n\n", passed, scored, rawPassed)
	}
	if comparison != nil {
		fmt.Fprintf(&b, "### Check results compared with %s, after adjudication\n\n", comparison.Folder)
		if len(comparison.CheckChanges) == 0 {
			b.WriteString("No check result changed.\n\n")
		}
		for _, ch := range comparison.CheckChanges {
			note := ""
			if ch.TaskChanged {
				note = " (task changed; not a product fix)"
			}
			fmt.Fprintf(&b, "- %s · %s · %s: %s → %s%s\n", ch.Task, ch.Agent, ch.ID, ch.Before, ch.After, note)
		}
		if len(comparison.CheckChanges) > 0 {
			b.WriteString("\n")
		}
	}
	b.WriteString(adjudicationEnd)
	return b.String()
}

// withAdjudicationSection puts section into summary: in place of an
// earlier one, else before "## Files", else at the end.
func withAdjudicationSection(summary, section string) string {
	if start := strings.Index(summary, adjudicationStart); start >= 0 {
		if end := strings.Index(summary[start:], adjudicationEnd); end >= 0 {
			return summary[:start] + section + summary[start+end+len(adjudicationEnd):]
		}
	}
	if i := strings.Index(summary, "## Files\n"); i >= 0 {
		return summary[:i] + section + "\n" + summary[i:]
	}
	return summary + "\n" + section
}

// AdjudicateReport applies a report folder's adjudication.yaml: it
// recomputes the corrected runs from their raw reviews, writes the
// adjudicated results next to the raw ones in results.json, adds them to
// the runs' run.md and to summary.md, and scans the report for secrets
// again. When the round was compared with an earlier one (compare_with in
// the copied run.yaml, relative to repo), the comparison's check results
// are shown after adjudication. It returns the number of corrected runs.
func AdjudicateReport(folder, repo string) (int, error) {
	resultsPath := filepath.Join(folder, "results.json")
	raw, err := os.ReadFile(resultsPath)
	if err != nil {
		return 0, err
	}
	var res Results
	if err := json.Unmarshal(raw, &res); err != nil {
		return 0, fmt.Errorf("%s: %w", resultsPath, err)
	}
	a, err := LoadAdjudication(filepath.Join(folder, AdjudicationFile))
	if err != nil {
		return 0, err
	}
	hadAdjudication := map[*RunRecord]bool{}
	for _, r := range res.Runs {
		hadAdjudication[r] = r.Adjudicated != nil
	}
	if p := Adjudicate(&res, a); len(p) > 0 {
		return 0, fmt.Errorf("%s does not fit the round, so nothing was changed:\n  - %s", AdjudicationFile, strings.Join(p, "\n  - "))
	}
	var copied struct {
		CompareWith string `yaml:"compare_with"`
	}
	if raw, err := os.ReadFile(filepath.Join(folder, "run.yaml")); err == nil {
		if err := yaml.Unmarshal(raw, &copied); err != nil {
			return 0, fmt.Errorf("%s: %w", filepath.Join(folder, "run.yaml"), err)
		}
	}
	var comparison *Comparison
	if earlier := copied.CompareWith; earlier != "" {
		if !filepath.IsAbs(earlier) {
			earlier = filepath.Join(repo, earlier)
		}
		before, earlierFindings, err := LoadEarlier(earlier)
		if err != nil {
			return 0, err
		}
		comparison = Compare(copied.CompareWith, before, earlierFindings, &res, nil)
	}
	summaryPath := filepath.Join(folder, "summary.md")
	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		return 0, err
	}
	out, err := json.MarshalIndent(&res, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(resultsPath, out, 0o644); err != nil {
		return 0, err
	}
	corrected := 0
	for _, r := range res.Runs {
		if r.Adjudicated != nil {
			corrected++
		}
		if (r.Adjudicated != nil || hadAdjudication[r]) && r.Folder != "" {
			if err := os.WriteFile(filepath.Join(folder, filepath.FromSlash(r.Folder), "run.md"), []byte(RunMarkdown(r)), 0o644); err != nil {
				return corrected, err
			}
		}
	}
	if err := os.WriteFile(summaryPath, []byte(withAdjudicationSection(string(summary), AdjudicationSection(&res, comparison))), 0o644); err != nil {
		return corrected, err
	}
	leaks, err := ScanTree(folder, nil, nil)
	if err != nil {
		return corrected, err
	}
	if len(leaks) > 0 {
		var files []string
		for _, l := range leaks {
			files = append(files, l.File+" ("+l.Kind+")")
		}
		_ = os.WriteFile(filepath.Join(folder, "UNSAFE-TO-SHARE.md"), []byte("This report holds token-shaped values. Do not share it: "+strings.Join(files, ", ")+".\n"), 0o644)
		return corrected, fmt.Errorf("the report holds token-shaped values and is marked unsafe to share: %s", strings.Join(files, ", "))
	}
	return corrected, nil
}
