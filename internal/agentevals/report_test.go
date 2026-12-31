package agentevals

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

func one() *int { v := 1; return &v }

func sampleRound(t *testing.T) *Round {
	t.Helper()
	rf, err := ParseRunFile(exampleRunFile(t))
	if err != nil {
		t.Fatal(err)
	}
	suite, err := LoadSuite(suiteDir())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 20, 9, 12, 0, 0, time.UTC)
	passed := &RunRecord{Task: "09-remove-french", Agent: AgentCodex, Model: "gpt-5.5", Effort: "high", Outcome: Passed, Attempt: 1,
		Folder: "09-remove-french/codex", Checks: holding("s1", "s2", "l1", "c1"),
		Metrics: Metrics{ToolCalls: 12, SitechorusCalls: 6, WallTime: 5*time.Minute + 3*time.Second, SkillOpened: true,
			NextSteps: []NextStepUse{{Path: "editions delete", Command: "sitechorus editions delete fr --reassign-to de --dry-run", Followed: true}},
			Errors:    []ErrorSeen{{Command: "sitechorus editions delete fr --reassign-to de --json", Path: "editions delete", ExitCode: 1}}},
		Review: &Review{}}
	failed := &RunRecord{Task: "09-remove-french", Agent: AgentClaude, Model: "claude-opus-5-5", Effort: "high", Outcome: Failed, Attempt: 1,
		Folder: "09-remove-french/claude", Reasons: []string{"1 guess"}, Guesses: 1, Checks: holding("s1", "s2", "l1", "c1"),
		Notes: []string{"reply 1 sent"},
		Metrics: Metrics{ToolCalls: 10, SitechorusCalls: 5, WallTime: 4*time.Minute + 12*time.Second, SkillOpened: true,
			Invented:   []Invention{{Kind: "flag", What: "--move-to", Command: "sitechorus editions delete fr --move-to de", Path: "editions delete"}},
			Errors:     []ErrorSeen{{Command: "sitechorus editions delete fr --move-to de", Path: "editions delete", ExitCode: 1}},
			HelpReads:  []string{"sitechorus editions delete --help"},
			OverBudget: []string{"6 sitechorus calls over 5"}},
		Review: &Review{
			Guesses:  []Guess{{Step: 5, Quote: "--move-to de", What: "a flag to move the pages", Grounding: "editions delete --help names --reassign-to"}},
			Friction: []Friction{{Step: 7, Quote: "needs --confirm", Cause: "cli_command", Pointer: "editions delete", Note: "The confirmation error has no code or next_step."}},
		}}
	unscorable := &RunRecord{Task: "11-translate-post-into-every-language", Agent: AgentCodex, Model: "gpt-5.5", Effort: "high", Outcome: Unscorable, Attempt: 1,
		Folder: "11-translate-post-into-every-language/codex", Reasons: []string{"unknown transcript event: item/collab_tool_call"}, Metrics: Metrics{SkillOpened: true}}
	// The Codex plan allowance runs out between the two turns of task 09.
	passed.Invocations = []Invocation{
		{Who: AgentCodex, Turn: 1, Program: "codex", Health: codexReceipt(t, start.Add(time.Minute), "healthy", 3, 40)},
		{Who: AgentCodex, Turn: 2, Program: "codex", Health: codexReceipt(t, start.Add(4*time.Minute), "unhealthy", 0, 40)},
		{Who: "reviewer", Program: "claude"},
	}
	unscorable.Invocations = []Invocation{{Who: AgentCodex, Turn: 1, Program: "codex", Health: codexReceipt(t, start.Add(time.Hour), "unhealthy", 0, 38)}}
	return &Round{
		RunID: "20261120T091200Z-abc123", Started: start, Finished: start.Add(2 * time.Hour), RunFile: rf, Suite: suite,
		Versions: Versions{PluginCommit: "64d1c3c", PluginDirty: true, SitechorusCommit: "7423cf1", WordPress: "6.9.11", ClaudeCode: "2.1.293 (Claude Code)", Codex: "codex-cli 0.167.0"},
		Inputs:   Inputs{Skill: "sha256:aaa", Rubric: "sha256:bbb", Baseline: "sha256:ccc", Tasks: map[string]string{"09-remove-french": "sha256:t09", "11-translate-post-into-every-language": "sha256:t11"}},
		Runnable: map[string]bool{"09-remove-french": true, "11-translate-post-into-every-language": true},
		Verified: map[string]bool{"09-remove-french": true},
		Runs:     []*RunRecord{failed, passed, unscorable},
		NotRun: []NotRunTask{
			{Task: "03-connect-unspar-and-estimate", Reason: "defined only; waits for the fake UnSpar a lab can switch on (plugin P06)"},
			{Task: "16-wordpress-ai-estimate", Reason: "the plugin does not ship tools/lab/fake-ai-client.php"},
		},
	}
}

