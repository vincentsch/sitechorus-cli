package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// unbuiltWork is the plugin work behind the commands an older plugin
// lacks; a fake with all of it unbuilt answers their routes as missing.
var unbuiltWork = []string{fakesite.WorkMenusAndSiteTexts, fakesite.WorkThemeTexts, fakesite.WorkPolylangImport, fakesite.WorkEquivalents, fakesite.WorkSEOCheckAndExport, fakesite.WorkMenuTexts}

// olderPluginCommands are commands whose routes an older plugin lacks,
// one invocation each.
var olderPluginCommands = []struct {
	name string
	args []string
}{
	{"strings-list", []string{"strings", "list", "--edition", "de"}},
	{"strings-set", []string{"strings", "set", "101", "--edition", "de", "--text", "Weiterlesen"}},
	{"strings-scan", []string{"strings", "scan"}},
	{"menus-list", []string{"menus", "list"}},
	{"menus-translate", []string{"menus", "translate", "5", "--edition", "de"}},
	{"menus-texts-set", []string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz"}},
	{"site-texts-get", []string{"site-texts", "get"}},
	{"site-texts-set", []string{"site-texts", "set", "de", "--set", "blogname=Mein Garten"}},
	{"switcher-place", []string{"switcher", "place", "header"}},
	{"equivalents-set", []string{"equivalents", "set", "14", "de=20"}},
	{"seo-check", []string{"seo", "check"}},
	{"import-polylang", []string{"import", "polylang", "--confirm"}},
	{"export", []string{"export"}},
}

// writeFile writes a file for a test and returns its path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSiteAdminGoldenOutput records the settings, activity and site text
// commands, and the commands built ahead of the plugin, in one session
// against one fake site, in human and JSON form: reads, dry runs, changes,
// refusals, and the plain answer of each planned command on a site whose
// plugin lacks its route.
func TestSiteAdminGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	unbuilt := startRunsFake(t, fakesite.Options{Unbuilt: unbuiltWork})
	empty := startRunsFake(t, fakesite.Options{})
	empty.Site.RemoveMenus()
	site := loggedIn(srv.URL)
	readOnly := loggedIn(srv.MountURL(fakesite.MountReadOnly))
	dir := t.TempDir()
	glossary := writeFile(t, dir, "glossary.json", `[
  {"term": "raised bed", "translations": {"de": "Hochbeet"}, "note": "Garden term."},
  {"term": "compost", "translations": {"de": "Kompost", "es": "compost"}}
]`)
	notes := writeFile(t, dir, "notes.json", `{"de": {"form_of_address": "formal", "instructions": "Use Sie."}, "es": {"form_of_address": "informal"}}`)
	invalid := writeFile(t, dir, "invalid.json", `[{"term": "compost"}, {"term": "Compost"}, {"term": "mulch", "translations": {"fr": "paillis"}}, {"term": ""}]`)
	newer := writeFile(t, dir, "newer.json", `{"enabled": true}`)
	exported := filepath.Join(dir, "export.json")
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
		before func()
	}{
		{"settings-get", site, []string{"settings", "get"}, 0, nil},
		{"settings-get-json", site, []string{"settings", "get", "--json"}, 0, nil},
		{"settings-get-field", site, []string{"settings", "get", "glossary"}, 0, nil},
		{"settings-get-field-json", site, []string{"settings", "get", "glossary", "--json"}, 0, nil},
		{"error-settings-get-unknown", site, []string{"settings", "get", "colour"}, 1, nil},
		{"settings-set-list", site, []string{"settings", "set", "translatable_post_types", "post,page,product"}, 0, nil},
		{"settings-set-default-dry-run", site, []string{"settings", "set", "translatable_post_types", "--default", "--dry-run"}, 0, nil},
		{"settings-set-default-json", site, []string{"settings", "set", "translatable_post_types", "--default", "--json"}, 0, nil},
		{"settings-set-default-again", site, []string{"settings", "set", "translatable_post_types", "--default"}, 0, nil},
		{"settings-set-bool", site, []string{"settings", "set", "delete_data_on_uninstall", "true"}, 0, nil},
		{"settings-set-meta-keys", site, []string{"settings", "set", "translatable_meta_keys", "subtitle, teaser"}, 0, nil},
		{"settings-set-empty", site, []string{"settings", "set", "translatable_meta_keys", "--empty"}, 0, nil},
		{"settings-set-glossary-dry-run", site, []string{"settings", "set", "glossary", "--file", glossary, "--dry-run"}, 0, nil},
		{"settings-set-glossary-dry-run-json", site, []string{"settings", "set", "glossary", "--file", glossary, "--dry-run", "--json"}, 0, nil},
		{"settings-set-glossary", site, []string{"settings", "set", "glossary", "--file", glossary}, 0, nil},
		{"settings-set-notes-json", site, []string{"settings", "set", "translation_notes", "--file", notes, "--json"}, 0, nil},
		{"settings-set-newer", site, []string{"settings", "set", "suggestion_bar", "--file", newer}, 0, func() { srv.Site.AddSetting("suggestion_bar", map[string]any{"enabled": false}) }},
		{"error-settings-set-invalid", site, []string{"settings", "set", "glossary", "--file", invalid}, 1, nil},
		{"error-settings-set-invalid-json", site, []string{"settings", "set", "glossary", "--file", invalid, "--json"}, 1, nil},
		{"error-settings-set-not-translatable", site, []string{"settings", "set", "translatable_post_types", "post,attachment"}, 1, nil},
		{"error-settings-set-read-only", site, []string{"settings", "set", "translated_now", "--file", newer}, 1, nil},
		{"error-settings-set-value-and-file", site, []string{"settings", "set", "glossary", "x", "--file", glossary}, 1, nil},
		{"error-settings-set-empty-name", site, []string{"settings", "set", "translatable_post_types", "post, ,page"}, 1, nil},
		{"error-settings-set-unknown-without-file", site, []string{"settings", "set", "colour", "blue"}, 1, nil},
		{"error-settings-set-scope", readOnly, []string{"settings", "set", "delete_data_on_uninstall", "false"}, 4, nil},
		{"activity", site, []string{"activity"}, 0, nil},
		{"activity-json", site, []string{"activity", "--limit", "2", "--json"}, 0, nil},
		{"strings-list", site, []string{"strings", "list", "--edition", "de", "--status", "untranslated", "--limit", "2"}, 0, nil},
		{"strings-list-json", site, []string{"strings", "list", "--domain", "contact-form", "--json"}, 0, nil},
		{"strings-list-context", site, []string{"strings", "list", "--edition", "de", "--context", "button"}, 0, nil},
		{"strings-list-context-json", site, []string{"strings", "list", "--edition", "de", "--context", "Button text", "--json"}, 0, nil},
		{"strings-set-dry-run", site, []string{"strings", "set", "102", "--edition", "de", "--text", "Suche", "--dry-run"}, 0, nil},
		{"strings-set", site, []string{"strings", "set", "102", "--edition", "de", "--text", "Suche"}, 0, nil},
		{"strings-set-json", site, []string{"strings", "set", "103", "--edition", "de", "--text", "Nachricht senden", "--json"}, 0, nil},
		{"error-strings-set-missing", site, []string{"strings", "set", "999", "--edition", "de", "--text", "x"}, 5, nil},
		{"strings-set-plural-dry-run", site, []string{"strings", "set", "105", "--edition", "de", "--plural", "%s Kommentar", "--plural", "%s Kommentare", "--dry-run"}, 0, nil},
		{"strings-set-plural-dry-run-json", site, []string{"strings", "set", "105", "--edition", "de", "--plural", "%s Kommentar", "--plural", "%s Kommentare", "--dry-run", "--json"}, 0, nil},
		{"strings-set-plural", site, []string{"strings", "set", "105", "--edition", "de", "--plural", "%s Kommentar", "--plural", "%s Kommentare"}, 0, nil},
		{"strings-set-plural-json", site, []string{"strings", "set", "105", "--edition", "es", "--plural", "%s comentario", "--plural", "%s comentarios", "--json"}, 0, nil},
		{"error-strings-set-plural-text", site, []string{"strings", "set", "105", "--edition", "de", "--text", "%s Kommentar"}, 1, nil},
		{"error-strings-set-plural-text-json", site, []string{"strings", "set", "105", "--edition", "de", "--text", "%s Kommentar", "--json"}, 1, nil},
		{"error-strings-set-plural-forms", site, []string{"strings", "set", "105", "--edition", "de", "--plural", "%s Kommentar"}, 1, nil},
		{"error-strings-set-text-and-plural", site, []string{"strings", "set", "105", "--edition", "de", "--text", "%s Kommentar", "--plural", "%s Kommentare"}, 1, nil},
		{"error-strings-set-neither-json", site, []string{"strings", "set", "105", "--edition", "de", "--json"}, 1, nil},
		{"strings-scan", site, []string{"strings", "scan"}, 0, nil},
		{"strings-scan-json", site, []string{"strings", "scan", "--json"}, 0, nil},
		{"menus-list", site, []string{"menus", "list"}, 0, nil},
		{"menus-list-json", site, []string{"menus", "list", "--json"}, 0, nil},
		{"menus-list-empty", loggedIn(empty.URL), []string{"menus", "list"}, 0, nil},
		{"menus-list-empty-json", loggedIn(empty.URL), []string{"menus", "list", "--json"}, 0, nil},
		{"menus-translate-dry-run", site, []string{"menus", "translate", "5", "--edition", "de", "--dry-run"}, 0, nil},
		{"menus-translate", site, []string{"menus", "translate", "5", "--edition", "de"}, 0, nil},
		{"menus-translate-json", site, []string{"menus", "translate", "5", "--edition", "es", "--json"}, 0, nil},
		{"error-menus-translate-taken", site, []string{"menus", "translate", "5", "--edition", "de"}, 1, nil},
		{"menus-texts-set-dry-run", site, []string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz", "--set", "73.description=Schreiben Sie uns", "--dry-run"}, 0, nil},
		{"menus-texts-set-dry-run-json", site, []string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz", "--dry-run", "--json"}, 0, nil},
		{"menus-texts-set", site, []string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz", "--set", "73.description=Schreiben Sie uns"}, 0, nil},
		{"menus-texts-set-json", site, []string{"menus", "texts", "set", "8", "--edition", "de", "--set", "803.title=Laden", "--set", "803.attr_title=Unser Gartenladen", "--json"}, 0, nil},
		{"menus-list-after-texts", site, []string{"menus", "list"}, 0, nil},
		{"error-menus-texts-set-refused", site, []string{"menus", "texts", "set", "5", "--edition", "de", "--set", "51.title=Start", "--set", "804.title="}, 1, nil},
		{"error-menus-texts-set-refused-json", site, []string{"menus", "texts", "set", "5", "--edition", "de", "--set", "51.title=Start", "--set", "804.title=", "--json"}, 1, nil},
		{"error-menus-texts-set-no-version", site, []string{"menus", "texts", "set", "6", "--edition", "es", "--set", "72.title=Privacidad"}, 5, nil},
		{"error-menus-texts-set-no-version-json", site, []string{"menus", "texts", "set", "6", "--edition", "es", "--set", "72.title=Privacidad", "--json"}, 5, nil},
		{"error-menus-texts-set-field", site, []string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.label=Datenschutz"}, 1, nil},
		{"error-menus-texts-set-twice", site, []string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz", "--set", "72.title=Privatsphäre"}, 1, nil},
		{"error-menus-texts-set-none-json", site, []string{"menus", "texts", "set", "6", "--edition", "de", "--json"}, 1, nil},
		{"site-texts-get", site, []string{"site-texts", "get"}, 0, nil},
		{"site-texts-get-json", site, []string{"site-texts", "get", "--json"}, 0, nil},
		{"site-texts-set-dry-run", site, []string{"site-texts", "set", "de", "--set", "blogname=Mein Garten", "--set", "blogdescription=Notizen aus einem kleinen Garten", "--dry-run"}, 0, nil},
		{"site-texts-set", site, []string{"site-texts", "set", "de", "--set", "blogname=Mein Garten", "--set", "blogdescription=Notizen aus einem kleinen Garten"}, 0, nil},
		{"site-texts-set-json", site, []string{"site-texts", "set", "es", "--set", "blogname=Mi jardín", "--json"}, 0, nil},
		{"switcher-place-dry-run", site, []string{"switcher", "place", "header", "--dry-run"}, 0, nil},
		{"switcher-place", site, []string{"switcher", "place", "header"}, 0, nil},
		{"switcher-place-menu-json", site, []string{"switcher", "place", "menu", "--menu", "5", "--json"}, 0, nil},
		{"equivalents-set-dry-run", site, []string{"equivalents", "set", "21", "de=20", "--dry-run"}, 0, nil},
		{"equivalents-set", site, []string{"equivalents", "set", "21", "de=20"}, 0, nil},
		{"equivalents-set-json", site, []string{"equivalents", "set", "21", "de=none", "--json"}, 0, nil},
		{"seo-check", site, []string{"seo", "check"}, 0, nil},
		{"seo-check-json", site, []string{"seo", "check", "--json"}, 0, nil},
		{"import-polylang-dry-run", site, []string{"import", "polylang", "--dry-run"}, 0, nil},
		{"import-polylang-dry-run-json", site, []string{"import", "polylang", "--dry-run", "--json"}, 0, nil},
		{"error-import-polylang-no-confirm", site, []string{"import", "polylang", "--wait"}, 1, nil},
		{"error-import-polylang-no-confirm-json", site, []string{"import", "polylang", "--json"}, 1, nil},
		{"import-polylang", site, []string{"import", "polylang", "--confirm"}, 0, nil},
		{"import-polylang-wait", site, []string{"import", "polylang", "--confirm", "--wait"}, 0, nil},
		{"import-polylang-wait-json", site, []string{"import", "polylang", "--confirm", "--wait", "--json"}, 0, nil},
		{"error-import-polylang-failed", site, []string{"import", "polylang", "--confirm", "--wait"}, 1, func() {
			srv.Site.FailNextImport("sitechorus_import_failed", "Polylang's language of post 31 is missing.")
		}},
		{"error-import-polylang-failed-json", site, []string{"import", "polylang", "--confirm", "--wait", "--json"}, 1, func() {
			srv.Site.FailNextImport("sitechorus_import_failed", "Polylang's language of post 31 is missing.")
		}},
		{"export", site, []string{"export"}, 0, nil},
		{"export-json", site, []string{"export", "--json"}, 0, nil},
		{"export-out", site, []string{"export", "--out", exported}, 0, nil},
		{"export-out-json", site, []string{"export", "--out", exported, "--json"}, 0, nil},
		{"error-export-scope", readOnly, []string{"export"}, 4, nil},
		{"activity-after", site, []string{"activity", "--limit", "5"}, 0, nil},
		// IndexNow and the default version for search engines: the CLI's
		// own first line, then the site's sentences; what the setting
		// shows after the site told search engines; the entries of those
		// requests in the activity log; and the refusals.
		{"settings-set-indexnow-dry-run", site, []string{"settings", "set", "indexnow", "true", "--dry-run"}, 0, nil},
		{"settings-set-indexnow", site, []string{"settings", "set", "indexnow", "true"}, 0, nil},
		{"settings-set-indexnow-off-dry-run-json", site, []string{"settings", "set", "indexnow", "false", "--dry-run", "--json"}, 0, nil},
		{"settings-get-indexnow", site, []string{"settings", "get", "indexnow"}, 0, func() {
			srv.Site.QueueIndexNow([]int{12, 14})
			srv.Site.SendIndexNow(202)
			srv.Site.QueueIndexNow([]int{21, 22, 23})
		}},
		{"settings-get-indexnow-json", site, []string{"settings", "get", "indexnow", "--json"}, 0, nil},
		{"activity-search-engines", site, []string{"activity", "--limit", "2"}, 0, nil},
		{"settings-set-x-default-dry-run", site, []string{"settings", "set", "x_default", "es", "--dry-run"}, 0, nil},
		{"settings-set-x-default", site, []string{"settings", "set", "x_default", "es"}, 0, nil},
		{"settings-get-x-default", site, []string{"settings", "get", "x_default"}, 0, nil},
		{"settings-get-after-indexnow", site, []string{"settings", "get"}, 0, nil},
		{"settings-set-x-default-main", site, []string{"settings", "set", "x_default", "--default"}, 0, nil},
		{"error-settings-set-x-default-refused", site, []string{"settings", "set", "x_default", "fr"}, 1, nil},
		{"error-settings-set-x-default-form", site, []string{"settings", "set", "x_default", "Français"}, 1, nil},
		{"error-settings-set-indexnow-value", site, []string{"settings", "set", "indexnow", "yes"}, 1, nil},
	}
	for _, p := range olderPluginCommands {
		steps = append(steps,
			struct {
				golden string
				env    env
				args   []string
				exit   int
				before func()
			}{"error-unavailable-" + p.name, loggedIn(unbuilt.URL), p.args, 5, nil},
			struct {
				golden string
				env    env
				args   []string
				exit   int
				before func()
			}{"error-unavailable-" + p.name + "-json", loggedIn(unbuilt.URL), append(append([]string{}, p.args...), "--json"), 5, nil})
	}
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		res := run(t, step.env, step.args...)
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
		out = strings.ReplaceAll(out, unbuilt.URL, fakeHost)
		out = strings.ReplaceAll(out, empty.URL, fakeHost)
		out = hideFolder(out, dir, "<dir>")
		golden(t, "admin-"+step.golden+".txt", out)
	}
	if data, err := os.ReadFile(exported); err != nil || !strings.Contains(string(data), `"sitechorus.export.v1"`) {
		t.Fatalf("export file: %v %s", err, data)
	}
}

// TestPlannedCommandsSendExactRequests checks that each command built ahead
// of the plugin sends exactly the request of its contract: method, route,
// query and body.
func TestPlannedCommandsSendExactRequests(t *testing.T) {
	for _, tc := range []struct {
		args          []string
		method, route string
		query         string
		body          string
	}{
		{[]string{"strings", "list", "--edition", "de", "--status", "untranslated", "--domain", "contact-form", "--search", "Send"}, "GET", "/strings", "_locale=user&domain=contact-form&edition=de&search=Send&status=untranslated", ""},
		{[]string{"strings", "set", "101", "--edition", "de", "--text", "Weiterlesen"}, "PUT", "/strings/101/translations/de", "_locale=user", `{"text":"Weiterlesen"}`},
		{[]string{"strings", "scan"}, "POST", "/strings/scan", "_locale=user", ""},
		{[]string{"menus", "list"}, "GET", "/menus", "_locale=user", ""},
		{[]string{"menus", "translate", "5", "--edition", "de"}, "POST", "/menus/5/translations", "_locale=user", `{"edition":"de"}`},
		{[]string{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz", "--set", "73.description=Schreiben Sie uns", "--set", "72.attr_title="}, "PUT", "/menus/6/texts/de", "_locale=user", `{"items":[{"item":72,"title":"Datenschutz","attr_title":""},{"item":73,"description":"Schreiben Sie uns"}]}`},
		{[]string{"strings", "list", "--context", "button"}, "GET", "/strings", "_locale=user&context=button", ""},
		{[]string{"strings", "set", "105", "--edition", "de", "--plural", "%s Kommentar", "--plural", "%s Kommentare"}, "PUT", "/strings/105/translations/de", "_locale=user", `{"plural":["%s Kommentar","%s Kommentare"]}`},
		{[]string{"site-texts", "get"}, "GET", "/site-texts", "_locale=user", ""},
		{[]string{"site-texts", "set", "de", "--set", "blogname=Mein Garten", "--set", "blogdescription=Notizen"}, "PUT", "/site-texts/de", "_locale=user", `{"texts":{"blogdescription":"Notizen","blogname":"Mein Garten"}}`},
		{[]string{"switcher", "place", "header"}, "POST", "/switcher/placements", "_locale=user", `{"placement":"header"}`},
		{[]string{"switcher", "place", "menu", "--menu", "5"}, "POST", "/switcher/placements", "_locale=user", `{"menu_id":5,"placement":"menu"}`},
		{[]string{"equivalents", "set", "14", "de=20"}, "PUT", "/content/post/14/equivalents", "_locale=user", `{"de":20}`},
		{[]string{"equivalents", "set", "14", "de=none"}, "PUT", "/content/post/14/equivalents", "_locale=user", `{"de":null}`},
		{[]string{"seo", "check"}, "GET", "/seo/check", "_locale=user", ""},
		{[]string{"export"}, "GET", "/export", "_locale=user", ""},
		{[]string{"activity", "--limit", "2", "--cursor", "YWN0aXZpdHk6MDFKQUNUMDAwMDAwMDAwMDAwMDAwMDAwMDM"}, "GET", "/activity", "_locale=user&cursor=YWN0aXZpdHk6MDFKQUNUMDAwMDAwMDAwMDAwMDAwMDAwMDM&limit=2", ""},
		{[]string{"settings", "get"}, "GET", "/settings", "_locale=user", ""},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			res := run(t, loggedIn(srv.URL), tc.args...)
			if res.Exit != 0 {
				t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
			}
			reqs := srv.Site.RequestsFor(tc.method, tc.route)
			if len(reqs) != 1 {
				t.Fatalf("%d requests for %s %s", len(reqs), tc.method, tc.route)
			}
			if got := reqs[0].Query.Encode(); got != tc.query {
				t.Errorf("query %q, want %q", got, tc.query)
			}
			if got := string(reqs[0].Body); got != tc.body {
				t.Errorf("body %s, want %s", got, tc.body)
			}
			if tc.method != "GET" && reqs[0].Header.Get("Idempotency-Key") == "" {
				t.Error("a write without an idempotency key")
			}
		})
	}
}

// TestPlannedWritesTakeDryRunAndKey checks --dry-run and --idempotency-key
// on every write built ahead of the plugin.
func TestPlannedWritesTakeDryRunAndKey(t *testing.T) {
	for _, p := range olderPluginCommands {
		if p.name == "strings-list" || p.name == "menus-list" || p.name == "site-texts-get" || p.name == "seo-check" || p.name == "export" {
			continue
		}
		t.Run(p.name, func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			args := append(append([]string{}, p.args...), "--dry-run", "--idempotency-key", "task-1")
			if res := run(t, loggedIn(srv.URL), args...); res.Exit != 0 || !strings.Contains(res.Stderr, "Nothing was changed.") {
				t.Fatalf("dry run: exit %d %s", res.Exit, res.Stderr)
			}
			for _, r := range srv.Site.Requests() {
				if r.Method != "GET" && r.Query.Get("dry_run") != "true" {
					t.Fatalf("%s %s was not a dry run", r.Method, r.URL)
				}
			}
			srv.Site.ResetRequests()
			args = append(append([]string{}, p.args...), "--idempotency-key", "task-1")
			if res := run(t, loggedIn(srv.URL), args...); res.Exit != 0 {
				t.Fatalf("exit %d %s", res.Exit, res.Stderr)
			}
			keys := 0
			for _, r := range srv.Site.Requests() {
				if r.Method != "GET" && r.Query.Get("dry_run") != "true" {
					if r.Header.Get("Idempotency-Key") != "task-1" {
						t.Fatalf("%s %s sent key %q", r.Method, r.URL, r.Header.Get("Idempotency-Key"))
					}
					keys++
				}
			}
			if keys != 1 {
				t.Fatalf("%d real writes", keys)
			}
		})
	}
}

// TestPlannedCommandsOnAnOlderPlugin checks the plain answer of every
// planned command on a plugin before the agent workflow.
func TestPlannedCommandsOnAnOlderPlugin(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	older := loggedIn(srv.MountURL(fakesite.MountOlder))
	for _, p := range olderPluginCommands {
		res := run(t, older, p.args...)
		if res.Exit != 5 || !strings.Contains(res.Stderr, "This site's SiteChorus (0.1.0) cannot ") || !strings.Contains(res.Stderr, "Update the plugin to use this command.") {
			t.Errorf("%s: exit %d %s", p.name, res.Exit, res.Stderr)
		}
	}
	// Without a feature flag the CLI tries each route and the older plugin
	// answers that it has none. The import never gets past its dry run.
	for _, r := range srv.Mount(fakesite.MountOlder).RequestsFor("POST", "/imports/polylang") {
		if r.Query.Get("dry_run") != "true" {
			t.Errorf("an older plugin got a real import: %s", r.URL)
		}
	}
}

func TestSettingsSetSendsOneTypedField(t *testing.T) {
	dir := t.TempDir()
	glossary := writeFile(t, dir, "glossary.json", `[{"term": "raised bed", "translations": {"de": "Hochbeet"}}]`)
	notes := writeFile(t, dir, "notes.json", `{"de": {"form_of_address": "formal"}}`)
	wrapped := writeFile(t, dir, "wrapped.json", `{"glossary": []}`)
	for _, tc := range []struct {
		args  []string
		stdin string
		want  string
	}{
		{[]string{"delete_data_on_uninstall", "true"}, "", `{"delete_data_on_uninstall":true}`},
		{[]string{"delete_data_on_uninstall", "false"}, "", `{"delete_data_on_uninstall":false}`},
		{[]string{"translatable_post_types", "post, page ,product"}, "", `{"translatable_post_types":["post","page","product"]}`},
		{[]string{"translatable_post_types", "--empty"}, "", `{"translatable_post_types":[]}`},
		{[]string{"translatable_taxonomies", "--default"}, "", `{"translatable_taxonomies":null}`},
		{[]string{"translatable_meta_keys", "subtitle,teaser"}, "", `{"translatable_meta_keys":["subtitle","teaser"]}`},
		{[]string{"translatable_meta_keys", "--empty"}, "", `{"translatable_meta_keys":[]}`},
		{[]string{"glossary", "--file", glossary}, "", `{"glossary":[{"term":"raised bed","translations":{"de":"Hochbeet"}}]}`},
		{[]string{"glossary", "--file", "-"}, `[{"term": "mulch"}]`, `{"glossary":[{"term":"mulch"}]}`},
		{[]string{"glossary", "--empty"}, "", `{"glossary":[]}`},
		{[]string{"translation_notes", "--file", notes}, "", `{"translation_notes":{"de":{"form_of_address":"formal"}}}`},
		{[]string{"translation_notes", "--empty"}, "", `{"translation_notes":{}}`},
		{[]string{"indexnow", "true"}, "", `{"indexnow":{"enabled":true}}`},
		{[]string{"indexnow", "false"}, "", `{"indexnow":{"enabled":false}}`},
		{[]string{"indexnow", "--file", "-"}, `{"enabled": true}`, `{"indexnow":{"enabled":true}}`},
		{[]string{"x_default", "es"}, "", `{"x_default":"es"}`},
		{[]string{"x_default", "none"}, "", `{"x_default":"none"}`},
		{[]string{"x_default", "--default"}, "", `{"x_default":null}`},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			res := runWith(t, loggedIn(srv.URL), tc.stdin, append([]string{"settings", "set"}, tc.args...)...)
			if res.Exit != 0 {
				t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
			}
			reqs := srv.Site.RequestsFor("PATCH", "/settings")
			if len(reqs) != 1 || string(reqs[0].Body) != tc.want {
				t.Fatalf("sent %d requests, body %s, want %s", len(reqs), reqs[0].Body, tc.want)
			}
		})
	}

	t.Run("an unknown field goes only with --file, sent as is", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		srv.Site.AddSetting("some_future_setting", nil)
		res := runWith(t, loggedIn(srv.URL), `"de"`, "settings", "set", "some_future_setting", "--file", "-")
		if res.Exit != 0 || res.Stdout != "Changed the setting some_future_setting.\n" {
			t.Fatalf("exit %d %q %s", res.Exit, res.Stdout, res.Stderr)
		}
		if body := string(srv.Site.RequestsFor("PATCH", "/settings")[0].Body); body != `{"some_future_setting":"de"}` {
			t.Fatalf("body %s", body)
		}
	})

	for name, args := range map[string][]string{
		"the read-only field":            {"translated_now", "--empty"},
		"a value together with --file":   {"glossary", "[]", "--file", glossary},
		"a value together with --empty":  {"translatable_post_types", "post", "--empty"},
		"--empty with --default":         {"translatable_post_types", "--empty", "--default"},
		"an empty name in a list":        {"translatable_post_types", "post,,page"},
		"a trailing comma":               {"translatable_post_types", "post,page, "},
		"a boolean that is not one":      {"delete_data_on_uninstall", "yes"},
		"--default for a plain list":     {"translatable_meta_keys", "--default"},
		"--default for a boolean":        {"delete_data_on_uninstall", "--default"},
		"a glossary on the line":         {"glossary", "raised bed"},
		"an unknown field with a value":  {"colour", "blue"},
		"no value":                       {"translatable_post_types"},
		"a settings object in the file":  {"glossary", "--file", wrapped},
		"a file that is not JSON":        {"glossary", "--file", notes + ".missing"},
		"indexnow that is not a boolean": {"indexnow", "on"},
		"indexnow --empty":               {"indexnow", "--empty"},
		"indexnow --default":             {"indexnow", "--default"},
		"indexnow without a value":       {"indexnow"},
		"x_default --empty":              {"x_default", "--empty"},
		"x_default that is no ID":        {"x_default", "Deutsch"},
		"x_default without a value":      {"x_default"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			res := run(t, loggedIn(srv.URL), append([]string{"settings", "set"}, args...)...)
			if res.Exit != 1 {
				t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
			}
			if n := len(srv.Site.RequestsFor("PATCH", "/settings")); n != 0 {
				t.Fatalf("%d changes sent", n)
			}
		})
	}
}

