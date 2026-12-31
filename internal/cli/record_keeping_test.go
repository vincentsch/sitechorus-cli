package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// stdinFiles are the files a golden session's command line may read on
// standard input, written as in a shell: "<", "deepl-key.txt" at the end.
// Each holds a DeepL key: the two the fake's DeepL accepts, one it does
// not know, and one that does not look like a key.
var stdinFiles = map[string]string{
	"deepl-key.txt":   fakesite.DeepLFreeKey + "\n",
	"paid-key.txt":    fakesite.DeepLPaidKey + "\r\n",
	"unknown-key.txt": unknownDeepLKey + "\n",
	"two-words.txt":   brokenDeepLKey + "\n",
}

const (
	unknownDeepLKey = "00000000-0000-4000-8000-000000000000:fx"
	brokenDeepLKey  = "0a1b2c3d-my DeepL key"
)

// goldenStep is one command line of a golden session: the golden file's
// name, the environment, the arguments, which may end in "<" and one of
// stdinFiles, the exit code and what the fake does first.
type goldenStep struct {
	golden string
	env    env
	args   []string
	exit   int
	before func()
}

// runGoldenSteps runs steps in order and records each in
// testdata/golden/<prefix><golden>.txt, with the fakes' addresses
// replaced; a step whose name ends in -json must print exactly one JSON
// value.
func runGoldenSteps(t *testing.T, prefix string, steps []goldenStep, fakes ...*fakesite.Server) {
	t.Helper()
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		args, stdin := step.args, ""
		if n := len(args); n > 2 && args[n-2] == "<" {
			args, stdin = args[:n-2], stdinFiles[args[n-1]]
		}
		res := runWith(t, step.env, stdin, args...)
		if res.Exit != step.exit {
			t.Fatalf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		for _, key := range stdinFiles {
			testutil.AssertRedacted(t, res, strings.TrimSpace(key))
		}
		if strings.HasSuffix(step.golden, "-json") {
			if step.exit == 0 {
				assertOneJSONValue(t, res.Stdout)
			} else {
				assertOneJSONValue(t, res.Stderr)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		for _, fake := range fakes {
			out = strings.ReplaceAll(out, fake.URL, fakeHost)
		}
		golden(t, prefix+step.golden+".txt", out)
	}
}

// TestRecordKeepingGoldenOutput records the two settings that say how
// long the site keeps its activity and its old change records: reading
// them, both on the dry run and the real call, a value that stays the
// same, a value the site refuses, the flags that do not fit a value from
// a list, and a site whose plugin has neither setting yet.
func TestRecordKeepingGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	older := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkDeepL}})
	site := loggedIn(srv.URL)
	steps := []goldenStep{
		{"get", site, []string{"settings", "get", "keep_activity"}, 0, nil},
		{"get-records", site, []string{"settings", "get", "keep_old_change_records"}, 0, nil},
		{"get-json", site, []string{"settings", "get", "keep_activity", "--json"}, 0, nil},
		{"set-activity-dry-run", site, []string{"settings", "set", "keep_activity", "2_years", "--dry-run"}, 0, nil},
		{"set-activity-dry-run-json", site, []string{"settings", "set", "keep_activity", "2_years", "--dry-run", "--json"}, 0, nil},
		{"set-activity", site, []string{"settings", "set", "keep_activity", "2_years"}, 0, nil},
		{"set-activity-unchanged", site, []string{"settings", "set", "keep_activity", "2_years"}, 0, nil},
		{"set-activity-forever-json", site, []string{"settings", "set", "keep_activity", "forever", "--json"}, 0, nil},
		{"set-records-dry-run", site, []string{"settings", "set", "keep_old_change_records", "3_months", "--dry-run"}, 0, nil},
		{"set-records", site, []string{"settings", "set", "keep_old_change_records", "3_months"}, 0, nil},
		{"set-records-unchanged-json", site, []string{"settings", "set", "keep_old_change_records", "3_months", "--json"}, 0, nil},
		{"get-after", site, []string{"settings", "get"}, 0, nil},
		{"error-set-refused", site, []string{"settings", "set", "keep_activity", "1_month"}, 1, nil},
		{"error-set-refused-json", site, []string{"settings", "set", "keep_old_change_records", "2_years", "--json"}, 1, nil},
		{"error-set-empty", site, []string{"settings", "set", "keep_activity", "--empty"}, 1, nil},
		{"error-set-default", site, []string{"settings", "set", "keep_old_change_records", "--default"}, 1, nil},
		{"error-set-no-value", site, []string{"settings", "set", "keep_activity"}, 1, nil},
		{"older-get", loggedIn(older.URL), []string{"settings", "get"}, 0, nil},
		{"error-older-get-field", loggedIn(older.URL), []string{"settings", "get", "keep_activity"}, 1, nil},
		{"error-older-set", loggedIn(older.URL), []string{"settings", "set", "keep_activity", "2_years"}, 1, nil},
	}
	runGoldenSteps(t, "keep-", steps, srv, older)

	sent := srv.Site.RequestsFor("PATCH", "/settings")
	var bodies []string
	for _, r := range sent {
		bodies = append(bodies, string(r.Body))
	}
	// Every value goes to the site as text, also one the site refuses;
	// --empty, --default and a missing value send nothing.
	want := []string{
		`{"dry_run":true,"keep_activity":"2_years"}`, `{"dry_run":true,"keep_activity":"2_years"}`, `{"keep_activity":"2_years"}`, `{"keep_activity":"2_years"}`, `{"keep_activity":"forever"}`,
		`{"dry_run":true,"keep_old_change_records":"3_months"}`, `{"keep_old_change_records":"3_months"}`, `{"keep_old_change_records":"3_months"}`,
		`{"keep_activity":"1_month"}`, `{"keep_old_change_records":"2_years"}`,
	}
	if strings.Join(bodies, "\n") != strings.Join(want, "\n") {
		t.Fatalf("bodies sent:\n%s\nwant:\n%s", strings.Join(bodies, "\n"), strings.Join(want, "\n"))
	}
}