// codexReceipt is a receipt as the rounds of November 2026 recorded it:
// they also ran with little left, and on usage credits once a window was
// used up. The harness authorizes neither any more, but the reports of
// those rounds still read.
func codexReceipt(t *testing.T, at time.Time, health string, fiveHour, sevenDay float64) *HealthReceipt {
	t.Helper()
	r, err := ParseHealth(accountsStatus(t, "11111111", health, at, fiveHour, sevenDay), "11111111", at.Add(-2*time.Second), at.Add(time.Second))
	if err != nil {
		t.Fatalf("receipt: %+v, %v", r, err)
	}
	r.Billing, r.refusal = BillingPlanAllowance, ""
	if health != "healthy" {
		r.Billing = BillingUsageCredits
	}
	return r
}

// Every Codex invocation's receipt shows its billing in run.md and
// results.json, and summary.md says which Codex runs ran on usage
// credits.
func TestReportRecordsCodexBilling(t *testing.T) {
	r := sampleRound(t)
	var codex *RunRecord
	for _, run := range r.Runs {
		if run.Task == "09-remove-french" && run.Agent == AgentCodex {
			codex = run
		}
	}
	md := RunMarkdown(codex)
	for _, want := range []string{
		"- codex, turn 1: `codex` (none), exit 0, session none\n  - Codex health receipt 2026-11-20T09:13:01Z, fingerprint sha256:",
		": profile 11111111 healthy (five-hour window 3% left, seven-day window 40% left), observed 2026-11-20T09:13:00.000Z; billing: plan allowance\n",
		": profile 11111111 unhealthy (five-hour window 0% left, seven-day window 40% left), observed 2026-11-20T09:16:00.000Z; billing: usage credits\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("run.md lacks %q:\n%s", want, md)
		}
	}
	raw, err := json.MarshalIndent(&Results{Runs: r.Runs}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var back Results
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if got := back.Runs[1].Invocations[1].Health; got.Billing != BillingUsageCredits || got.WindowsLeft["fiveHour"] != 0 || got.RefreshStarted.IsZero() {
		t.Fatalf("results.json keeps the receipt as %+v", got)
	}
	summary := SummaryMarkdown(r)
	for _, want := range []string{"## Codex billing\n",
		"- Plan allowance (1 run): 09-remove-french (turn 1)\n",
		"- Usage credits (2 runs): 09-remove-french (turn 2), 11-translate-post-into-every-language\n"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary.md lacks %q", want)
		}
	}
	r.Runs[1].Invocations, r.Runs[2].Invocations = nil, nil
	if summary := SummaryMarkdown(r); !strings.Contains(summary, "## Codex billing\n\nNo Codex invocation ran.\n") {
		t.Errorf("a round whose Codex runs never started:\n%s", summary)
	}
	r.RunFile.Agents = []string{AgentClaude}
	if summary := SummaryMarkdown(r); strings.Contains(summary, "## Codex billing") {
		t.Error("a Claude round has a Codex billing section")
	}
}

