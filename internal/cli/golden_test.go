package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// fakeName replaces the saved site name derived from the fake's address.
const fakeName = "fake-site-test"

// TestLoginGoldenOutput records every login, sites, auth and doctor result
// in one session, in human and JSON form, including the dry-run previews
// and the main errors. Tokens never appear, except the new personal access
// token in auth token create's own result.
func TestLoginGoldenOutput(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	other := s.startFake(fakesite.Options{})
	name := nameOf(srv.URL)
	var secrets []string
	steps := []struct {
		golden string
		args   []string
		exit   int
		before func()
	}{
		{"login-dry-run", []string{"login", srv.URL, "--dry-run"}, 0, nil},
		{"login-dry-run-json", []string{"login", srv.URL, "--dry-run", "--json"}, 0, nil},
		{"login", []string{"login", srv.URL, "--no-browser"}, 0, nil},
		{"login-json", []string{"login", srv.URL, "--name", "other", "--no-browser", "--json"}, 0, func() { srv.Site.ApproveAfterPolls(1) }},
		{"error-login-exists-json", []string{"login", srv.URL, "--no-browser", "--json"}, 1, nil},
		{"login-dry-run-replace", []string{"login", srv.URL, "--dry-run"}, 0, nil},
		{"whoami", []string{"whoami"}, 0, nil},
		{"whoami-json", []string{"whoami", "--json"}, 0, nil},
		{"auth-status", []string{"auth", "status"}, 0, nil},
		{"auth-status-json", []string{"auth", "status", "--json"}, 0, nil},
		{"sites-list", []string{"sites", "list"}, 0, nil},
		{"sites-list-json", []string{"sites", "list", "--json"}, 0, nil},
		{"sites-show", []string{"sites", "show"}, 0, nil},
		{"sites-show-json", []string{"sites", "show", "--json"}, 0, nil},
		{"sites-use-dry-run", []string{"sites", "use", "other", "--dry-run"}, 0, nil},
		{"sites-use-json", []string{"sites", "use", "other", "--json"}, 0, nil},
		{"sites-use", []string{"sites", "use", name}, 0, nil},
		{"sites-rename-dry-run-json", []string{"sites", "rename", "other", "spare", "--dry-run", "--json"}, 0, nil},
		{"sites-rename", []string{"sites", "rename", "other", "spare"}, 0, nil},
		{"error-sites-rename-taken-json", []string{"sites", "rename", "spare", name, "--json"}, 1, nil},
		// The default login leaves manage out, and tokens need it: exit 4
		// names the login that asks for it.
		{"error-auth-token-create-scope", []string{"auth", "token", "create", "--name", "deploy"}, 4, nil},
		{"login-manage", []string{"login", srv.URL, "--scope", "read,write,translate,manage", "--force", "--no-browser"}, 0, nil},
		{"auth-token-create-dry-run", []string{"auth", "token", "create", "--name", "deploy", "--scopes", "read,write", "--dry-run"}, 0, nil},
		{"auth-token-create-dry-run-json", []string{"auth", "token", "create", "--name", "deploy", "--dry-run", "--json"}, 0, nil},
		{"auth-token-create", []string{"auth", "token", "create", "--name", "deploy"}, 0, nil},
		{"auth-token-create-json", []string{"auth", "token", "create", "--name", "ci", "--scopes", "read,write", "--expires-in-days", "30", "--json"}, 0, nil},
		{"doctor", []string{"doctor"}, 0, nil},
		{"doctor-json", []string{"doctor", "--json"}, 0, nil},
		{"logout-dry-run", []string{"logout", "--dry-run"}, 0, nil},
		{"logout-dry-run-json", []string{"logout", "--site", "spare", "--dry-run", "--json"}, 0, nil},
		{"logout", []string{"logout"}, 0, nil},
		{"logout-json", []string{"logout", "--site", "spare", "--json"}, 0, nil},
		{"error-not-logged-in-site", []string{"whoami"}, 3, nil},
		{"auth-status-logged-out-json", []string{"auth", "status", "--json"}, 3, nil},
		{"doctor-logged-out", []string{"doctor"}, 3, nil},
		{"sites-remove-dry-run", []string{"sites", "remove", "spare", "--dry-run"}, 0, nil},
		{"error-sites-remove-no-confirm-json", []string{"sites", "remove", "spare", "--json"}, 1, nil},
		{"sites-remove-json", []string{"sites", "remove", "spare", "--confirm", "--json"}, 0, nil},
		{"sites-remove", []string{"sites", "remove", name, "--local", "--confirm"}, 0, nil},
		{"error-not-logged-in-no-sites", []string{"whoami"}, 3, nil},
		{"login-other-site", []string{"login", other.URL, "--name", "two", "--no-browser"}, 0, nil},
		{"login-third", []string{"login", other.URL, "--name", "three", "--no-browser"}, 0, func() { other.Site.ApproveAfterPolls(1) }},
		{"sites-remove-current", []string{"sites", "remove", "two", "--confirm"}, 0, nil},
		{"error-no-site-selected-json", []string{"whoami", "--json"}, 3, nil},
		{"error-login-ended", []string{"whoami", "--site", "three"}, 3, func() {
			s.clock.Advance(2 * time.Hour)
			other.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 400, OAuthError: "invalid_grant"})
		}},
	}
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		res := s.run(step.args...)
		if res.Exit != step.exit {
			t.Fatalf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		for _, p := range []string{name, "other", "spare", "two", "three"} {
			if e := s.entry(p); e.LoggedIn() {
				secrets = append(secrets, e.Token, e.RefreshToken)
			}
		}
		for _, secret := range secrets {
			testutil.AssertRedacted(t, res, secret)
		}
		for _, device := range srv.Site.RequestsFor("POST", "/oauth/token") {
			if f := formOf(t, device); f.Get("device_code") != "" {
				testutil.AssertRedacted(t, res, f.Get("device_code"))
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = strings.ReplaceAll(out, name, fakeName)
		out = strings.ReplaceAll(out, nameOf(other.URL), "other-fake-site-test")
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		out = strings.ReplaceAll(out, other.URL, "http://other-fake-site.test")
		golden(t, step.golden+".txt", out)
	}
}
