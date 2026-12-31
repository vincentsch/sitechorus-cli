package wpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

const token = fakesite.FixtureToken

// sleeper records waits instead of sleeping.
type sleeper struct {
	mu    sync.Mutex
	waits []time.Duration
}

func (s *sleeper) sleep(_ context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waits = append(s.waits, d)
	return nil
}

func newClient(t *testing.T, siteURL string, cfg wpapi.Config) (*wpapi.Client, *sleeper) {
	t.Helper()
	sl := &sleeper{}
	cfg.SiteURL = siteURL
	if cfg.Token == "" {
		cfg.Token = token
	}
	cfg.Sleep = sl.sleep
	cfg.Jitter = func(d time.Duration) time.Duration { return d }
	return wpapi.New(cfg), sl
}

func discovered(t *testing.T, siteURL string, cfg wpapi.Config) (*wpapi.Client, *sleeper) {
	t.Helper()
	c, sl := newClient(t, siteURL, cfg)
	if _, err := c.Discover(context.Background()); err != nil {
		t.Fatalf("discover %s: %v", siteURL, err)
	}
	return c, sl
}

func asError(t *testing.T, err error) *wpapi.Error {
	t.Helper()
	var e *wpapi.Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v (%T) is not a *wpapi.Error", err, err)
	}
	return e
}

