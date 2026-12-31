// Package cli defines the sitechorus commands on rungrad.
package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"time"

	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/version"
)

// Environment variables beyond rungrad's own.
const (
	envToken      = "SITECHORUS_TOKEN"
	envAuthHeader = "SITECHORUS_AUTH_HEADER"
)

// deps are the parts tests replace: the HTTP transport, the waits between
// retries and polls, the client's time limits, the clock and its time
// zone, the computer's name, Ctrl-C while waiting for a run, and whether
// stderr is a terminal.
type deps struct {
	transport http.RoundTripper
	sleep     func(context.Context, time.Duration) error
	build     func() buildInfo
	now       func() time.Time
	zone      *time.Location
	hostname  func() (string, error)
	interrupt func(context.Context) (context.Context, context.CancelFunc)
	terminal  func(io.Writer) bool
	// timeout and estimateTimeout replace the client's limits of 30
	// seconds per request and 5 minutes per estimate when set.
	timeout, estimateTimeout time.Duration
}

func (d deps) clock() time.Time {
	if d.now != nil {
		return d.now()
	}
	return time.Now()
}

// local is t in the person's time zone.
func (d deps) local(t time.Time) time.Time {
	if d.zone != nil {
		return t.In(d.zone)
	}
	return t.Local()
}

func (d deps) deviceName() string {
	name, err := os.Hostname()
	if d.hostname != nil {
		name, err = d.hostname()
	}
	if err != nil || name == "" {
		return "sitechorus"
	}
	return name
}

// New builds the sitechorus command tree.
func New() *rungrad.App { return newApp(deps{}) }

func newApp(d deps) *rungrad.App {
	creds := &resolver{d: d}
	app := rungrad.New(rungrad.AppConfig{
		Name:           "sitechorus",
		Short:          "Control SiteChorus multilingual WordPress sites from the terminal",
		Long:           "sitechorus controls SiteChorus, the multilingual plugin for WordPress, from the terminal. It works with any number of sites, gives people readable output and gives scripts and coding agents stable JSON with --json.",
		Version:        version.Version,
		EnvVar:         envToken,
		AdvancedOutput: true,
		ErrorPolicy:    &rungrad.ErrorPolicy{Classify: classifyError, Render: renderError},
		Auth:           creds,
		Resolution: &rungrad.ResolutionConfig{
			Profile:        true,
			ProfileEnvVar:  "SITECHORUS_SITE",
			AuthFile:       true,
			AuthFileEnvVar: "SITECHORUS_AUTH_FILE",
			ConfigEnvVar:   "SITECHORUS_CONFIG",
			Services: []rungrad.Service{{
				Name:      "site",
				Flag:      "site-url",
				EnvVar:    "SITECHORUS_SITE_URL",
				ConfigKey: "base_url",
				Usage:     "Address of the WordPress site, such as https://example.com",
			}},
		},
		Surface: rungrad.SurfaceConfig{
			GlobalFlags: rungrad.GlobalFlagSurface{
				Mode: rungrad.SurfaceHostOwned,
				Bindings: rungrad.GlobalFlagBindings{
					JSON:        rungrad.GlobalFlagBinding{Name: "json"},
					DryRun:      rungrad.GlobalFlagBinding{Name: "dry-run", Usage: "Show what a change would do without changing anything"},
					NoPrompt:    rungrad.GlobalFlagBinding{Name: "no-prompt"},
					Quiet:       rungrad.GlobalFlagBinding{Name: "quiet"},
					Config:      rungrad.GlobalFlagBinding{Name: "config"},
					Profile:     rungrad.GlobalFlagBinding{Name: "site", Usage: "Saved site to use (default: the current site)"},
					AuthFile:    rungrad.GlobalFlagBinding{Name: "auth-file"},
					Plain:       rungrad.GlobalFlagBinding{Name: "plain"},
					JQ:          rungrad.GlobalFlagBinding{Name: "jq"},
					Template:    rungrad.GlobalFlagBinding{Name: "template"},
					IncludeMeta: rungrad.GlobalFlagBinding{Name: "include-meta"},
					NoColor:     rungrad.GlobalFlagBinding{Name: "no-color"},
					NoANSI:      rungrad.GlobalFlagBinding{Name: "no-ansi"},
					NoPager:     rungrad.GlobalFlagBinding{Name: "no-pager"},
					Services:    map[string]rungrad.GlobalFlagBinding{"site": {Name: "site-url"}},
				},
			},
		},
	})
	creds.app = app
	app.AddCommand(
		loginCommand(d),
		logoutCommand(d),
		whoamiCommand(d),
		authCommand(d),
		sitesCommand(d),
		doctorCommand(d),
		editionsCommand(d),
		statusCommand(d),
		guideCommand(d),
		coverageCommand(d),
		contentCommand(d),
		translationsCommand(d),
		segmentsCommand(d),
		diffCommand(d),
		withIdempotencyKey(syncCommand(d)),
		withIdempotencyKey(markUpToDateCommand(d)),
		conflictsCommand(d),
		withIdempotencyKey(translateCommand(d)),
		jobsCommand(d),
		sourcesCommand(d),
		stringsCommand(d),
		menusCommand(d),
		siteTextsCommand(d),
		switcherCommand(d),
		equivalentsCommand(d),
		marketPagesCommand(d),
		setRoleCommand(d),
		settingsCommand(d),
		seoCommand(d),
		mediaCommand(d),
		importCommand(d),
		exportCommand(d),
		activityCommand(d),
		apiCommand(d),
		mcpCommand(d),
		updateCommand(d),
		versionCommand(d),
	)
	strictUsage(app.Root())
	return app
}
