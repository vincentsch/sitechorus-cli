package cli

import (
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/credstore"
	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

func TestLoginThenWhoamiOnBothPermalinkStyles(t *testing.T) {
	for _, plain := range []bool{false, true} {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		siteURL, site := srv.URL, srv.Site
		if plain {
			siteURL, site = srv.MountURL(fakesite.MountPlain), srv.Mount(fakesite.MountPlain)
		}
		res := s.login(siteURL)
		// The printed address carries the code, so it opens the approval
		// with the code filled in; the Code line stays.
		wantPrompt := "Approve this login in your browser:\n  " + siteURL + "/wp-admin/admin.php?page=sitechorus-connect&user_code=WDJB-MJHT\n  Code: WDJB-MJHT\n"
		if !strings.HasPrefix(res.Stderr, wantPrompt) {
			t.Fatalf("plain=%v: stderr %q", plain, res.Stderr)
		}
		if res.Stdout != "Logged in to Fixture Site ("+siteURL+") as Fixture Admin. Scopes: read, write, translate.\nSaved as the site \""+nameOf(siteURL)+"\". Use --site "+nameOf(siteURL)+" when you have several.\n" {
			t.Fatalf("plain=%v: stdout %q", plain, res.Stdout)
		}
		if len(s.opened) != 0 {
			t.Fatal("--no-browser opened the browser")
		}
		name := nameOf(siteURL)
		cfg := s.config()
		p := cfg.Profiles[name]
		if cfg.CurrentProfile != name || p.BaseURL != siteURL || p.Defaults["auth_header"] != "authorization" || !strings.Contains(p.Services["rest_root"], "sitechorus/v1") {
			t.Fatalf("config:\n%s", yamlOf(t, cfg))
		}
		if plain != strings.Contains(p.Services["rest_root"], "?rest_route=") {
			t.Fatalf("rest_root %s", p.Services["rest_root"])
		}
		e := s.entry(name)
		if !strings.HasPrefix(e.Token, "sc_at_") || !strings.HasPrefix(e.RefreshToken, "sc_rt_") || e.ClientID != "sitechorus-cli" ||
			e.Scope != "read write translate" || e.User == nil || e.User.ID != 1 || e.Connection == "" ||
			e.ExpiresAt != "2026-11-07T11:00:10Z" || e.LoggedInAt != "2026-11-07T10:00:10Z" {
			t.Fatalf("entry %+v", e)
		}

		site.ResetRequests()
		res = s.must("whoami", "--json")
		v := decode(t, res.Stdout)
		if v["profile"] != name || v["credential_source"] != "stored" || v["display_name"] != "Fixture Admin" {
			t.Fatalf("whoami %v", v)
		}
		if siteRef := v["site"].(map[string]any); siteRef["url"] != siteURL || siteRef["name"] != "Fixture Site" {
			t.Fatalf("site %v", siteRef)
		}
		if n := len(site.RequestsFor("GET", "/me")); n != 1 {
			t.Fatalf("%d /me requests", n)
		}
		testutil.AssertRedacted(t, res, e.Token)
		testutil.AssertRedacted(t, res, e.RefreshToken)
	}
}

// The default login asks for read, write and translate; manage only when
// --scope names it.
func TestLoginAsksForManageOnlyWhenNamed(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL)
	s.login(srv.URL, "--scope", "read,write,translate,manage", "--force")
	device := srv.Site.RequestsFor("POST", "/oauth/device")
	if len(device) != 2 {
		t.Fatalf("%d device requests", len(device))
	}
	for i, want := range []string{"read write translate", "read write translate manage"} {
		form, _ := url.ParseQuery(string(device[i].Body))
		if got := form.Get("scope"); got != want {
			t.Errorf("login %d asked for %q, want %q", i+1, got, want)
		}
	}
	if e := s.entry(nameOf(srv.URL)); e.Scope != "read write translate manage" {
		t.Fatalf("scope after the second login %q", e.Scope)
	}
}

