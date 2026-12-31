package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/config"

	"github.com/vincentsch/sitechorus-cli/internal/credstore"
	"github.com/vincentsch/sitechorus-cli/internal/oauth"
	"github.com/vincentsch/sitechorus-cli/internal/sites"
	"github.com/vincentsch/sitechorus-cli/internal/version"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// Where a command's credential comes from.
const (
	sourceStored      = "stored"
	sourceEnvironment = "environment"
)

// siteLogin is what a site command needs besides the token.
type siteLogin struct {
	SiteURL    string
	AuthHeader wpapi.AuthHeader
	// Root is the API root saved at login; zero means discover it.
	Root wpapi.Root
	// Profile is the saved site, or "" for a site named only by address.
	Profile string
	Source  string
	// renew renews a stored login after the site refused its token; nil
	// for an environment token, which is never renewed.
	renew func(ctx context.Context, rejected string) (string, error)
}

// selection is the site a command works on and what this computer knows
// about its login. It is read from the files without the lock.
type selection struct {
	Site sites.Site
	// Saved reports whether Site is a saved site.
	Saved bool
	// Entry is the saved login of a saved site; it may hold no token.
	Entry    credstore.Entry
	EnvToken string
}

// HasCredential reports whether a command could authenticate.
func (s selection) HasCredential() bool { return s.EnvToken != "" || s.Entry.LoggedIn() }

// selectionInput is the resolved state a selection is made from.
type selectionInput struct {
	lookupEnv     func(string) (string, bool)
	profile       string
	profileSource config.ProfileSource
	siteURL       config.ResolvedService
	store         credstore.Store
}

func inputFrom(f *rungrad.Factory) selectionInput {
	resolved, _ := f.Resolved()
	lookup := f.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	return selectionInput{
		lookupEnv:     lookup,
		profile:       resolved.Profile,
		profileSource: resolved.ProfileSource,
		siteURL:       resolved.Services["site"],
		store:         storeFor(f),
	}
}

// selectedProfile is the saved site chosen with --site, SITECHORUS_SITE or
// current_profile. rungrad falls back to a profile called "default" when none
// of them is set; that fallback is not a selection, so a saved site that
// happens to be called default is never used without being chosen.
func selectedProfile(f *rungrad.Factory) (string, bool) {
	resolved, _ := f.Resolved()
	if resolved.ProfileSource == config.ProfileDefault {
		return "", false
	}
	return resolved.Profile, true
}

func storeFor(f *rungrad.Factory) credstore.Store {
	return credstore.Store{ConfigPath: f.ConfigPath(), CredentialsPath: f.AuthFilePath()}
}

// selectSite picks the site: --site-url or SITECHORUS_SITE_URL name a site
// by address (its saved login is used when one matches); otherwise --site,
// SITECHORUS_SITE or the current saved site.
func selectSite(in selectionInput) (selection, error) {
	sel := selection{}
	if token, ok := in.lookupEnv(envToken); ok {
		sel.EnvToken = strings.TrimSpace(token)
	}
	cfg, err := in.store.LoadConfig()
	if err != nil {
		return sel, fileError(err)
	}
	creds, err := in.store.LoadCredentials()
	if err != nil {
		return sel, fileError(err)
	}
	byAddress := in.siteURL.Source == config.SourceFlag || in.siteURL.Source == config.SourceEnv
	switch {
	case byAddress && strings.TrimSpace(in.siteURL.Value) != "":
		siteURL, err := wpapi.NormalizeSiteURL(in.siteURL.Value)
		if err != nil {
			return sel, err
		}
		if s, ok := sites.FindByURL(cfg, siteURL); ok {
			sel.Site, sel.Saved = s, true
		} else {
			sel.Site = sites.Site{URL: siteURL}
		}
	default:
		s, ok := sites.Get(cfg, in.profile)
		switch {
		case ok && in.profileSource != config.ProfileDefault:
			sel.Site, sel.Saved = s, true
		case in.profileSource == config.ProfileFlag || in.profileSource == config.ProfileEnv:
			return sel, siteNotFound(in.profile)
		case sel.EnvToken != "":
			// A token without a site; the caller says what is missing.
		case len(cfg.Profiles) == 0:
			return sel, wpapi.NotLoggedIn("")
		default:
			return sel, noSiteSelected()
		}
	}
	if sel.Saved {
		sel.Entry, _ = creds.Entry(sel.Site.Name)
	}
	return sel, nil
}

// resolver is the credential resolver for site commands: SITECHORUS_TOKEN
// as is, then the stored login of the selected site, renewed under the lock
// when its access token expires within a minute.
type resolver struct {
	d   deps
	app *rungrad.App
}

