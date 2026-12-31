package agentevals

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// What pays for a Codex invocation. A receipt authorizes only the plan
// allowance; usage credits cost money, and stay here so that the reports of
// the rounds of November 2026, which ran on them, still read.
const (
	BillingPlanAllowance = "plan allowance"
	BillingUsageCredits  = "usage credits"
)

// leastLeft is the percent every plan window must have left before a Codex
// invocation starts: room to finish it, because an invocation that uses the
// window up would go on with usage credits.
const leastLeft = 10

// readingTolerance is how long before the refresh started a profile's
// reading may have been observed and still count as fresh: room for clock
// differences between the harness and vroni-engine.
const readingTolerance = 5 * time.Second

// planWindows are the plan allowance windows, with the names reports give
// them. Codex goes on with usage credits once one of them is used up.
var planWindows = []struct{ key, name string }{{"fiveHour", "five-hour"}, {"sevenDay", "seven-day"}}

// HealthReceipt is a fresh Codex account health check, recorded with the
// Codex invocation it authorized.
//
// It authorizes an invocation only when the profile's reading was
// observed at or after the moment the refresh started (with five seconds
// of tolerance), shows the profile healthy, names the seven-day window, and
// leaves at least leastLeft percent in every window it names. Anything else
// authorizes nothing, so no invocation starts on usage credits.
type HealthReceipt struct {
	// Time is when the refresh answered.
	Time time.Time `json:"time"`
	// RefreshStarted is when the refresh began. A reading observed before
	// it, less the tolerance, is stale.
	RefreshStarted time.Time `json:"refresh_started"`
	Fingerprint    string    `json:"fingerprint"`
	Profile        string    `json:"profile"`
	Status         string    `json:"status"`
	ObservedAt     string    `json:"observed_at,omitempty"`
	// WindowsLeft is the percent left of each plan window the reading
	// names, such as fiveHour and sevenDay.
	WindowsLeft map[string]float64 `json:"windows_left,omitempty"`
	// Billing is what pays for the invocation the receipt authorizes:
	// BillingPlanAllowance. Empty when it authorizes none.
	// BillingUsageCredits only in rounds before 29 December 2026.
	Billing string `json:"billing,omitempty"`

	refusal string
}

// Authorized reports a receipt that authorizes a Codex invocation.
func (h *HealthReceipt) Authorized() bool { return h != nil && h.Billing != "" }

// Refusal says why the receipt authorizes no invocation, completing "the
// Codex health receipt <time> …".
func (h *HealthReceipt) Refusal() string { return h.refusal }

// Describe writes the reading and the billing, such as "profile p1
// healthy (five-hour window 65% left, seven-day window 48% left),
// observed 2026-11-17T07:40:01.5Z; billing: plan allowance".
func (h *HealthReceipt) Describe() string {
	s := "profile " + h.Profile + " " + h.Status + h.windowsNote()
	if h.ObservedAt != "" {
		s += ", observed " + h.ObservedAt
	}
	if h.Billing != "" {
		s += "; billing: " + h.Billing
	}
	return s
}

// windowsNote writes the plan windows' percent left in parentheses.
func (h *HealthReceipt) windowsNote() string {
	var parts []string
	for _, w := range planWindows {
		if left, ok := h.WindowsLeft[w.key]; ok {
			parts = append(parts, w.name+" window "+percent(left)+" left")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func percent(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "%" }

// shortWindow is the name of the first plan window with less than
// leastLeft percent left, empty when none is that short.
func (h *HealthReceipt) shortWindow() string {
	for _, w := range planWindows {
		if left, ok := h.WindowsLeft[w.key]; ok && left < leastLeft {
			return w.name
		}
	}
	return ""
}

// decide applies the billing rule to the reading.
func (h *HealthReceipt) decide() {
	if h.Status == "not listed" {
		h.refusal = "does not list profile " + h.Profile
		return
	}
	observed, err := time.Parse(time.RFC3339Nano, h.ObservedAt)
	if err != nil {
		h.refusal = fmt.Sprintf("gives no time for the reading of profile %s, so it may be stale", h.Profile)
		return
	}
	if observed.Before(h.RefreshStarted.Add(-readingTolerance)) {
		h.refusal = fmt.Sprintf("holds a stale reading of profile %s: observed %s, before the refresh started at %s",
			h.Profile, h.ObservedAt, h.RefreshStarted.UTC().Format(time.RFC3339))
		return
	}
	_, week := h.WindowsLeft["sevenDay"]
	short := h.shortWindow()
	switch {
	case short != "":
		h.refusal = "shows profile " + h.Profile + " " + h.Status + h.windowsNote() + ": less than " + percent(leastLeft) + " of its " + short + " window is left, and usage credits are never used"
	case h.Status != "healthy":
		h.refusal = "shows profile " + h.Profile + " " + h.Status + h.windowsNote()
	case !week:
		h.refusal = "does not say how much of profile " + h.Profile + "'s seven-day window is left"
	default:
		h.Billing = BillingPlanAllowance
	}
}

// HealthChecker refreshes the Codex health receipt.
type HealthChecker func(ctx context.Context, profile string) (*HealthReceipt, error)

// VroniHealth runs `vroni-engine accounts status --refresh --json` and
// reads the named profile's health from it. VRONI_ENGINE names another
// vroni-engine binary.
func VroniHealth(ctx context.Context, profile string) (*HealthReceipt, error) {
	bin := os.Getenv("VRONI_ENGINE")
	if bin == "" {
		bin = "vroni-engine"
	}
	started := time.Now()
	out, err := exec.CommandContext(ctx, bin, "accounts", "status", "--refresh", "--json").Output()
	if err != nil {
		return nil, fmt.Errorf("vroni-engine accounts status --refresh failed: %w", err)
	}
	return ParseHealth(out, profile, started, time.Now())
}

// ParseHealth reads a profile's health from the output of a refresh that
// started at refreshStarted and answered at now, and decides whether it
// authorizes a Codex invocation and what pays for it.
func ParseHealth(out []byte, profile string, refreshStarted, now time.Time) (*HealthReceipt, error) {
	var status struct {
		Accounts []struct {
			Provider         string `json:"provider"`
			ProviderID       string `json:"providerId"`
			HealthStatus     string `json:"healthStatus"`
			LastObservedAt   string `json:"lastObservedAt"`
			CanonicalWindows map[string]struct {
				RemainingPercent *float64 `json:"remainingPercent"`
			} `json:"canonicalWindows"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return nil, fmt.Errorf("vroni-engine accounts status gave no JSON: %w", err)
	}
	sum := sha256.Sum256(out)
	receipt := &HealthReceipt{Time: now.UTC(), RefreshStarted: refreshStarted.UTC(), Fingerprint: "sha256:" + hex.EncodeToString(sum[:])[:16],
		Profile: profile, Status: "not listed"}
	for _, a := range status.Accounts {
		if a.Provider != "codex" || a.ProviderID != profile {
			continue
		}
		receipt.Status, receipt.ObservedAt, receipt.WindowsLeft = a.HealthStatus, a.LastObservedAt, nil
		for key, w := range a.CanonicalWindows {
			if w.RemainingPercent == nil {
				continue
			}
			if receipt.WindowsLeft == nil {
				receipt.WindowsLeft = map[string]float64{}
			}
			receipt.WindowsLeft[key] = *w.RemainingPercent
		}
	}
	receipt.decide()
	return receipt, nil
}