// When the site sends no verification_uri_complete, login prints the bare
// address, and the Code line still carries the code.
func TestLoginPrintsTheBareAddressWithoutACompleteOne(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{NoCompleteVerificationURI: true})
	res := s.login(srv.URL)
	want := "Approve this login in your browser:\n  " + srv.URL + "/wp-admin/admin.php?page=sitechorus-connect\n  Code: WDJB-MJHT\n"
	if !strings.HasPrefix(res.Stderr, want) {
		t.Fatalf("stderr %q", res.Stderr)
	}
}

// After the Code line, login says until when the code works, in the
// person's time zone with the minutes rounded, on stderr in every output
// mode. The line never starts with "Code:", which tools read the code
// from. A site that sends no expires_in gets no such line.
func TestLoginSaysUntilWhenTheCodeWorks(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	// testStart is 10:00 UTC; the test zone is an hour ahead, and the fake's
	// codes work for 600 seconds.
	for _, args := range [][]string{{"--no-browser"}, {"--no-browser", "--json", "--force"}} {
		res := s.must(append([]string{"login", srv.URL}, args...)...)
		if !regexp.MustCompile(`\n  Code: [A-Z]{4}-[A-Z]{4}\nThe code works until 11:10, about 10 minutes\.\n`).MatchString(res.Stderr) {
			t.Fatalf("%v: stderr %q", args, res.Stderr)
		}
		if strings.Contains(res.Stdout, "The code works") {
			t.Fatalf("%v: the expiry went to stdout", args)
		}
	}
	for _, tc := range []struct {
		seconds int
		want    string
	}{
		{600, "The code works until 11:10, about 10 minutes."},
		{900, "The code works until 11:15, about 15 minutes."},
		{570, "The code works until 11:09, about 10 minutes."},
		{20, "The code works until 11:00, about 1 minute."},
	} {
		if got := codeExpiry(testStart.In(testZone), tc.seconds); got != tc.want {
			t.Errorf("%d seconds: %q, want %q", tc.seconds, got, tc.want)
		}
	}

	quiet := newSession(t)
	srv = quiet.startFake(fakesite.Options{NoDeviceExpiry: true})
	res := quiet.login(srv.URL)
	if strings.Contains(res.Stderr, "The code works") || !strings.Contains(res.Stderr, "  Code: WDJB-MJHT\n") {
		t.Fatalf("without expires_in: %q", res.Stderr)
	}
}

func TestLoginOpensTheBrowserAndSendsTheRightRequests(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	res := s.must("login", srv.URL, "--scope", "read,write")
	if len(s.opened) != 1 || s.opened[0] != srv.URL+"/wp-admin/admin.php?page=sitechorus-connect&user_code=WDJB-MJHT" {
		t.Fatalf("opened %v", s.opened)
	}
	if !strings.Contains(res.Stdout, "Scopes: read, write.") {
		t.Fatalf("stdout %q", res.Stdout)
	}
	device := srv.Site.RequestsFor("POST", "/oauth/device")
	if len(device) != 1 {
		t.Fatalf("%d device requests", len(device))
	}
	form := formOf(t, device[0])
	if form.Get("client_id") != "sitechorus-cli" || form.Get("scope") != "read write" || form.Get("device_name") != "test-host" || form.Get("client_version") != "dev" {
		t.Fatalf("device form %v", form)
	}
	if device[0].Header.Get("Authorization") != "" {
		t.Fatal("the device request carried a token")
	}
	polls := srv.Site.RequestsFor("POST", "/oauth/token")
	if len(polls) != 2 {
		t.Fatalf("%d polls", len(polls))
	}
	for _, p := range polls {
		f := formOf(t, p)
		if f.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" || f.Get("client_id") != "sitechorus-cli" || !strings.HasPrefix(f.Get("device_code"), "sc_dc_") {
			t.Fatalf("poll form %v", f)
		}
	}
	if sleeps := s.clock.Sleeps(); len(sleeps) != 2 || sleeps[0] != 5*time.Second || sleeps[1] != 5*time.Second {
		t.Fatalf("waits %v", sleeps)
	}
	me := srv.Site.RequestsFor("GET", "/me")
	if len(me) != 1 || me[0].Header.Get("Authorization") != "Bearer "+s.entry(nameOf(srv.URL)).Token {
		t.Fatal("login did not check the new token with GET /me")
	}

	s.must("logout")
	revoke := srv.Site.RequestsFor("POST", "/oauth/revoke")
	if len(revoke) != 1 {
		t.Fatalf("%d revoke requests", len(revoke))
	}
	if f := formOf(t, revoke[0]); !strings.HasPrefix(f.Get("token"), "sc_rt_") || f.Get("client_id") != "sitechorus-cli" {
		t.Fatalf("revoke form %v", f)
	}
}

