package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

func TestSitesCommands(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL, "--name", "one")
	s.login(srv.MountURL(fakesite.MountPlain), "--name", "two")

	res := s.must("sites", "list", "--json")
	var list siteList
	if err := json.Unmarshal([]byte(res.Stdout), &list); err != nil || len(list.Items) != 2 || !list.Items[0].Current || list.Items[1].Current || !list.Items[1].LoggedIn || list.Items[1].User == nil {
		t.Fatalf("list %s", res.Stdout)
	}

	t.Run("rename moves the login and the current site", func(t *testing.T) {
		before := s.entry("one")
		res := s.must("sites", "rename", "one", "main", "--dry-run", "--json")
		if v := decode(t, res.Stdout); v["dry_run"] != true || s.config().CurrentProfile != "one" {
			t.Fatalf("dry run changed something: %v", v)
		}
		s.must("sites", "rename", "one", "main")
		cfg := s.config()
		if cfg.CurrentProfile != "main" || s.entry("main").Token != before.Token || s.entry("one").Token != "" {
			t.Fatalf("after rename:\n%s", yamlOf(t, cfg))
		}
		if _, ok := cfg.Profiles["one"]; ok {
			t.Fatal("the old name is still there")
		}
		s.must("whoami")
	})

	t.Run("rename refuses a taken name", func(t *testing.T) {
		cfgBefore, credsBefore := yamlOf(t, s.config()), s.rawCredentials()
		res := s.run("sites", "rename", "main", "two", "--json")
		if res.Exit != 1 || decode(t, res.Stderr)["code"] != "cli_site_exists" {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if yamlOf(t, s.config()) != cfgBefore || s.rawCredentials() != credsBefore {
			t.Fatal("a refused rename changed the files")
		}
		if res := s.run("sites", "rename", "nope", "x"); res.Exit != 5 {
			t.Fatalf("unknown site: exit %d", res.Exit)
		}
		if res := s.run("sites", "rename", "main", "-bad name"); res.Exit != 1 {
			t.Fatalf("bad name: exit %d", res.Exit)
		}
	})

	t.Run("remove asks, revokes and clears the current site", func(t *testing.T) {
		e := s.entry("main")
		res := s.run("sites", "remove", "main", "--json")
		if v := decode(t, res.Stderr); res.Exit != 1 || v["code"] != "cli_confirmation_required" || !s.entry("main").LoggedIn() ||
			fmt.Sprint(v["next_step"]) != "map[cli:sitechorus sites remove main --confirm text:Ask the person first. If they agree, run it with --confirm.]" {
			t.Fatalf("without --confirm: exit %d\n%s", res.Exit, res.Stderr)
		}
		res = s.runIn("2\n", "sites", "remove", "main", "--no-ansi")
		if !strings.Contains(res.Stderr, "About to log out of and forget the saved site main (") || !s.entry("main").LoggedIn() {
			t.Fatalf("answering no: exit %d\n%s", res.Exit, res.Stderr)
		}
		assertCancelled(t, res, "Cancelled. Nothing was removed.")
		res = s.must("sites", "remove", "main", "--dry-run", "--json")
		if v := decode(t, res.Stdout); v["action"] != "remove" || v["dry_run"] != true || !s.entry("main").LoggedIn() {
			t.Fatalf("dry run %v", v)
		}
		res = s.must("sites", "remove", "main", "--confirm", "--json")
		v := decode(t, res.Stdout)
		if v["action"] != "remove" || v["changed"] != true || v["site"].(map[string]any)["name"] != "main" {
			t.Fatalf("result %v", v)
		}
		cfg := s.config()
		if _, ok := cfg.Profiles["main"]; ok || cfg.CurrentProfile != "" || strings.Contains(s.rawCredentials(), `"main"`) {
			t.Fatalf("after remove:\n%s\n%s", yamlOf(t, cfg), s.rawCredentials())
		}
		if srv.Site.TokenAccepted(e.Token) {
			t.Fatal("remove did not revoke the login")
		}
		res = s.run("whoami")
		if res.Exit != 3 || res.Stderr != "Error: No site is selected. Run `sitechorus sites use <name>` or `sitechorus login <url>`.\nNext: Choose one of the saved sites.\nRun: sitechorus sites list\n" {
			t.Fatalf("after removing the current site: exit %d %q", res.Exit, res.Stderr)
		}
		s.must("whoami", "--site", "two")
	})

	t.Run("remove --local skips the site", func(t *testing.T) {
		plain := srv.Mount(fakesite.MountPlain)
		plain.ResetRequests()
		s.must("sites", "remove", "two", "--local", "--confirm")
		if len(plain.Requests()) != 0 {
			t.Fatal("--local contacted the site")
		}
		if res := s.run("whoami"); res.Exit != 3 || !strings.Contains(res.Stderr, "You are not logged in to a site.") {
			t.Fatalf("no sites left: exit %d\n%s", res.Exit, res.Stderr)
		}
	})

	t.Run("remove of an unreachable site removes nothing", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL, "--name", "gone")
		srv.Site.QueueFaults("POST", "/oauth/revoke", fakesite.Fault{Status: 502, Raw: "bad gateway"})
		res := s.run("sites", "remove", "gone", "--confirm")
		if res.Exit != 2 || !strings.Contains(res.Stderr, "sitechorus sites remove gone --local") || !s.entry("gone").LoggedIn() {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
	})

	t.Run("use", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL, "--name", "a")
		s.login(srv.URL, "--name", "b")
		res := s.must("sites", "use", "b", "--dry-run", "--json")
		if v := decode(t, res.Stdout); v["changed"] != true || v["dry_run"] != true || s.config().CurrentProfile != "a" {
			t.Fatalf("dry run %v", v)
		}
		s.must("sites", "use", "b")
		if s.config().CurrentProfile != "b" {
			t.Fatal("use did not change the current site")
		}
		res = s.must("sites", "use", "b", "--json")
		if v := decode(t, res.Stdout); v["changed"] != false {
			t.Fatalf("second use %v", v)
		}
		if res := s.run("sites", "use", "c"); res.Exit != 5 {
			t.Fatalf("unknown site: exit %d", res.Exit)
		}
	})
}

