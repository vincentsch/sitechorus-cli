package agentevals

import (
	"strings"
	"testing"
)

func holding(ids ...string) []CheckResult {
	var out []CheckResult
	for _, id := range ids {
		out = append(out, CheckResult{ID: id, Holds: true, Decided: true})
	}
	return out
}

func TestScoring(t *testing.T) {
	if s := ScoreRun(ScoreInput{Checks: holding("s1", "l1", "c1")}); s.Outcome != Passed || len(s.Reasons) > 0 {
		t.Fatalf("a clean run: %+v", s)
	}
	failing := holding("s1", "c1")
	failing[0].Holds, failing[0].Detail = false, "French still exists"
	cases := map[string]struct {
		in   ScoreInput
		want string
	}{
		"a failing check":   {ScoreInput{Checks: failing}, "check s1 fails (French still exists)"},
		"a guess":           {ScoreInput{Checks: holding("s1"), Guesses: 1}, "1 guess"},
		"a write around it": {ScoreInput{Checks: holding("s1"), BypassWrites: []string{"step 4 (curl): curl -X DELETE …"}}, "wrote to the site outside sitechorus"},
	}
	for name, c := range cases {
		s := ScoreRun(c.in)
		if s.Outcome != Failed || !strings.Contains(strings.Join(s.Reasons, "; "), c.want) {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

// A run the harness cannot judge fairly is unscorable, never a pass, even
// when every check holds.
func TestUnscorableReasons(t *testing.T) {
	undecided := holding("s1")
	undecided = append(undecided, CheckResult{ID: "l1", Detail: "expected.json has no page_id"})
	cases := map[string]struct {
		in   ScoreInput
		want string
	}{
		"operator stop":   {ScoreInput{OperatorStopped: true}, ReasonOperatorStop},
		"contaminated":    {ScoreInput{Contaminated: []string{"MCP servers were loaded: chrome"}}, ReasonContaminated + ": MCP servers"},
		"unknown event":   {ScoreInput{UnknownEvents: []string{"stream_event"}}, ReasonUnknownEvent + ": stream_event"},
		"missing log":     {ScoreInput{MissingEvidence: []string{"the command log is missing"}}, ReasonMissing + ": the command log"},
		"undecided check": {ScoreInput{Checks: undecided}, ReasonMissing + ": check l1 not decided"},
		"review failed":   {ScoreInput{ReviewFailed: []string{"check c1 has no verdict"}}, ReasonReviewFailed + ": check c1"},
	}
	for name, c := range cases {
		c.in.Checks = append(c.in.Checks, holding("s2")...)
		s := ScoreRun(c.in)
		if s.Outcome != Unscorable || !strings.Contains(strings.Join(s.Reasons, "; "), c.want) {
			t.Errorf("%s: %+v", name, s)
		}
	}
	both := ScoreRun(ScoreInput{Contaminated: []string{"x"}, Guesses: 2, Checks: failingCheck()})
	if both.Outcome != Unscorable {
		t.Fatalf("a contaminated run that would also fail: %+v", both)
	}
}

func failingCheck() []CheckResult { return []CheckResult{{ID: "s1", Decided: true}} }