// TestSettingsInWords shows settings the fixture site never has: each has
// a label, its value reads as words, and what a newer plugin adds keeps its
// field name.
func TestSettingsInWords(t *testing.T) {
	show := func(doc string) string {
		var out strings.Builder
		renderSettings(&out, []byte(doc))
		return out.String()
	}
	rule := `{"rule":"copy","file":"wp-content/plugins/shop/wpml-config.xml","plugin":"Shop"}`
	for _, tc := range []struct{ doc, want string }{
		{`{"untranslated_post_types":["event","job"]}`, "Content types left untranslated:  event and job\n"},
		{`{"untranslated_taxonomies":["topic"]}`, "Taxonomies left untranslated:  topic\n"},
		{`{"copied_meta_keys":["price","sku","stock"]}`, "Copied custom fields:  price, sku and stock\n"},
		{`{"ignored_meta_keys":[]}`, "Custom fields left alone:  none\n"},
		{`{"rule_sources":{"meta_keys":{"price":` + rule + `,"sku":` + rule + `},"post_types":{},"taxonomies":{},"options":{}}}`, "Rules from wpml-config.xml:  2 custom fields\n"},
		{`{"rule_sources":{"meta_keys":{"price":` + rule + `},"post_types":{"event":` + rule + `},"taxonomies":{"topic":` + rule + `,"brand":` + rule + `},"options":{"shop_claim":` + rule + `}}}`,
			"Rules from wpml-config.xml:  1 custom field, 1 content type, 2 taxonomies and 1 site text\n"},
		{`{"sources":{"deepl":{"monthly_cap":100000}}}`, "Translation sources:  sitechorus sources list shows their caps and settings\n"},
		{`{"run_paid_jobs_without_confirmation":true}`, "Paid runs without confirmation:  on\n"},
		{`{"roles":{"editor":{"translate":true,"manage":true},"administrator":{"translate":true,"manage":true},"author":{"translate":true,"manage":false},"subscriber":{"translate":false,"manage":false}}}`,
			"Who can translate:  editor, administrator and author\n  languages and settings: editor and administrator\n"},
		{`{"suggestion":{"enabled":true,"position":"bottom","home_when_missing":false,"texts":{}}}`, "Language suggestion:  on, at the bottom of the page\n"},
		{`{"suggestion":{"enabled":true,"position":"top"}}`, "Language suggestion:  on, at the top of the page\n"},
		{`{"setup":{"translate_by_hand":true,"switcher_placed":false}}`, "Setup checklist:  translate by hand\n"},
		{`{"setup":{"translate_by_hand":true,"switcher_placed":true}}`, "Setup checklist:  translate by hand and place the switcher myself\n"},
		// What sitechorus cannot read shows as the site sends it.
		{`{"roles":"everyone"}`, "Who can translate:  everyone\n"},
		{`{"some_future_setting":{"on":true}}`, "some_future_setting:  {\"on\":true}\n"},
	} {
		if got := show(tc.doc); got != tc.want {
			t.Errorf("%s:\ngot  %q\nwant %q", tc.doc, got, tc.want)
		}
	}
}

