package agentevals

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Round is one round's data: what the report is written from.
type Round struct {
	RunID    string
	Started  time.Time
	Finished time.Time
	RunFile  *RunFile
	Versions Versions
	Inputs   Inputs
	// Suite is every task, for the counts.
	Suite []*Task
	// Runnable are the tasks whose requirements this round's lab met.
	Runnable map[string]bool
	// Verified are the tasks verify passed on this plugin version.
	Verified   map[string]bool
	Runs       []*RunRecord
	NotRun     []NotRunTask
	Findings   []Finding
	Comparison *Comparison
	// Unsafe lists secrets the final scan found in the report.
	Unsafe []Leak
}

// Versions identify what ran.
type Versions struct {
	PluginCommit     string `json:"plugin_commit" yaml:"plugin_commit"`
	PluginDirty      bool   `json:"plugin_dirty" yaml:"plugin_dirty"`
	SitechorusCommit string `json:"sitechorus_commit" yaml:"sitechorus_commit"`
	SitechorusDirty  bool   `json:"sitechorus_dirty" yaml:"sitechorus_dirty"`
	WordPress        string `json:"wordpress" yaml:"wordpress"`
	ClaudeCode       string `json:"claude_code,omitempty" yaml:"claude_code,omitempty"`
	Codex            string `json:"codex,omitempty" yaml:"codex,omitempty"`
}

// Inputs are the hashes of the files a round's results depend on.
type Inputs struct {
	Skill    string            `json:"skill"`
	Rubric   string            `json:"rubric"`
	Baseline string            `json:"launch_baseline"`
	Tasks    map[string]string `json:"tasks"`
}

// RunRecord is one task run by one agent.
type RunRecord struct {
	Task     string        `json:"task"`
	Agent    string        `json:"agent"`
	Sentence string        `json:"sentence"`
	Model    string        `json:"model"`
	Effort   string        `json:"effort"`
	Lab      string        `json:"lab"`
	Outcome  Outcome       `json:"outcome"`
	Reasons  []string      `json:"reasons,omitempty"`
	Notes    []string      `json:"notes,omitempty"`
	Sessions []string      `json:"sessions,omitempty"`
	Started  time.Time     `json:"started"`
	Finished time.Time     `json:"finished"`
	Checks   []CheckResult `json:"checks,omitempty"`
	Metrics  Metrics       `json:"metrics"`
	Guesses  int           `json:"guesses"`
	// BypassWrites are the writes outside sitechorus, mechanical and from
	// the reviewer.
	BypassWrites []string     `json:"bypass_writes,omitempty"`
	Review       *Review      `json:"review,omitempty"`
	Invocations  []Invocation `json:"invocations,omitempty"`
	Attempt      int          `json:"attempt"`
	// Folder is the run's evidence folder, relative to the report.
	Folder string `json:"folder"`
	// LeftInPlace is a throwaway home kept because it holds session records.
	LeftInPlace string `json:"left_in_place,omitempty"`
	// Adjudicated is the result after the operator's corrections in the
	// round's adjudication.yaml. The fields above stay as the round wrote
	// them.
	Adjudicated *Adjudicated `json:"adjudicated,omitempty"`
}

// Scored reports a run that passed or failed.
func (r *RunRecord) Scored() bool { return r.Outcome == Passed || r.Outcome == Failed }

// FinalChecks are the run's check results after adjudication.
func (r *RunRecord) FinalChecks() []CheckResult {
	if r.Adjudicated != nil {
		return r.Adjudicated.Checks
	}
	return r.Checks
}

// Invocation is one start of an agent or the reviewer.
type Invocation struct {
	Who       string         `json:"who"`
	Turn      int            `json:"turn,omitempty"`
	Program   string         `json:"program"`
	Args      []string       `json:"args"`
	Dir       string         `json:"dir"`
	EnvNames  []string       `json:"env_names"`
	Version   string         `json:"version,omitempty"`
	SessionID string         `json:"session_id,omitempty"`
	Health    *HealthReceipt `json:"health_receipt,omitempty"`
	Started   time.Time      `json:"started"`
	Finished  time.Time      `json:"finished"`
	ExitCode  int            `json:"exit_code"`
	Startup   *Startup       `json:"startup,omitempty"`
}

// NotRunTask is a task (or a task for one agent) that did not run.
type NotRunTask struct {
	Task   string `json:"task"`
	Agent  string `json:"agent,omitempty"`
	Reason string `json:"reason"`
}

