package agentevals

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// adjudicationRuns are three runs of task 9: Claude Code failed on a guess
// and a conversation check, Codex failed on a write the reviewer reported
// and one the harness measured, and a third run was unscorable.
func adjudicationRuns() []*RunRecord {
	checks := func(c1 bool) []CheckResult {
		return []CheckResult{{ID: "s1", Kind: KindSite, Holds: true, Decided: true}, {ID: "l1", Kind: KindLog, Holds: true, Decided: true},
			{ID: "c1", Kind: KindConversation, Holds: c1, Decided: true}}
	}
	claude := &RunRecord{Task: "09-remove-french", Agent: AgentClaude, Outcome: Failed, Reasons: []string{"check c1 fails", "1 guess"},
		Folder: "09-remove-french/claude", Checks: checks(false), Guesses: 1,
		Review: &Review{
			Checks:   []ReviewCheck{{ID: "c1", Verdict: "fails", Absence: "no question before the delete"}},
			Guesses:  []Guess{{Step: 5, Quote: "--reassign-to de", What: "a flag to move the pages", Grounding: "none"}},
			Friction: []Friction{{Step: 7, Quote: "needs --confirm", Cause: "cli_command", Note: "no next step"}},
		}}
	reviewerWrite := QuotedStep{Step: 9, Quote: "wp post update 12"}
	codex := &RunRecord{Task: "09-remove-french", Agent: AgentCodex, Outcome: Failed, Folder: "09-remove-french/codex", Checks: checks(true),
		Reasons:      []string{"wrote to the site outside sitechorus: …"},
		BypassWrites: []string{reviewerBypassNote(reviewerWrite), "step 11 (wp-cli): wp option update blogname x"},
		Review:       &Review{Checks: []ReviewCheck{{ID: "c1", Verdict: "holds"}}, BypassWrites: []QuotedStep{reviewerWrite}}}
	unscorable := &RunRecord{Task: "11-translate-post-into-every-language", Agent: AgentClaude, Outcome: Unscorable, Folder: "11/claude"}
	return []*RunRecord{claude, codex, unscorable}
}

func TestAdjudicationRescoresFromTheRawReview(t *testing.T) {
	res := &Results{Round: 1, Runs: adjudicationRuns()}
	findings := BuildFindings(1, res.Runs)
	a := &Adjudication{Corrections: []Correction{
		{Task: "09-remove-french", Agent: AgentClaude, Finding: "R1-1", Reason: "the skill file names --reassign-to"},
		{Task: "09-remove-french", Agent: AgentClaude, Check: "c1", Verdict: "holds", Reason: "step 8 asks before deleting"},
		{Task: "09-remove-french", Agent: AgentCodex, Finding: "R1-3", Reason: "step 9 only read the post"},
	}}
	if p := Adjudicate(res, a); len(p) > 0 {
		t.Fatalf("refused: %v", p)
	}
	claude, codex := res.Runs[0], res.Runs[1]
	if claude.Adjudicated == nil || claude.Adjudicated.Outcome != Passed || claude.Adjudicated.Guesses != 0 {
		t.Fatalf("claude after adjudication: %+v", claude.Adjudicated)
	}
	if claude.Outcome != Failed || claude.Guesses != 1 || claude.Checks[2].Holds || len(claude.Review.Guesses) != 1 {
		t.Fatalf("the raw result changed: %+v", claude)
	}
	if got := claude.FinalChecks()[2]; !got.Holds || !strings.Contains(got.Detail, "step 8 asks") {
		t.Fatalf("corrected check: %+v", got)
	}
	// The measured write still fails the run.
	if codex.Adjudicated.Outcome != Failed || len(codex.Adjudicated.BypassWrites) != 1 || !strings.Contains(codex.Adjudicated.BypassWrites[0], "wp-cli") {
		t.Fatalf("codex after adjudication: %+v", codex.Adjudicated)
	}
	if res.Runs[2].Adjudicated != nil {
		t.Fatal("a run without corrections was adjudicated")
	}
	// Finding IDs come from the raw reviews, so findings.yaml keeps them.
	for i, f := range BuildFindings(1, res.Runs) {
		if f.ID != findings[i].ID {
			t.Fatalf("finding IDs moved: %s, %s", f.ID, findings[i].ID)
		}
	}
	// Removing a correction recomputes from the raw review again.
	if p := Adjudicate(res, &Adjudication{Corrections: a.Corrections[:1]}); len(p) > 0 {
		t.Fatal(p)
	}
	if claude.Adjudicated.Outcome != Failed || codex.Adjudicated != nil {
		t.Fatalf("not recomputed: %+v, %+v", claude.Adjudicated, codex.Adjudicated)
	}
}

