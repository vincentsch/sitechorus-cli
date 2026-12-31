package credstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/config"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
	"github.com/vincentsch/sitechorus-cli/internal/oauth"
)

func newStore(t *testing.T) Store {
	dir := filepath.Join(t.TempDir(), "sitechorus")
	return Store{ConfigPath: filepath.Join(dir, "config.yaml"), CredentialsPath: filepath.Join(dir, "credentials.json")}
}

func save(t *testing.T, s Store, profile string, e Entry) {
	t.Helper()
	if err := s.Update(func(_ *config.Config, f *File) error { f.Set(profile, e); return nil }); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, s Store, profile string) Entry {
	t.Helper()
	f, err := s.LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	e, _ := f.Entry(profile)
	return e
}

func TestPermissionsAndAtomicWrites(t *testing.T) {
	s := newStore(t)
	save(t, s, "example-com", Entry{Token: "sc_at_one", RefreshToken: "sc_rt_one"})
	save(t, s, "example-com", Entry{Token: "sc_at_two", RefreshToken: "sc_rt_two"})
	dir := filepath.Dir(s.CredentialsPath)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Fatalf("a temporary file was left behind: %s", e.Name())
		}
	}
	data, err := os.ReadFile(s.CredentialsPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil || raw["version"] != float64(1) {
		t.Fatalf("file %s", data)
	}
	if got := load(t, s, "example-com"); got.Token != "sc_at_two" {
		t.Fatalf("entry %+v", got)
	}
	// rungrad's own store reads the same file.
	cred, err := config.Store{Override: s.ConfigPath}.LoadCredential("example-com")
	if err != nil || cred.Token != "sc_at_two" {
		t.Fatalf("rungrad read %+v %v", cred, err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permissions")
	}
	for path, want := range map[string]os.FileMode{s.CredentialsPath: 0o600, dir: 0o700, s.LockPath(): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s: %v, want %v", path, info.Mode().Perm(), want)
		}
	}
}

func TestUpdateWritesOnlyWhatChanged(t *testing.T) {
	s := newStore(t)
	if err := s.Update(func(cfg *config.Config, _ *File) error {
		cfg.CurrentProfile = "a"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.CredentialsPath); !os.IsNotExist(err) {
		t.Fatal("an unchanged credentials file was written")
	}
	failed := errors.New("no")
	if err := s.Update(func(cfg *config.Config, f *File) error {
		cfg.CurrentProfile = "b"
		f.Set("b", Entry{Token: "x"})
		return failed
	}); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	if cfg, _ := s.LoadConfig(); cfg.CurrentProfile != "a" {
		t.Fatal("a failed change was written")
	}
}

func TestEntryTimes(t *testing.T) {
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	e := Entry{Token: "t", RefreshToken: "r", ExpiresAt: "2026-11-07T10:00:59Z", LoggedInAt: "2026-10-01T00:00:00Z"}
	if !e.ExpiresSoon(now) {
		t.Fatal("a token expiring within a minute does not count as soon")
	}
	e.ExpiresAt = "2026-11-07T10:01:01Z"
	if e.ExpiresSoon(now) {
		t.Fatal("a token with more than a minute left counts as soon")
	}
	if got, _ := e.RefreshExpiresEstimate(); !got.Equal(time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("estimate without renewals %v", got)
	}
	e.RefreshedAt = "2026-11-05T00:00:00Z"
	if got, _ := e.RefreshExpiresEstimate(); !got.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("estimate after a renewal %v", got)
	}
	e.RefreshedAt = "2026-12-25T00:00:00Z"
	if got, _ := e.RefreshExpiresEstimate(); !got.Equal(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("estimate capped at 90 days %v", got)
	}
}