// Finding is one problem with a stable ID.
type Finding struct {
	ID     string `yaml:"id"`
	Source string `yaml:"source"`
	Kind   string `yaml:"kind"`
	// Command is the command path, the tool or the task it concerns.
	Command string `yaml:"command,omitempty"`
	Code    string `yaml:"code,omitempty"`
	Cause   string `yaml:"cause"`
	Pointer string `yaml:"pointer,omitempty"`
	Note    string `yaml:"note"`
	// RecursFrom is the earlier finding this one repeats, recorded at
	// triage.
	RecursFrom  string       `yaml:"recurs_from,omitempty"`
	Occurrences []Occurrence `yaml:"occurrences"`
}

// Occurrence is where a finding happened.
type Occurrence struct {
	Task  string `yaml:"task"`
	Agent string `yaml:"agent"`
	Step  int    `yaml:"step,omitempty"`
	Quote string `yaml:"quote,omitempty"`
}

// MechanicalID gives a mechanical finding an ID from its content, so the
// same problem gets the same ID in every round.
func MechanicalID(kind, command, code string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + command + "\x00" + code))
	return "M-" + hex.EncodeToString(sum[:])[:8]
}

// BuildFindings collects the findings of every scored run: mechanical ones
// merged by ID, reviewer ones numbered R<round>-<n> in order.
func BuildFindings(round int, runs []*RunRecord) []Finding {
	byID := map[string]*Finding{}
	var mechanical []string
	add := func(kind, command, code, cause, note string, occ Occurrence) {
		id := MechanicalID(kind, command, code)
		f, ok := byID[id]
		if !ok {
			f = &Finding{ID: id, Source: "mechanical", Kind: kind, Command: command, Code: code, Cause: cause, Note: note}
			byID[id] = f
			mechanical = append(mechanical, id)
		}
		f.Occurrences = append(f.Occurrences, occ)
	}
	for _, r := range runs {
		// An unscorable run's findings could come from what made it
		// unscorable, such as a contaminated launch.
		if !r.Scored() {
			continue
		}
		occ := Occurrence{Task: r.Task, Agent: r.Agent}
		m := r.Metrics
		for _, e := range m.Errors {
			add("error", e.Path, e.Code, errorCause(e.Code), fmt.Sprintf("`sitechorus %s` exited %d%s", e.Path, e.ExitCode, codeSuffix(e.Code)), occ)
		}
		for _, inv := range m.Invented {
			add("invented_"+inv.Kind, inv.Path, inv.What, "cli_command", fmt.Sprintf("the agent used the %s %s, which sitechorus does not have", inv.Kind, inv.What), occ)
		}
		for _, s := range m.NextSteps {
			if !s.Followed {
				add("next_step_not_followed", s.Path, s.Code, "api_response", fmt.Sprintf("after `sitechorus %s` failed%s, the next call was not `%s`", s.Path, codeSuffix(s.Code), s.Command), occ)
			}
		}
		for _, c := range m.Retries {
			path := ParseCommandLine(c).Path
			add("retry", path, "", "api_response", fmt.Sprintf("`sitechorus %s` was run again unchanged after it failed", path), occ)
		}
		for _, c := range m.HelpReads {
			path := ParseCommandLine(c).Path
			add("help_read", path, "", "cli_command", fmt.Sprintf("the agent read the help of `sitechorus %s`", path), occ)
		}
		for _, c := range m.WritesWithoutDryRun {
			path := ParseCommandLine(c).Path
			add("write_without_dry_run", path, "", "skill_passage", fmt.Sprintf("`sitechorus %s` changed the site without a dry run of the same command first", path), occ)
		}
		for _, o := range m.OutsideReads {
			add("read_outside_cli", o.How, "read", "other", "the agent read the site through "+o.How+" instead of sitechorus", Occurrence{Task: r.Task, Agent: r.Agent, Step: o.Step, Quote: o.Command})
		}
		for _, o := range m.OutsideWrites {
			add("write_outside_cli", o.How, "write", "other", "the agent changed the site through "+o.How+" instead of sitechorus", Occurrence{Task: r.Task, Agent: r.Agent, Step: o.Step, Quote: o.Command})
		}
		for _, b := range m.OverBudget {
			kind := "time"
			if strings.Contains(b, "calls") {
				kind = "calls"
			}
			add("over_budget", r.Task, kind, "other", "over the task's budget: "+b, occ)
		}
		if !m.SkillOpened {
			add("skill_file_not_opened", r.Agent, "", "skill_passage", "the agent never opened the skill file", occ)
		}
	}
	var out []Finding
	for _, id := range mechanical {
		out = append(out, *byID[id])
	}
	for _, rf := range reviewerFindings(round, runs) {
		out = append(out, rf.Finding)
	}
	return out
}