func formOf(t *testing.T, r fakesite.Request) url.Values {
	t.Helper()
	if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Fatalf("%s %s sent %q", r.Method, r.Route, r.Header.Get("Content-Type"))
	}
	f, err := url.ParseQuery(string(r.Body))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLoginAnswers(t *testing.T) {
	t.Run("denied in the browser exits 4", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		srv.Site.ApproveAfterPolls(-1)
		srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 400, OAuthError: "access_denied"})
		res := s.run("login", srv.URL, "--no-browser", "--json")
		if res.Exit != 4 || !strings.Contains(res.Stderr, "The login was denied in the browser.") || res.Stdout != "" {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if _, err := os.Stat(s.credentialsPath()); !os.IsNotExist(err) {
			t.Fatal("a denied login wrote credentials")
		}
	})
	// An expired code says when it expired, at the time the login printed,
	// and leaves a new login to the person: its next step has no command.
	// testStart is 10:00 UTC, the test zone is an hour ahead, and the
	// fake's codes work for 600 seconds.
	expired := "Error: The code expired at 11:10 before anyone approved the login.\n" +
		"Next: Tell the person that nobody approved the code in time. Start a new login only when they ask for one.\n"
	t.Run("an expired code exits 3", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 400, OAuthError: "expired_token"})
		res := s.run("login", srv.URL, "--no-browser")
		if res.Exit != 3 || !strings.HasSuffix(res.Stderr, "The code works until 11:10, about 10 minutes.\n"+expired) {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
	})
	t.Run("nobody approves before the deadline", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		srv.Site.ApproveAfterPolls(-1)
		res := s.run("login", srv.URL, "--no-browser")
		if res.Exit != 3 || !strings.HasSuffix(res.Stderr, expired) {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if n := len(srv.Site.RequestsFor("POST", "/oauth/token")); n < 100 || n > 120 {
			t.Fatalf("%d polls in ten minutes", n)
		}
	})
	t.Run("an expired code in --json gains no field", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		srv.Site.ApproveAfterPolls(-1)
		res := s.run("login", srv.URL, "--no-browser", "--json")
		if res.Exit != 3 || res.Stdout != "" {
			t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
		}
		// The address and code lines come first on stderr, then the error.
		e := decodeObject(t, res.Stderr[strings.Index(res.Stderr, "{"):])
		next, _ := e["next_step"].(map[string]any)
		if e["code"] != "cli_login_expired" || e["error"] != "The code expired at 11:10 before anyone approved the login." || len(e) != 4 ||
			len(next) != 1 || next["text"] != "Tell the person that nobody approved the code in time. Start a new login only when they ask for one." {
			t.Fatalf("error %v", e)
		}
	})
	t.Run("a site that names no expiry gets no time", func(t *testing.T) {
		for _, fault := range []bool{true, false} {
			s := newSession(t)
			srv := s.startFake(fakesite.Options{NoDeviceExpiry: true})
			if fault {
				srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 400, OAuthError: "expired_token"})
			} else {
				srv.Site.ApproveAfterPolls(-1)
			}
			res := s.run("login", srv.URL, "--no-browser")
			if res.Exit != 3 || !strings.HasSuffix(res.Stderr, "Error: The code expired before anyone approved the login.\n"+
				"Next: Tell the person that nobody approved the code in time. Start a new login only when they ask for one.\n") {
				t.Fatalf("expired_token %v: exit %d\n%s", fault, res.Exit, res.Stderr)
			}
		}
	})
	t.Run("slow_down and 429 make the CLI wait longer", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		srv.Site.QueueFaults("POST", "/oauth/token",
			fakesite.Fault{Status: 400, OAuthError: "slow_down"},
			fakesite.Fault{Status: 429, OAuthError: "temporarily_unavailable", RetryAfter: "20"},
		)
		s.login(srv.URL)
		sleeps := s.clock.Sleeps()
		want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 10 * time.Second}
		if len(sleeps) != len(want) {
			t.Fatalf("waits %v, want %v", sleeps, want)
		}
		for i := range want {
			if sleeps[i] != want[i] {
				t.Fatalf("waits %v, want %v", sleeps, want)
			}
		}
	})
	t.Run("an existing login needs --force without a terminal", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		srv.Site.ResetRequests()
		res := s.run("login", srv.URL, "--no-browser", "--no-prompt")
		if res.Exit != 1 || !strings.Contains(res.Stderr, "--force") {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if n := len(srv.Site.Requests()); n != 0 {
			t.Fatalf("%d requests before refusing", n)
		}
		before := s.entry(nameOf(srv.URL)).Token
		s.login(srv.URL, "--no-prompt", "--force")
		if s.entry(nameOf(srv.URL)).Token == before {
			t.Fatal("--force did not replace the login")
		}
	})
	t.Run("a person can keep the current login", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		srv.Site.ResetRequests()
		res := s.runIn("2\n", "login", srv.URL, "--no-browser", "--no-ansi")
		if res.Exit != 0 || !strings.Contains(res.Stderr, "Kept the current login") || len(srv.Site.Requests()) != 0 {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		res = s.runIn("1\n", "login", srv.URL, "--no-browser", "--no-ansi")
		if res.Exit != 0 || !strings.Contains(res.Stdout, "Logged in to") {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
	})
	t.Run("a name that belongs to another site is refused", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL, "--name", "shop")
		res := s.run("login", srv.MountURL(fakesite.MountPlain), "--name", "shop", "--no-browser")
		if res.Exit != 1 || !strings.Contains(res.Stderr, "Choose another name with --name") {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
	})
	t.Run("unknown scopes are refused before any request", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		if res := s.run("login", srv.URL, "--scope", "read,edit"); res.Exit != 1 || len(srv.Site.Requests()) != 0 {
			t.Fatalf("exit %d", res.Exit)
		}
	})
	t.Run("the environment token is noted and not used for the check", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.env["SITECHORUS_TOKEN"] = token
		res := s.login(srv.URL)
		if !strings.Contains(res.Stderr, "SITECHORUS_TOKEN is set, so sitechorus uses that token instead of this login until you unset it.") {
			t.Fatalf("stderr %q", res.Stderr)
		}
		me := srv.Site.RequestsFor("GET", "/me")
		if len(me) != 1 || me[0].Header.Get("Authorization") == "Bearer "+token {
			t.Fatal("login checked the environment token instead of the new one")
		}
		res = s.must("login", srv.URL, "--no-browser", "--force", "--json")
		if v := decode(t, res.Stdout); v["env_token_active"] != true {
			t.Fatalf("result %v", v)
		}
	})
}

