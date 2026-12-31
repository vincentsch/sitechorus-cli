package cli

import (
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestOrientationGoldenOutput records the commands an agent orients with
// and the token commands, in one session with a saved site: status and the
// site's guide, then a token created, listed and revoked, and the errors of
// each, in human and JSON form.
func TestOrientationGoldenOutput(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	older := s.startFake(fakesite.Options{Unbuilt: []string{fakesite.WorkGuide}})
	name := nameOf(srv.URL)
	// Tokens need the manage scope, which a login asks for only when named.
	s.login(srv.URL, "--scope", "read,write,translate,manage")
	s.login(older.URL, "--name", "older")
	created := decode(t, s.must("auth", "token", "create", "--name", "CI", "--expires-in-days", "90", "--json").Stdout)
	tokenID := created["connection"].(map[string]any)["id"].(string)
	ownLogin := s.entry(name).Connection
	steps := []struct {
		golden string
		args   []string
		exit   int
	}{
		{"status-saved", []string{"status"}, 0},
		{"status-saved-json", []string{"status", "--json"}, 0},
		{"guide", []string{"guide"}, 0},
		{"guide-json", []string{"guide", "--json"}, 0},
		{"status-without-guide-json", []string{"status", "--site", "older", "--json"}, 0},
		{"error-guide-older-json", []string{"guide", "--site", "older", "--json"}, 5},
		{"auth-token-list", []string{"auth", "token", "list"}, 0},
		{"auth-token-list-json", []string{"auth", "token", "list", "--json"}, 0},
		{"auth-token-revoke-dry-run", []string{"auth", "token", "revoke", tokenID, "--dry-run"}, 0},
		{"auth-token-revoke-dry-run-json", []string{"auth", "token", "revoke", tokenID, "--dry-run", "--json"}, 0},
		{"error-auth-token-revoke-login-json", []string{"auth", "token", "revoke", ownLogin, "--json"}, 1},
		{"error-auth-token-revoke-login", []string{"auth", "token", "revoke", ownLogin}, 1},
		{"error-auth-token-revoke-unknown-json", []string{"auth", "token", "revoke", "01JC0NNECT10N9999999999999", "--json"}, 5},
		{"auth-token-revoke", []string{"auth", "token", "revoke", tokenID, "--idempotency-key", "revoke-ci"}, 0},
		{"auth-token-list-empty", []string{"auth", "token", "list"}, 0},
		{"logout-for-orientation", []string{"logout"}, 0},
		{"error-status-not-logged-in-json", []string{"status", "--json"}, 3},
		{"error-guide-not-logged-in", []string{"guide"}, 3},
	}
	for _, step := range steps {
		res := s.run(step.args...)
		if res.Exit != step.exit {
			t.Fatalf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, created["token"].(string))
		if strings.HasSuffix(step.golden, "-json") {
			if step.exit == 0 {
				assertOneJSONValue(t, res.Stdout)
			} else {
				assertOneJSONValue(t, res.Stderr)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = strings.ReplaceAll(out, name, fakeName)
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		out = strings.ReplaceAll(out, older.URL, "http://older-fake-site.test")
		golden(t, step.golden+".txt", out)
	}
	revoked := srv.Site.RequestsFor("DELETE", "/connections/"+tokenID)
	if len(revoked) != 3 || revoked[2].Header.Get("Idempotency-Key") != "revoke-ci" || revoked[2].Query.Get("dry_run") != "" {
		t.Fatalf("revoke requests: %+v", revoked)
	}
	for _, refused := range []string{ownLogin, "01JC0NNECT10N9999999999999"} {
		if n := len(srv.Site.RequestsFor("DELETE", "/connections/"+refused)); n != 0 {
			t.Fatalf("a refused revoke sent %d requests", n)
		}
	}
}

// TestOrientationWithEnvironmentToken: an environment token used with
// --site keeps the saved site's name. (A token named only by its address
// has no saved site; the status goldens of the agent workflow show that.)
func TestOrientationWithEnvironmentToken(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	name := nameOf(srv.URL)
	s.login(srv.URL)
	s.env[envToken] = fakesite.FixtureToken
	v := decode(t, s.must("status", "--site", name, "--json").Stdout)
	login := v["login"].(map[string]any)
	if login["profile"] != name || login["credential_source"] != "environment" {
		t.Fatalf("--site with an environment token: %v", login)
	}
}

// TestUsageErrorsGoldenOutput: an unknown command, subcommand or flag exits
// 1 with cli_usage and the --help of the command concerned; a group alone
// still prints its help.
func TestUsageErrorsGoldenOutput(t *testing.T) {
	s := newSession(t)
	for _, step := range []struct {
		golden string
		args   []string
	}{
		{"error-usage-command-json", []string{"bogus", "--json"}},
		{"error-usage-command", []string{"statu"}},
		{"error-usage-subcommand-json", []string{"editions", "bogus", "--json"}},
		{"error-usage-subcommand", []string{"auth", "token", "remove", "12"}},
		{"error-usage-flag-json", []string{"auth", "token", "create", "--name", "ci", "--idempotency-key", "ci-token", "--json"}},
		{"error-usage-flag", []string{"segments", "get", "41", "--edition", "de", "--only-changed"}},
		{"error-usage-argument-json", []string{"whoami", "extra", "--json"}},
		// A word that is not a command of its group fails the same way with
		// --help, and the message names the group's commands.
		{"error-usage-subcommand-group", []string{"site-texts", "list"}},
		{"error-usage-subcommand-help", []string{"site-texts", "list", "--help"}},
		{"error-usage-subcommand-help-json", []string{"site-texts", "list", "--help", "--json"}},
		{"error-usage-subcommand-suggestion-help", []string{"editions", "lis", "-h"}},
		{"error-usage-subcommand-help-command", []string{"help", "site-texts", "list"}},
		// A group with one command names it as its only one.
		{"error-usage-subcommand-only-command", []string{"menus", "texts", "get", "--help"}},
	} {
		res := s.run(step.args...)
		if res.Exit != 1 || res.Stdout != "" {
			t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, res.Stdout, res.Stderr)
		}
		if strings.HasSuffix(step.golden, "-json") {
			if v := decode(t, res.Stderr); v["code"] != "cli_usage" {
				t.Fatalf("%s: %v", step.golden, v)
			}
		}
		golden(t, step.golden+".txt", "$ sitechorus "+strings.Join(step.args, " ")+"\n--- stdout\n"+res.Stdout+"--- stderr\n"+res.Stderr)
	}
	// A group alone, --help on a group or a real command, and the help
	// command with a real command print their help as before.
	for _, args := range [][]string{
		{"editions"},
		{"site-texts", "--help"},
		{"site-texts", "set", "--help"},
		{"auth", "token", "-h"},
		{"help", "site-texts"},
		{"strings", "set", "--help", "--json"},
	} {
		if res := s.run(args...); res.Exit != 0 || res.Stderr != "" || !strings.Contains(res.Stdout, "Usage:") {
			t.Fatalf("%v: exit %d\n%s%s", args, res.Exit, res.Stdout, res.Stderr)
		}
	}
	if res := s.run("site-texts", "--help"); !strings.Contains(res.Stdout, "Available Commands:") {
		t.Fatalf("site-texts --help:\n%s", res.Stdout)
	}
}

// The command line the program runs: a stray word of a group loses its
// help flag, so cobra fails as without it; every other line stays.
func TestCommandLineDropsHelpOnlyAfterAStrayWord(t *testing.T) {
	root := testApp().Root()
	for _, tc := range []struct {
		args, want []string
	}{
		{[]string{"site-texts", "list", "--help"}, []string{"site-texts", "list"}},
		{[]string{"--json", "site-texts", "-h", "list"}, []string{"--json", "site-texts", "list"}},
		{[]string{"help", "auth", "token", "remove"}, []string{"auth", "token", "remove"}},
		{[]string{"site-texts", "--site", "shop", "--help"}, []string{"site-texts", "--site", "shop", "--help"}},
		{[]string{"site-texts", "--help"}, []string{"site-texts", "--help"}},
		{[]string{"site-texts", "get", "--help"}, []string{"site-texts", "get", "--help"}},
		{[]string{"api", "get", "/editions", "--help"}, []string{"api", "get", "/editions", "--help"}},
		{[]string{"help", "site-texts"}, []string{"help", "site-texts"}},
		{[]string{"lsit", "--help"}, []string{"lsit", "--help"}},
	} {
		if got := commandLine(root, tc.args); strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%v: %v, want %v", tc.args, got, tc.want)
		}
	}
}

// A plugin that sends no summary with decisions and marks: the CLI says
// what it said before and invents no sentence about what happens next.
func TestOutcomeWithoutThePluginsSentences(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{Unbuilt: []string{fakesite.WorkGuide}})
	site := loggedIn(srv.URL)
	res := run(t, site, "conflicts", "resolve", "40", "--edition", "de", "--part", "blocks/3/p", "--keep")
	if res.Exit != 0 || res.Stdout != "Kept your hand-edited text in German for part blocks/3/p. Status: outdated.\n" {
		t.Fatalf("keep: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	res = run(t, site, "mark-up-to-date", "12", "--edition", "de", "--json")
	if res.Exit != 0 || strings.Contains(res.Stdout, "next_change") || strings.Contains(res.Stdout, "recorded") {
		t.Fatalf("mark --json: exit %d\n%s", res.Exit, res.Stdout)
	}
	res = run(t, site, "mark-up-to-date", "15", "--edition", "de")
	if res.Exit != 0 || res.Stdout != "Marked the German version of post 15 as up to date. Status: draft.\n" {
		t.Fatalf("mark: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
}