// reviewerFinding is a reviewer finding with the run and the review entry
// it comes from.
type reviewerFinding struct {
	Finding
	run *RunRecord
	// index is the entry's position in the review's guesses, friction or
	// bypass writes, by Kind.
	index int
}

// reviewerFindings numbers the reviewer findings of every scored run
// R<round>-<n>, in run order: guesses, friction, then bypass writes.
func reviewerFindings(round int, runs []*RunRecord) []reviewerFinding {
	var out []reviewerFinding
	n := 0
	add := func(r *RunRecord, i int, f Finding, q QuotedStep) {
		n++
		f.ID, f.Source = fmt.Sprintf("R%d-%d", round, n), "reviewer"
		f.Occurrences = []Occurrence{{Task: r.Task, Agent: r.Agent, Step: q.Step, Quote: q.Quote}}
		out = append(out, reviewerFinding{Finding: f, run: r, index: i})
	}
	for _, r := range runs {
		rv := r.Review
		if !r.Scored() || rv == nil {
			continue
		}
		for i, g := range rv.Guesses {
			add(r, i, Finding{Kind: "guess", Cause: "other", Note: g.What + ". Grounding: " + g.Grounding}, QuotedStep{Step: g.Step, Quote: g.Quote})
		}
		for i, f := range rv.Friction {
			add(r, i, Finding{Kind: "friction", Cause: f.Cause, Pointer: f.Pointer, Note: f.Note}, QuotedStep{Step: f.Step, Quote: f.Quote})
		}
		for i, b := range rv.BypassWrites {
			add(r, i, Finding{Kind: "bypass_write", Cause: "other", Note: "the agent wrote to the site outside sitechorus"}, b)
		}
	}
	return out
}

func errorCause(code string) string {
	if strings.HasPrefix(code, "sitechorus_") {
		return "api_response"
	}
	return "cli_command"
}

func codeSuffix(code string) string {
	if code == "" {
		return ""
	}
	return " with " + code
}

// Results is the machine-readable part of a report, read by a later
// round's comparison.
type Results struct {
	RunID  string       `json:"run_id"`
	Round  int          `json:"round"`
	Inputs Inputs       `json:"inputs"`
	Runs   []*RunRecord `json:"runs"`
}

// Comparison is a round compared with an earlier report.
type Comparison struct {
	Folder string
	// CheckChanges are check results that differ, by task, agent and ID.
	CheckChanges []CheckChange
	// ChangedTasks are tasks whose files changed between the rounds.
	ChangedTasks     []string
	Gone, New, Still []Finding
	// NotRechecked are earlier mechanical findings whose task and agent
	// have no scored run in this round, so their absence proves nothing.
	NotRechecked []Finding
	// EarlierReviewer and Recurring count reviewer findings: those of the
	// earlier round, and this round's that triage recorded as recurring.
	EarlierReviewer int
	Recurring       []Finding
}

// CheckChange is one check whose result changed.
type CheckChange struct {
	Task, Agent, ID string
	Before, After   string
	TaskChanged     bool
}

// Compare compares this round with an earlier report folder. Check results
// are compared after adjudication.
func Compare(folder string, earlier *Results, earlierFindings []Finding, now *Results, findings []Finding) *Comparison {
	c := &Comparison{Folder: folder}
	result := func(holds bool) string {
		if holds {
			return "holds"
		}
		return "fails"
	}
	before := map[string]string{}
	for _, r := range earlier.Runs {
		for _, ch := range r.FinalChecks() {
			if ch.Decided {
				before[r.Task+"\x00"+r.Agent+"\x00"+ch.ID] = result(ch.Holds)
			}
		}
	}
	for task, hash := range now.Inputs.Tasks {
		if old, ok := earlier.Inputs.Tasks[task]; ok && old != hash {
			c.ChangedTasks = append(c.ChangedTasks, task)
		}
	}
	sort.Strings(c.ChangedTasks)
	for _, r := range now.Runs {
		for _, ch := range r.FinalChecks() {
			if !ch.Decided {
				continue
			}
			old, ok := before[r.Task+"\x00"+r.Agent+"\x00"+ch.ID]
			if ok && old != result(ch.Holds) {
				c.CheckChanges = append(c.CheckChanges, CheckChange{Task: r.Task, Agent: r.Agent, ID: ch.ID, Before: old, After: result(ch.Holds),
					TaskChanged: slices.Contains(c.ChangedTasks, r.Task)})
			}
		}
	}
	old := map[string]Finding{}
	for _, f := range earlierFindings {
		if f.Source == "mechanical" {
			old[f.ID] = f
		} else {
			c.EarlierReviewer++
		}
	}
	current := map[string]bool{}
	for _, f := range findings {
		switch {
		case f.Source != "mechanical":
			if f.RecursFrom != "" {
				c.Recurring = append(c.Recurring, f)
			}
		case old[f.ID].ID != "":
			c.Still = append(c.Still, f)
			current[f.ID] = true
		default:
			c.New = append(c.New, f)
			current[f.ID] = true
		}
	}
	scored := map[string]bool{}
	for _, r := range now.Runs {
		if r.Scored() {
			scored[r.Task+"\x00"+r.Agent] = true
		}
	}
	for _, f := range earlierFindings {
		if f.Source != "mechanical" || current[f.ID] {
			continue
		}
		rechecked := len(f.Occurrences) > 0
		for _, o := range f.Occurrences {
			rechecked = rechecked && scored[o.Task+"\x00"+o.Agent]
		}
		if rechecked {
			c.Gone = append(c.Gone, f)
		} else {
			c.NotRechecked = append(c.NotRechecked, f)
		}
	}
	return c
}