func TestRenewOutcomes(t *testing.T) {
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	expired := Entry{Token: "sc_at_old", RefreshToken: "sc_rt_old", ExpiresAt: "2026-11-07T09:00:00Z", User: &User{ID: 1}}
	for _, tc := range []struct {
		name    string
		err     error
		wantErr error
		kept    bool
	}{
		{"invalid_grant ends the login", &oauth.Error{Code: oauth.ErrInvalidGrant, Status: 400}, ErrLoginEnded, false},
		{"a network error keeps it", &oauth.NetworkError{Host: "x", Err: errors.New("reset")}, nil, true},
		{"a 5xx keeps it", &oauth.Error{Status: 503}, nil, true},
		{"a 429 keeps it", &oauth.Error{Code: oauth.ErrTemporarilyBusy, Status: 429}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			save(t, s, "p", expired)
			calls := 0
			_, err := s.Renew(context.Background(), RenewRequest{Profile: "p", Now: now, Refresh: func(context.Context, string) (*oauth.Token, error) {
				calls++
				return nil, tc.err
			}})
			if calls != 1 || err == nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
				t.Fatalf("calls %d err %v", calls, err)
			}
			got := load(t, s, "p")
			if tc.kept != (got.Token == expired.Token && got.RefreshToken == expired.RefreshToken) {
				t.Fatalf("entry %+v", got)
			}
			if !tc.kept && (got.LoggedIn() || got.User == nil) {
				t.Fatalf("an ended login keeps its tokens or lost its user: %+v", got)
			}
		})
	}

	t.Run("a fresh token is not renewed, a refused one is", func(t *testing.T) {
		s := newStore(t)
		fresh := expired
		fresh.ExpiresAt = "2026-11-07T11:00:00Z"
		save(t, s, "p", fresh)
		calls := 0
		refresh := func(context.Context, string) (*oauth.Token, error) {
			calls++
			return &oauth.Token{AccessToken: fmt.Sprintf("sc_at_%d", calls), RefreshToken: fmt.Sprintf("sc_rt_%d", calls), ExpiresIn: 3600, TokenType: "Bearer"}, nil
		}
		if e, err := s.Renew(context.Background(), RenewRequest{Profile: "p", Now: now, Refresh: refresh}); err != nil || e.Token != fresh.Token || calls != 0 {
			t.Fatalf("fresh: %v %d", err, calls)
		}
		e, err := s.Renew(context.Background(), RenewRequest{Profile: "p", Now: now, Force: true, Rejected: fresh.Token, Refresh: refresh})
		if err != nil || e.Token != "sc_at_1" || e.RefreshToken != "sc_rt_1" || e.ExpiresAt != "2026-11-07T11:00:00Z" || e.RefreshedAt != "2026-11-07T10:00:00Z" {
			t.Fatalf("forced: %+v %v", e, err)
		}
		// Another command already renewed the refused token.
		if e, err := s.Renew(context.Background(), RenewRequest{Profile: "p", Now: now, Force: true, Rejected: fresh.Token, Refresh: refresh}); err != nil || e.Token != "sc_at_1" || calls != 1 {
			t.Fatalf("stale refusal renewed again: %+v %d", e, calls)
		}
	})
}

// TestTwoProfilesKeepEachOther renews one login while another is saved, many
// times over, and checks that neither change is lost.
func TestTwoProfilesKeepEachOther(t *testing.T) {
	s := newStore(t)
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	save(t, s, "a", Entry{Token: "sc_at_a0", RefreshToken: "sc_rt_a0", ExpiresAt: "2026-11-07T11:00:00Z"})
	var n atomic.Int32
	refresh := func(context.Context, string) (*oauth.Token, error) {
		i := n.Add(1)
		time.Sleep(time.Millisecond)
		return &oauth.Token{AccessToken: fmt.Sprintf("sc_at_a%d", i), RefreshToken: fmt.Sprintf("sc_rt_a%d", i), ExpiresIn: 3600, TokenType: "Bearer"}, nil
	}
	const rounds = 25
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			current := load(t, s, "a").Token
			if _, err := s.Renew(context.Background(), RenewRequest{Profile: "a", Now: now, Force: true, Rejected: current, Refresh: refresh}); err != nil {
				t.Error(err)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			err := s.Update(func(cfg *config.Config, f *File) error {
				f.Set("b", Entry{Token: fmt.Sprintf("sc_at_b%d", i)})
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}
	}()
	wg.Wait()
	a, b := load(t, s, "a"), load(t, s, "b")
	if a.Token != fmt.Sprintf("sc_at_a%d", n.Load()) || b.Token != fmt.Sprintf("sc_at_b%d", rounds-1) {
		t.Fatalf("a %+v b %+v after %d refreshes", a, b, n.Load())
	}
}

const (
	helperEnv     = "SITECHORUS_CREDSTORE_HELPER"
	helperDirEnv  = "SITECHORUS_CREDSTORE_DIR"
	helperSiteEnv = "SITECHORUS_CREDSTORE_TOKEN_ENDPOINT"
)

var helperNow = time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)