func TestDiscoveryPaths(t *testing.T) {
	for _, tc := range []struct {
		name     string
		opts     fakesite.Options
		wantRoot string
		probes   []string
	}{
		{"wp-json", fakesite.Options{}, "/wp-json/sitechorus/v1", []string{"/wp-json/sitechorus/v1/"}},
		{"link header", fakesite.Options{RESTPrefix: "api"}, "/api/sitechorus/v1", []string{"/wp-json/sitechorus/v1/", "/", "/api/sitechorus/v1/"}},
		{"plain link header", fakesite.Options{Plain: true}, "/?rest_route=/sitechorus/v1", []string{"/wp-json/sitechorus/v1/", "/", "/?rest_route=/sitechorus/v1/"}},
		{"rest_route fallback", fakesite.Options{Plain: true, NoLinkHeader: true}, "/?rest_route=/sitechorus/v1", []string{"/wp-json/sitechorus/v1/", "/", "/?rest_route=/sitechorus/v1/"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakesite.Start(t, tc.opts)
			c, _ := newClient(t, srv.URL, wpapi.Config{})
			d, err := c.Discover(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Root().String(); got != srv.URL+tc.wantRoot {
				t.Fatalf("root %s, want %s", got, srv.URL+tc.wantRoot)
			}
			if d.Name != "Fixture Site" || d.API.Version != 1 {
				t.Fatalf("discovery document %+v", d)
			}
			var got []string
			for _, r := range srv.Site.Requests() {
				got = append(got, r.URL)
				if r.Header.Get("Authorization") != "SiteChorus-Probe" && r.URL != "/" {
					t.Errorf("discovery sent Authorization %q, want the probe value", r.Header.Get("Authorization"))
				}
			}
			if strings.Join(got, " ") != strings.Join(tc.probes, " ") {
				t.Fatalf("probes %v, want %v", got, tc.probes)
			}
		})
	}
}

func TestDiscoveryReportsAuthorizationHeader(t *testing.T) {
	for _, strip := range []bool{false, true} {
		srv := fakesite.Start(t, fakesite.Options{StripAuthorization: strip})
		c, _ := newClient(t, srv.URL, wpapi.Config{})
		d, err := c.Discover(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if d.Authentication.AuthorizationHeader == strip {
			t.Errorf("strip=%v: authorization_header = %v", strip, d.Authentication.AuthorizationHeader)
		}
	}
}

func TestDiscoveryFailures(t *testing.T) {
	notWordPress := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(notWordPress.Close)
	newer := fakesite.Start(t, fakesite.Options{APIVersion: 2})
	srv := fakesite.Start(t, fakesite.Options{})
	for _, tc := range []struct {
		name, site string
		exit       int
		code       string
	}{
		{"not active", notWordPress.URL, 5, wpapi.CodeSiteChorusNotFound},
		{"newer api", newer.URL, 2, wpapi.CodeUnsupportedAPIVersion},
		{"broken", srv.MountURL(fakesite.MountBroken), 2, "sitechorus_request_failed"},
		{"rate limited", srv.MountURL(fakesite.MountRateLimited), 6, ""},
		{"unreachable", "http://127.0.0.1:1", 2, wpapi.CodeNetworkError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newClient(t, tc.site, wpapi.Config{})
			_, err := c.Discover(context.Background())
			e := asError(t, err)
			if e.Exit != tc.exit || e.Code != tc.code {
				t.Fatalf("exit %d code %q (%s), want exit %d code %q", e.Exit, e.Code, e.Message, tc.exit, tc.code)
			}
		})
	}
	c, _ := newClient(t, notWordPress.URL, wpapi.Config{})
	_, err := c.Discover(context.Background())
	if e := asError(t, err); e.Message != "SiteChorus is not active on this site." {
		t.Fatalf("message %q", e.Message)
	}
	c, _ = newClient(t, newer.URL, wpapi.Config{})
	_, err = c.Discover(context.Background())
	if e := asError(t, err); !strings.Contains(e.Message, "version 2") || e.Hint == "" {
		t.Fatalf("unsupported version error %q, hint %q", e.Message, e.Hint)
	}
}

// The plain-permalink fake only answers ?rest_route=, so every request below
// proves the client builds rest_route URLs for more than discovery.
func TestPlainPermalinkSite(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{Plain: true})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	srv.Site.ResetRequests()
	ctx := context.Background()

	resp, err := c.Do(ctx, wpapi.Request{Method: "GET", Route: "/me"})
	if err != nil {
		t.Fatal(err)
	}
	var me struct {
		UserID int `json:"user_id"`
	}
	if json.Unmarshal(resp.Body, &me) != nil || me.UserID != 1 {
		t.Fatalf("GET /me answered %s", resp.Body)
	}

	resp, err = c.Do(ctx, wpapi.Request{Method: "POST", Route: "/editions", Body: []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Action string `json:"action"`
		DryRun bool   `json:"dry_run"`
	}
	if json.Unmarshal(resp.Body, &report) != nil || report.Action != "create" || !report.DryRun || resp.Status != 200 {
		t.Fatalf("dry run answered %d %s", resp.Status, resp.Body)
	}

	list, err := c.All(ctx, wpapi.Request{Method: "GET", Route: "/editions", Query: []wpapi.Param{{"limit", "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 4 || list.Pages != 4 || list.NextCursor != nil {
		t.Fatalf("--all joined %d items over %d pages", len(list.Items), list.Pages)
	}

	var urls []string
	for _, r := range srv.Site.Requests() {
		urls = append(urls, r.URL)
		if r.Route == "" {
			t.Errorf("request %s missed the API", r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("request %s carried no bearer token", r.URL)
		}
	}
	want := []string{
		"/?rest_route=/sitechorus/v1/me&_locale=user",
		"/?rest_route=/sitechorus/v1/editions&_locale=user&dry_run=true",
		"/?rest_route=/sitechorus/v1/editions&limit=1&_locale=user",
		"/?rest_route=/sitechorus/v1/editions&limit=1&cursor=",
		"/?rest_route=/sitechorus/v1/editions&limit=1&cursor=",
		"/?rest_route=/sitechorus/v1/editions&limit=1&cursor=",
	}
	if len(urls) != len(want) {
		t.Fatalf("urls %v", urls)
	}
	for i := range want {
		if !strings.HasPrefix(urls[i], want[i]) {
			t.Errorf("request %d went to %s, want %s", i, urls[i], want[i])
		}
		// Every request asks for the person's language once, in the
		// rest_route form too and on every page of a list.
		if strings.Count(urls[i], "_locale=user") != 1 {
			t.Errorf("request %d went to %s, without _locale=user once", i, urls[i])
		}
	}
	dry := srv.Site.RequestsFor("POST", "/editions")[0]
	if dry.Header.Get("Content-Type") != "application/json" || !strings.Contains(string(dry.Body), `"name":"French"`) {
		t.Fatalf("dry run sent %s with %q", dry.Body, dry.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(dry.Header.Get("Idempotency-Key"), "sitechorus-") {
		t.Fatal("write sent no idempotency key")
	}
}

func TestErrorsMapToExitCodes(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		exit   int
	}{
		{400, "sitechorus_invalid_parameter", 1},
		{409, "sitechorus_edition_exists", 1},
		{422, "sitechorus_invalid_parameter", 1},
		{401, "sitechorus_invalid_token", 3},
		{403, "sitechorus_forbidden", 4},
		{404, "sitechorus_edition_not_found", 5},
		{429, "sitechorus_rate_limited", 6},
		{500, "sitechorus_request_failed", 2},
		{503, "sitechorus_request_failed", 2},
	} {
		srv := fakesite.Start(t, fakesite.Options{})
		c, _ := discovered(t, srv.URL, wpapi.Config{})
		fault := fakesite.Fault{Status: tc.status, Code: tc.code, Message: "Plain words.", Details: map[string]any{"field": "x"}}
		srv.Site.QueueFaults("GET", "/editions", fault, fault, fault)
		_, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/editions"})
		e := asError(t, err)
		if e.Exit != tc.exit || e.Status != tc.status || e.Code != tc.code || e.Message != "Plain words." {
			t.Errorf("%d: exit %d status %d code %s message %q", tc.status, e.Exit, e.Status, e.Code, e.Message)
		}
		details := e.ErrorDetails().(map[string]any)
		if details["code"] != tc.code || details["status"] != tc.status || details["details"].(map[string]any)["field"] != "x" {
			t.Errorf("%d: envelope fields %v", tc.status, details)
		}
	}
}

func TestErrorHints(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	ro := srv.MountURL(fakesite.MountReadOnly)
	c, _ := discovered(t, ro, wpapi.Config{})
	_, err := c.Do(context.Background(), wpapi.Request{Method: "POST", Route: "/editions", Body: []byte(`{}`)})
	e := asError(t, err)
	if e.Exit != 4 || e.Code != "sitechorus_insufficient_scope" || e.Hint != "Log in again with: sitechorus login "+ro+" --scope read,write,translate,manage" {
		t.Fatalf("scope error %+v", e)
	}
	c, _ = discovered(t, srv.URL, wpapi.Config{})
	// The default login has no manage, so a missing scope that the default
	// already holds asks only for the default.
	srv.Site.QueueFaults("POST", "/jobs", fakesite.Fault{Status: 403, Code: "sitechorus_insufficient_scope", Message: "No permission.", Details: map[string]any{"scope": "translate"}})
	_, err = c.Do(context.Background(), wpapi.Request{Method: "POST", Route: "/jobs", Body: []byte(`{}`)})
	if e := asError(t, err); e.Exit != 4 || e.Hint != "Log in again with: sitechorus login "+srv.URL+" --scope read,write,translate" {
		t.Fatalf("translate scope error %+v", e)
	}
	srv.Site.QueueFaults("GET", "/me", fakesite.Fault{Status: 403, Code: "sitechorus_https_required", Message: "Tokens only work over HTTPS on this site."})
	_, err = c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"})
	if e := asError(t, err); e.Exit != 4 || e.Hint != "This site only accepts tokens over HTTPS." {
		t.Fatalf("https error %+v", e)
	}
	srv.Site.QueueFaults("GET", "/me", fakesite.Fault{Status: 404, Code: "sitechorus_route_not_found", Message: "No route."})
	_, err = c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"})
	if e := asError(t, err); e.Hint != "" {
		t.Fatalf("hint %q on an error without a next step", e.Hint)
	}
}

func TestRetries(t *testing.T) {
	ctx := context.Background()
	get := wpapi.Request{Method: "GET", Route: "/editions"}
	unavailable := fakesite.Fault{Status: 503, Raw: "<html>Service unavailable</html>"}

	t.Run("503 then 200", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("GET", "/editions", unavailable)
		resp, err := c.Do(ctx, get)
		if err != nil || resp.Attempts != 2 || len(sl.waits) != 1 || sl.waits[0] != 500*time.Millisecond {
			t.Fatalf("resp %+v err %v waits %v", resp, err, sl.waits)
		}
	})
	t.Run("three 503s", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("GET", "/editions", unavailable, unavailable, unavailable)
		_, err := c.Do(ctx, get)
		e := asError(t, err)
		if e.Exit != 2 || e.Message != "The site had a problem and answered with HTTP 503. Try again later." {
			t.Fatalf("error %+v", e)
		}
		if got := len(srv.Site.RequestsFor("GET", "/editions")); got != 3 {
			t.Fatalf("%d attempts, want 3", got)
		}
		if len(sl.waits) != 2 || sl.waits[0] != 500*time.Millisecond || sl.waits[1] != time.Second {
			t.Fatalf("waits %v", sl.waits)
		}
	})
	t.Run("dropped connection", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, _ := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Drop: true})
		if _, err := c.Do(ctx, get); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("429 with Retry-After", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 429, Raw: "slow down", RetryAfter: "2"})
		if _, err := c.Do(ctx, get); err != nil || len(sl.waits) != 1 || sl.waits[0] != 2*time.Second {
			t.Fatalf("err %v waits %v", err, sl.waits)
		}
	})
	t.Run("429 without usable Retry-After", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{})
		for _, ra := range []string{"", "soon", "3600"} {
			srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 429, Raw: "slow down", RetryAfter: ra})
			_, err := c.Do(ctx, get)
			if e := asError(t, err); e.Exit != 6 {
				t.Fatalf("Retry-After %q: exit %d", ra, e.Exit)
			}
		}
		if len(sl.waits) != 0 || len(srv.Site.RequestsFor("GET", "/editions")) != 3 {
			t.Fatalf("retried a 429 without a usable Retry-After: waits %v", sl.waits)
		}
	})
	t.Run("400 is not retried", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, _ := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 400, Code: "sitechorus_invalid_parameter", Message: "No."})
		c.Do(ctx, get)
		if n := len(srv.Site.RequestsFor("GET", "/editions")); n != 1 {
			t.Fatalf("%d attempts", n)
		}
	})
	t.Run("write keeps its key across retries", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, _ := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("POST", "/editions", unavailable, fakesite.Fault{Drop: true})
		resp, err := c.Do(ctx, wpapi.Request{Method: "POST", Route: "/editions", Body: []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`)})
		if err != nil || resp.Status != 201 {
			t.Fatalf("resp %+v err %v", resp, err)
		}
		keys := map[string]bool{}
		sent := srv.Site.RequestsFor("POST", "/editions")
		for _, r := range sent {
			keys[r.Header.Get("Idempotency-Key")] = true
		}
		if len(sent) < 2 || len(keys) != 1 || !keys[resp.IdempotencyKey] {
			t.Fatalf("%d attempts used keys %v, reported %s", len(sent), keys, resp.IdempotencyKey)
		}
	})
	t.Run("write still in progress", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.HoldKey("held-key", 1)
		resp, err := c.Do(ctx, wpapi.Request{Method: "POST", Route: "/editions", IdempotencyKey: "held-key", Body: []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`)})
		if err != nil || resp.Status != 201 || len(sl.waits) != 1 || sl.waits[0] != 5*time.Second {
			t.Fatalf("resp %+v err %v waits %v", resp, err, sl.waits)
		}
	})
	t.Run("secret-issuing request is sent once", func(t *testing.T) {
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{})
		srv.Site.QueueFaults("POST", "/tokens", unavailable, unavailable)
		_, err := c.Do(ctx, wpapi.Request{Method: "POST", Route: "/tokens", Body: []byte(`{"name":"ci"}`)})
		if e := asError(t, err); e.Exit != 2 {
			t.Fatalf("exit %d", e.Exit)
		}
		sent := srv.Site.RequestsFor("POST", "/tokens")
		if len(sent) != 1 || len(sl.waits) != 0 {
			t.Fatalf("POST /tokens sent %d times", len(sent))
		}
		if sent[0].Header.Get("Idempotency-Key") != "" {
			t.Fatal("POST /tokens carried an idempotency key")
		}
	})
}

