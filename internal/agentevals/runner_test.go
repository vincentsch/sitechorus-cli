package agentevals

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// The Codex health receipt before the round decides whether the Codex runs
// start and what pays for them. A receipt that authorizes nothing stops
// only the Codex runs: the round goes on with Claude, and the reason is
// what their not-run rows and the exit say.
func TestCodexHealthBeforeTheRoundStopsOnlyCodex(t *testing.T) {
	started := time.Date(2026, 11, 17, 7, 40, 0, 0, time.UTC)
	at := started.Add(3 * time.Second)
	receipt := func(health string, observed time.Time, fiveHour, sevenDay float64, profile string) *HealthReceipt {
		r, err := ParseHealth(accountsStatus(t, profile, health, observed, fiveHour, sevenDay), "p1", started, at)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	cases := []struct {
		name     string
		receipt  *HealthReceipt
		err      error
		progress string
		stopped  string
	}{
		{"healthy", receipt("healthy", at, 65, 48, "p1"), nil,
			"==> Codex health receipt 2026-11-17T07:40Z: profile p1 healthy (five-hour window 65% left, seven-day window 48% left), observed 2026-11-17T07:40:03.000Z; billing: plan allowance", ""},
		{"five-hour window used up", receipt("unhealthy", at, 0, 22, "p1"), nil, "",
			"the Codex health receipt 2026-11-17T07:40:03Z shows profile p1 unhealthy (five-hour window 0% left, seven-day window 22% left): less than 10% of its five-hour window is left, and usage credits are never used; the Codex runs did not start"},
		{"unhealthy with room left", receipt("unhealthy", at, 15, 22, "p1"), nil, "",
			"the Codex health receipt 2026-11-17T07:40:03Z shows profile p1 unhealthy (five-hour window 15% left, seven-day window 22% left); the Codex runs did not start"},
		{"stale", receipt("unhealthy", started.Add(-time.Minute), 0, 22, "p1"), nil, "",
			"the Codex health receipt 2026-11-17T07:40:03Z holds a stale reading of profile p1: observed 2026-11-17T07:39:00.000Z, before the refresh started at 2026-11-17T07:40:00Z; the Codex runs did not start"},
		{"not listed", receipt("healthy", at, 65, 48, "p2"), nil, "",
			"the Codex health receipt 2026-11-17T07:40:03Z does not list profile p1; the Codex runs did not start"},
		{"no answer", nil, errors.New("vroni-engine accounts status --refresh failed: exit status 1"), "",
			"vroni-engine accounts status --refresh failed: exit status 1; the Codex runs did not start"},
	}
	for _, c := range cases {
		var out bytes.Buffer
		rr := &RoundRunner{Harness: &Harness{Stderr: &out}, RunFile: &RunFile{Codex: &ModelSettings{HealthProfile: "p1"}},
			Health: func(_ context.Context, profile string) (*HealthReceipt, error) {
				if profile != "p1" {
					t.Fatalf("the receipt was asked for profile %q", profile)
				}
				return c.receipt, c.err
			}}
		rr.checkCodexBeforeRound(context.Background())
		if rr.codexStopped != c.stopped || rr.failed != (c.stopped != "") || rr.roundStopped != "" {
			t.Errorf("%s: codex stopped %q, failed %v, round stopped %q", c.name, rr.codexStopped, rr.failed, rr.roundStopped)
		}
		want := c.progress
		if c.stopped != "" {
			want = c.stopped
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s: progress %q, want %q", c.name, out.String(), want)
		}
		if c.stopped == "" && rr.codexBilling != c.receipt.Billing {
			t.Errorf("%s: the round's billing is %q, the receipt's %q", c.name, rr.codexBilling, c.receipt.Billing)
		}
	}
}

func TestWorkerContextIsAskedOnlyForAWorkerProfile(t *testing.T) {
	var asked []Process
	answer, code := contextAnswer(false), 0
	rr := &RoundRunner{Harness: &Harness{Stderr: io.Discard, Getenv: func(string) string { return "" }}, RunFile: &RunFile{Claude: &ModelSettings{Model: "m", Effort: "high", ProfileFolder: "/p"}},
		Process: func(_ context.Context, p Process) (int, error) {
			asked = append(asked, p)
			io.WriteString(p.Stdout, answer)
			return code, nil
		}}
	if p := rr.preflightWorkerContext(context.Background()); len(p) > 0 || len(asked) != 0 {
		t.Fatalf("a dedicated profile folder: %v, asked %d times", p, len(asked))
	}
	rr.RunFile.Claude.AllowWorkerProfile = true
	if p := rr.preflightWorkerContext(context.Background()); len(p) > 0 || len(asked) != 1 {
		t.Fatalf("a clean worker profile: %v, asked %d times", p, len(asked))
	}
	if !slices.Contains(asked[0].Env, "CLAUDE_CONFIG_DIR=/p") || !slices.Contains(asked[0].Args, "--setting-sources") {
		t.Fatalf("the question did not use the launch's own settings: %v %v", asked[0].Args, asked[0].Env)
	}
	answer = contextAnswer(true)
	if p := rr.preflightWorkerContext(context.Background()); len(p) != 1 {
		t.Fatalf("a loaded instruction file: %v", p)
	}
	answer, code, asked = contextAnswer(false), 1, nil
	if p := rr.preflightWorkerContext(context.Background()); len(p) != 1 || len(asked) != 2 {
		t.Fatalf("a failed question: %v, asked %d times", p, len(asked))
	}
}