// TestHelperRenew is the second process in TestParallelRefreshRenewsOnce.
func TestHelperRenew(t *testing.T) {
	if os.Getenv(helperEnv) == "" {
		t.Skip("runs only as a helper process")
	}
	dir := os.Getenv(helperDirEnv)
	s := Store{ConfigPath: filepath.Join(dir, "config.yaml"), CredentialsPath: filepath.Join(dir, "credentials.json")}
	e, err := s.Renew(context.Background(), RenewRequest{Profile: "site", Now: helperNow, Refresh: refresher(os.Getenv(helperSiteEnv))})
	if err != nil {
		fmt.Fprintln(os.Stderr, "renew:", err)
		os.Exit(1)
	}
	fmt.Print(e.Token)
	os.Exit(0)
}

func refresher(endpoint string) func(context.Context, string) (*oauth.Token, error) {
	client := oauth.New(oauth.Config{IsDevelopmentHost: func(string) bool { return true }})
	return func(ctx context.Context, rt string) (*oauth.Token, error) {
		return client.Refresh(ctx, endpoint, oauth.ClientID, rt, nil)
	}
}

// TestParallelRefreshRenewsOnce has goroutines and two other processes renew
// the same expired login at once. The lock makes exactly one of them
// refresh; the others read the renewed login, and nobody is logged out.
func TestParallelRefreshRenewsOnce(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	srv.Site.ApproveAfterPolls(0)
	client := oauth.New(oauth.Config{IsDevelopmentHost: func(string) bool { return true }, Sleep: func(context.Context, time.Duration) error { return nil }})
	root := srv.URL + "/wp-json/sitechorus/v1"
	device, err := client.StartDevice(context.Background(), root+"/oauth/device", oauth.DeviceRequest{ClientID: oauth.ClientID})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := client.PollDevice(context.Background(), root+"/oauth/token", device, oauth.PollOptions{ClientID: oauth.ClientID})
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	save(t, s, "site", Entry{Token: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresAt: "2026-11-07T09:00:00Z"})

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	tokens := make(chan string, 12)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(exe, "-test.run=^TestHelperRenew$")
			cmd.Env = append(os.Environ(), helperEnv+"=1", helperDirEnv+"="+filepath.Dir(s.ConfigPath), helperSiteEnv+"="+root+"/oauth/token")
			out, err := cmd.Output()
			if err != nil {
				t.Errorf("helper process: %v", err)
				return
			}
			tokens <- string(out)
		}()
	}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e, err := s.Renew(context.Background(), RenewRequest{Profile: "site", Now: helperNow, Refresh: refresher(root + "/oauth/token")})
			if err != nil {
				t.Error(err)
				return
			}
			tokens <- e.Token
		}()
	}
	wg.Wait()
	close(tokens)
	final := load(t, s, "site")
	for got := range tokens {
		if got != final.Token {
			t.Errorf("a caller ended with another token than the saved one")
		}
	}
	if n := srv.Site.GrantCount("refresh_token"); n != 1 {
		t.Fatalf("%d refreshes, want 1", n)
	}
	if !srv.Site.TokenAccepted(final.Token) || !srv.Site.RefreshAccepted(final.RefreshToken) {
		t.Fatal("the saved login no longer works on the site")
	}
}