func (r *resolver) ResolveCredential(ac *rungrad.AuthContext) (rungrad.Credential, error) {
	ctx := ac.Context
	if ctx == nil {
		ctx = context.Background()
	}
	f := r.app.Factory()
	return resolveCredential(ctx, r.d, inputFrom(f), f.RegisterSecret)
}

func resolveCredential(ctx context.Context, d deps, in selectionInput, register func(string)) (rungrad.Credential, error) {
	sel, err := selectSite(in)
	if err != nil {
		return rungrad.Credential{}, err
	}
	register(sel.EnvToken)
	register(sel.Entry.Token)
	register(sel.Entry.RefreshToken)
	login := siteLogin{SiteURL: sel.Site.URL, Profile: sel.Site.Name}
	if sel.Saved {
		if header, err := wpapi.ParseAuthHeader(sel.Site.AuthHeader); err == nil {
			login.AuthHeader = header
		}
		if root, err := wpapi.ParseRoot(sel.Site.RESTRoot); err == nil {
			login.Root = root
		}
	}
	if sel.EnvToken != "" {
		if sel.Site.URL == "" {
			return rungrad.Credential{}, wpapi.NotLoggedIn("Set the site's address with --site-url or SITECHORUS_SITE_URL to use the token in SITECHORUS_TOKEN.")
		}
		if setting, ok := in.lookupEnv(envAuthHeader); ok && strings.TrimSpace(setting) != "" {
			header, err := wpapi.ParseAuthHeader(setting)
			if err != nil {
				return rungrad.Credential{}, err
			}
			login.AuthHeader = header
		}
		login.Source = sourceEnvironment
		return rungrad.Credential{Token: sel.EnvToken, Profile: sel.Site.Name, Source: sourceEnvironment, Extra: login}, nil
	}
	if !sel.Entry.LoggedIn() {
		return rungrad.Credential{}, wpapi.NotLoggedInTo(sel.Site.URL)
	}
	renew := renewer(d, in.store, sel.Site, register)
	entry := sel.Entry
	if entry.ExpiresSoon(d.clock()) {
		if entry, err = renew(ctx, false, ""); err != nil {
			return rungrad.Credential{}, err
		}
	}
	login.Source = sourceStored
	login.renew = func(ctx context.Context, rejected string) (string, error) {
		e, err := renew(ctx, true, rejected)
		return e.Token, err
	}
	return rungrad.Credential{Token: entry.Token, Profile: sel.Site.Name, Source: sourceStored, Display: entry.DisplayName, Extra: login}, nil
}

// renewer returns the function that renews the stored login of site under
// the lock, registering the new tokens for redaction.
func renewer(d deps, store credstore.Store, site sites.Site, register func(string)) func(ctx context.Context, force bool, rejected string) (credstore.Entry, error) {
	return func(ctx context.Context, force bool, rejected string) (credstore.Entry, error) {
		client := oauthClient(d)
		endpoint := loginEndpoint(site, site.TokenEndpoint, "/oauth/token")
		entry, err := store.Renew(ctx, credstore.RenewRequest{
			Profile:  site.Name,
			Force:    force,
			Rejected: rejected,
			Now:      d.clock(),
			Refresh: func(ctx context.Context, refreshToken string) (*oauth.Token, error) {
				if endpoint == "" {
					return nil, &oauth.Error{Code: oauth.ErrInvalidGrant, Status: http.StatusBadRequest}
				}
				return client.Refresh(ctx, endpoint, oauth.ClientID, refreshToken, register)
			},
		})
		if err != nil {
			return credstore.Entry{}, renewalError(site.URL, err)
		}
		register(entry.Token)
		register(entry.RefreshToken)
		return entry, nil
	}
}

// loginEndpoint is the saved endpoint, or the route under the saved API
// root for sites saved without one.
func loginEndpoint(site sites.Site, saved, route string) string {
	if saved != "" {
		return saved
	}
	root, err := wpapi.ParseRoot(site.RESTRoot)
	if err != nil {
		return ""
	}
	return root.URL(route, nil)
}

func oauthClient(d deps) *oauth.Client {
	return oauth.New(oauth.Config{
		UserAgent:         "sitechorus/" + version.Version,
		Transport:         d.transport,
		Sleep:             d.sleep,
		Now:               d.clock,
		IsDevelopmentHost: wpapi.IsDevelopmentHost,
	})
}

