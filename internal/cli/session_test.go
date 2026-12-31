package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vincentsch/rungrad/config"
	"github.com/vincentsch/rungrad/testutil"
	"gopkg.in/yaml.v3"

	"github.com/vincentsch/sitechorus-cli/internal/credstore"
	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
	"github.com/vincentsch/sitechorus-cli/internal/sites"
)

// testStart is the fixed time sessions start at.
var testStart = time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)

// clock is a fake clock shared by the CLI and the fake site. Sleeping moves
// it on, so polling and expiry run instantly.
type clock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func newClock() *clock { return &clock{now: testStart} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.sleeps = append(c.sleeps, d)
	return nil
}

func (c *clock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

// session runs several commands against one config directory, like a
// person working in one terminal.
type session struct {
	t      *testing.T
	dir    string
	clock  *clock
	env    env
	opened []string
	mu     sync.Mutex
}

func newSession(t *testing.T) *session {
	return &session{t: t, dir: t.TempDir(), clock: newClock(), env: env{}}
}

// startFake starts a fake site on the session's clock that approves each
// login after one pending poll.
func (s *session) startFake(opts fakesite.Options) *fakesite.Server {
	opts.Now = s.clock.Now
	srv := fakesite.Start(s.t, opts)
	srv.Site.ApproveAfterPolls(1)
	srv.Mount(fakesite.MountPlain).ApproveAfterPolls(1)
	return srv
}

func (s *session) app() *testutil.Options {
	return &testutil.Options{
		LookupEnv:     func(k string) (string, bool) { v, ok := s.env[k]; return v, ok },
		UserConfigDir: func() (string, error) { return s.dir, nil },
		TerminalSet:   true,
		BrowserOpener: func(_ context.Context, url string) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.opened = append(s.opened, url)
			return nil
		},
	}
}

func (s *session) run(args ...string) testutil.Result {
	s.t.Helper()
	return s.runIn("", args...)
}

func (s *session) runIn(stdin string, args ...string) testutil.Result {
	s.t.Helper()
	return s.prepare(stdin)(args...)
}

// prepare builds the app for one run. rungrad.New sets a process-wide cobra
// switch, so parallel runs must build their apps before they start.
func (s *session) prepare(stdin string) func(args ...string) testutil.Result {
	opts := s.app()
	opts.Stdin = strings.NewReader(stdin)
	// Answers on stdin stand for a person at a terminal.
	opts.Terminal = stdin != ""
	app := newApp(deps{
		sleep:    s.clock.Sleep,
		now:      s.clock.Now,
		zone:     testZone,
		hostname: func() (string, error) { return "test-host", nil },
		build: func() buildInfo {
			return buildInfo{Version: "dev", Commit: "abc1234", Go: "go1.27.2", OS: "linux", Arch: "amd64"}
		},
	})
	return func(args ...string) testutil.Result { return runApp(app, *opts, args...) }
}

// must runs a command that has to succeed.
func (s *session) must(args ...string) testutil.Result {
	s.t.Helper()
	res := s.run(args...)
	if res.Exit != 0 {
		s.t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, res.Exit, res.Stdout, res.Stderr)
	}
	return res
}

// login logs in to siteURL and fails the test if that does not work.
func (s *session) login(siteURL string, args ...string) testutil.Result {
	s.t.Helper()
	return s.must(append([]string{"login", siteURL, "--no-browser"}, args...)...)
}

func (s *session) configPath() string { return filepath.Join(s.dir, "sitechorus", "config.yaml") }

func (s *session) credentialsPath() string {
	return filepath.Join(s.dir, "sitechorus", "credentials.json")
}

func (s *session) store() credstore.Store {
	return credstore.Store{ConfigPath: s.configPath(), CredentialsPath: s.credentialsPath()}
}

func (s *session) config() config.Config {
	s.t.Helper()
	cfg, err := s.store().LoadConfig()
	if err != nil {
		s.t.Fatal(err)
	}
	return cfg
}

func (s *session) entry(profile string) credstore.Entry {
	s.t.Helper()
	creds, err := s.store().LoadCredentials()
	if err != nil {
		s.t.Fatal(err)
	}
	e, _ := creds.Entry(profile)
	return e
}

func (s *session) rawCredentials() string {
	s.t.Helper()
	data, err := os.ReadFile(s.credentialsPath())
	if err != nil && !os.IsNotExist(err) {
		s.t.Fatal(err)
	}
	return string(data)
}

// setEntry changes a saved login directly, as another program could.
func (s *session) setEntry(profile string, change func(*credstore.Entry)) {
	s.t.Helper()
	err := s.store().Update(func(_ *config.Config, f *credstore.File) error {
		e, _ := f.Entry(profile)
		change(&e)
		f.Set(profile, e)
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
}

func nameOf(siteURL string) string { return sites.NameFor(siteURL) }

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	v, ok := assertOneJSONValue(t, s).(map[string]any)
	if !ok {
		t.Fatalf("not an object: %s", s)
	}
	return v
}

func yamlOf(t *testing.T, cfg config.Config) string {
	t.Helper()
	b, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
