package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestDeepLGoldenOutput records DeepL as a source in one session against
// one fake site, in human and JSON form: no key yet, a key from standard
// input that is checked, refused and saved, the plan and the notes, a cap
// in characters, estimates and runs in characters, the other states of a
// key, its removal, and what sitechorus refuses itself.
func TestDeepLGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	older := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkDeepL}})
	site := loggedIn(srv.URL)
	unreachable := func(on bool) func() { return func() { srv.Site.SetDeepLUnreachable(on) } }
	keyState := func(state string) func() { return func() { srv.Site.SetDeepLKeyState(state) } }
	posts := []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "deepl"}
	images := []string{"translate", "--kind", "media", "--edition", "es", "--status", "missing", "--source", "deepl"}
	const first = "01JJ0B00000000000000000001"
	runGoldenSteps(t, "deepl-", []goldenStep{
		// No key yet.
		{"show-no-key", site, []string{"sources", "show", "deepl"}, 0, nil},
		{"error-test-no-key", site, []string{"sources", "test", "deepl"}, 1, nil},
		{"error-translate-no-key", site, with(posts, "--dry-run"), 1, nil},
		{"remove-key-none", site, []string{"sources", "set", "deepl", "--remove-key"}, 0, nil},
		// The dry run checks the key's form, the real call has DeepL check it.
		{"set-key-dry-run", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--dry-run", "<", "deepl-key.txt"}, 0, nil},
		{"set-key-dry-run-json", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--dry-run", "--json", "<", "deepl-key.txt"}, 0, nil},
		{"error-set-key-form", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--dry-run", "<", "two-words.txt"}, 1, nil},
		{"error-set-key-refused", site, []string{"sources", "set", "deepl", "--secret", "api_key", "<", "unknown-key.txt"}, 1, nil},
		{"error-set-key-refused-json", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--json", "<", "unknown-key.txt"}, 1, nil},
		{"error-set-key-unreachable", site, []string{"sources", "set", "deepl", "--secret", "api_key", "<", "deepl-key.txt"}, 1, unreachable(true)},
		{"set-key", site, []string{"sources", "set", "deepl", "--secret", "api_key", "<", "deepl-key.txt"}, 0, unreachable(false)},
		{"show", site, []string{"sources", "show", "deepl"}, 0, nil},
		{"show-json", site, []string{"sources", "show", "deepl", "--json"}, 0, nil},
		{"list", site, []string{"sources", "list"}, 0, nil},
		{"test-dry-run", site, []string{"sources", "test", "deepl", "--dry-run"}, 0, nil},
		{"test", site, []string{"sources", "test", "deepl"}, 0, nil},
		{"test-json", site, []string{"sources", "test", "deepl", "--json"}, 0, nil},
		{"error-test-unreachable", site, []string{"sources", "test", "deepl"}, 1, unreachable(true)},
		// Estimates, the confirmation and runs count characters.
		{"translate-dry-run", site, with(posts, "--dry-run"), 0, unreachable(false)},
		{"translate-dry-run-json", site, with(posts, "--dry-run", "--json"), 0, nil},
		{"error-translate-no-yes", site, with(posts, "--no-prompt"), 1, nil},
		{"error-translate-no-yes-json", site, with(posts, "--json"), 1, nil},
		{"set-cap-dry-run", site, []string{"sources", "set", "deepl", "--cap", "5,000", "--dry-run"}, 0, nil},
		{"set-cap", site, []string{"sources", "set", "deepl", "--cap", "5000"}, 0, nil},
		{"set-cap-unchanged", site, []string{"sources", "set", "deepl", "--cap", "5000"}, 0, nil},
		{"error-translate-over-cap", site, with(posts, "--confirm-estimate", first, "--yes"), 1, nil},
		{"set-cap-none-json", site, []string{"sources", "set", "deepl", "--cap", "none", "--json"}, 0, nil},
		{"translate-confirm", site, with(posts, "--confirm-estimate", first, "--yes"), 0, nil},
		{"jobs-wait", site, []string{"jobs", "wait", first}, 0, nil},
		{"jobs-show", site, []string{"jobs", "show", first}, 0, nil},
		{"translate-media-dry-run", site, with(images, "--dry-run"), 0, nil},
		{"translate-media", site, with(images, "--yes", "--wait"), 0, nil},
		{"list-after-runs", site, []string{"sources", "list"}, 0, nil},
		// Another key, and the states a saved key can get into.
		{"set-key-and-cap-dry-run", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--cap", "100000", "--dry-run", "<", "paid-key.txt"}, 0, nil},
		{"set-key-and-cap", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--cap", "100000", "<", "paid-key.txt"}, 0, nil},
		{"show-paid", site, []string{"sources", "show", "deepl"}, 0, nil},
		{"translate-dry-run-paid", site, []string{"translate", "23", "--edition", "es", "--source", "deepl", "--dry-run"}, 0, nil},
		{"show-key-refused", site, []string{"sources", "show", "deepl"}, 0, keyState("refused")},
		{"error-test-key-refused-json", site, []string{"sources", "test", "deepl", "--json"}, 1, nil},
		{"show-key-unreadable", site, []string{"sources", "show", "deepl"}, 0, keyState("unreadable")},
		{"remove-key-dry-run", site, []string{"sources", "set", "deepl", "--remove-key", "--dry-run"}, 0, nil},
		{"remove-key", site, []string{"sources", "set", "deepl", "--remove-key"}, 0, nil},
		{"remove-key-none-dry-run", site, []string{"sources", "set", "deepl", "--remove-key", "--dry-run"}, 0, nil},
		{"show-key-removed", site, []string{"sources", "show", "deepl"}, 0, nil},
		{"remove-key-none-json", site, []string{"sources", "set", "deepl", "--remove-key", "--json"}, 0, nil},
		// The site refuses to remove UnSpar's key this way.
		{"error-remove-key-unspar", site, []string{"sources", "set", "unspar", "--remove-key"}, 1, nil},
		// What sitechorus refuses itself.
		{"error-set-key-and-remove", site, []string{"sources", "set", "deepl", "--secret", "api_key", "--remove-key", "<", "deepl-key.txt"}, 1, nil},
		{"error-remove-key-and-cap", site, []string{"sources", "set", "deepl", "--remove-key", "--cap", "none"}, 1, nil},
		{"error-set-key-empty", site, []string{"sources", "set", "deepl", "--secret", "api_key"}, 1, nil},
		// A plugin before DeepL has no such source.
		{"error-older-show", loggedIn(older.URL), []string{"sources", "show", "deepl"}, 5, nil},
		{"error-older-set-key", loggedIn(older.URL), []string{"sources", "set", "deepl", "--secret", "api_key", "--dry-run", "<", "deepl-key.txt"}, 5, nil},
	}, srv, older)

	// Standard input reached the site as the key, and only as the key.
	for _, body := range bodies(t, srv.Site, "PATCH", "/sources/deepl") {
		if key, sent := body["api_key"]; sent && key != nil && key != fakesite.DeepLFreeKey && key != fakesite.DeepLPaidKey && key != unknownDeepLKey && key != brokenDeepLKey {
			t.Errorf("the site was sent %v", body)
		}
	}
	// No golden file of any test holds a key.
	entries, err := os.ReadDir("testdata/golden")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile("testdata/golden/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range stdinFiles {
			if strings.Contains(string(data), strings.TrimSpace(key)) {
				t.Errorf("%s holds a DeepL key", entry.Name())
			}
		}
	}
}

// with is a command line with more arguments, as a new slice.
func with(args []string, more ...string) []string {
	return append(append([]string{}, args...), more...)
}

// TestDeepLKeyIsNeverShown sends DeepL's key on standard input in every
// output form sitechorus has, on the dry run, on the real call, with
// another setting the site refuses, and when DeepL refuses it or does not
// answer: the key reaches the site and appears in no output or error.
func TestDeepLKeyIsNeverShown(t *testing.T) {
	forms := [][]string{nil, {"--json"}, {"--jq", "."}, {"--template", "{{.}}"}, {"--quiet"}, {"--no-ansi"}}
	for _, tc := range []struct {
		name   string
		key    string
		args   []string
		exit   int
		before func(*fakesite.Site)
	}{
		{"dry run", fakesite.DeepLFreeKey, []string{"--dry-run"}, 0, nil},
		{"saved", fakesite.DeepLFreeKey, nil, 0, nil},
		{"saved with the request's IDs", fakesite.DeepLFreeKey, []string{"--include-meta", "--json"}, 0, nil},
		{"replaced", fakesite.DeepLPaidKey, []string{"--cap", "5000"}, 0, func(s *fakesite.Site) { s.SetDeepLKey(fakesite.DeepLFreeKey) }},
		{"with a setting DeepL does not have", fakesite.DeepLFreeKey, []string{"--set", "quality=standard"}, 1, nil},
		{"refused by DeepL", unknownDeepLKey, nil, 1, nil},
		{"not a key", brokenDeepLKey, []string{"--dry-run"}, 1, nil},
		{"DeepL does not answer", fakesite.DeepLFreeKey, nil, 1, func(s *fakesite.Site) { s.SetDeepLUnreachable(true) }},
	} {
		for _, form := range forms {
			t.Run(tc.name+" "+strings.Join(form, " "), func(t *testing.T) {
				srv := startRunsFake(t, fakesite.Options{})
				if tc.before != nil {
					tc.before(srv.Site)
				}
				res := runWith(t, loggedIn(srv.URL), tc.key+"\n", with(with([]string{"sources", "set", "deepl", "--secret", "api_key"}, tc.args...), form...)...)
				if res.Exit != tc.exit {
					t.Fatalf("exit %d, want %d\n%s\n%s", res.Exit, tc.exit, res.Stdout, res.Stderr)
				}
				testutil.AssertRedacted(t, res, tc.key)
				testutil.AssertRedacted(t, res, strings.TrimSuffix(tc.key, ":fx"))
				sent := bodies(t, srv.Site, "PATCH", "/sources/deepl")
				if len(sent) != 1 || sent[0]["api_key"] != tc.key {
					t.Fatalf("the key did not reach the site: %d requests", len(sent))
				}
			})
		}
	}
}

// TestSettingsSentWithAKey sends a key together with other settings to a
// plugin that answers no fields and no sentences of its own. It says only
// that something changed, which the key always does, so the output lists
// the other settings as they are now: the same words whether they changed
// or not.
func TestSettingsSentWithAKey(t *testing.T) {
	for _, tc := range []struct {
		source, key string
		settings    []string
		first       string
		has         string
	}{
		{"deepl", fakesite.DeepLPaidKey, []string{"--cap", "100000"},
			"Saved the DeepL key ending in 7c2e. Your DeepL plan has no character limit.", "monthly cap 100,000 characters"},
		{"deepl", fakesite.DeepLPaidKey, []string{"--cap", "none", "--set", "auto_update:=true"},
			"Saved the DeepL key ending in 7c2e. Your DeepL plan has no character limit.", "no monthly cap, automatic updates on since 2026-11-07 (Lena Hartmann)"},
		{"unspar", "usk_0123456789abcdef", []string{"--cap", "500", "--set", "quality=economy"},
			"Updated UnSpar: api_key set.", "monthly cap 500 credits, quality economy"},
	} {
		srv := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkSiteWords}})
		site := loggedIn(srv.URL)
		label := map[string]string{"deepl": "DeepL", "unspar": "UnSpar"}[tc.source]
		args := with([]string{"sources", "set", tc.source, "--secret", "api_key"}, tc.settings...)
		dry := runWith(t, site, tc.key+"\n", with(args, "--dry-run")...)
		if want := "\n" + label + " would have: " + tc.has + ".\n"; dry.Exit != 0 || !strings.HasSuffix(dry.Stdout, want) || strings.Contains(dry.Stdout, "now has") {
			t.Errorf("%v --dry-run: exit %d\n%s%s", args, dry.Exit, dry.Stdout, dry.Stderr)
		}
		// The second time, only the key is new.
		for range 2 {
			res := runWith(t, site, tc.key+"\n", args...)
			if want := tc.first + "\n" + label + " now has: " + tc.has + ".\n"; res.Exit != 0 || res.Stdout != want {
				t.Errorf("%v: exit %d\n%s%s", args, res.Exit, res.Stdout, res.Stderr)
			}
			testutil.AssertRedacted(t, res, tc.key)
		}
		// Without a key, the site's changed is about these settings.
		res := run(t, site, with([]string{"sources", "set", tc.source}, tc.settings...)...)
		if res.Exit != 0 || res.Stdout != "Nothing to change for "+label+".\n" {
			t.Errorf("%v without a key: exit %d\n%s%s", tc.settings, res.Exit, res.Stdout, res.Stderr)
		}
	}
}

// TestSourcesSetShowsTheSiteWords prints the site's sentences when its
// answer names the fields that changed: one per setting, on the dry run
// and the real call, and "Nothing changed." when nothing did. --json
// passes the answer on with its fields and summary. The key never shows.
func TestSourcesSetShowsTheSiteWords(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	args := []string{"sources", "set", "deepl", "--secret", "api_key", "--cap", "100000"}
	dry := runWith(t, site, fakesite.DeepLPaidKey+"\n", with(args, "--dry-run")...)
	want := "Would save the DeepL key ending in 7c2e.\nWould set the monthly cap of DeepL to 100,000 characters.\n"
	if dry.Exit != 0 || dry.Stdout != want || dry.Stderr != "Nothing was changed.\n" {
		t.Errorf("dry run: exit %d\n%s%s", dry.Exit, dry.Stdout, dry.Stderr)
	}
	res := runWith(t, site, fakesite.DeepLPaidKey+"\n", args...)
	if want := "Saved the DeepL key ending in 7c2e.\nSet the monthly cap of DeepL to 100,000 characters.\n"; res.Exit != 0 || res.Stdout != want {
		t.Errorf("real call: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	testutil.AssertRedacted(t, res, fakesite.DeepLPaidKey)
	same := run(t, site, "sources", "set", "deepl", "--cap", "100000")
	if same.Exit != 0 || same.Stdout != "Nothing changed.\n" {
		t.Errorf("no change: exit %d\n%s%s", same.Exit, same.Stdout, same.Stderr)
	}
	js := run(t, site, "sources", "set", "deepl", "--cap", "none", "--json")
	var answer map[string]any
	if js.Exit != 0 || json.Unmarshal([]byte(js.Stdout), &answer) != nil ||
		fmt.Sprint(answer["fields"]) != "[monthly_cap]" || fmt.Sprint(answer["summary"]) != "[Removed the monthly cap of DeepL.]" {
		t.Errorf("--json: exit %d\n%s%s", js.Exit, js.Stdout, js.Stderr)
	}
}

// TestKeyOnCommandLineSendsNothing covers the ways a key can end up on the
// command line: each is refused before any request, without repeating the
// key, and the error says where the key belongs.
func TestKeyOnCommandLineSendsNothing(t *testing.T) {
	const key = fakesite.DeepLFreeKey
	srv := startRunsFake(t, fakesite.Options{})
	for _, source := range []string{"deepl", "unspar", "wordpress-ai"} {
		pass := fmt.Sprintf("A key never goes on the command line. Pass it on standard input: sitechorus sources set %[1]s --secret api_key < %[1]s-key.txt.", source)
		next := "Next: Pass the key on standard input.\nRun: sitechorus sources set " + source + " --secret api_key\n"
		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"--set", "api_key=" + key}, pass},
			{[]string{"--set", `api_key:="` + key + `"`}, pass},
			{[]string{"--set", "api_key:=null"}, pass},
			{[]string{"--set", "API_KEY=" + key}, pass},
			{[]string{"--cap", "5000", "--set", "api_key=" + key, "--dry-run"}, pass},
			{[]string{"--secret", key}, pass},
			{[]string{"--secret", "usk_0123456789abcdef"}, pass},
			{[]string{"--cap", key}, "--cap must be a whole number in the source's unit, such as 50000, or none for no cap."},
			{[]string{"--set", "api_key:" + key}, "A key goes on standard input, with --secret api_key."},
			{[]string{"--set", key}, "A key goes on standard input, with --secret api_key."},
		} {
			for _, form := range []string{"", "--json"} {
				args := with([]string{"sources", "set", source}, tc.args...)
				if form != "" {
					args = append(args, form)
				}
				res := run(t, loggedIn(srv.URL), args...)
				if res.Exit != 1 || !strings.Contains(res.Stderr, tc.want) {
					t.Errorf("%v: exit %d\n%s", args, res.Exit, res.Stderr)
				}
				if form == "" && tc.want == pass && !strings.HasSuffix(res.Stderr, next) {
					t.Errorf("%v: no next step %q:\n%s", args, next, res.Stderr)
				}
				testutil.AssertRedacted(t, res, key)
				testutil.AssertRedacted(t, res, "usk_0123456789abcdef")
				if removes := strings.Contains(res.Stderr, "--remove-key"); tc.want == pass && removes != (source == "deepl") {
					t.Errorf("%v: names --remove-key: %v", args, removes)
				}
			}
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

// TestNoSourceIDSendsNothing covers what can stand where a source's ID
// belongs, such as DeepL's label or a key: each is refused before any
// request, with the same words, so nothing typed there is repeated.
func TestNoSourceIDSendsNothing(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	for _, typed := range []string{"DeepL", "word_press", "", "unspar/test", fakesite.DeepLFreeKey, fakesite.DeepLPaidKey, "usk_0123456789abcdef"} {
		for _, args := range [][]string{
			{"sources", "show", typed},
			{"sources", "test", typed},
			{"sources", "set", typed, "--cap", "5000"},
			{"sources", "set", typed, "--secret", "api_key"},
		} {
			res := run(t, loggedIn(srv.URL), args...)
			want := "Error: Name the source by its ID, such as deepl or wordpress-ai. `sitechorus sources list` shows them.\nNext: List the sources and use one of their IDs.\nRun: sitechorus sources list\n"
			if res.Exit != 1 || res.Stdout != "" || res.Stderr != want {
				t.Errorf("%v: exit %d\n%s%s", args, res.Exit, res.Stdout, res.Stderr)
			}
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

// TestDeepLAsksInWordsAndCharacters answers the question before a paid
// run at a terminal: for DeepL it names the words and the characters,
// and no line calls DeepL an AI key.
func TestDeepLAsksInWordsAndCharacters(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	srv.Site.SetDeepLKey(fakesite.DeepLFreeKey)
	site := loggedIn(srv.URL)
	args := []string{"translate", "--edition", "de", "--status", "missing", "--type", "post", "--source", "deepl"}
	est := decodeObject(t, run(t, site, with(args, "--dry-run", "--json")...).Stdout)["estimate"].(map[string]any)
	question := fmt.Sprintf("Translate 4 pages into German with DeepL (%s words, %s characters)?", thousands(int(est["words"].(float64))), thousands(int(est["characters"].(float64))))

	res := runAnswering(t, site, "2\n", args...)
	assertCancelled(t, res, "Cancelled. Nothing was started.")
	if !strings.Contains(res.Stderr, question) || strings.Contains(res.Stderr, "AI key") {
		t.Fatalf("want the question %q:\n%s", question, res.Stderr)
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
		t.Fatalf("%d starts sent after a no", n)
	}
	if res := runAnswering(t, site, "1\n", args...); res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Started run ") {
		t.Fatalf("yes: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 1 {
		t.Fatalf("%d starts sent after a yes", n)
	}
}

// TestUsedUpPlanGoldenOutput records a run whose items failed because
// DeepL's plan had no characters left: the next step says to wait for the
// plan and names the retry in words, with no command for a tool to run at
// once. A run with any other failure keeps the retry command.
func TestUsedUpPlanGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	srv.Site.SetDeepLKey(fakesite.DeepLFreeKey)
	site := loggedIn(srv.URL)
	const usedUp, mixed = "01JJ0B00000000000000000001", "01JJ0B00000000000000000003"
	pages := []string{"translate", "21", "23", "--edition", "es", "--source", "deepl"}
	runGoldenSteps(t, "deepl-used-up-", []goldenStep{
		{"error-translate-wait", site, with(pages, "--yes", "--wait"), 1, func() { srv.Site.SetDeepLUsedUp(true) }},
		{"error-jobs-wait", site, []string{"jobs", "wait", usedUp}, 1, nil},
		{"error-jobs-wait-json", site, []string{"jobs", "wait", usedUp, "--quiet", "--json"}, 1, nil},
		{"jobs-show", site, []string{"jobs", "show", usedUp}, 0, nil},
		{"translate-dry-run", site, with(pages, "--dry-run"), 0, nil},
		{"error-mixed-translate-wait", site, with(pages, "--yes", "--wait"), 1, func() {
			srv.Site.FailItem(23, "es", "sitechorus_placeholder_mismatch", "The translation did not keep the link markers in 1 part.")
		}},
		{"mixed-jobs-show", site, []string{"jobs", "show", mixed}, 0, nil},
	}, srv)
}