func TestLoginOnAHostThatStripsTheAuthorizationHeader(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{StripAuthorization: true})
	res := s.login(srv.URL)
	if !strings.Contains(res.Stderr, "sends the token in X-SiteChorus-Authorization instead") {
		t.Fatalf("stderr %q", res.Stderr)
	}
	if got := s.config().Profiles[nameOf(srv.URL)].Defaults["auth_header"]; got != "x-sitechorus" {
		t.Fatalf("auth_header %q", got)
	}
	if !strings.Contains(srv.Site.RequestsFor("GET", "/")[0].Header.Get("Authorization"), "SiteChorus-Probe") {
		t.Fatal("discovery did not probe the header")
	}
	srv.Site.ResetRequests()
	s.must("whoami")
	r := srv.Site.RequestsFor("GET", "/me")[0]
	if !strings.HasPrefix(r.Header.Get("X-SiteChorus-Authorization"), "Bearer sc_at_") || r.Header.Get("Authorization") != "" {
		t.Fatalf("headers %v", r.Header)
	}

	res = s.run("doctor")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "warn  Authorization header: The host removes the Authorization header before WordPress sees it. sitechorus sends the token in X-SiteChorus-Authorization instead, which works.") ||
		!strings.Contains(res.Stdout, `Fix: To let the header through on Apache, add this line to the site's .htaccess: SetEnvIf Authorization "(.*)" HTTP_AUTHORIZATION=$1`) {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, res.Stdout, res.Stderr)
	}
}

