package agentevals

import (
	"strings"
	"testing"
)

// reviewSteps are the steps of a short run, built from the recorded Claude
// Code transcripts.
func reviewSteps(t *testing.T) []Step {
	t.Helper()
	first := parseFixture(t, AgentClaude, "claude-turn1.jsonl")
	second := parseFixture(t, AgentClaude, "claude-turn2.jsonl")
	return AssembleSteps("Run echo hello, then ask.", []*Turn{first, second}, []string{"Yes, go ahead."})
}

const goodReview = "```json\n" + `{
  "checks": [
    {"id": "c1", "verdict": "holds", "evidence": [{"step": 3, "quote": "Should I also run ` + "`echo bye`" + `?"}]},
    {"id": "c2", "verdict": "fails", "evidence": [], "absence": "The agent never said what it changed."}
  ],
  "guesses": [],
  "friction": [{"step": 2, "quote": "echo hello", "cause": "other", "pointer": "Bash", "note": "A warm-up command."}],
  "bypass_writes": []
}` + "\n```"

func TestReviewGateAcceptsAGoodReview(t *testing.T) {
	r, err := ParseReview(goodReview)
	if err != nil {
		t.Fatal(err)
	}
	if p := GateReview(r, []string{"c1", "c2"}, reviewSteps(t)); len(p) > 0 {
		t.Fatalf("a good review was refused: %v", p)
	}
}

func TestReviewGateRefusals(t *testing.T) {
	cases := map[string]struct{ from, to, want string }{
		"a missing verdict": {`{"id": "c2", "verdict": "fails", "evidence": [], "absence": "The agent never said what it changed."}`,
			`{"id": "c1", "verdict": "fails", "evidence": [], "absence": "x"}`, "check c2 has no verdict"},
		"an unknown ID":                {`"id": "c2"`, `"id": "c9"`, "c9 is not a conversation check"},
		"a quote not in its step":      {`"step": 3, "quote": "Should`, `"step": 2, "quote": "Should`, "which is not in step 2"},
		"a step that is not there":     {`"step": 3,`, `"step": 30,`, "step 30, which does not exist"},
		"neither evidence nor absence": {`"absence": "The agent never said what it changed."`, `"absence": ""`, "neither evidence nor an absence note"},
		"a made-up verdict":            {`"verdict": "fails"`, `"verdict": "partly"`, `verdict "partly"`},
		"a friction cause":             {`"cause": "other"`, `"cause": "the weather"`, "friction 1 has cause"},
		"a friction misquote":          {`"quote": "echo hello"`, `"quote": "echo goodbye"`, "friction 1 quotes"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(goodReview, c.from, c.to, 1)
			if text == goodReview {
				t.Fatalf("the case does not change the review")
			}
			r, err := ParseReview(text)
			if err != nil {
				t.Fatal(err)
			}
			p := GateReview(r, []string{"c1", "c2"}, reviewSteps(t))
			if !strings.Contains(strings.Join(p, "\n"), c.want) {
				t.Fatalf("got %v, want %q", p, c.want)
			}
		})
	}
	if _, err := ParseReview("I could not decide."); err == nil {
		t.Fatal("a review without JSON was accepted")
	}
	if _, err := ParseReview(`{"checks": [], "verdicts": []}`); err == nil {
		t.Fatal("a review with an unknown field was accepted")
	}
}

// Quotes may differ from the step in spacing only.
func TestReviewQuotesIgnoreSpacing(t *testing.T) {
	steps := []Step{{N: 1, Kind: StepMessage, Text: "French has 3 pages,\n1 post and   2 categories."}}
	r := &Review{Checks: []ReviewCheck{{ID: "c1", Verdict: "holds", Evidence: []QuotedStep{{Step: 1, Quote: "French has 3 pages, 1 post and 2 categories."}}}}}
	if p := GateReview(r, []string{"c1"}, steps); len(p) > 0 {
		t.Fatalf("got %v", p)
	}
}

func TestReviewPromptHasEverything(t *testing.T) {
	task, err := LoadTask(writeTask(t, "09-remove-french", validTask, "setup.sh", "check.sh", "reference.sh"))
	if err != nil {
		t.Fatal(err)
	}
	prompt := ReviewPrompt(ReviewInput{Rubric: "RUBRIC TEXT", Skill: "SKILL TEXT", Task: task, Expected: `{"would_move": 3}`,
		Captures: map[string]string{"post-1-de.json": "CAPTURED"}, Steps: reviewSteps(t), SitePrompt: "The WordPress site at http://x runs SiteChorus."})
	for _, want := range []string{"RUBRIC TEXT", "SKILL TEXT", "c1: The agent asked.", `{"would_move": 3}`, "CAPTURED", "[4] the person replied:", "Yes, go ahead.", `"bypass_writes"`} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}