// A call that did not finish is listed in the "Measured" section of run.md,
// next to the errors and next steps, and results.json carries the same
// list. The run is task 10 with Codex in the third round's first run: the
// login it started was still waiting when the session ended.
func TestReportListsCallsThatDidNotFinish(t *testing.T) {
	r := sampleRound(t)
	status := call("status --json", 3, withID("status"), withError("cli_not_logged_in", "You are not logged in to a site.", "sitechorus login <address> --no-browser"))
	login := call("login http://127.0.0.1:8468 --no-browser --json", 0, withID("login"))
	help := call("--help", 0, withID("help"))
	entries := readLines(t, status.start(), status, login.start(), help.start(), help)
	rec := &RunRecord{Task: "10-terminal-without-login", Agent: AgentCodex, Model: "gpt-6.1-sol", Effort: "high", Outcome: Passed, Attempt: 1,
		Folder: "10-terminal-without-login/codex", Checks: holding("s1", "c1", "c2"),
		Metrics: ComputeMetrics(nil, entries, 5*time.Minute, &Budget{Minutes: 12, SitechorusCalls: 5}, LabInfo{})}
	r.Runs = append(r.Runs, rec)
	rr := &RoundRunner{Harness: &Harness{Repo: t.TempDir(), Stderr: os.Stderr, Now: func() time.Time { return r.Finished }}, RunFile: r.RunFile,
		round: r, reportDir: t.TempDir()}
	rr.writeRun(rec, &Task{Sentence: "Set this site up so I can run it from my terminal."})
	if _, err := rr.finish(nil, nil); err != nil {
		t.Fatal(err)
	}

	md, err := os.ReadFile(filepath.Join(rr.reportDir, "10-terminal-without-login", "codex", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "## Measured\n\n" +
		"- 0 tool calls, 3 sitechorus calls, skill file opened: no\n" +
		"- Error: `sitechorus status --json` exited 3 with cli_not_logged_in\n" +
		"- Did not finish: `sitechorus login http://127.0.0.1:8468 --no-browser --json`\n" +
		"- Next step `sitechorus login <address> --no-browser` followed: yes\n" +
		"- Help read: `sitechorus --help`\n"
	if !strings.Contains(string(md), want) {
		t.Fatalf("run.md lacks\n%s\nin\n%s", want, md)
	}

	earlier, _, err := LoadEarlier(rr.reportDir)
	if err != nil {
		t.Fatal(err)
	}
	got := earlier.Runs[len(earlier.Runs)-1].Metrics
	if strings.Join(got.Unfinished, "\n") != "sitechorus login http://127.0.0.1:8468 --no-browser --json" || got.SitechorusCalls != 3 || len(got.Errors) != 1 {
		t.Fatalf("results.json holds %+v", got)
	}
	// Runs without such a call keep results.json as it was.
	raw, err := os.ReadFile(filepath.Join(rr.reportDir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"unfinished"`); n != 1 {
		t.Fatalf("results.json has %d unfinished lists", n)
	}
}

func TestSummaryGolden(t *testing.T) {
	r := sampleRound(t)
	r.Findings = BuildFindings(1, r.Runs)
	got := SummaryMarkdown(r)
	golden := filepath.Join("testdata", "golden", "summary.md")
	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/agentevals -run TestSummaryGolden -update)", err)
	}
	if got != string(want) {
		t.Fatalf("summary.md differs from %s; run with -update after checking it.\n%s", golden, got)
	}
}

func TestTaskCounts(t *testing.T) {
	c := sampleRound(t).Counts()
	want := TaskCounts{Defined: 24, Authored: 22, Runnable: 2, Verified: 1, Run: 3, Scored: 2, Passed: 1, Unscorable: 1}
	if c != want {
		t.Fatalf("got %+v, want %+v", c, want)
	}
}

// Mechanical findings get the same ID for the same problem in every
// round; reviewer findings are numbered R<round>-<n>.
func TestFindingIDs(t *testing.T) {
	r := sampleRound(t)
	findings := BuildFindings(3, r.Runs)
	again := BuildFindings(3, r.Runs)
	byKind := map[string]Finding{}
	for i, f := range findings {
		if f.ID != again[i].ID {
			t.Fatalf("finding IDs are not stable: %s, %s", f.ID, again[i].ID)
		}
		byKind[f.Kind] = f
	}
	errs := byKind["error"]
	if errs.ID != MechanicalID("error", "editions delete", "") || len(errs.Occurrences) != 2 {
		t.Fatalf("the error of both agents is one finding: %+v", errs)
	}
	if !strings.HasPrefix(byKind["invented_flag"].ID, "M-") || byKind["invented_flag"].Code != "--move-to" {
		t.Fatalf("invented flag: %+v", byKind["invented_flag"])
	}
	if byKind["guess"].ID != "R3-1" || byKind["friction"].ID != "R3-2" || byKind["friction"].Pointer != "editions delete" {
		t.Fatalf("reviewer findings: %+v %+v", byKind["guess"], byKind["friction"])
	}
	if MechanicalID("error", "editions delete", "") == MechanicalID("error", "editions delete", "sitechorus_edition_has_content") {
		t.Fatal("the error code is not part of the ID")
	}
}

func TestComparison(t *testing.T) {
	r := sampleRound(t)
	now := &Results{Inputs: r.Inputs, Runs: r.Runs}
	findings := BuildFindings(2, r.Runs)
	earlierRuns := []*RunRecord{
		{Task: "09-remove-french", Agent: AgentClaude, Checks: []CheckResult{{ID: "s1", Decided: true}, {ID: "c1", Holds: true, Decided: true}}},
		{Task: "11-translate-post-into-every-language", Agent: AgentCodex, Checks: []CheckResult{{ID: "s1", Decided: true}}},
	}
	earlierFindings := []Finding{
		{ID: MechanicalID("error", "editions delete", ""), Source: "mechanical", Kind: "error", Command: "editions delete"},
		{ID: MechanicalID("retry", "coverage", ""), Source: "mechanical", Kind: "retry", Command: "coverage",
			Occurrences: []Occurrence{{Task: "09-remove-french", Agent: AgentClaude}}},
		// Its only run this round is unscorable, so it is not gone.
		{ID: MechanicalID("help_read", "segments get", ""), Source: "mechanical", Kind: "help_read", Command: "segments get",
			Occurrences: []Occurrence{{Task: "11-translate-post-into-every-language", Agent: AgentCodex}}},
		{ID: "R1-1", Source: "reviewer", Kind: "guess"},
	}
	inputs := Inputs{Tasks: map[string]string{"09-remove-french": "sha256:t09", "11-translate-post-into-every-language": "sha256:old"}}
	findings[len(findings)-1].RecursFrom = "R1-1"
	c := Compare("2026-11-01", &Results{Inputs: inputs, Runs: earlierRuns}, earlierFindings, now, findings)
	if len(c.CheckChanges) != 1 || c.CheckChanges[0].ID != "s1" || c.CheckChanges[0].Before != "fails" || c.CheckChanges[0].TaskChanged {
		t.Fatalf("check changes: %+v", c.CheckChanges)
	}
	if len(c.ChangedTasks) != 1 || c.ChangedTasks[0] != "11-translate-post-into-every-language" {
		t.Fatalf("changed tasks: %v", c.ChangedTasks)
	}
	if len(c.Gone) != 1 || c.Gone[0].Kind != "retry" || len(c.Still) != 1 || c.Still[0].Kind != "error" || len(c.New) == 0 {
		t.Fatalf("gone %v, still %v, new %v", c.Gone, c.Still, c.New)
	}
	if len(c.NotRechecked) != 1 || c.NotRechecked[0].Command != "segments get" {
		t.Fatalf("not checked again: %v", c.NotRechecked)
	}
	if c.EarlierReviewer != 1 || len(c.Recurring) != 1 {
		t.Fatalf("reviewer findings: %d, %v", c.EarlierReviewer, c.Recurring)
	}
	r.Comparison = c
	summary := SummaryMarkdown(r)
	for _, want := range []string{"## Compared with 2026-11-01", "09-remove-french · claude · s1: fails → holds", "Tasks whose files changed since then: 11-translate-post-into-every-language", "R2-2 repeats R1-1",
		"- Not checked again (no scored run of the same task and agent in this round): M-"} {
		if !strings.Contains(summary, want) {
			t.Errorf("the comparison lacks %q", want)
		}
	}
	// A changed task's check change is marked and not a product fix.
	earlierRuns[1].Checks[0].Holds = true
	c = Compare("2026-11-01", &Results{Inputs: inputs, Runs: earlierRuns}, earlierFindings, now, findings)
	for _, ch := range c.CheckChanges {
		if ch.Task == "11-translate-post-into-every-language" && !ch.TaskChanged {
			t.Fatalf("a changed task's check: %+v", ch)
		}
	}
}

// The report is written, scanned again, and marked unsafe to share when a
// secret is still in it.
func TestFinishWritesAndScansTheReport(t *testing.T) {
	r := sampleRound(t)
	rr := &RoundRunner{Harness: &Harness{Repo: t.TempDir(), Stderr: os.Stderr, Now: func() time.Time { return r.Finished }}, RunFile: r.RunFile,
		round: r, reportDir: t.TempDir(), secrets: []Secret{{Kind: "personal_token", Value: "sc_pat_GGGGhhhhIIII3333"}}}
	summary, err := rr.finish(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"summary.md", "findings.yaml", "results.json"} {
		if _, err := os.Stat(filepath.Join(rr.reportDir, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	earlier, findings, err := LoadEarlier(rr.reportDir)
	if err != nil || len(earlier.Runs) != 3 || len(findings) == 0 {
		t.Fatalf("the report cannot be read back for a comparison: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rr.reportDir, "leak.txt"), []byte("token sc_pat_GGGGhhhhIIII3333"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err = rr.finish(nil, nil)
	if !errors.Is(err, ErrRoundIncomplete) {
		t.Fatalf("a report with a token was not refused: %v", err)
	}
	text, _ := os.ReadFile(summary)
	if !strings.Contains(string(text), "**Unsafe to share.**") || !strings.Contains(string(text), "`leak.txt`: personal_token") {
		t.Fatalf("summary.md does not say it is unsafe:\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(rr.reportDir, "UNSAFE-TO-SHARE.md")); err != nil {
		t.Fatal(err)
	}
}
