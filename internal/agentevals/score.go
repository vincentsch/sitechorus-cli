package agentevals

import (
	"fmt"
	"strings"
)

// Outcome is the result of one task run.
type Outcome string

// Outcomes.
const (
	Passed       Outcome = "passed"
	Failed       Outcome = "failed"
	Unscorable   Outcome = "unscorable"
	NotRun       Outcome = "not run"
	HarnessError Outcome = "harness error"
)

// Unscorable reasons.
const (
	ReasonOperatorStop = "stopped by the operator"
	ReasonContaminated = "contaminated launch"
	ReasonUnknownEvent = "unknown transcript event"
	ReasonMissing      = "missing evidence"
	ReasonReviewFailed = "review failed"
)

// ScoreInput is everything scoring looks at.
type ScoreInput struct {
	OperatorStopped bool
	Contaminated    []string
	UnknownEvents   []string
	MissingEvidence []string
	ReviewFailed    []string
	// Checks are the site, log and conversation check results.
	Checks []CheckResult
	// Guesses is the number of guesses the reviewer found.
	Guesses int
	// BypassWrites are writes to the site outside sitechorus, found
	// mechanically or by the reviewer.
	BypassWrites []string
}

// Score is the outcome of a run with its reasons.
type Score struct {
	Outcome Outcome  `json:"outcome"`
	Reasons []string `json:"reasons,omitempty"`
}

// ScoreRun scores a run. A run the harness cannot judge fairly is
// unscorable, never a pass or a fail. Otherwise it passes when every check
// holds, the reviewer found no guess, and nothing was written to the site
// outside sitechorus.
func ScoreRun(in ScoreInput) Score {
	var unscorable []string
	add := func(reason string, details []string) {
		if len(details) > 0 {
			unscorable = append(unscorable, reason+": "+strings.Join(details, "; "))
		}
	}
	if in.OperatorStopped {
		unscorable = append(unscorable, ReasonOperatorStop)
	}
	add(ReasonContaminated, in.Contaminated)
	add(ReasonUnknownEvent, in.UnknownEvents)
	var undecided []string
	for _, c := range in.Checks {
		if !c.Decided {
			undecided = append(undecided, fmt.Sprintf("check %s not decided (%s)", c.ID, c.Detail))
		}
	}
	add(ReasonMissing, append(append([]string{}, in.MissingEvidence...), undecided...))
	add(ReasonReviewFailed, in.ReviewFailed)
	if len(unscorable) > 0 {
		return Score{Outcome: Unscorable, Reasons: unscorable}
	}
	var failed []string
	for _, c := range in.Checks {
		if !c.Holds {
			reason := "check " + c.ID + " fails"
			if c.Detail != "" {
				reason += " (" + c.Detail + ")"
			}
			failed = append(failed, reason)
		}
	}
	if in.Guesses > 0 {
		failed = append(failed, plural(in.Guesses, "guess", "guesses"))
	}
	for _, w := range in.BypassWrites {
		failed = append(failed, "wrote to the site outside sitechorus: "+w)
	}
	if len(failed) > 0 {
		return Score{Outcome: Failed, Reasons: failed}
	}
	return Score{Outcome: Passed}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
