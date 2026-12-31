package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestLanguageSettingsGoldenOutput records the reader choices of a
// language's translation notes and the front of its addresses, in human
// and JSON form: the settings as people see them, dry runs, changes, the
// translator lines they give, and each refusal.
func TestLanguageSettingsGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	bases := writeFile(t, dir, "bases.json", `{"de": {"front": "artikel", "search": "suche", "taxonomies": {"category": "kategorie"}}}`)
	steps := []struct {
		golden string
		args   []string
		exit   int
	}{
		{"settings-get-bases-previous-none", []string{"settings", "get", "bases_previous"}, 0},
		{"settings-set-readers-dry-run", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "Austria", "--measurements", "readers_first", "--dry-run"}, 0},
		{"settings-set-readers", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "Austria", "--measurements", "readers_first"}, 0},
		{"settings-set-readers-again", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "Austria"}, 0},
		{"settings-set-readers-json", []string{"settings", "set", "translation_notes", "--edition", "es", "--local-facts", "keep", "--json"}, 0},
		{"settings-set-readers-default", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "default"}, 0},
		{"settings-get-notes", []string{"settings", "get", "translation_notes"}, 0},
		{"editions-show-translator-lines", []string{"editions", "show", "de"}, 0},
		{"error-settings-set-readers-too-long", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", strings.Repeat("Vorarlberg", 7)}, 1},
		{"error-settings-set-readers-no-edition-json", []string{"settings", "set", "translation_notes", "--readers", "Austria", "--json"}, 1},
		{"error-settings-set-notes-edition-only", []string{"settings", "set", "translation_notes", "--edition", "de"}, 1},
		{"error-settings-set-measurements", []string{"settings", "set", "translation_notes", "--edition", "de", "--measurements", "metric"}, 1},
		{"error-settings-set-readers-and-file", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "Austria", "--file", bases}, 1},
		{"error-settings-set-readers-glossary", []string{"settings", "set", "glossary", "--readers", "Austria"}, 1},
		{"settings-set-front-dry-run", []string{"settings", "set", "bases", "--edition", "de", "--front", "artikel", "--dry-run"}, 0},
		{"settings-set-front", []string{"settings", "set", "bases", "--edition", "de", "--front", "artikel"}, 0},
		{"settings-set-front-json", []string{"settings", "set", "bases", "--edition", "de", "--front", "beitraege", "--json"}, 0},
		{"settings-set-front-again", []string{"settings", "set", "bases", "--edition", "de", "--front", "beitraege"}, 0},
		{"settings-set-bases-file", []string{"settings", "set", "bases", "--file", bases}, 0},
		{"settings-get-bases", []string{"settings", "get", "bases"}, 0},
		{"settings-get-bases-json", []string{"settings", "get", "bases", "--json"}, 0},
		{"settings-get-bases-previous", []string{"settings", "get", "bases_previous"}, 0},
		{"settings-get-bases-main", []string{"settings", "get", "bases_main"}, 0},
		{"settings-get-bases-active", []string{"settings", "get", "bases_active"}, 0},
		{"settings-get-translated-now", []string{"settings", "get", "translated_now"}, 0},
		{"settings-set-front-remove", []string{"settings", "set", "bases", "--edition", "de", "--front", ""}, 0},
		{"error-settings-set-front-refused", []string{"settings", "set", "bases", "--edition", "de", "--front", "Feed!"}, 1},
		{"error-settings-set-front-main-json", []string{"settings", "set", "bases", "--edition", "en", "--front", "topic", "--json"}, 1},
		{"error-settings-set-bases-neither", []string{"settings", "set", "bases"}, 1},
		{"error-settings-set-front-no-edition", []string{"settings", "set", "bases", "--front", "artikel"}, 1},
		{"error-settings-set-bases-main", []string{"settings", "set", "bases_main", "--file", bases}, 1},
	}
	for _, step := range steps {
		res := run(t, site, step.args...)
		if res.Exit != step.exit {
			t.Fatalf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if strings.HasSuffix(step.golden, "-json") {
			if step.exit == 0 {
				assertOneJSONValue(t, res.Stdout)
			} else {
				assertOneJSONValue(t, res.Stderr)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		out = hideFolder(out, dir, "/tmp")
		golden(t, step.golden+".txt", out)
	}
}

// TestFrontWithoutFixedWordsGoldenOutput records the front of a
// language's addresses on a site whose permalink structure starts with no
// fixed words, such as Post name. The site then ignores every language's
// front, so no change and no view says that addresses move.
func TestFrontWithoutFixedWordsGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	srv.Site.SetPermalinkFront("")
	site := loggedIn(srv.URL)
	steps := []struct {
		golden string
		args   []string
	}{
		{"settings-set-front-no-fixed-words-dry-run", []string{"settings", "set", "bases", "--edition", "de", "--front", "thema", "--dry-run"}},
		{"settings-set-front-no-fixed-words", []string{"settings", "set", "bases", "--edition", "de", "--front", "thema"}},
		{"settings-get-bases-no-fixed-words", []string{"settings", "get", "bases"}},
		{"settings-get-bases-main-no-fixed-words", []string{"settings", "get", "bases_main"}},
		{"settings-set-front-remove-no-fixed-words-dry-run", []string{"settings", "set", "bases", "--edition", "de", "--front", "", "--dry-run"}},
		{"settings-set-front-remove-no-fixed-words", []string{"settings", "set", "bases", "--edition", "de", "--front", ""}},
	}
	for _, step := range steps {
		res := run(t, site, step.args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		for _, claim := range []string{"would move, and", "moved, and", "answer one 301", "they use none"} {
			if strings.Contains(res.Stdout, claim) {
				t.Errorf("%s says %q, but no address moves:\n%s", step.golden, claim, res.Stdout)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		golden(t, step.golden+".txt", strings.ReplaceAll(out, srv.URL, fakeHost))
	}
}

// TestLanguageSettingsSendTheWholeEntry checks the bodies: a reader
// choice changes only its key of the language's note and sends every
// note, and the front changes only the front of the language's entry.
func TestLanguageSettingsSendTheWholeEntry(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	if res := run(t, site, "settings", "set", "bases", "--file", writeFile(t, t.TempDir(), "bases.json", `{"de": {"search": "suche"}}`)); res.Exit != 0 {
		t.Fatalf("bases file: %s", res.Stderr)
	}
	srv.Site.ResetRequests()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"settings", "set", "translation_notes", "--edition", "es", "--measurements", "as_written"},
			`{"translation_notes":{"de":{"form_of_address":"informal","instructions":"Keep product names in English.","local_facts":"explain","measurements":"original_first"},"es":{"form_of_address":"default","instructions":"","local_facts":"explain","measurements":"as_written"}}}`},
		{[]string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "default", "--local-facts", "keep"},
			`{"translation_notes":{"de":{"form_of_address":"informal","instructions":"Keep product names in English.","local_facts":"keep","measurements":"original_first","readers":null},"es":{"form_of_address":"default","instructions":"","local_facts":"explain","measurements":"as_written"}}}`},
		{[]string{"settings", "set", "bases", "--edition", "de", "--front", "artikel"},
			`{"bases":{"de":{"front":"artikel","search":"suche"}}}`},
		{[]string{"settings", "set", "bases", "--edition", "de", "--front", ""},
			`{"bases":{"de":{"search":"suche"}}}`},
	} {
		srv.Site.ResetRequests()
		if res := run(t, site, tc.args...); res.Exit != 0 {
			t.Fatalf("%v: exit %d %s", tc.args, res.Exit, res.Stderr)
		}
		reqs := srv.Site.RequestsFor("PATCH", "/settings")
		if len(reqs) != 1 {
			t.Fatalf("%v: %d changes", tc.args, len(reqs))
		}
		var got, want any
		_ = json.Unmarshal(reqs[0].Body, &got)
		_ = json.Unmarshal([]byte(tc.want), &want)
		if g, w := mustJSON(got), mustJSON(want); string(g) != string(w) {
			t.Errorf("%v sent\n%s\nwant\n%s", tc.args, g, w)
		}
	}
}