// siteClient returns a client for the logged-in site, with the saved API
// root or a discovered one. The discovery document is returned when the
// root had to be discovered.
func siteClient(f *rungrad.Factory, cmd *cobra.Command, d deps) (*wpapi.Client, *wpapi.Discovery, error) {
	cred := f.Credential()
	login, ok := cred.Extra.(siteLogin)
	if !ok || cred.Token == "" {
		return nil, nil, wpapi.NotLoggedIn("")
	}
	client := clientFor(d, login, cred.Token)
	if !login.Root.IsZero() {
		client.SetRoot(login.Root)
		return client, nil, nil
	}
	disc, err := client.Discover(cmd.Context())
	if err != nil {
		return nil, nil, err
	}
	return client, disc, nil
}

func clientFor(d deps, login siteLogin, token string) *wpapi.Client {
	return wpapi.New(wpapi.Config{
		SiteURL:    login.SiteURL,
		Token:      token,
		AuthHeader: login.AuthHeader,
		UserAgent:  "sitechorus/" + version.Version,
		Transport:  d.transport,
		Sleep:      d.sleep,
		Renew:      login.renew,

		Timeout:         d.timeout,
		EstimateTimeout: d.estimateTimeout,
	})
}

// renewalError explains a failed renewal. An ended login exits 3, a busy
// site 6, and everything else 2 with the login kept.
func renewalError(siteURL string, err error) error {
	var oe *oauth.Error
	var ne *oauth.NetworkError
	var ie *oauth.InsecureError
	switch {
	case errors.Is(err, credstore.ErrLoginEnded):
		return &wpapi.Error{
			Message: fmt.Sprintf("Your login to %s has ended. Run `sitechorus login %s`.", siteURL, siteURL),
			Exit:    rungrad.ExitAuth,
			Code:    wpapi.CodeLoginEnded,
			Next:    wpapi.LoginStep(siteURL),
		}
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &ie):
		return httpsRequired()
	case errors.As(err, &oe) && oe.Status == http.StatusTooManyRequests:
		return &wpapi.Error{
			Message: fmt.Sprintf("%s is receiving too many login requests. Wait a moment and try again.", siteURL),
			Exit:    rungrad.ExitRateLimited,
			Code:    oauth.ErrTemporarilyBusy,
			Status:  oe.Status,
		}
	case errors.As(err, &oe):
		e := &wpapi.Error{
			Message: fmt.Sprintf("Could not reach %s to renew your login. Try again.", siteURL),
			Exit:    rungrad.ExitAPI,
			Code:    wpapi.CodeRenewalFailed,
			Status:  oe.Status,
		}
		if oe.Code != "" {
			e.Details = map[string]any{"error": oe.Code}
		}
		return e
	case errors.As(err, &ne):
		return &wpapi.Error{
			Message: fmt.Sprintf("Could not reach %s to renew your login. Try again.", siteURL),
			Exit:    rungrad.ExitAPI,
			Code:    wpapi.CodeRenewalFailed,
			Err:     err,
		}
	}
	return storeError(err)
}

// storeError explains a problem with the saved files or the lock.
func storeError(err error) error {
	if errors.Is(err, credstore.ErrBusy) {
		return &wpapi.Error{
			Message: "Another sitechorus command is busy with the saved logins. Try again in a moment.",
			Exit:    rungrad.ExitAPI,
			Code:    wpapi.CodeBusy,
		}
	}
	return fileError(err)
}

func fileError(err error) error {
	var fe *credstore.FileError
	if errors.As(err, &fe) {
		return &wpapi.Error{
			Message: fmt.Sprintf("sitechorus could not use %s: %v", fe.Path, fe.Err),
			Exit:    rungrad.ExitUsage,
			Code:    wpapi.CodeFileError,
			Err:     err,
		}
	}
	return err
}

func siteNotFound(name string) error {
	return &wpapi.Error{
		Message: fmt.Sprintf("There is no saved site called %q.", name),
		Exit:    rungrad.ExitNotFound,
		Code:    wpapi.CodeSiteNotFound,
		Hint:    "Run `sitechorus sites list` to see your saved sites.",
	}
}

func noSiteSelected() error {
	return &wpapi.Error{
		Message: "No site is selected. Run `sitechorus sites use <name>` or `sitechorus login <url>`.",
		Exit:    rungrad.ExitAuth,
		Code:    wpapi.CodeNoSiteSelected,
		Next:    &wpapi.NextStep{Text: "Choose one of the saved sites.", CLI: "sitechorus sites list"},
	}
}

func httpsRequired() error {
	return &wpapi.Error{
		Message: "This site's login address uses plain HTTP, so sitechorus sent nothing.",
		Exit:    rungrad.ExitForbidden,
		Code:    wpapi.CodeHTTPSRequired,
		Hint:    "This site only accepts tokens over HTTPS.",
	}
}