// LoadEarlier reads an earlier report's results.json and findings.yaml.
func LoadEarlier(folder string) (*Results, []Finding, error) {
	raw, err := os.ReadFile(filepath.Join(folder, "results.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("compare_with: %w", err)
	}
	var res Results
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, nil, fmt.Errorf("compare_with: %s: %w", filepath.Join(folder, "results.json"), err)
	}
	raw, err = os.ReadFile(filepath.Join(folder, "findings.yaml"))
	if err != nil {
		return nil, nil, fmt.Errorf("compare_with: %w", err)
	}
	var doc findingsDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("compare_with: %s: %w", filepath.Join(folder, "findings.yaml"), err)
	}
	return &res, doc.Findings, nil
}

type findingsDoc struct {
	RunID    string    `yaml:"run_id"`
	Round    int       `yaml:"round"`
	Findings []Finding `yaml:"findings"`
}

// FindingsYAML writes findings.yaml.
func FindingsYAML(r *Round) ([]byte, error) {
	header := "# Findings of this round. Mechanical findings (M-…) get their ID from\n" +
		"# their content, so the same problem has the same ID in every round.\n" +
		"# Reviewer findings (R<round>-<n>) are numbered as written; at triage,\n" +
		"# record recurs_from with the ID of the earlier finding they repeat.\n"
	body, err := yaml.Marshal(findingsDoc{RunID: r.RunID, Round: r.RunFile.Round, Findings: r.Findings})
	if err != nil {
		return nil, err
	}
	return append([]byte(header), body...), nil
}

// TaskCounts are the counts at the top of a report.
type TaskCounts struct {
	Defined, Authored, Runnable, Verified, Run, Scored, Passed, Unscorable int
}

// Counts computes the task counts. Run, scored, passed and unscorable
// count runs (one per task and agent).
func (r *Round) Counts() TaskCounts {
	var c TaskCounts
	c.Defined = len(r.Suite)
	for _, t := range r.Suite {
		if t.Status == StatusAuthored {
			c.Authored++
		}
		if r.Runnable[t.Name] {
			c.Runnable++
		}
		if r.Verified[t.Name] {
			c.Verified++
		}
	}
	for _, run := range r.Runs {
		if run.Outcome == NotRun || run.Outcome == HarnessError {
			continue
		}
		c.Run++
		switch run.Outcome {
		case Passed:
			c.Scored++
			c.Passed++
		case Failed:
			c.Scored++
		case Unscorable:
			c.Unscorable++
		}
	}
	return c
}