func TestRefresh(t *testing.T) {
	t.Run("an expired access token is renewed silently", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		name := nameOf(srv.URL)
		old := s.entry(name)
		s.clock.Advance(2 * time.Hour)
		res := s.must("whoami")
		if res.Stderr != "" {
			t.Fatalf("stderr %q", res.Stderr)
		}
		renewed := s.entry(name)
		if renewed.Token == old.Token || renewed.RefreshToken == old.RefreshToken || renewed.RefreshedAt != "2026-11-07T12:00:10Z" || renewed.ExpiresAt != "2026-11-07T13:00:10Z" {
			t.Fatalf("entry %+v", renewed)
		}
		if srv.Site.GrantCount("refresh_token") != 1 {
			t.Fatalf("%d refreshes", srv.Site.GrantCount("refresh_token"))
		}
		f := formOf(t, srv.Site.RequestsFor("POST", "/oauth/token")[2])
		if f.Get("grant_type") != "refresh_token" || f.Get("refresh_token") != old.RefreshToken || f.Get("client_id") != "sitechorus-cli" {
			t.Fatalf("refresh form %v", f)
		}
		testutil.AssertRedacted(t, res, old.Token)
		testutil.AssertRedacted(t, res, renewed.Token)
	})

	t.Run("a refused token is renewed once and the request sent again", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		srv.Site.Advance(2 * time.Hour) // the site's clock only: the CLI still trusts the token
		srv.Site.ResetRequests()
		res := s.must("api", "get", "/editions", "--json")
		assertOneJSONValue(t, res.Stdout)
		if n := len(srv.Site.RequestsFor("GET", "/editions")); n != 2 || srv.Site.GrantCount("refresh_token") != 1 {
			t.Fatalf("%d requests, %d refreshes", n, srv.Site.GrantCount("refresh_token"))
		}
	})

	t.Run("ten parallel commands renew once and all succeed", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		s.clock.Advance(2 * time.Hour)
		var wg sync.WaitGroup
		results := make([]testutil.Result, 10)
		runs := make([]func(...string) testutil.Result, len(results))
		for i := range runs {
			runs[i] = s.prepare("")
		}
		for i := range results {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i] = runs[i]("whoami", "--json")
			}(i)
		}
		wg.Wait()
		for i, res := range results {
			if res.Exit != 0 {
				t.Fatalf("call %d: exit %d\n%s", i, res.Exit, res.Stderr)
			}
		}
		if n := srv.Site.GrantCount("refresh_token"); n != 1 {
			t.Fatalf("%d refreshes", n)
		}
	})

	for _, tc := range []struct {
		name  string
		fault fakesite.Fault
	}{
		{"a network error", fakesite.Fault{Drop: true}},
		{"a 5xx answer", fakesite.Fault{Status: 503, Raw: "busy"}},
	} {
		t.Run(tc.name+" exits 2 and keeps the login", func(t *testing.T) {
			s := newSession(t)
			srv := s.startFake(fakesite.Options{})
			s.login(srv.URL)
			s.clock.Advance(2 * time.Hour)
			before := s.rawCredentials()
			srv.Site.QueueFaults("POST", "/oauth/token", tc.fault)
			res := s.run("whoami")
			if res.Exit != 2 || res.Stderr != "Error: Could not reach "+srv.URL+" to renew your login. Try again.\n" {
				t.Fatalf("exit %d: %q", res.Exit, res.Stderr)
			}
			if s.rawCredentials() != before {
				t.Fatal("the stored login changed")
			}
			if n := srv.Site.GrantCount("refresh_token"); n != 1 {
				t.Fatalf("the refresh was sent %d times", n)
			}
			s.must("whoami")
		})
	}

	t.Run("a busy site exits 6 and keeps the login", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		s.clock.Advance(2 * time.Hour)
		before := s.rawCredentials()
		srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 429, OAuthError: "temporarily_unavailable", RetryAfter: "5"})
		res := s.run("whoami", "--json")
		if res.Exit != 6 || s.rawCredentials() != before {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
	})

	t.Run("invalid_grant ends the login", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		name := nameOf(srv.URL)
		s.clock.Advance(2 * time.Hour)
		srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 400, OAuthError: "invalid_grant"})
		res := s.run("whoami", "--json")
		want := "Your login to " + srv.URL + " has ended. Run `sitechorus login " + srv.URL + "`."
		if res.Exit != 3 || decode(t, res.Stderr)["error"] != want {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		e := s.entry(name)
		if e.LoggedIn() || e.RefreshToken != "" || e.User == nil {
			t.Fatalf("entry %+v", e)
		}
		if _, ok := s.config().Profiles[name]; !ok {
			t.Fatal("the saved site was removed")
		}
		if res := s.run("whoami"); res.Exit != 3 || !strings.Contains(res.Stderr, "sitechorus login "+srv.URL) {
			t.Fatalf("next call: exit %d\n%s", res.Exit, res.Stderr)
		}
	})

	t.Run("reusing a rotated refresh token after the grace ends the login", func(t *testing.T) {
		s := newSession(t)
		srv := s.startFake(fakesite.Options{})
		s.login(srv.URL)
		name := nameOf(srv.URL)
		stale := s.entry(name)
		s.clock.Advance(2 * time.Hour)
		s.must("whoami")
		// Another copy of the old file comes back, as if a backup were
		// restored: its refresh token was already rotated.
		s.setEntry(name, func(e *credstore.Entry) { *e = stale })
		s.clock.Advance(time.Minute)
		if res := s.run("whoami"); res.Exit != 3 || !strings.Contains(res.Stderr, "has ended") {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
	})
}

