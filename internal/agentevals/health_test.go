package agentevals

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// accountsStatus is `vroni-engine accounts status --refresh --json` with
// one Codex profile, in the form it had on 2026-11-17, next to a Claude
// account with the same ID, which must not count.
func accountsStatus(t *testing.T, profile, health string, observed time.Time, fiveHour, sevenDay float64) []byte {
	t.Helper()
	window := func(label string, left float64) map[string]any {
		return map[string]any{"label": label, "usedPercent": 100 - left, "remainingPercent": left}
	}
	raw, err := json.Marshal(map[string]any{
		"success":   true,
		"authModes": map[string]string{"codex": "subscription"},
		"accounts": []map[string]any{
			{"provider": "claude", "providerId": profile, "healthStatus": "healthy", "lastObservedAt": observed.UTC().Format("2006-01-02T15:04:05.000Z")},
			{"provider": "codex", "providerId": profile, "healthStatus": health, "authMode": "subscription",
				"lastObservedAt":   observed.UTC().Format("2006-01-02T15:04:05.000Z"),
				"canonicalWindows": map[string]any{"fiveHour": window("5h", fiveHour), "sevenDay": window("7d", sevenDay)}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Only a fresh reading of a healthy profile with room in every plan window
// authorizes a Codex invocation. A window that is used up or nearly so, an
// unhealthy state, a stale reading and a profile that is not listed
// authorize none, so nothing ever runs on usage credits.
func TestHealthReceiptBilling(t *testing.T) {
	started := time.Date(2026, 11, 17, 7, 40, 0, 0, time.UTC)
	answered := started.Add(3 * time.Second)
	cases := []struct {
		name               string
		health             string
		observed           time.Time
		fiveHour, sevenDay float64
		profile            string
		billing            string
		refusal            string
	}{
		{"healthy", "healthy", answered, 65, 48, "p1", BillingPlanAllowance, ""},
		// The eval profile's reading on 2026-11-17.
		{"five-hour window used up", "unhealthy", answered, 0, 22, "p1", "",
			"shows profile p1 unhealthy (five-hour window 0% left, seven-day window 22% left): less than 10% of its five-hour window is left, and usage credits are never used"},
		{"seven-day window used up", "unhealthy", answered, 100, 0, "p1", "",
			"shows profile p1 unhealthy (five-hour window 100% left, seven-day window 0% left): less than 10% of its seven-day window is left, and usage credits are never used"},
		{"healthy with a window nearly used up", "healthy", answered, 9.5, 48, "p1", "",
			"shows profile p1 healthy (five-hour window 9.5% left, seven-day window 48% left): less than 10% of its five-hour window is left, and usage credits are never used"},
		{"healthy with just enough left", "healthy", answered, 10, 10, "p1", BillingPlanAllowance, ""},
		{"unhealthy with both windows left", "unhealthy", answered, 15, 22, "p1", "",
			"shows profile p1 unhealthy (five-hour window 15% left, seven-day window 22% left)"},
		{"another state", "expired", answered, 50, 22, "p1", "",
			"shows profile p1 expired (five-hour window 50% left, seven-day window 22% left)"},
		{"stale exhausted reading", "unhealthy", started.Add(-time.Minute), 0, 22, "p1", "",
			"holds a stale reading of profile p1: observed 2026-11-17T07:39:00.000Z, before the refresh started at 2026-11-17T07:40:00Z"},
		{"stale healthy reading", "healthy", started.Add(-6 * time.Second), 65, 48, "p1", "",
			"holds a stale reading of profile p1: observed 2026-11-17T07:39:54.000Z, before the refresh started at 2026-11-17T07:40:00Z"},
		// Five seconds of tolerance for clock differences.
		{"observed just before the refresh started", "healthy", started.Add(-4 * time.Second), 65, 22, "p1", BillingPlanAllowance, ""},
		{"not listed", "healthy", answered, 65, 48, "p2", "", "does not list profile p1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := ParseHealth(accountsStatus(t, c.profile, c.health, c.observed, c.fiveHour, c.sevenDay), "p1", started, answered)
			if err != nil {
				t.Fatal(err)
			}
			if r.Billing != c.billing || r.Refusal() != c.refusal || r.Authorized() != (c.billing != "") {
				t.Fatalf("billing %q, refusal %q, authorized %v; want %q, %q", r.Billing, r.Refusal(), r.Authorized(), c.billing, c.refusal)
			}
			if !r.RefreshStarted.Equal(started) || !r.Time.Equal(answered) || !strings.HasPrefix(r.Fingerprint, "sha256:") {
				t.Fatalf("receipt times or fingerprint: %+v", r)
			}
		})
	}
	// A reading without a time cannot be shown to be fresh.
	r, err := ParseHealth([]byte(`{"accounts":[{"provider":"codex","providerId":"p1","healthStatus":"healthy"}]}`), "p1", started, answered)
	if err != nil || r.Authorized() || !strings.Contains(r.Refusal(), "gives no time for the reading") {
		t.Fatalf("a reading without a time: %+v, %v", r, err)
	}
	// A healthy profile whose seven-day window is not named may be used up.
	r, err = ParseHealth([]byte(`{"accounts":[{"provider":"codex","providerId":"p1","healthStatus":"healthy","lastObservedAt":"2026-11-17T07:40:03Z"}]}`), "p1", started, answered)
	if err != nil || r.Authorized() || r.Refusal() != "does not say how much of profile p1's seven-day window is left" {
		t.Fatalf("a reading without windows: %+v, %v", r, err)
	}
	if _, err := ParseHealth([]byte("Error: not logged in"), "p1", started, answered); err == nil {
		t.Fatal("an answer without JSON gave a receipt")
	}
}

// VroniHealth notes when the refresh starts, so only a reading the refresh
// made counts, and a failed status command gives no receipt.
func TestVroniHealthTakesOnlyAFreshReading(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake vroni-engine is a shell script")
	}
	engine := func(observed string, exit int) {
		path := filepath.Join(t.TempDir(), "vroni-engine")
		script := "#!/bin/sh\n" +
			"[ \"$*\" = 'accounts status --refresh --json' ] || { echo \"unexpected arguments: $*\" >&2; exit 2; }\n" +
			"[ " + strconv.Itoa(exit) + " = 0 ] || { echo 'refresh failed' >&2; exit " + strconv.Itoa(exit) + "; }\n" +
			"observed=\"" + observed + "\"\n" +
			"[ -n \"$observed\" ] || observed=$(date -u +%Y-%m-%dT%H:%M:%SZ)\n" +
			"printf '%s\\n' '{\"accounts\":[{\"provider\":\"codex\",\"providerId\":\"p1\",\"healthStatus\":\"healthy\",\"lastObservedAt\":\"'\"$observed\"'\"," +
			"\"canonicalWindows\":{\"fiveHour\":{\"remainingPercent\":60},\"sevenDay\":{\"remainingPercent\":22}}}]}'\n"
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("VRONI_ENGINE", path)
	}

	engine("", 0)
	r, err := VroniHealth(context.Background(), "p1")
	if err != nil || r.Billing != BillingPlanAllowance || r.WindowsLeft["fiveHour"] != 60 || r.WindowsLeft["sevenDay"] != 22 {
		t.Fatalf("a fresh reading of a healthy profile: %+v, %v", r, err)
	}
	if r.RefreshStarted.After(r.Time) || r.Time.After(time.Now()) {
		t.Fatalf("the refresh started at %s and answered at %s", r.RefreshStarted, r.Time)
	}

	engine("2026-11-17T07:13:40.113Z", 0)
	r, err = VroniHealth(context.Background(), "p1")
	if err != nil || r.Authorized() || !strings.Contains(r.Refusal(), "stale reading") {
		t.Fatalf("an old reading: %+v, %v", r, err)
	}

	engine("", 1)
	r, err = VroniHealth(context.Background(), "p1")
	if err == nil || r != nil || !strings.Contains(err.Error(), "vroni-engine accounts status --refresh failed") {
		t.Fatalf("a failed status command: %+v, %v", r, err)
	}
}