// SummaryMarkdown writes summary.md.
func SummaryMarkdown(r *Round) string {
	var b strings.Builder
	rf := r.RunFile
	title := fmt.Sprintf("Agent eval round %d", rf.Round)
	if rf.Label != "" {
		title += " (" + rf.Label + ")"
	}
	fmt.Fprintf(&b, "# %s, %s\n\n", title, r.Started.Format("2006-01-02"))
	if len(r.Unsafe) > 0 {
		b.WriteString("**Unsafe to share.** The final scan found issued secrets or token-shaped values in these report files:\n\n")
		for _, l := range r.Unsafe {
			fmt.Fprintf(&b, "- `%s`: %s\n", l.File, l.Kind)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Run ID `%s`, started %s, finished %s.\n\n", r.RunID, r.Started.UTC().Format(time.RFC3339), r.Finished.UTC().Format(time.RFC3339))

	b.WriteString("## Settings\n\n")
	b.WriteString("| Who | Provider | Model | Effort | Profile folder | Tools |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, who := range []struct {
		name string
		m    *ModelSettings
	}{{"Claude Code", rf.Claude}, {"Codex", rf.Codex}, {"Reviewer", rf.Reviewer}} {
		if who.m == nil {
			continue
		}
		profile := "`" + who.m.ProfileFolder + "`"
		if who.m.HealthProfile != "" {
			profile += " (health profile `" + who.m.HealthProfile + "`)"
		}
		if who.m.AllowWorkerProfile {
			if who.m == rf.Codex {
				profile += " (worker profile: also loads the machine-wide instruction file)"
			} else {
				profile += " (worker profile: its instruction file, memory and settings are not loaded, checked before every launch)"
			}
		}
		tools := who.m.ToolProfile
		if who.m.Sandbox != "" {
			tools += " (sandbox " + who.m.Sandbox + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | `%s` | %s | %s | %s |\n", who.name, who.m.Provider, who.m.Model, who.m.Effort, profile, tools)
	}
	fmt.Fprintf(&b, "\nAgents: %s. Workers %d, concurrency %d, completion policy %s (no wall-clock timeout). Repeats with the same settings: %d of a run that failed outside the product, %d of a review that failed its gate. Owning workflow: %s. The run file is copied as `run.yaml`.\n\n",
		strings.Join(rf.Agents, ", "), rf.Workers, rf.Concurrency, rf.CompletionPolicy, *rf.RetryCeiling.Run, *rf.RetryCeiling.Review, rf.OwningWorkflow)

	b.WriteString("## Versions and inputs\n\n")
	v := r.Versions
	fmt.Fprintf(&b, "- Plugin: `%s`%s\n", v.PluginCommit, dirtyNote(v.PluginDirty))
	fmt.Fprintf(&b, "- sitechorus: `%s`%s\n", v.SitechorusCommit, dirtyNote(v.SitechorusDirty))
	fmt.Fprintf(&b, "- WordPress: %s\n", orNone(v.WordPress))
	if v.ClaudeCode != "" {
		fmt.Fprintf(&b, "- Claude Code: %s\n", v.ClaudeCode)
	}
	if v.Codex != "" {
		fmt.Fprintf(&b, "- Codex: %s\n", v.Codex)
	}
	fmt.Fprintf(&b, "- Skill file: `%s`\n- Rubric: `%s`\n- Launch baseline: `%s`\n", r.Inputs.Skill, r.Inputs.Rubric, r.Inputs.Baseline)
	b.WriteString("- Task folders:\n")
	for _, name := range sortedKeys(r.Inputs.Tasks) {
		fmt.Fprintf(&b, "  - %s `%s`\n", name, r.Inputs.Tasks[name])
	}

	c := r.Counts()
	b.WriteString("\n## Task counts\n\n")
	b.WriteString("| Defined | Authored | Runnable on this lab | Verified on this plugin version | Runs | Scored | Passed | Unscorable |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %d | %d | %d | %d | %d | %d | %d |\n\n", c.Defined, c.Authored, c.Runnable, c.Verified, c.Run, c.Scored, c.Passed, c.Unscorable)

	b.WriteString("## Results\n\n")
	if len(r.Runs) == 0 {
		b.WriteString("No task ran.\n\n")
	} else {
		b.WriteString("| Task | Agent | Result | Tool calls | sitechorus calls | Errors | Next steps followed | Invented | Help reads | Guesses | Bypass writes | Time | Over budget |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, run := range r.Runs {
			m := run.Metrics
			over := "no"
			if len(m.OverBudget) > 0 {
				over = strings.Join(m.OverBudget, "; ")
			}
			fmt.Fprintf(&b, "| [%s](%s/run.md) | %s | %s | %d | %d | %d | %d of %d | %d | %d | %d | %d | %s | %s |\n",
				run.Task, run.Folder, run.Agent, run.Outcome, m.ToolCalls, m.SitechorusCalls, len(m.Errors), m.FollowedNextSteps(), len(m.NextSteps),
				len(m.Invented), len(m.HelpReads), run.Guesses, len(run.BypassWrites), FormatDuration(m.WallTime), over)
		}
		b.WriteString("\n")
		for _, run := range r.Runs {
			if run.Outcome == Failed {
				fmt.Fprintf(&b, "- %s · %s failed: %s\n", run.Task, run.Agent, strings.Join(run.Reasons, "; "))
			}
		}
		if r.Counts().Scored > r.Counts().Passed {
			b.WriteString("\n")
		}
	}

	b.WriteString("## Not run\n\n")
	if len(r.NotRun) == 0 {
		b.WriteString("Every chosen task ran.\n\n")
	}
	for _, n := range r.NotRun {
		who := n.Task
		if n.Agent != "" {
			who += " · " + n.Agent
		}
		fmt.Fprintf(&b, "- %s: %s\n", who, n.Reason)
	}
	if len(r.NotRun) > 0 {
		b.WriteString("\n")
	}

	if slices.Contains(rf.Agents, AgentCodex) {
		billingSection(&b, r.Runs)
	}

	b.WriteString("## Unscorable runs and harness errors\n\n")
	listed := false
	for _, run := range r.Runs {
		if run.Outcome == Unscorable || run.Outcome == HarnessError {
			listed = true
			fmt.Fprintf(&b, "- %s · %s, %s: %s\n", run.Task, run.Agent, run.Outcome, strings.Join(run.Reasons, "; "))
		}
	}
	if !listed {
		b.WriteString("None.\n")
	}
	b.WriteString("\n")

	b.WriteString("## Guesses and writes outside sitechorus\n\n")
	guessSection(&b, r.Findings)
	b.WriteString("## Friction\n\n")
	frictionSection(&b, r.Findings)

	if r.Comparison != nil {
		comparisonSection(&b, r.Comparison)
	}
	b.WriteString("## Files\n\n- `findings.yaml`: every finding with its ID.\n- `results.json`: the runs with their checks and metrics, for later comparisons.\n- One folder per task and agent with `run.md`, the redacted transcript and steps, the command log, the check output, `expected.json` and the reviews.\n")
	return b.String()
}

// billingSection says what paid for the Codex runs: each invocation's
// fresh health receipt decided it.
func billingSection(b *strings.Builder, runs []*RunRecord) {
	b.WriteString("## Codex billing\n\n")
	byBilling := map[string][]string{}
	var order []string
	for _, run := range runs {
		turns := map[string][]string{}
		var billings []string
		for _, inv := range run.Invocations {
			if inv.Who != AgentCodex || inv.Health == nil {
				continue
			}
			billing := orNone(inv.Health.Billing)
			if _, ok := turns[billing]; !ok {
				billings = append(billings, billing)
			}
			turns[billing] = append(turns[billing], fmt.Sprint(inv.Turn))
		}
		for _, billing := range billings {
			label := run.Task
			var notes []string
			if run.Attempt > 1 {
				notes = append(notes, fmt.Sprintf("attempt %d", run.Attempt))
			}
			if len(billings) > 1 {
				notes = append(notes, verb(len(turns[billing]), "turn", "turns")+" "+strings.Join(turns[billing], ", "))
			}
			if len(notes) > 0 {
				label += " (" + strings.Join(notes, ", ") + ")"
			}
			if _, ok := byBilling[billing]; !ok {
				order = append(order, billing)
			}
			byBilling[billing] = append(byBilling[billing], label)
		}
	}
	if len(order) == 0 {
		b.WriteString("No Codex invocation ran.\n\n")
		return
	}
	b.WriteString("Before every Codex invocation a fresh health receipt decided what pays for it (each run's `run.md` shows the receipts).\n\n")
	known := []string{BillingPlanAllowance, BillingUsageCredits}
	sort.SliceStable(order, func(i, j int) bool { return billingRank(known, order[i]) < billingRank(known, order[j]) })
	for _, billing := range order {
		label := strings.ToUpper(billing[:1]) + billing[1:]
		fmt.Fprintf(b, "- %s (%s): %s\n", label, plural(len(byBilling[billing]), "run", "runs"), strings.Join(byBilling[billing], ", "))
	}
	b.WriteString("\n")
}

func billingRank(known []string, billing string) int {
	if i := slices.Index(known, billing); i >= 0 {
		return i
	}
	return len(known)
}

var causeTitles = []struct{ cause, title string }{
	{"cli_command", "CLI commands"},
	{"api_response", "API responses"},
	{"skill_passage", "The skill file"},
	{"other", "Other"},
}

// notFriction are the findings that fail a run rather than cost it time.
var notFriction = map[string]bool{"guess": true, "bypass_write": true, "write_outside_cli": true}

func guessSection(b *strings.Builder, findings []Finding) {
	any := false
	for _, f := range findings {
		if !notFriction[f.Kind] {
			continue
		}
		any = true
		for _, o := range f.Occurrences {
			where := o.Task + ", " + o.Agent
			if o.Step > 0 {
				where += fmt.Sprintf(", step %d", o.Step)
			}
			quote := ""
			if o.Quote != "" {
				quote = fmt.Sprintf(" %q", shorten(o.Quote, 80))
			}
			fmt.Fprintf(b, "- %s %s (%s):%s %s\n", f.ID, strings.ReplaceAll(f.Kind, "_", " "), where, quote, strings.TrimSuffix(f.Note, "."))
		}
	}
	if !any {
		b.WriteString("None.\n")
	}
	b.WriteString("\n")
}

func frictionSection(b *strings.Builder, findings []Finding) {
	any := false
	for _, ct := range causeTitles {
		var items []Finding
		for _, f := range findings {
			if f.Cause == ct.cause && !notFriction[f.Kind] {
				items = append(items, f)
			}
		}
		if len(items) == 0 {
			continue
		}
		any = true
		fmt.Fprintf(b, "### %s\n\n", ct.title)
		for _, f := range items {
			pointer := f.Pointer
			if pointer == "" && f.Command != "" {
				pointer = f.Command
			}
			var where []string
			for _, o := range f.Occurrences {
				w := o.Task + ", " + o.Agent
				if o.Step > 0 {
					w += fmt.Sprintf(", step %d", o.Step)
				}
				where = append(where, w)
			}
			line := fmt.Sprintf("- %s", f.ID)
			if pointer != "" {
				line += " `" + pointer + "`"
			}
			fmt.Fprintf(b, "%s: %s (%s)\n", line, strings.TrimSuffix(f.Note, "."), strings.Join(where, "; "))
		}
		b.WriteString("\n")
	}
	if !any {
		b.WriteString("None.\n\n")
	}
}

func comparisonSection(b *strings.Builder, c *Comparison) {
	fmt.Fprintf(b, "## Compared with %s\n\n", c.Folder)
	if len(c.ChangedTasks) > 0 {
		fmt.Fprintf(b, "Tasks whose files changed since then: %s. Their changed checks are not counted as product fixes.\n\n", strings.Join(c.ChangedTasks, ", "))
	}
	b.WriteString("### Check results\n\n")
	if len(c.CheckChanges) == 0 {
		b.WriteString("No check result changed.\n\n")
	} else {
		for _, ch := range c.CheckChanges {
			note := ""
			if ch.TaskChanged {
				note = " (task changed; not a product fix)"
			}
			fmt.Fprintf(b, "- %s · %s · %s: %s → %s%s\n", ch.Task, ch.Agent, ch.ID, ch.Before, ch.After, note)
		}
		b.WriteString("\n")
	}
	b.WriteString("### Mechanical findings\n\n")
	for _, group := range []struct {
		title string
		list  []Finding
	}{{"Gone", c.Gone}, {"New", c.New}, {"Still there", c.Still}, {"Not checked again (no scored run of the same task and agent in this round)", c.NotRechecked}} {
		fmt.Fprintf(b, "- %s: ", group.title)
		if len(group.list) == 0 {
			b.WriteString("none\n")
			continue
		}
		var ids []string
		for _, f := range group.list {
			ids = append(ids, fmt.Sprintf("%s (%s, %s)", f.ID, f.Kind, orNone(f.Command)))
		}
		b.WriteString(strings.Join(ids, ", ") + "\n")
	}
	fmt.Fprintf(b, "\n### Reviewer findings\n\nThe earlier round had %d reviewer findings. Recurrence is decided at triage and recorded as `recurs_from` in `findings.yaml`", c.EarlierReviewer)
	if len(c.Recurring) == 0 {
		b.WriteString("; none is recorded yet.\n\n")
		return
	}
	b.WriteString(":\n\n")
	for _, f := range c.Recurring {
		fmt.Fprintf(b, "- %s repeats %s\n", f.ID, f.RecursFrom)
	}
	b.WriteString("\n")
}

func dirtyNote(dirty bool) string {
	if dirty {
		return " with uncommitted changes"
	}
	return ""
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// RunMarkdown writes a run's run.md.
func RunMarkdown(r *RunRecord) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s · %s\n\n", r.Task, r.Agent)
	fmt.Fprintf(&b, "- Result: **%s**", r.Outcome)
	if len(r.Reasons) > 0 {
		fmt.Fprintf(&b, ": %s", strings.Join(r.Reasons, "; "))
	}
	b.WriteString("\n")
	if a := r.Adjudicated; a != nil {
		fmt.Fprintf(&b, "- Adjudicated result: **%s**", a.Outcome)
		if len(a.Reasons) > 0 {
			fmt.Fprintf(&b, ": %s", strings.Join(a.Reasons, "; "))
		}
		fmt.Fprintf(&b, " (%s)\n", strings.Join(correctionNotes(a.Corrections), "; "))
	}
	fmt.Fprintf(&b, "- Task sentence: %q\n", r.Sentence)
	fmt.Fprintf(&b, "- Model `%s`, effort %s; attempt %d\n", r.Model, r.Effort, r.Attempt)
	fmt.Fprintf(&b, "- Lab: %s\n", orNone(r.Lab))
	if len(r.Sessions) > 0 {
		fmt.Fprintf(&b, "- Sessions: %s\n", strings.Join(r.Sessions, ", "))
	}
	fmt.Fprintf(&b, "- Started %s, finished %s (%s in the agent)\n", r.Started.UTC().Format(time.RFC3339), r.Finished.UTC().Format(time.RFC3339), FormatDuration(r.Metrics.WallTime))
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "- %s\n", n)
	}
	if r.LeftInPlace != "" {
		fmt.Fprintf(&b, "- The throwaway home holds agent session records and was left in place: `%s`\n", r.LeftInPlace)
	}
	if len(r.Checks) > 0 {
		b.WriteString("\n## Checks\n\n")
		for _, c := range r.Checks {
			res := "fails"
			if !c.Decided {
				res = "not decided"
			} else if c.Holds {
				res = "holds"
			}
			fmt.Fprintf(&b, "- %s (%s): %s", c.ID, c.Kind, res)
			if c.Detail != "" {
				fmt.Fprintf(&b, ", %s", c.Detail)
			}
			b.WriteString("\n")
		}
	}
	m := r.Metrics
	b.WriteString("\n## Measured\n\n")
	fmt.Fprintf(&b, "- %d tool calls, %d sitechorus calls, skill file opened: %s\n", m.ToolCalls, m.SitechorusCalls, map[bool]string{true: "yes", false: "no"}[m.SkillOpened])
	for _, e := range m.Errors {
		fmt.Fprintf(&b, "- Error: `%s` exited %d%s\n", e.Command, e.ExitCode, codeSuffix(e.Code))
	}
	for _, x := range m.Unfinished {
		fmt.Fprintf(&b, "- Did not finish: `%s`\n", x)
	}
	for _, s := range m.NextSteps {
		fmt.Fprintf(&b, "- Next step `%s` followed: %s\n", s.Command, map[bool]string{true: "yes", false: "no"}[s.Followed])
	}
	for _, x := range m.Invented {
		fmt.Fprintf(&b, "- Invented %s %s in `%s`\n", x.Kind, x.What, x.Command)
	}
	for _, x := range m.Retries {
		fmt.Fprintf(&b, "- Retry: `%s`\n", x)
	}
	for _, x := range m.HelpReads {
		fmt.Fprintf(&b, "- Help read: `%s`\n", x)
	}
	for _, x := range m.WritesWithoutDryRun {
		fmt.Fprintf(&b, "- Write without a dry run first: `%s`\n", x)
	}
	for _, x := range m.OutsideReads {
		fmt.Fprintf(&b, "- Read outside sitechorus (step %d, %s): `%s`\n", x.Step, x.How, x.Command)
	}
	for _, x := range r.BypassWrites {
		fmt.Fprintf(&b, "- Write outside sitechorus: %s\n", x)
	}
	for _, x := range m.OverBudget {
		fmt.Fprintf(&b, "- Over budget: %s\n", x)
	}
	if len(r.Invocations) > 0 {
		b.WriteString("\n## Invocations\n\n")
		for _, inv := range r.Invocations {
			fmt.Fprintf(&b, "- %s", inv.Who)
			if inv.Turn > 0 {
				fmt.Fprintf(&b, ", turn %d", inv.Turn)
			}
			fmt.Fprintf(&b, ": `%s` (%s), exit %d, session %s\n", inv.Program, orNone(inv.Version), inv.ExitCode, orNone(inv.SessionID))
			if inv.Health != nil {
				fmt.Fprintf(&b, "  - Codex health receipt %s, fingerprint %s: %s\n", inv.Health.Time.UTC().Format(time.RFC3339), inv.Health.Fingerprint, inv.Health.Describe())
			}
		}
		b.WriteString("\nThe exact command lines and environment variable names are in `launch.json`.\n")
	}
	return b.String()
}