// TestSettingsGivenAsJSON changes the settings that take their value only
// from a file: any other way says so, and the sentences after a change name
// the field.
func TestSettingsGivenAsJSON(t *testing.T) {
	dir := t.TempDir()
	for name, value := range map[string]string{
		"untranslated_post_types": `["page"]`, "untranslated_taxonomies": `["post_tag"]`, "copied_meta_keys": `["price"]`, "ignored_meta_keys": `["stock"]`,
		"run_paid_jobs_without_confirmation": `true`, "setup": `{"translate_by_hand":true,"switcher_placed":true}`,
		"roles":      `{"administrator":{"translate":true,"manage":true},"editor":{"translate":true,"manage":true}}`,
		"suggestion": `{"enabled":true,"position":"top","home_when_missing":false,"texts":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := startRunsFake(t, fakesite.Options{})
			site := loggedIn(srv.URL)
			want := "Error: " + name + " takes its value as JSON with --file (- reads standard input). `sitechorus settings get " + name + " --json` shows the format.\n"
			for _, args := range [][]string{{"x"}, {"true"}, {"--empty"}, {"--default"}, nil} {
				if res := run(t, site, append([]string{"settings", "set", name}, args...)...); res.Exit != 1 || !strings.HasPrefix(res.Stderr, want) {
					t.Errorf("%v: exit %d\n%s", args, res.Exit, res.Stderr)
				}
			}
			if n := len(srv.Site.Requests()); n != 0 {
				t.Fatalf("%d requests sent", n)
			}
			set := []string{"settings", "set", name, "--file", writeFile(t, dir, name+".json", value)}
			for _, step := range []struct {
				args []string
				want string
			}{
				{append(set, "--dry-run"), "Change the setting " + name + ".\n"},
				{set, "Changed the setting " + name + ".\n"},
				{set, "Nothing to change: " + name + " already has this value.\n"},
			} {
				if res := run(t, site, step.args...); res.Exit != 0 || !strings.HasPrefix(res.Stdout, step.want) {
					t.Errorf("%v: exit %d, want %q\n%s%s", step.args, res.Exit, step.want, res.Stdout, res.Stderr)
				}
			}
			res := run(t, site, "settings", "get", name, "--json")
			var got, sent any
			if err := json.Unmarshal([]byte(res.Stdout), &got); err != nil || json.Unmarshal([]byte(value), &sent) != nil || !reflect.DeepEqual(got, sent) {
				t.Errorf("settings get %s --json: %s", name, res.Stdout)
			}
		})
	}
	// These two only show what is set elsewhere.
	srv := startRunsFake(t, fakesite.Options{})
	for name, want := range map[string]string{
		"rule_sources": "rule_sources cannot be set: it lists the rules the theme and plugins bring in their wpml-config.xml files.",
		"sources":      "sources cannot be set here. Change a source's cap or settings with `sitechorus sources set`",
	} {
		for _, args := range [][]string{{"--file", writeFile(t, dir, "empty.json", `{}`)}, {"x"}, nil} {
			if res := run(t, loggedIn(srv.URL), append([]string{"settings", "set", name}, args...)...); res.Exit != 1 || !strings.Contains(res.Stderr, want) {
				t.Errorf("%s %v: exit %d\n%s", name, args, res.Exit, res.Stderr)
			}
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

// A setting that is true or false has neither a default nor an empty value,
// so the refusal of --default names what it does take.
func TestNoDefaultForTrueOrFalse(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	for _, name := range []string{"delete_data_on_uninstall", "indexnow"} {
		res := run(t, loggedIn(srv.URL), "settings", "set", name, "--default")
		if want := "Error: " + name + " has no default to go back to. Give true or false.\n"; res.Exit != 1 || !strings.HasPrefix(res.Stderr, want) {
			t.Errorf("%s: exit %d\n%s", name, res.Exit, res.Stderr)
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

// TestSettingsHelpNamesEveryField keeps the names findable: settings get
// shows people labels, and settings set needs the field names.
func TestSettingsHelpNamesEveryField(t *testing.T) {
	for _, command := range []string{"get", "set"} {
		res := run(t, env{}, "settings", command, "--help")
		for _, s := range settings {
			if !regexp.MustCompile(`\b` + s.name + `\b`).MatchString(res.Stdout) {
				t.Errorf("settings %s --help does not name %s", command, s.name)
			}
		}
	}
}

func TestSettingsShowsEveryProblemWithItsField(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	file := writeFile(t, t.TempDir(), "glossary.json", `[{"term": "compost"}, {"term": "Compost"}, {"term": "mulch", "translations": {"fr": "paillis"}}, {"term": "x", "colour": "red"}]`)
	res := run(t, loggedIn(srv.URL), "settings", "set", "glossary", "--file", file)
	want := "Error: The site did not save the setting (3 problems):\n" +
		"glossary[1].term: The glossary lists \"Compost\" twice.\n" +
		"glossary[2].translations.fr: There is no language with the ID \"fr\".\n" +
		"glossary[3].colour: Glossary entries have no field called \"colour\".\n"
	if res.Exit != 1 || !strings.HasPrefix(res.Stderr, want) {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}
	res = run(t, loggedIn(srv.URL), "settings", "get", "glossary", "--json")
	var kept []any
	if err := json.Unmarshal([]byte(res.Stdout), &kept); err != nil || len(kept) != 1 {
		t.Fatalf("the refused glossary was saved: %s", res.Stdout)
	}
}

// The glossary read with --json goes back unchanged with --file.
func TestSettingsGlossaryRoundTrip(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "settings", "get", "glossary", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	res = runWith(t, site, res.Stdout, "settings", "set", "glossary", "--file", "-")
	if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Nothing to change: the glossary is already exactly these (1 term).") {
		t.Fatalf("exit %d %q %s", res.Exit, res.Stdout, res.Stderr)
	}
}

func TestImportPolylangConfirmation(t *testing.T) {
	realImports := func(site *fakesite.Site) int {
		n := 0
		for _, r := range site.RequestsFor("POST", "/imports/polylang") {
			if r.Query.Get("dry_run") != "true" {
				n++
			}
		}
		return n
	}

	t.Run("a terminal asks after the dry run", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		res := runAnswering(t, loggedIn(srv.URL), "y\n", "import", "polylang")
		if res.Exit != 0 || !strings.Contains(res.Stderr, "Import 2 languages, 96 posts") || !strings.Contains(res.Stderr, "About to import from Polylang.") {
			t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
		}
		if strings.Index(res.Stderr, "Import 2 languages") > strings.Index(res.Stderr, "About to import") {
			t.Fatal("the question came before the dry run")
		}
		if n := realImports(srv.Site); n != 1 {
			t.Fatalf("%d imports", n)
		}
	})

	t.Run("answering no imports nothing", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		res := runAnswering(t, loggedIn(srv.URL), "n\n", "import", "polylang")
		assertCancelled(t, res, "Cancelled. Nothing was imported.")
		if n := realImports(srv.Site); n != 0 {
			t.Fatalf("%d imports after no", n)
		}
	})

	t.Run("without a terminal it needs --confirm", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		for _, extra := range [][]string{nil, {"--no-prompt"}, {"--json"}} {
			res := run(t, loggedIn(srv.URL), append([]string{"import", "polylang", "--wait"}, extra...)...)
			if res.Exit != 1 || !strings.Contains(res.Stderr, "needs --confirm") {
				t.Fatalf("%v: exit %d %s", extra, res.Exit, res.Stderr)
			}
		}
		if n := len(srv.Site.RequestsFor("POST", "/imports/polylang")); n != 3 {
			t.Fatalf("%d dry runs, want 3", n)
		}
		if n := realImports(srv.Site); n != 0 {
			t.Fatalf("%d imports without --confirm", n)
		}
		res := runAnswering(t, loggedIn(srv.URL), "", "import", "polylang", "--no-prompt")
		if res.Exit != 1 || realImports(srv.Site) != 0 {
			t.Fatalf("--no-prompt on a terminal: exit %d, %d imports", res.Exit, realImports(srv.Site))
		}
	})

	t.Run("--wait exits 0 when done and 1 when failed", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		if res := run(t, site, "import", "polylang", "--confirm", "--wait"); res.Exit != 0 {
			t.Fatalf("done: exit %d %s", res.Exit, res.Stderr)
		}
		srv.Site.FailNextImport("sitechorus_import_failed", "Polylang's data is incomplete.")
		res := run(t, site, "import", "polylang", "--confirm", "--wait", "--json")
		if res.Exit != 1 {
			t.Fatalf("failed: exit %d", res.Exit)
		}
		e := decodeObject(t, res.Stderr)
		if e["code"] != "sitechorus_import_failed" || e["error"] != "Polylang's data is incomplete." {
			t.Fatalf("error %v", e)
		}
		if decodeObject(t, res.Stdout)["status"] != "failed" {
			t.Fatalf("stdout %s", res.Stdout)
		}
	})

	t.Run("--wait ends on done_with_problems, exits 0 and prints the problems", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		srv.Site.ImportProblems(map[string]any{
			"code": "group_mismatch", "message": "The page \"Contact\" is linked to another German page than in Polylang.",
			"next_step": map[string]any{"text": "Check its German version and link the right one.", "cli": "sitechorus content show post 14"},
		})
		res := run(t, loggedIn(srv.URL), "import", "polylang", "--confirm", "--wait")
		if res.Exit != 0 {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		for _, want := range []string{
			"is done, and its check found 1 problem:",
			`The page "Contact" is linked to another German page than in Polylang.`,
			"Next: Check its German version and link the right one.",
			"Run: sitechorus content show post 14",
			"Fix each problem the check found",
		} {
			if !strings.Contains(res.Stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, res.Stdout)
			}
		}
		res = run(t, loggedIn(srv.URL), "import", "polylang", "--confirm", "--wait", "--json")
		if res.Exit != 0 || decodeObject(t, res.Stdout)["status"] != "done" {
			t.Fatalf("a second import: exit %d %s", res.Exit, res.Stdout)
		}
	})

	t.Run("a site without Polylang data answers with the plugin's own error", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		srv.Site.SetPolylangData(false)
		res := run(t, loggedIn(srv.URL), "import", "polylang", "--confirm", "--wait", "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 5 || e["code"] != "sitechorus_polylang_not_found" || e["error"] != "This site has no Polylang data." {
			t.Fatalf("exit %d %v", res.Exit, e)
		}
	})

	t.Run("--wait exits 1 on timeout", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		d := testDeps()
		clock := runsClock()
		d.now = func() time.Time { return clock }
		d.sleep = func(_ context.Context, wait time.Duration) error { clock = clock.Add(wait); return nil }
		res := runDeps(t, d, loggedIn(srv.URL), "", false, "import", "polylang", "--confirm", "--wait", "--timeout", "1s", "--json")
		if res.Exit != 1 {
			t.Fatalf("exit %d %s", res.Exit, res.Stderr)
		}
		e := decodeObject(t, res.Stderr)
		if e["code"] != codeImportIncomplete || e["details"].(map[string]any)["reason"] != "timeout" {
			t.Fatalf("error %v", e)
		}
	})

	t.Run("--progress writes events", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		res := run(t, loggedIn(srv.URL), "import", "polylang", "--confirm", "--wait", "--progress", "--json")
		lines := strings.Split(strings.TrimSpace(res.Stderr), "\n")
		var last map[string]any
		if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil || last["status"] != "done" || last["import"] == nil {
			t.Fatalf("exit %d events %s", res.Exit, res.Stderr)
		}
	})

	t.Run("--timeout needs --wait", func(t *testing.T) {
		srv := startRunsFake(t, fakesite.Options{})
		if res := run(t, loggedIn(srv.URL), "import", "polylang", "--confirm", "--timeout", "1m"); res.Exit != 1 || len(srv.Site.Requests()) != 0 {
			t.Fatalf("exit %d, %d requests", res.Exit, len(srv.Site.Requests()))
		}
	})
}

func TestActivityAllPages(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	res := run(t, loggedIn(srv.URL), "activity", "--limit", "1", "--all", "--json")
	if res.Exit != 0 {
		t.Fatalf("exit %d %s", res.Exit, res.Stderr)
	}
	v := decodeObject(t, res.Stdout)
	items := v["items"].([]any)
	if len(items) != 3 || v["next_cursor"] != nil || len(srv.Site.RequestsFor("GET", "/activity")) != 3 {
		t.Fatalf("items %d, requests %d", len(items), len(srv.Site.RequestsFor("GET", "/activity")))
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.(map[string]any)["id"].(string))
	}
	want := []string{"01JACT00000000000000000003", "01JACT00000000000000000002", "01JACT00000000000000000001"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("not newest first: %v", ids)
	}
}

func TestPlannedRouteKeyValueListing(t *testing.T) {
	var out strings.Builder
	writeFields(&out, []byte(`{"zeta": 1, "alpha": ["a", "b"], "nested": {"x": 1}, "none": null, "empty": [], "flag": true}`), "")
	want := "zeta:    1\nalpha:   a, b\nnested:  {\"x\":1}\nnone:    -\nempty:   -\nflag:    true\n"
	if out.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
	}
}

// Changing settings needs only the manage permission. A login without read
// still changes them; the answer then cannot say what the value was.
func TestSettingsSetWithManageOnly(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{Tokens: map[string][]string{token: {"manage"}}})
	site := loggedIn(srv.URL)
	file := writeFile(t, t.TempDir(), "glossary.json", `[{"term": "compost", "translations": {"de": "Kompost"}}]`)
	res := run(t, site, "settings", "set", "delete_data_on_uninstall", "true", "--dry-run", "--json")
	if res.Exit != 0 || decodeObject(t, res.Stdout)["dry_run"] != true {
		t.Fatalf("dry run: exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"delete_data_on_uninstall", "true"}, "Deleting SiteChorus's data when the plugin is deleted is now on.\n"},
		{[]string{"glossary", "--file", file}, "Replaced the glossary: 1 term.\nFrom now on, German pages are translated with the new instructions. SiteChorus offers to translate their 3 pages again under Needs attention.\n"},
		{[]string{"translatable_post_types", "post,page", "--dry-run"}, "Set the translated content types to post and page.\n"},
	} {
		res := run(t, site, append([]string{"settings", "set"}, tc.args...)...)
		if res.Exit != 0 || res.Stdout != tc.want {
			t.Fatalf("%v: exit %d\n%q\n%s", tc.args, res.Exit, res.Stdout, res.Stderr)
		}
	}
	if n := len(srv.Site.RequestsFor("PATCH", "/settings")); n != 4 {
		t.Fatalf("%d changes sent, want 4", n)
	}
	// Reading still needs read, and says so.
	if res := run(t, site, "settings", "get"); res.Exit != 4 {
		t.Fatalf("settings get with manage only: exit %d", res.Exit)
	}
}

// A menus texts set the CLI cannot send exits 1 with cli_usage and the
// command's --help as the next step, before anything reaches the site.
func TestMenuTextsSetUsageErrors(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, args := range [][]string{
		{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.label=Datenschutz"},
		{"menus", "texts", "set", "6", "--edition", "de", "--set", "72title=Datenschutz"},
		{"menus", "texts", "set", "6", "--edition", "de", "--set", "0.title=Datenschutz"},
		{"menus", "texts", "set", "6", "--edition", "de", "--set", "72.title=Datenschutz", "--set", "72.title=Privatsphäre"},
		{"menus", "texts", "set", "6", "--edition", "de"},
		{"menus", "texts", "set", "6", "--set", "72.title=Datenschutz"},
		{"menus", "texts", "set", "footer", "--edition", "de", "--set", "72.title=Datenschutz"},
	} {
		res := run(t, site, append(args, "--json")...)
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		if res.Exit != 1 || e["code"] != "cli_usage" || next["cli"] != "sitechorus menus texts set --help" {
			t.Errorf("%v: exit %d\n%s", args, res.Exit, res.Stderr)
		}
	}
	if n := len(srv.Site.RequestsFor("PUT", "/menus/6/texts/de")); n != 0 {
		t.Fatalf("%d requests sent for command lines that cannot run", n)
	}
}

// A refusal of menus texts set comes through as the site sent it: --json
// prints the site's message, code and details.errors unchanged, and people
// also see each problem the message does not name, under it.
func TestMenuTextsRefusalComesThroughAsSent(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	if res := run(t, site, "menus", "translate", "5", "--edition", "de"); res.Exit != 0 {
		t.Fatalf("menus translate: exit %d\n%s", res.Exit, res.Stderr)
	}
	args := []string{"menus", "texts", "set", "5", "--edition", "de", "--set", "51.title=Start", "--set", "804.title="}
	res := run(t, site, append(args, "--json")...)
	e := decodeObject(t, res.Stderr)
	problems, _ := e["details"].(map[string]any)["errors"].([]any)
	first, _ := problems[0].(map[string]any)
	if res.Exit != 1 || e["code"] != "sitechorus_invalid_parameter" || len(problems) != 2 || e["error"] != first["message"] {
		t.Fatalf("--json: exit %d\n%s", res.Exit, res.Stderr)
	}
	res = run(t, site, args...)
	want := "Error: Item 51 is not an item of \"Main menu (Deutsch)\".\nitems[1].title: Item 804 is a custom link, so it needs a label.\nNext: "
	if res.Exit != 1 || !strings.HasPrefix(res.Stderr, want) {
		t.Fatalf("for people: exit %d\n%s", res.Exit, res.Stderr)
	}
}