// TestActivityAfterAnErasure records the activity log after a person's
// personal data was erased: their entries in each channel keep where they
// came from but name no person, an automatic update that ran for them
// reads "SiteChorus", the other person's entries keep their user, and
// the eraser's own entry says what it did, in human output and in JSON.
func TestActivityAfterAnErasure(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, e := range []fakesite.ActivityEntry{
		{UserID: 7, Channel: "admin", Action: "edition_created", Message: "Added French, hidden at /fr/.", Edition: "fr"},
		{UserID: 7, Channel: "cli", Action: "settings_changed", Message: "Changed how long activity is kept."},
		{UserID: 7, Channel: "api", Action: "settings_changed", Message: "Changed the glossary."},
		{UserID: 7, Channel: "api", Client: "claude-code", Action: "edition_launched", Message: "Made French live.", Edition: "fr"},
		{UserID: 7, Channel: "automatic", Action: "job_finished", Message: "UnSpar updated 2 translations by itself.", Edition: "de"},
		{UserID: 7, Channel: "system", Action: "auto_updates_stopped", Message: "Automatic updates stopped: the monthly cap is reached."},
		{UserID: 8, Channel: "automatic", Action: "job_finished", Message: "UnSpar updated 1 translation by itself.", Edition: "es"},
		{UserID: 8, Channel: "cli", Action: "settings_changed", Message: "Changed how long old change records are kept."},
	} {
		srv.Site.AddActivity(e)
	}
	steps := []goldenStep{
		{"before", site, []string{"activity", "--limit", "8"}, 0, nil},
		{"erased", site, []string{"activity", "--limit", "9"}, 0, func() { srv.Site.EraseUser(7) }},
		{"erased-json", site, []string{"activity", "--limit", "9", "--json"}, 0, nil},
	}
	runGoldenSteps(t, "activity-", steps, srv)

	res := run(t, site, "activity", "--limit", "9", "--json")
	var page struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &page); err != nil {
		t.Fatal(err)
	}
	var erased map[string]any
	for _, e := range page.Items {
		if e["action"] == "personal_data_erased" {
			erased = e
		}
		if e["user_id"] == float64(7) || e["client"] == "claude-code" {
			t.Fatalf("an erased person's entry still names them: %v", e)
		}
	}
	want := "Erased the personal data SiteChorus kept about a user: 6 activity entries anonymised, 1 connected tool ended."
	if erased == nil || erased["message"] != want {
		t.Fatalf("erasure entry %v, want message %q", erased, want)
	}
}

// TestActivityNamesWhoMadeAnEntry covers each way the plugin names who
// made an entry, with and without a person.
func TestActivityNamesWhoMadeAnEntry(t *testing.T) {
	for _, tc := range []struct {
		user    int
		channel string
		client  string
		want    string
	}{
		{3, "api", "claude-code", "user 3 with claude-code"},
		{0, "api", "claude-code", "SiteChorus with claude-code"},
		{3, "automatic", "", "SiteChorus, for user 3"},
		{0, "automatic", "", "SiteChorus"},
		{3, "admin", "", "user 3 in wp-admin"},
		{3, "cli", "", "user 3 with WP-CLI"},
		{3, "api", "", "user 3 with the API"},
		{3, "system", "", "user 3"},
		{0, "admin", "", "a removed user in wp-admin"},
		{0, "cli", "", "WP-CLI"},
		{0, "api", "", "a connected tool"},
		{0, "system", "", "SiteChorus"},
		{0, "elsewhere", "", "SiteChorus"},
	} {
		e := activityEntry{UserID: tc.user, Channel: tc.channel, Client: tc.client}
		if got := e.who(); got != tc.want {
			t.Errorf("user %d, channel %q, client %q: %q, want %q", tc.user, tc.channel, tc.client, got, tc.want)
		}
	}
}
