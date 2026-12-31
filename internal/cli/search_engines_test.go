package cli

import (
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestSiteSentencesGoldenOutput records the site's sentences about search
// engines and its other newer sentences, as people and agents see them: a
// launch that tells search engines through IndexNow and makes the language
// the default version for search engines, a saved theme text, a menu's
// next step with the site's own command, a refused language ID, and the
// CLI's own words from a plugin that sends none of them.
func TestSiteSentencesGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	older := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkIndexNow}})
	olderSite := loggedIn(older.URL)
	for _, setup := range [][]string{
		{"settings", "set", "indexnow", "true"},
		{"settings", "set", "x_default", "es"},
	} {
		if res := run(t, site, setup...); res.Exit != 0 {
			t.Fatalf("%v: exit %d\n%s", setup, res.Exit, res.Stderr)
		}
	}
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
		before func()
	}{
		{"editions-launch-indexnow-dry-run", site, []string{"editions", "launch", "es", "--dry-run"}, 0, nil},
		{"editions-launch-indexnow-dry-run-json", site, []string{"editions", "launch", "es", "--dry-run", "--json"}, 0, nil},
		{"editions-launch-indexnow", site, []string{"editions", "launch", "es"}, 0, nil},
		// The request a few minutes after the launch: the Spanish home and
		// the Spanish pages, as one entry with the language as its object.
		{"activity-launch-indexnow", site, []string{"activity", "--limit", "1"}, 0, func() { srv.Site.SendIndexNow(202) }},
		{"editions-launch-older", olderSite, []string{"editions", "launch", "es"}, 0, nil},
		{"strings-set-older", olderSite, []string{"strings", "set", "102", "--edition", "de", "--text", "Suche"}, 0, nil},
		{"menus-translate-older", olderSite, []string{"menus", "translate", "5", "--edition", "de"}, 0, nil},
		{"error-editions-create-digits", site, []string{"editions", "create", "123", "--language", "fr", "--locale", "fr_FR", "--name", "French"}, 1, nil},
		{"error-editions-create-digits-json", site, []string{"editions", "create", "123", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--dry-run", "--json"}, 1, nil},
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
		out = strings.ReplaceAll(out, older.URL, "http://older-fake-site.test")
		golden(t, step.golden+".txt", out)
	}
}

// TestMenusTranslatePrintsTheSitesCommand checks that menus translate
// prints the command of the site's next step, with the first text still
// the same as in the main menu filled in, and its own command only for a
// plugin whose next step has none.
func TestMenusTranslatePrintsTheSitesCommand(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts fakesite.Options
		want string
	}{
		{"site", fakesite.Options{}, "Run: sitechorus menus texts set 5 --edition de --set 803.title=<text>\n"},
		{"older plugin", fakesite.Options{Unbuilt: []string{fakesite.WorkIndexNow}}, "Run: sitechorus menus texts set 5 --edition de --set <item>.<field>=<text>\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakesite.Start(t, tc.opts)
			res := run(t, loggedIn(srv.URL), "menus", "translate", "5", "--edition", "de")
			if res.Exit != 0 || !strings.HasSuffix(res.Stdout, tc.want) {
				t.Fatalf("exit %d, want the line %q at the end:\n%s%s", res.Exit, tc.want, res.Stdout, res.Stderr)
			}
		})
	}
}

// On a plugin before IndexNow, settings set indexnow ends in the site's
// refusal of an unknown field, and settings get indexnow names a setting
// the site does not have.
func TestIndexNowOnAnOlderPlugin(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{Unbuilt: []string{fakesite.WorkIndexNow}})
	site := loggedIn(srv.URL)
	res := run(t, site, "settings", "set", "indexnow", "true", "--json")
	if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "sitechorus_unknown_field" {
		t.Fatalf("set: exit %d %v", res.Exit, e)
	}
	res = run(t, site, "settings", "get", "indexnow", "--json")
	if e := decodeObject(t, res.Stderr); res.Exit != 1 || e["code"] != "cli_unknown_setting" {
		t.Fatalf("get: exit %d %v", res.Exit, e)
	}
}

// TestIndexNowAndXDefaultGoldenOutput records the settings for search
// engines where the site has more to say: a site that asks search engines
// not to index it, another plugin that already tells them, x-default left
// out, and the values the CLI refuses before anything is sent.
func TestIndexNowAndXDefaultGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	discouraged := startRunsFake(t, fakesite.Options{DiscouragesSearchEngines: true})
	sender := startRunsFake(t, fakesite.Options{IndexNowSender: "Rank Math"})
	steps := []struct {
		golden string
		srv    *fakesite.Server
		args   []string
		exit   int
	}{
		{"settings-set-indexnow-discouraged-dry-run", discouraged, []string{"settings", "set", "indexnow", "true", "--dry-run"}, 0},
		{"settings-set-indexnow-discouraged", discouraged, []string{"settings", "set", "indexnow", "true"}, 0},
		{"settings-get-indexnow-discouraged", discouraged, []string{"settings", "get", "indexnow"}, 0},
		{"settings-set-indexnow-sender-json", sender, []string{"settings", "set", "indexnow", "true", "--json"}, 0},
		{"settings-get-indexnow-sender", sender, []string{"settings", "get", "indexnow"}, 0},
		{"settings-set-x-default-none", srv, []string{"settings", "set", "x_default", "none"}, 0},
		{"settings-get-x-default-none-json", srv, []string{"settings", "get", "x_default", "--json"}, 0},
		{"error-settings-set-x-default-empty", srv, []string{"settings", "set", "x_default", "--empty"}, 1},
		{"error-settings-set-indexnow-empty-json", srv, []string{"settings", "set", "indexnow", "--empty", "--json"}, 1},
	}
	for _, step := range steps {
		res := run(t, loggedIn(step.srv.URL), step.args...)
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
		out = strings.ReplaceAll(out, step.srv.URL, fakeHost)
		golden(t, step.golden+".txt", out)
	}
}