func TestTwoSitesSideBySide(t *testing.T) {
	s := newSession(t)
	one := s.startFake(fakesite.Options{})
	two := s.startFake(fakesite.Options{})
	s.login(one.URL, "--name", "one")
	s.login(two.URL, "--name", "two")
	if s.config().CurrentProfile != "one" {
		t.Fatal("a later login changed the current site")
	}
	one.Site.ResetRequests()
	two.Site.ResetRequests()
	s.must("whoami")
	s.must("whoami", "--site", "two")
	if len(one.Site.RequestsFor("GET", "/me")) != 1 || len(two.Site.RequestsFor("GET", "/me")) != 1 {
		t.Fatal("--site did not switch sites")
	}
	s.env["SITECHORUS_SITE"] = "two"
	s.must("whoami")
	delete(s.env, "SITECHORUS_SITE")
	if len(two.Site.RequestsFor("GET", "/me")) != 2 {
		t.Fatal("SITECHORUS_SITE did not switch sites")
	}
	s.must("sites", "use", "two")
	s.must("whoami")
	if len(two.Site.RequestsFor("GET", "/me")) != 3 {
		t.Fatal("sites use did not switch sites")
	}
	s.must("whoami", "--site-url", one.URL)
	if len(one.Site.RequestsFor("GET", "/me")) != 2 {
		t.Fatal("--site-url did not find the saved login of that address")
	}
	s.login(one.URL, "--name", "one", "--force", "--use")
	if s.config().CurrentProfile != "one" {
		t.Fatal("--use did not make the site current")
	}
	if res := s.run("whoami", "--site", "three"); res.Exit != 5 || !strings.Contains(res.Stderr, `no saved site called "three"`) {
		t.Fatalf("unknown site: exit %d\n%s", res.Exit, res.Stderr)
	}
}