func TestReplayAndConflict(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	ctx := context.Background()
	req := wpapi.Request{Method: "POST", Route: "/editions", IdempotencyKey: "same-key", Body: []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`)}
	first, err := c.Do(ctx, req)
	if err != nil || first.Replayed {
		t.Fatalf("first: %+v %v", first, err)
	}
	again, err := c.Do(ctx, req)
	if err != nil || !again.Replayed || again.Status != 201 || string(again.Body) != string(first.Body) {
		t.Fatalf("repeat: %+v %v", again, err)
	}
	req.Body = []byte(`{"id":"it","language":"it","locale":"it_IT","name":"Italian"}`)
	_, err = c.Do(ctx, req)
	if e := asError(t, err); e.Exit != 1 || e.Code != "sitechorus_idempotency_conflict" {
		t.Fatalf("conflict: %+v", e)
	}
	// A dry run neither reads nor stores keys.
	req.DryRun = true
	if resp, err := c.Do(ctx, req); err != nil || resp.Replayed {
		t.Fatalf("dry run with a used key: %+v %v", resp, err)
	}
}

func TestAuthHeaderSetting(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{StripAuthorization: true})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	_, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"})
	if e := asError(t, err); e.Exit != 3 {
		t.Fatalf("stripped Authorization: exit %d", e.Exit)
	}
	c, _ = discovered(t, srv.URL, wpapi.Config{AuthHeader: wpapi.AuthHeaderSiteChorus})
	if _, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"}); err != nil {
		t.Fatal(err)
	}
	last := srv.Site.RequestsFor("GET", "/me")[1]
	if last.Header.Get("X-SiteChorus-Authorization") != "Bearer "+token || last.Header.Get("Authorization") != "" {
		t.Fatalf("headers %v", last.Header)
	}
	if h, err := wpapi.ParseAuthHeader("X-SiteChorus"); err != nil || h != wpapi.AuthHeaderSiteChorus {
		t.Fatal("x-sitechorus setting not read")
	}
	if _, err := wpapi.ParseAuthHeader("basic"); err == nil {
		t.Fatal("unknown setting accepted")
	}
}

func TestRequestBasics(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{UserAgent: "sitechorus/1.2.3"})
	if _, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"}); err != nil {
		t.Fatal(err)
	}
	r := srv.Site.RequestsFor("GET", "/me")[0]
	if r.Header.Get("User-Agent") != "sitechorus/1.2.3" || r.Header.Get("Accept") != "application/json" {
		t.Fatalf("headers %v", r.Header)
	}
}

func TestTokenNeverLeavesTheSite(t *testing.T) {
	var leaked []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = append(leaked, r.Header.Get("Authorization")+r.Header.Get("X-SiteChorus-Authorization"))
	}))
	t.Cleanup(other.Close)
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirect.Close)
	for _, header := range []wpapi.AuthHeader{wpapi.AuthHeaderAuthorization, wpapi.AuthHeaderSiteChorus} {
		c, _ := newClient(t, redirect.URL, wpapi.Config{AuthHeader: header})
		root, _ := wpapi.ParseRoot(redirect.URL + "/wp-json/sitechorus/v1")
		c.SetRoot(root)
		_, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/editions"})
		e := asError(t, err)
		if e.Code != wpapi.CodeUnsafeRedirect || e.Exit != 2 {
			t.Fatalf("redirect to another host: %+v", e)
		}
		assertNoSecret(t, e, token)
	}
	if len(leaked) != 0 {
		t.Fatalf("the other host received %v", leaked)
	}

	// A token is never sent over plain HTTP to a host that is not a
	// development host.
	c, _ := newClient(t, "http://example.com", wpapi.Config{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("request sent to %s", r.URL)
		return nil, nil
	})})
	root, _ := wpapi.ParseRoot("http://example.com/wp-json/sitechorus/v1")
	c.SetRoot(root)
	_, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/editions"})
	if e := asError(t, err); e.Exit != 4 || e.Code != wpapi.CodeHTTPSRequired {
		t.Fatalf("plain HTTP: %+v", e)
	}
}

func TestErrorsCarryNoSecrets(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	srv.Close()
	_, err := c.Do(context.Background(), wpapi.Request{Method: "POST", Route: "/editions", Body: []byte(`{"secret":"` + token + `"}`)})
	e := asError(t, err)
	if e.Exit != 2 || e.Code != wpapi.CodeNetworkError {
		t.Fatalf("closed site: %+v", e)
	}
	assertNoSecret(t, e, token)
}

func assertNoSecret(t *testing.T, e *wpapi.Error, secret string) {
	t.Helper()
	b, _ := json.Marshal(e.ErrorDetails())
	if strings.Contains(e.Error(), secret) || strings.Contains(string(b), secret) || strings.Contains(e.Hint, secret) {
		t.Fatalf("error carries the secret: %s %s", e.Error(), b)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// WordPress reads JSON body parameters before the query string, so a dry run
// must also win over "dry_run": false in the body.
func TestDryRunOverridesBodyValue(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	ctx := context.Background()
	body := []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French","order":3,"dry_run":false}`)
	resp, err := c.Do(ctx, wpapi.Request{Method: "POST", Route: "/editions", Body: body, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		DryRun bool `json:"dry_run"`
	}
	if json.Unmarshal(resp.Body, &report) != nil || !report.DryRun || resp.Status != 200 {
		t.Fatalf("dry run answered %d %s", resp.Status, resp.Body)
	}
	sent := srv.Site.RequestsFor("POST", "/editions")[0]
	var got map[string]any
	if json.Unmarshal(sent.Body, &got) != nil || got["dry_run"] != true || got["order"] != float64(3) || got["name"] != "French" || sent.Query.Get("dry_run") != "true" {
		t.Fatalf("dry run sent %s with query %v", sent.Body, sent.Query)
	}
	if _, err := c.Do(ctx, wpapi.Request{Method: "GET", Route: "/editions/fr"}); asError(t, err).Exit != 5 {
		t.Fatal("the dry run created the edition")
	}

	// Bodies that are not objects are sent as they are.
	if _, err := c.Do(ctx, wpapi.Request{Method: "PUT", Route: "/editions/fr", Body: []byte(`[1,2]`), DryRun: true}); err == nil {
		t.Fatal("the fake has no PUT /editions/{id}; expected an error answer")
	}
	if last := srv.Site.RequestsFor("PUT", "/editions/fr")[0]; string(last.Body) != `[1,2]` {
		t.Fatalf("array body changed to %s", last.Body)
	}
}

// A refused token is renewed once and the request sent once more; a failed
// renewal and a second refusal are returned as they are.
func TestRenewAfterInvalidToken(t *testing.T) {
	const fresh = "sc_pat_fresh"
	srv := fakesite.Start(t, fakesite.Options{Tokens: map[string][]string{fresh: fakesite.AllScopes}})
	var rejected []string
	renew := func(_ context.Context, old string) (string, error) {
		rejected = append(rejected, old)
		return fresh, nil
	}
	c, _ := discovered(t, srv.URL, wpapi.Config{Token: "sc_at_stale", Renew: renew})
	if _, err := c.Do(context.Background(), wpapi.Request{Method: "POST", Route: "/editions", Body: []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`)}); err != nil {
		t.Fatal(err)
	}
	reqs := srv.Site.RequestsFor("POST", "/editions")
	if len(rejected) != 1 || rejected[0] != "sc_at_stale" || len(reqs) != 2 {
		t.Fatalf("renewals %v, %d requests", rejected, len(reqs))
	}
	if reqs[1].Header.Get("Authorization") != "Bearer "+fresh || reqs[0].Header.Get("Idempotency-Key") != reqs[1].Header.Get("Idempotency-Key") {
		t.Fatal("the second request did not carry the new token and the same key")
	}
	// The new token is used from then on.
	if _, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"}); err != nil || len(rejected) != 1 {
		t.Fatalf("after renewal: %v, %d renewals", err, len(rejected))
	}

	failed := errors.New("renewal failed")
	c, _ = discovered(t, srv.URL, wpapi.Config{Token: "sc_at_stale", Renew: func(context.Context, string) (string, error) { return "", failed }})
	if _, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"}); !errors.Is(err, failed) {
		t.Fatalf("a failed renewal: %v", err)
	}

	calls := 0
	signedOut := srv.MountURL(fakesite.MountSignedOut)
	c, _ = discovered(t, signedOut, wpapi.Config{Token: token, Renew: func(context.Context, string) (string, error) { calls++; return "sc_at_other", nil }})
	_, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"})
	if e := asError(t, err); e.Exit != 3 || calls != 1 {
		t.Fatalf("a renewed token refused again: exit %d after %d renewals", e.Exit, calls)
	}

}

// TestNextStepLines prints an error's next step for people: the sentence
// and the command on a line each, or one line when the step has only one of
// them or asks for its command alone, which its JSON never shows.
func TestNextStepLines(t *testing.T) {
	const text, cli = "List the sources and use one of their IDs.", "sitechorus sources list"
	for _, tc := range []struct {
		step wpapi.NextStep
		want []string
	}{
		{wpapi.NextStep{Text: text, CLI: cli}, []string{"Next: " + text, "Run: " + cli}},
		{wpapi.NextStep{Text: text, CLI: cli, CommandOnly: true}, []string{"Next: " + cli}},
		{wpapi.NextStep{Text: text}, []string{"Next: " + text}},
		{wpapi.NextStep{Text: text, CommandOnly: true}, []string{"Next: " + text}},
		{wpapi.NextStep{CLI: cli}, []string{"Next: " + cli}},
		{wpapi.NextStep{}, nil},
	} {
		if got := tc.step.Lines(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%+v: %q, want %q", tc.step, got, tc.want)
		}
	}
	login := wpapi.LoginStep("https://example.com")
	data, err := json.Marshal(login)
	var fields map[string]any
	if err != nil || json.Unmarshal(data, &fields) != nil || len(fields) != 2 || fields["text"] != login.Text || fields["cli"] != login.CLI {
		t.Fatalf("login step as JSON: %s %v", data, err)
	}
	if lines := login.Lines(); len(lines) != 1 || lines[0] != "Next: sitechorus login https://example.com --no-browser" {
		t.Fatalf("login step: %q", lines)
	}
}

// Errors carry the plugin's next step and the ID of the failing request;
// the client keeps the IDs of the requests it sent.
func TestNextStepsAndRequestIDs(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	ctx := context.Background()
	resp, err := c.Do(ctx, wpapi.Request{Method: "GET", Route: "/editions/de"})
	if err != nil || resp.RequestID == "" {
		t.Fatalf("answer without a request ID: %v", err)
	}
	_, err = c.Do(ctx, wpapi.Request{Method: "GET", Route: "/editions/missing"})
	e := asError(t, err)
	if e.RequestID == "" || e.NextStep() == nil || e.NextStep().CLI != "sitechorus editions list" {
		t.Fatalf("error %+v next %+v", e, e.NextStep())
	}
	details := e.ErrorDetails().(map[string]any)
	if details["request_id"] != e.RequestID || details["next_step"] == nil {
		t.Fatalf("envelope %v", details)
	}
	if ids := c.RequestIDs(); len(ids) != 2 || ids[0] != resp.RequestID || ids[1] != e.RequestID {
		t.Fatalf("request IDs %v", ids)
	}

	// A plugin without next steps: the CLI's hint becomes the next step.
	older, _ := discovered(t, srv.MountURL(fakesite.MountOlder), wpapi.Config{})
	_, err = older.Do(ctx, wpapi.Request{Method: "GET", Route: "/editions/missing"})
	if e := asError(t, err); e.RequestID != "" || e.NextStep() != nil {
		t.Fatalf("older plugin error %+v", e)
	}
	e = &wpapi.Error{Message: "x", Hint: "Do this."}
	if next := e.NextStep(); next == nil || next.Text != "Do this." || next.Line() != "Do this." {
		t.Fatalf("hint as next step: %+v", next)
	}
}

// The discovery read with the login is made once per client and lists
// hidden editions, feature flags and limits.
func TestDiscoveryWithLogin(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{Features: map[string]any{"jobs": false}})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	srv.Site.ResetRequests()
	ctx := context.Background()
	d, body, err := c.DiscoveryWithLogin(ctx)
	if err != nil || len(body) == 0 {
		t.Fatal(err)
	}
	if _, _, err := c.DiscoveryWithLogin(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(srv.Site.RequestsFor("GET", "/")); n != 1 {
		t.Fatalf("%d discovery reads, want 1", n)
	}
	if d.EditionName("es") != "Spanish" || d.Limits.SegmentsPerPut != 200 {
		t.Fatalf("document %+v", d)
	}
	for _, tc := range []struct {
		name         string
		enabled, set bool
	}{{"segments", true, true}, {"jobs", false, true}, {"markets", true, true}, {"no_such_feature", false, false}} {
		if on, known := d.Feature(tc.name); on != tc.enabled || known != tc.set {
			t.Errorf("%s: %v %v", tc.name, on, known)
		}
	}
}

// Every answered attempt is reported: a retry after a 5xx and the repeat
// after a renewed token each add their own request ID.
func TestRequestIDsOfRetries(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	srv.Site.QueueFaults("GET", "/editions/de", fakesite.Fault{Status: 503, Raw: "busy"})
	resp, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/editions/de"})
	if err != nil || resp.Attempts != 2 {
		t.Fatalf("attempts %v: %v", resp, err)
	}
	ids := c.RequestIDs()
	if len(ids) != 2 || ids[0] == ids[1] || ids[1] != resp.RequestID {
		t.Fatalf("request IDs %v, final %s", ids, resp.RequestID)
	}

	const fresh = "sc_pat_fresh"
	renewing := fakesite.Start(t, fakesite.Options{Tokens: map[string][]string{fresh: fakesite.AllScopes}})
	c, _ = discovered(t, renewing.URL, wpapi.Config{Token: "sc_at_stale", Renew: func(context.Context, string) (string, error) { return fresh, nil }})
	if _, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/me"}); err != nil {
		t.Fatal(err)
	}
	if ids := c.RequestIDs(); len(ids) != 2 || ids[0] == ids[1] {
		t.Fatalf("request IDs after a renewal %v", ids)
	}

	// A failed request keeps the IDs of every attempt too.
	srv.Site.QueueFaults("GET", "/editions/de", fakesite.Fault{Status: 503, Raw: "busy"}, fakesite.Fault{Status: 503, Raw: "busy"}, fakesite.Fault{Status: 503, Raw: "busy"})
	c, _ = discovered(t, srv.URL, wpapi.Config{})
	_, err = c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/editions/de"})
	if e := asError(t, err); len(c.RequestIDs()) != 3 || c.RequestIDs()[2] != e.RequestID {
		t.Fatalf("request IDs %v, error %s", c.RequestIDs(), e.RequestID)
	}
}

// --all keeps the shape of one page: the first page's other top-level
// fields stay, in their order, the items of every page are joined, and
// next_cursor is null.
func TestAllKeepsTheShapeOfOnePage(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	ctx := context.Background()
	list, err := c.All(ctx, wpapi.Request{Method: "GET", Route: "/strings", Query: []wpapi.Param{{"edition", "de"}, {"limit", "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 5 || list.Pages != 5 {
		t.Fatalf("joined %d items over %d pages", len(list.Items), list.Pages)
	}
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	var joined map[string]json.RawMessage
	if err := json.Unmarshal(raw, &joined); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range joined {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "counts,edition,files,items,next_cursor,next_step" || string(joined["next_cursor"]) != "null" || string(joined["edition"]) != `"de"` {
		t.Fatalf("joined list: %s", raw)
	}
	first, err := c.Do(ctx, wpapi.Request{Method: "GET", Route: "/strings", Query: []wpapi.Param{{"edition", "de"}, {"limit", "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	order := func(body []byte) string {
		var out []string
		dec := json.NewDecoder(strings.NewReader(string(body)))
		_, _ = dec.Token()
		for dec.More() {
			tok, _ := dec.Token()
			out = append(out, tok.(string))
			var skip json.RawMessage
			_ = dec.Decode(&skip)
		}
		return strings.Join(out, ",")
	}
	if order(raw) != order(first.Body) {
		t.Fatalf("field order changed: %s, the page has %s", order(raw), order(first.Body))
	}
	// A list without other fields stays {items, next_cursor}.
	editions, err := c.All(ctx, wpapi.Request{Method: "GET", Route: "/editions", Query: []wpapi.Param{{"limit", "2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(editions); !strings.HasSuffix(string(raw), `],"next_cursor":null}`) || strings.Count(string(raw), `"next_cursor"`) != 1 {
		t.Fatalf("editions: %s", raw)
	}
}

// An estimate (POST /jobs/estimate) is sent once and waits longer than
// other requests: an answer slower than the client's limit is still read,
// one slower than the estimate's limit ends in cli_estimate_timeout with
// exit 2, and a 5xx or a write still in progress is not sent again. The
// limits are short here; the client's real ones are 30 seconds and 5
// minutes.
func TestEstimateIsSentOnceAndWaitsLonger(t *testing.T) {
	const (
		limit         = 200 * time.Millisecond
		estimateLimit = 800 * time.Millisecond
	)
	estimate := wpapi.Request{Method: "POST", Route: "/jobs/estimate", Body: []byte(`{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`)}
	slow := func(srv *fakesite.Server, route string, d time.Duration) {
		srv.Site.BeforeAnswer(func(r fakesite.Request) {
			if r.Route == route {
				time.Sleep(d)
			}
		})
	}
	t.Run("slower than other requests may take", func(t *testing.T) {
		t.Parallel()
		srv := fakesite.Start(t, fakesite.Options{})
		c, _ := discovered(t, srv.URL, wpapi.Config{Timeout: limit, EstimateTimeout: estimateLimit})
		slow(srv, "/jobs/estimate", 2*limit)
		resp, err := c.Do(context.Background(), estimate)
		if err != nil || resp.Attempts != 1 || !strings.Contains(string(resp.Body), `"words"`) {
			t.Fatalf("a slow estimate: %v %+v", err, resp)
		}
	})
	t.Run("slower than an estimate may take", func(t *testing.T) {
		t.Parallel()
		srv := fakesite.Start(t, fakesite.Options{})
		c, _ := discovered(t, srv.URL, wpapi.Config{Timeout: limit, EstimateTimeout: estimateLimit})
		slow(srv, "/jobs/estimate", estimateLimit+400*time.Millisecond)
		_, err := c.Do(context.Background(), estimate)
		e := asError(t, err)
		if e.Code != wpapi.CodeEstimateTimeout || e.Exit != 2 || !strings.Contains(e.Message, "Nothing was started") || e.Next == nil || e.Next.CLI != "" {
			t.Fatalf("a timed-out estimate: %+v", e)
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 1 {
			t.Fatalf("the estimate was sent %d times", n)
		}
	})
	for _, fault := range []fakesite.Fault{
		{Status: 503, Code: "sitechorus_request_failed", Message: "The site is busy."},
		{Status: 504, Raw: "Gateway Timeout"},
		{Status: 409, Code: "sitechorus_idempotency_in_progress", Message: "A request with this Idempotency-Key is still running.", RetryAfter: "1"},
	} {
		t.Run(fmt.Sprintf("answered %d", fault.Status), func(t *testing.T) {
			t.Parallel()
			srv := fakesite.Start(t, fakesite.Options{})
			c, sl := discovered(t, srv.URL, wpapi.Config{Timeout: limit, EstimateTimeout: estimateLimit})
			srv.Site.QueueFaults("POST", "/jobs/estimate", fault, fault, fault)
			_, err := c.Do(context.Background(), estimate)
			if e := asError(t, err); e.Status != fault.Status || e.Code == wpapi.CodeEstimateTimeout {
				t.Fatalf("the site's own error: %+v", e)
			}
			if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 1 || len(sl.waits) != 0 {
				t.Fatalf("the estimate was sent %d times after waits %v", n, sl.waits)
			}
		})
	}
	// A refused token is renewed and the estimate sent once more, because
	// the site did nothing with it.
	t.Run("renewed token", func(t *testing.T) {
		t.Parallel()
		const fresh = "sc_pat_fresh"
		srv := fakesite.Start(t, fakesite.Options{Tokens: map[string][]string{fresh: fakesite.AllScopes}})
		c, _ := discovered(t, srv.URL, wpapi.Config{Token: "sc_at_stale", Timeout: limit, EstimateTimeout: estimateLimit, Renew: func(context.Context, string) (string, error) { return fresh, nil }})
		if _, err := c.Do(context.Background(), estimate); err != nil {
			t.Fatal(err)
		}
		if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 2 {
			t.Fatalf("the estimate was sent %d times", n)
		}
	})
	// The confirmed start and every other request keep the client's limit
	// and their retries with the same key.
	t.Run("other requests", func(t *testing.T) {
		t.Parallel()
		srv := fakesite.Start(t, fakesite.Options{})
		c, sl := discovered(t, srv.URL, wpapi.Config{Timeout: limit, EstimateTimeout: estimateLimit})
		slow(srv, "/jobs", 2*limit)
		start := wpapi.Request{Method: "POST", Route: "/jobs", Body: []byte(`{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai","confirm_estimate":"01JJ0B00000000000000000001"}`)}
		_, err := c.Do(context.Background(), start)
		if e := asError(t, err); e.Code != wpapi.CodeNetworkError || len(sl.waits) != 2 {
			t.Fatalf("a slow start: %+v after waits %v", e, sl.waits)
		}
		sent := srv.Site.RequestsFor("POST", "/jobs")
		if len(sent) != 3 || sent[0].Header.Get("Idempotency-Key") != sent[2].Header.Get("Idempotency-Key") {
			t.Fatalf("the start was sent %d times", len(sent))
		}
		srv.Site.QueueFaults("GET", "/editions", fakesite.Fault{Status: 503, Raw: "busy"})
		resp, err := c.Do(context.Background(), wpapi.Request{Method: "GET", Route: "/editions"})
		if err != nil || resp.Attempts != 2 {
			t.Fatalf("a read after a 503: %v %+v", err, resp)
		}
	})
}

// Every request through Do asks for the person's language once, also when
// the caller already set _locale, and alike on a retried attempt, whose
// idempotency fingerprint must match the first.
func TestEveryRequestAsksForThePersonsLanguage(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	c, _ := discovered(t, srv.URL, wpapi.Config{})
	srv.Site.ResetRequests()
	srv.Site.QueueFaults("POST", "/editions", fakesite.Fault{Status: 503, Raw: "busy"})
	_, err := c.Do(context.Background(), wpapi.Request{Method: "POST", Route: "/editions", Query: []wpapi.Param{{"_locale", "de_DE"}}, Body: []byte(`{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	sent := srv.Site.RequestsFor("POST", "/editions")
	if len(sent) != 2 || sent[0].URL != sent[1].URL {
		t.Fatalf("attempts %d", len(sent))
	}
	for _, r := range sent {
		if got := r.Query["_locale"]; len(got) != 1 || got[0] != "user" {
			t.Fatalf("%s carried _locale %v", r.URL, got)
		}
	}
}