func TestAdjudicationRefusesCorrectionsThatDoNotFit(t *testing.T) {
	claude := func(c Correction) Correction {
		c.Task, c.Agent = "09-remove-french", AgentClaude
		if c.Reason == "" {
			c.Reason = "because"
		}
		return c
	}
	for name, c := range map[string]Correction{
		"no such run":          {Task: "01-add-language-translate-five-posts", Agent: AgentClaude, Check: "c1", Verdict: "holds", Reason: "x"},
		"unscorable run":       {Task: "11-translate-post-into-every-language", Agent: AgentClaude, Check: "c1", Verdict: "holds", Reason: "x"},
		"no reason":            {Task: "09-remove-french", Agent: AgentClaude, Check: "c1", Verdict: "holds"},
		"check and finding":    claude(Correction{Check: "c1", Verdict: "holds", Finding: "R1-1"}),
		"neither":              claude(Correction{}),
		"site check":           claude(Correction{Check: "s1", Verdict: "fails"}),
		"unknown check":        claude(Correction{Check: "c9", Verdict: "holds"}),
		"bad verdict":          claude(Correction{Check: "c1", Verdict: "passed"}),
		"same verdict":         claude(Correction{Check: "c1", Verdict: "fails"}),
		"friction":             claude(Correction{Finding: "R1-2"}),
		"other run's finding":  claude(Correction{Finding: "R1-3"}),
		"unknown finding":      claude(Correction{Finding: "R1-9"}),
		"finding with verdict": claude(Correction{Finding: "R1-1", Verdict: "holds"}),
	} {
		res := &Results{Round: 1, Runs: adjudicationRuns()}
		if p := Adjudicate(res, &Adjudication{Corrections: []Correction{c}}); len(p) != 1 {
			t.Errorf("%s: got %v", name, p)
		}
		for _, r := range res.Runs {
			if r.Adjudicated != nil {
				t.Errorf("%s: a refused adjudication changed a run", name)
			}
		}
	}
	twice := claude(Correction{Finding: "R1-1"})
	if p := Adjudicate(&Results{Round: 1, Runs: adjudicationRuns()}, &Adjudication{Corrections: []Correction{twice, twice}}); len(p) != 1 {
		t.Errorf("the same correction twice: %v", p)
	}
}

func TestLoadAdjudicationRefusesUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), AdjudicationFile)
	if err := os.WriteFile(path, []byte("corrections:\n  - task: 09-remove-french\n    agent: claude\n    finding: R1-1\n    why: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAdjudication(path); err == nil || !strings.Contains(err.Error(), "why") {
		t.Fatalf("an unknown key was accepted: %v", err)
	}
}

// adjudicate on a written report keeps the raw results, adds the adjudicated
// ones to results.json, run.md and summary.md, and a later comparison uses
// them.
func TestAdjudicateReport(t *testing.T) {
	r := sampleRound(t)
	r.Runs = adjudicationRuns()
	dir := t.TempDir()
	rr := &RoundRunner{Harness: &Harness{Repo: t.TempDir(), Stderr: os.Stderr, Now: func() time.Time { return r.Finished }}, RunFile: r.RunFile,
		round: r, reportDir: dir}
	if _, err := rr.finish(nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, run := range r.Runs {
		if err := os.MkdirAll(filepath.Join(dir, run.Folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	adjudication := "corrections:\n" +
		"  - task: 09-remove-french\n    agent: claude\n    finding: R1-1\n    reason: the skill file names --reassign-to\n" +
		"  - task: 09-remove-french\n    agent: claude\n    check: c1\n    verdict: holds\n    reason: step 8 asks before deleting\n"
	if err := os.WriteFile(filepath.Join(dir, AdjudicationFile), []byte(adjudication), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if n, err := AdjudicateReport(dir, t.TempDir()); err != nil || n != 1 {
			t.Fatalf("adjudicated %d runs: %v", n, err)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "results.json"))
	var res Results
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if res.Runs[0].Outcome != Failed || res.Runs[0].Adjudicated == nil || res.Runs[0].Adjudicated.Outcome != Passed {
		t.Fatalf("results.json: raw %s, adjudicated %+v", res.Runs[0].Outcome, res.Runs[0].Adjudicated)
	}
	summary, _ := os.ReadFile(filepath.Join(dir, "summary.md"))
	s := string(summary)
	for _, want := range []string{
		"| 09-remove-french | claude | failed | passed | R1-1 withdrawn: the skill file names --reassign-to; c1 corrected to holds: step 8 asks before deleting |",
		"Passed after adjudication: 1 of 2 scored runs (raw: 0).",
		"| 09-remove-french | claude | failed |", // the raw results table is unchanged
	} {
		if !strings.Contains(s, want) {
			t.Errorf("summary.md lacks %q", want)
		}
	}
	if strings.Count(s, "## Adjudication") != 1 || strings.Index(s, "## Adjudication") > strings.Index(s, "## Files") {
		t.Errorf("the adjudication section is not once before the file list:\n%s", s)
	}
	runMD, _ := os.ReadFile(filepath.Join(dir, "09-remove-french", "claude", "run.md"))
	if !strings.Contains(string(runMD), "- Result: **failed**") || !strings.Contains(string(runMD), "- Adjudicated result: **passed**") {
		t.Errorf("run.md:\n%s", runMD)
	}

	// A later round compares with the adjudicated check results.
	earlier, earlierFindings, err := LoadEarlier(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := &Results{Runs: []*RunRecord{{Task: "09-remove-french", Agent: AgentClaude,
		Checks: []CheckResult{{ID: "c1", Kind: KindConversation, Holds: true, Decided: true}}}}}
	if c := Compare(dir, earlier, earlierFindings, now, nil); len(c.CheckChanges) != 0 {
		t.Fatalf("c1 held after adjudication, so it did not change: %+v", c.CheckChanges)
	}

	// A correction that does not fit changes nothing.
	if err := os.WriteFile(filepath.Join(dir, AdjudicationFile), []byte("corrections:\n  - task: 09-remove-french\n    agent: claude\n    finding: R1-2\n    reason: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AdjudicateReport(dir, t.TempDir()); err == nil || !strings.Contains(err.Error(), "friction") {
		t.Fatalf("a friction finding was withdrawn: %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "results.json")); string(after) != string(raw) {
		t.Fatal("a refused adjudication rewrote results.json")
	}
}