func TestAuthStatusAnswersLocally(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL)
	s.clock.Advance(2 * time.Hour)
	before := s.rawCredentials()
	srv.Site.ResetRequests()
	res := s.must("auth", "status", "--json")
	v := decode(t, res.Stdout)
	if v["credential_source"] != "stored" || v["access_expires_at"] != "2026-11-07T11:00:10Z" || v["refresh_expires_at_estimate"] != "2026-12-07T10:00:10Z" || v["profile"] != nameOf(srv.URL) {
		t.Fatalf("status %v", v)
	}
	human := s.must("auth", "status")
	if !strings.Contains(human.Stdout, "Access token: expired at 2026-11-07T11:00:10Z") {
		t.Fatalf("human %s", human.Stdout)
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("auth status sent %d requests", n)
	}
	if s.rawCredentials() != before {
		t.Fatal("auth status changed the stored login")
	}
	testutil.AssertRedacted(t, res, s.entry(nameOf(srv.URL)).Token)

	env := newSession(t)
	env.env["SITECHORUS_TOKEN"] = token
	env.env["SITECHORUS_SITE_URL"] = srv.URL
	res = env.must("auth", "status", "--json")
	v = decode(t, res.Stdout)
	if v["credential_source"] != "environment" || v["scopes"] != nil || v["access_expires_at"] != nil || v["site_url"] != srv.URL {
		t.Fatalf("env status %v", v)
	}
	testutil.AssertRedacted(t, res, token)

	s.must("logout", "--local")
	res = s.run("auth", "status", "--json")
	if res.Exit != 3 || decode(t, res.Stdout)["credential_source"] != nil {
		t.Fatalf("after logout: exit %d\n%s", res.Exit, res.Stdout)
	}
	if res := newSession(t).run("auth", "status"); res.Exit != 3 {
		t.Fatalf("no login at all: exit %d", res.Exit)
	}
}

