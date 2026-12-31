package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

var userCode = regexp.MustCompile(`^[A-Z]{4}-[A-Z]{4}$`)

type clock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.sleeps = append(c.sleeps, d)
	return nil
}

type fixture struct {
	srv    *fakesite.Server
	clock  *clock
	client *Client
	root   string
}

func newFixture(t *testing.T) *fixture {
	c := &clock{now: time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)}
	srv := fakesite.Start(t, fakesite.Options{Now: c.Now})
	return &fixture{
		srv:    srv,
		clock:  c,
		client: New(Config{Sleep: c.Sleep, Now: c.Now, IsDevelopmentHost: func(string) bool { return true }}),
		root:   srv.URL + "/wp-json/sitechorus/v1",
	}
}

func (f *fixture) start(t *testing.T) *DeviceAuthorization {
	t.Helper()
	md, err := f.client.Metadata(context.Background(), f.root+"/oauth/metadata")
	if err != nil {
		t.Fatal(err)
	}
	if md.TokenEndpoint != f.root+"/oauth/token" || md.RevocationEndpoint != f.root+"/oauth/revoke" {
		t.Fatalf("metadata %+v", md)
	}
	d, err := f.client.StartDevice(context.Background(), md.DeviceAuthorizationEndpoint, DeviceRequest{ClientID: ClientID, Scopes: []string{"read", "manage"}, DeviceName: "laptop", ClientVersion: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if !userCode.MatchString(d.UserCode) || d.Interval != 5 || d.ExpiresIn != 600 {
		t.Fatalf("device %+v", d)
	}
	return d
}

func (f *fixture) poll(d *DeviceAuthorization) (*Token, error) {
	return f.client.PollDevice(context.Background(), f.root+"/oauth/token", d, PollOptions{ClientID: ClientID})
}

func TestDeviceFlow(t *testing.T) {
	t.Run("pending until approved", func(t *testing.T) {
		f := newFixture(t)
		f.srv.Site.ApproveAfterPolls(2)
		var secrets []string
		tok, err := f.client.PollDevice(context.Background(), f.root+"/oauth/token", f.start(t), PollOptions{ClientID: ClientID, OnSecret: func(s string) { secrets = append(secrets, s) }})
		if err != nil {
			t.Fatal(err)
		}
		if tok.Scope != "read manage" || tok.ExpiresIn != 3600 || tok.Site.Name != "Fixture Site" || len(secrets) != 2 || secrets[0] != tok.AccessToken {
			t.Fatalf("token %+v", tok)
		}
		if len(f.clock.sleeps) != 3 {
			t.Fatalf("waits %v", f.clock.sleeps)
		}
		if _, err := f.poll(&DeviceAuthorization{DeviceCode: "used", Interval: 5, ExpiresIn: 600}); ErrorCode(err) != ErrInvalidGrant {
			t.Fatalf("unknown code: %v", err)
		}
	})
	t.Run("slow_down adds five seconds up to a minute", func(t *testing.T) {
		f := newFixture(t)
		f.srv.Site.ApproveAfterPolls(0)
		faults := make([]fakesite.Fault, 12)
		for i := range faults {
			faults[i] = fakesite.Fault{Status: 400, OAuthError: ErrSlowDown}
		}
		f.srv.Site.QueueFaults("POST", "/oauth/token", faults...)
		if _, err := f.poll(f.start(t)); err != nil {
			t.Fatal(err)
		}
		s := f.clock.sleeps
		if s[0] != 5*time.Second || s[1] != 10*time.Second || s[2] != 15*time.Second || s[len(s)-1] != 60*time.Second {
			t.Fatalf("waits %v", s)
		}
	})
	t.Run("access_denied", func(t *testing.T) {
		f := newFixture(t)
		d := f.start(t)
		f.srv.Site.DenyDevices()
		if _, err := f.poll(d); ErrorCode(err) != ErrAccessDenied {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("expired_token", func(t *testing.T) {
		f := newFixture(t)
		d := f.start(t)
		d.ExpiresIn = 3600 // the server's clock decides here, not the client's deadline
		f.srv.Site.Advance(11 * time.Minute)
		if _, err := f.poll(d); ErrorCode(err) != ErrExpiredToken {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("the deadline ends the wait", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.poll(f.start(t)); !errors.Is(err, ErrDeadline) {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("429 waits for Retry-After", func(t *testing.T) {
		f := newFixture(t)
		f.srv.Site.ApproveAfterPolls(0)
		f.srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 429, OAuthError: ErrTemporarilyBusy, RetryAfter: "30"})
		if _, err := f.poll(f.start(t)); err != nil {
			t.Fatal(err)
		}
		if s := f.clock.sleeps; len(s) != 2 || s[1] != 30*time.Second {
			t.Fatalf("waits %v", s)
		}
	})
	t.Run("other errors stop", func(t *testing.T) {
		f := newFixture(t)
		f.srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Status: 503, Raw: "busy"})
		var oe *Error
		if _, err := f.poll(f.start(t)); !errors.As(err, &oe) || oe.Status != 503 {
			t.Fatalf("err %v", err)
		}
		f.srv.Site.QueueFaults("POST", "/oauth/token", fakesite.Fault{Drop: true})
		var ne *NetworkError
		if _, err := f.poll(f.start(t)); !errors.As(err, &ne) {
			t.Fatalf("err %v", err)
		}
	})
}

func login(t *testing.T, f *fixture) *Token {
	t.Helper()
	f.srv.Site.ApproveAfterPolls(0)
	tok, err := f.poll(f.start(t))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestRefreshRotationAndReuseGrace(t *testing.T) {
	f := newFixture(t)
	first := login(t, f)
	endpoint := f.root + "/oauth/token"
	ctx := context.Background()

	second, err := f.client.Refresh(ctx, endpoint, ClientID, first.RefreshToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	if second.AccessToken == first.AccessToken || second.RefreshToken == first.RefreshToken || f.srv.Site.RefreshAccepted(first.RefreshToken) {
		t.Fatal("the refresh did not rotate the pair")
	}
	// Within 30 seconds the old refresh token yields another valid pair.
	f.srv.Site.Advance(20 * time.Second)
	third, err := f.client.Refresh(ctx, endpoint, ClientID, first.RefreshToken, nil)
	if err != nil {
		t.Fatalf("reuse within the grace: %v", err)
	}
	if third.AccessToken == second.AccessToken || !f.srv.Site.TokenAccepted(second.AccessToken) || !f.srv.Site.TokenAccepted(third.AccessToken) {
		t.Fatal("the grace did not give another valid pair in the same login")
	}
	// After it, reuse ends the whole login.
	f.srv.Site.Advance(20 * time.Second)
	if _, err := f.client.Refresh(ctx, endpoint, ClientID, first.RefreshToken, nil); ErrorCode(err) != ErrInvalidGrant {
		t.Fatalf("late reuse: %v", err)
	}
	if f.srv.Site.TokenAccepted(third.AccessToken) || f.srv.Site.RefreshAccepted(third.RefreshToken) {
		t.Fatal("late reuse did not end the login")
	}
	for _, r := range f.srv.Site.RequestsFor("POST", "/oauth/token") {
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Fatalf("token request sent %q", r.Header.Get("Content-Type"))
		}
	}
}

func TestRevoke(t *testing.T) {
	f := newFixture(t)
	tok := login(t, f)
	endpoint := f.root + "/oauth/revoke"
	if err := f.client.Revoke(context.Background(), endpoint, ClientID, "sc_rt_unknown"); err != nil {
		t.Fatalf("unknown token: %v", err)
	}
	if !f.srv.Site.TokenAccepted(tok.AccessToken) {
		t.Fatal("revoking an unknown token ended the login")
	}
	if err := f.client.Revoke(context.Background(), endpoint, ClientID, tok.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if f.srv.Site.TokenAccepted(tok.AccessToken) || f.srv.Site.RefreshAccepted(tok.RefreshToken) {
		t.Fatal("revoke did not end the login")
	}
	if _, err := f.client.Refresh(context.Background(), f.root+"/oauth/token", ClientID, tok.RefreshToken, nil); ErrorCode(err) != ErrInvalidGrant {
		t.Fatalf("refresh after revoke: %v", err)
	}
}

func TestSecretsStayOnSafeTransport(t *testing.T) {
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent++
		http.Redirect(w, r, "https://elsewhere.example/token", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	strict := New(Config{})
	if _, err := strict.Refresh(context.Background(), "http://example.com/token", ClientID, "sc_rt_x", nil); !errors.As(err, new(*InsecureError)) {
		t.Fatalf("plain HTTP: %v", err)
	}
	dev := New(Config{IsDevelopmentHost: func(string) bool { return true }})
	var oe *Error
	if _, err := dev.Refresh(context.Background(), srv.URL, ClientID, "sc_rt_x", nil); !errors.As(err, &oe) || oe.Status != http.StatusTemporaryRedirect || sent != 1 {
		t.Fatalf("redirect: %v (sent %d)", err, sent)
	}
}