func TestLogout(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL)
	name := nameOf(srv.URL)
	e := s.entry(name)

	res := s.must("logout", "--dry-run", "--json")
	v := decode(t, res.Stdout)
	if v["dry_run"] != true || v["revoked"] != false || v["connection"] != e.Connection || len(srv.Site.RequestsFor("POST", "/oauth/revoke")) != 0 || !s.entry(name).LoggedIn() {
		t.Fatalf("dry run %v", v)
	}

	srv.Site.QueueFaults("POST", "/oauth/revoke", fakesite.Fault{Drop: true})
	res = s.run("logout")
	if res.Exit != 2 || !strings.Contains(res.Stderr, "nothing was removed") || !strings.Contains(res.Stderr, "sitechorus logout --local") || !s.entry(name).LoggedIn() {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
	}

	res = s.must("logout", "--json")
	v = decode(t, res.Stdout)
	if v["action"] != "logout" || v["revoked"] != true || v["removed_local"] != true || v["changed"] != true || v["profile"] != name {
		t.Fatalf("result %v", v)
	}
	if srv.Site.TokenAccepted(e.Token) || srv.Site.RefreshAccepted(e.RefreshToken) {
		t.Fatal("the tokens still work on the site")
	}
	if _, ok := s.config().Profiles[name]; !ok || s.entry(name).LoggedIn() {
		t.Fatal("logout should keep the saved site and drop the login")
	}
	res = s.run("api", "get", "/editions")
	if res.Exit != 3 || !strings.Contains(res.Stderr, "Run `sitechorus login "+srv.URL+"`.") {
		t.Fatalf("after logout: exit %d\n%s", res.Exit, res.Stderr)
	}
	if res := s.run("logout"); res.Exit != 3 {
		t.Fatalf("second logout: exit %d", res.Exit)
	}

	s.login(srv.URL)
	srv.Site.ResetRequests()
	s.must("logout", "--local")
	if len(srv.Site.Requests()) != 0 || s.entry(name).LoggedIn() {
		t.Fatal("--local contacted the site or kept the login")
	}

	s.env["SITECHORUS_TOKEN"] = token
	if res := s.run("logout"); res.Exit != 1 || !strings.Contains(res.Stderr, "there is no saved login to log out from") {
		t.Fatalf("environment token: exit %d\n%s", res.Exit, res.Stderr)
	}
}

func TestCredentialFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permissions")
	}
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL)
	for path, want := range map[string]os.FileMode{
		s.credentialsPath(): 0o600,
		strings.TrimSuffix(s.configPath(), "/config.yaml"): 0o700,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s: %v, want %v", path, info.Mode().Perm(), want)
		}
	}
}

// Every error that needs a new login gives the skill file's login as its
// next step: the command an agent starts and keeps running, without a
// browser, with the site's address when sitechorus knows it and the
// one-word placeholder <address> when it does not, and a text that says
// what to do with it.
func TestLoginErrorsNameTheSkillFilesLogin(t *testing.T) {
	step := func(t *testing.T, res testutil.Result, code, address string) {
		t.Helper()
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		want := "Start this login and keep it running: give the person the link and the code it prints, and wait until they approve. " +
			"If you cannot keep a command running for a few minutes, ask the person to run `sitechorus login " + address + "` in their own terminal instead. " +
			"Do not read the site another way meanwhile."
		if res.Exit != 3 || e["code"] != code || len(next) != 2 || next["cli"] != "sitechorus login "+address+" --no-browser" || next["text"] != want {
			t.Fatalf("exit %d, error %v", res.Exit, e)
		}
	}
	s := newSession(t)
	// A computer with no saved site knows no address.
	step(t, s.run("status", "--json"), "cli_not_logged_in", "<address>")

	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL)
	s.must("logout")
	t.Run("a saved site without a login", func(t *testing.T) {
		step(t, s.run("status", "--json"), "cli_not_logged_in", srv.URL)
	})
	t.Run("doctor", func(t *testing.T) {
		// The report goes to stdout; the error with its next step to stderr.
		step(t, s.run("doctor", "--json"), "cli_not_logged_in", srv.URL)
	})
	t.Run("an ended login", func(t *testing.T) {
		s.login(srv.URL)
		s.clock.Advance(2 * time.Hour)
		srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 400, OAuthError: "invalid_grant"})
		step(t, s.run("whoami", "--json"), "cli_login_ended", srv.URL)
	})
}