func TestAuthTokenCreate(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	// Tokens need manage, which the default login leaves out.
	s.login(srv.URL, "--scope", "read,write,translate,manage")
	access := s.entry(nameOf(srv.URL)).Token

	res := s.must("auth", "token", "create", "--name", "deploy", "--scopes", "read,write", "--expires-in-days", "30", "--dry-run", "--json")
	if len(srv.Site.RequestsFor("POST", "/tokens")) != 0 || !strings.Contains(res.Stdout, `"dry_run": true`) || strings.Contains(res.Stdout, "sc_pat_") {
		t.Fatalf("dry run %s", res.Stdout)
	}

	res = s.must("auth", "token", "create", "--name", "deploy", "--scopes", "read,write", "--expires-in-days", "30", "--json")
	var created struct {
		Token      string         `json:"token"`
		TokenType  string         `json:"token_type"`
		Connection map[string]any `json:"connection"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &created); err != nil || !strings.HasPrefix(created.Token, "sc_pat_") || created.TokenType != "Bearer" || created.Connection["kind"] != "personal" {
		t.Fatalf("result %s", res.Stdout)
	}
	testutil.AssertRedacted(t, res, access)
	r := srv.Site.RequestsFor("POST", "/tokens")[0]
	if string(r.Body) != `{"expires_in_days":30,"name":"deploy","scopes":["read","write"]}` || r.Header.Get("Idempotency-Key") != "" || r.Query.Has("dry_run") {
		t.Fatalf("request %s %v", r.Body, r.Header)
	}

	human := s.must("auth", "token", "create", "--name", "second")
	lines := strings.Split(strings.TrimSpace(human.Stdout), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "sc_pat_") || !strings.Contains(human.Stderr, "Store this token now") || strings.Contains(human.Stderr, "sc_pat_") {
		t.Fatalf("human\n%s\n%s", human.Stdout, human.Stderr)
	}

	ci := newSession(t)
	ci.env["SITECHORUS_SITE_URL"] = srv.URL
	ci.env["SITECHORUS_TOKEN"] = created.Token
	res = ci.must("whoami", "--json")
	v := decode(t, res.Stdout)
	if v["credential_source"] != "environment" {
		t.Fatalf("whoami with the new token %v", v)
	}
	testutil.AssertRedacted(t, res, created.Token)
	srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 400, Code: "sitechorus_invalid_parameter", Message: "Odd token " + created.Token})
	testutil.AssertRedacted(t, ci.run("api", "get", "/editions", "--json"), created.Token)
	testutil.AssertRedacted(t, ci.run("auth", "status"), created.Token)

	readOnly := newSession(t)
	readOnly.env["SITECHORUS_SITE_URL"] = srv.MountURL(fakesite.MountReadOnly)
	readOnly.env["SITECHORUS_TOKEN"] = token
	res = readOnly.run("auth", "token", "create", "--name", "x")
	if res.Exit != 4 {
		t.Fatalf("read-only: exit %d\n%s", res.Exit, res.Stderr)
	}
	testutil.AssertRedacted(t, res, token)
	if res := s.run("auth", "token", "create"); res.Exit != 1 {
		t.Fatalf("without --name: exit %d", res.Exit)
	}
	if res := s.run("auth", "token", "create", "--name", "x", "--expires-in-days", "400"); res.Exit != 1 {
		t.Fatalf("too long: exit %d", res.Exit)
	}
}

func TestDoctor(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	res := s.run("doctor", "--site-url", srv.URL, "--json")
	v := decode(t, res.Stdout)
	if res.Exit != 3 || v["ok"] != false {
		t.Fatalf("no login: exit %d\n%s", res.Exit, res.Stdout)
	}
	s.login(srv.URL)
	res = s.must("doctor", "--json")
	v = decode(t, res.Stdout)
	if v["ok"] != true {
		t.Fatalf("report %s", res.Stdout)
	}
	ids := []string{}
	for _, c := range v["checks"].([]any) {
		check := c.(map[string]any)
		ids = append(ids, check["id"].(string))
		if check["status"] != "pass" {
			t.Fatalf("check %v", check)
		}
	}
	if strings.Join(ids, ",") != "site,sitechorus,permalinks,authorization_header,https,login,login_expiry,login_renewal,scopes" {
		t.Fatalf("checks %v", ids)
	}

	env := newSession(t)
	env.env["SITECHORUS_TOKEN"] = token
	res = env.run("doctor", "--site-url", srv.MountURL(fakesite.MountBroken))
	if res.Exit != 2 || !strings.Contains(res.Stdout, "fail  Site: The site could not handle the request.") {
		t.Fatalf("broken site: exit %d\n%s", res.Exit, res.Stdout)
	}
	res = env.run("doctor", "--site-url", srv.MountURL(fakesite.MountPlain))
	if res.Exit != 0 || !strings.Contains(res.Stdout, "plain permalinks") {
		t.Fatalf("plain site: exit %d\n%s", res.Exit, res.Stdout)
	}
	res = env.run("doctor", "--site-url", srv.MountURL(fakesite.MountSignedOut))
	if res.Exit != 3 || !strings.Contains(res.Stdout, "The site no longer accepts this login.") {
		t.Fatalf("refused token: exit %d\n%s", res.Exit, res.Stdout)
	}
	testutil.AssertRedacted(t, res, token)
}

// A saved site called default is only used when it is chosen: after the
// current site is removed, nothing is selected even though rungrad falls
// back to a profile of that name.
func TestSavedSiteCalledDefaultIsNotPickedImplicitly(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL, "--name", "default")
	s.login(srv.URL, "--name", "other", "--use")
	s.must("sites", "remove", "other", "--confirm")
	if cfg := s.config(); cfg.CurrentProfile != "" {
		t.Fatalf("current site %q", cfg.CurrentProfile)
	}
	srv.Site.ResetRequests()
	for _, args := range [][]string{
		{"auth", "status", "--json"},
		{"whoami", "--json"},
		{"api", "get", "/editions", "--json"},
		{"logout", "--json"},
		{"doctor", "--json"},
		{"sites", "show", "--json"},
	} {
		res := s.run(args...)
		if res.Exit != 3 || res.Stdout != "" || decode(t, res.Stderr)["code"] != "cli_no_site_selected" {
			t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, res.Exit, res.Stdout, res.Stderr)
		}
	}
	if res := s.run("login", "--no-browser"); res.Exit != 1 || !strings.Contains(res.Stderr, "Give the address") {
		t.Fatalf("login without an address: exit %d\n%s", res.Exit, res.Stderr)
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests went to a site nobody chose", n)
	}
	if !s.entry("default").LoggedIn() {
		t.Fatal("the site called default lost its login")
	}
	s.must("whoami", "--site", "default")
	s.must("sites", "show", "default")
	s.env["SITECHORUS_SITE"] = "default"
	s.must("auth", "status")
}

// A failing --jq or --template expression must not carry the new token, or
// part of it, into the error.
func TestNewTokenStaysOutOfOutputErrors(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL, "--scope", "read,write,translate,manage")
	for _, args := range [][]string{
		{"--jq", ".token | error"},
		{"--jq", ".token.value"},
		{"--jq", ".token | error", "--json"},
		{"--template", "{{.token.value}}"},
	} {
		res := s.run(append([]string{"auth", "token", "create", "--name", "review"}, args...)...)
		if res.Exit == 0 {
			t.Fatalf("%v: exit 0\n%s", args, res.Stdout)
		}
		if strings.Contains(res.Stdout+res.Stderr, "sc_pat_") {
			t.Fatalf("%v: the new token leaked\nstdout: %s\nstderr: %s", args, res.Stdout, res.Stderr)
		}
		if !strings.Contains(res.Stderr, "The token was created, but sitechorus could not print it") {
			t.Fatalf("%v: stderr %q", args, res.Stderr)
		}
	}
	if n := len(srv.Site.RequestsFor("POST", "/tokens")); n != 4 {
		t.Fatalf("%d tokens created", n)
	}
	res := s.must("auth", "token", "create", "--name", "review", "--jq", ".token")
	if !strings.HasPrefix(res.Stdout, `"sc_pat_`) {
		t.Fatalf("a working --jq lost the token: %q", res.Stdout)
	}
}
