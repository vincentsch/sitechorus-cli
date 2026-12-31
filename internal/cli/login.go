package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/choose"
	"github.com/vincentsch/rungrad/config"

	"github.com/vincentsch/sitechorus-cli/internal/credstore"
	"github.com/vincentsch/sitechorus-cli/internal/oauth"
	"github.com/vincentsch/sitechorus-cli/internal/sites"
	"github.com/vincentsch/sitechorus-cli/internal/version"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// validScopes are the plugin's scopes, all of which --scope accepts.
var validScopes = []string{"read", "write", "translate", "manage"}

// defaultScopes are what login asks for unless --scope says otherwise:
// everything but manage, which a person asks for on purpose when a task
// needs it (scopeHelp says what manage covers).
var defaultScopes = []string{"read", "write", "translate"}

type siteRef struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

type userRef struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
}

// loginResult is the --json result of login.
type loginResult struct {
	Profile        string   `json:"profile"`
	Site           siteRef  `json:"site"`
	User           userRef  `json:"user"`
	Scopes         []string `json:"scopes"`
	ExpiresAt      *string  `json:"expires_at"`
	EnvTokenActive bool     `json:"env_token_active"`
}

// loginPreview is the --json result of login --dry-run.
type loginPreview struct {
	Action        string   `json:"action"`
	DryRun        bool     `json:"dry_run"`
	Changed       bool     `json:"changed"`
	Profile       string   `json:"profile"`
	SiteURL       string   `json:"site_url"`
	Scopes        []string `json:"scopes"`
	ReplacesLogin bool     `json:"replaces_login"`
}

func loginCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "login [url]",
		Short: "Log in to a site through your browser",
		Long: "Log in to a WordPress site with SiteChorus. sitechorus shows an address and a code; open the address, check the code and approve the login in wp-admin. sitechorus waits for the approval and saves the login, so later commands work without another login.\n\n" +
			"Each login is saved as a site named after its address (example.com becomes example-com); --name picks another name. The first login becomes the current site; --use makes a later one current. Without an address, sitechorus logs in again to the current site.\n\n" +
			"The address carries the code, so it opens the approval with the code filled in; the code is printed on its own line too, for the person to compare, followed by the time until which the code works (about 10 minutes on most sites). They go to standard error, also with --json, so a coding agent can pass them on to its person while the command waits. Without --no-browser and --no-prompt the browser opens by itself.\n\n" +
			"A login asks for read, write and translate. Managing languages and their market details, translation sources, settings, imports and tokens needs manage as well, and so does the export: add --scope read,write,translate,manage.",
		Examples: []string{
			"sitechorus login example.com",
			"sitechorus login example.com --scope read,write,translate,manage",
			"sitechorus login https://example.com --scope read,write --name shop",
			"sitechorus login example.com --no-browser --json",
		},
		Related:     []string{"sitechorus whoami", "sitechorus sites list", "sitechorus logout"},
		OutputModes: machineModes,
		Mutates:     true,
		Args:        cobra.MaximumNArgs(1),
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("name", "", "Name for the saved site (default: from the address, such as example-com)")
			cmd.Flags().String("scope", strings.Join(defaultScopes, ","), "Scopes to ask for, as a comma list of read, write, translate and manage; manage covers languages and their market details, translation sources, settings, imports, the export and tokens")
			cmd.Flags().Bool("use", false, "Make this site the current site")
			cmd.Flags().Bool("no-browser", false, "Do not open the browser; only show the address and code")
			cmd.Flags().Bool("force", false, "Replace an existing login without asking")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			return runLogin(f, cmd, args, d)
		},
	}
}

func parseScopes(raw string) ([]string, error) {
	var out []string
	for _, s := range strings.Split(raw, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if !containsString(validScopes, s) {
			return nil, usageError(fmt.Sprintf("%q is not a scope. Use read, write, translate or manage.", s))
		}
		if !containsString(out, s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, usageError("Give at least one scope: read, write, translate or manage.")
	}
	return out, nil
}

func runLogin(f *rungrad.Factory, cmd *cobra.Command, args []string, d deps) error {
	ctx := cmd.Context()
	store := storeFor(f)
	scopeFlag, _ := cmd.Flags().GetString("scope")
	scopes, err := parseScopes(scopeFlag)
	if err != nil {
		return err
	}
	cfg, err := store.LoadConfig()
	if err != nil {
		return fileError(err)
	}
	creds, err := store.LoadCredentials()
	if err != nil {
		return fileError(err)
	}
	name, _ := cmd.Flags().GetString("name")
	raw := ""
	if len(args) == 1 {
		raw = args[0]
	} else if profile, selected := selectedProfile(f); selected {
		if current, ok := sites.Get(cfg, profile); ok {
			raw = current.URL
			if name == "" {
				name = current.Name
			}
		}
	}
	if raw == "" {
		return usageError("Give the address of the site to log in to, such as `sitechorus login example.com`.")
	}
	siteURL, err := wpapi.NormalizeSiteURL(raw)
	if err != nil {
		return err
	}
	if name == "" {
		name = sites.NameFor(siteURL)
	}
	if err := sites.CheckName(name); err != nil {
		return usageError(err.Error() + ". Choose another with --name.")
	}
	if existing, ok := sites.Get(cfg, name); ok && !strings.EqualFold(existing.URL, siteURL) {
		return &wpapi.Error{
			Message: fmt.Sprintf("The saved site %s is %s, not %s. Choose another name with --name.", name, existing.URL, siteURL),
			Exit:    rungrad.ExitUsage,
			Code:    wpapi.CodeSiteExists,
		}
	}
	entry, _ := creds.Entry(name)
	envActive := false
	if token, ok := inputFrom(f).lookupEnv(envToken); ok && strings.TrimSpace(token) != "" {
		envActive = true
	}

	if f.DryRun() {
		preview := loginPreview{Action: "login", DryRun: true, Changed: true, Profile: name, SiteURL: siteURL, Scopes: scopes, ReplacesLogin: entry.LoggedIn()}
		err := writeResult(f, preview, func(w io.Writer) {
			fmt.Fprintf(w, "Would log in to %s as the saved site %s, asking for %s.\n", siteURL, name, strings.Join(scopes, ", "))
			if preview.ReplacesLogin {
				fmt.Fprintln(w, "This would replace the current login.")
			}
		})
		if err == nil {
			infof(f, "Nothing was changed.")
		}
		return err
	}

	if entry.LoggedIn() {
		if force, _ := cmd.Flags().GetBool("force"); !force {
			if !f.CanPrompt() {
				return &wpapi.Error{
					Message: fmt.Sprintf("You are already logged in to %s (saved as %s). Run again with --force to replace the login.", siteURL, name),
					Exit:    rungrad.ExitUsage,
					Code:    wpapi.CodeLoginExists,
				}
			}
			who := ""
			if entry.User != nil {
				who = " as " + entry.User.DisplayName
			}
			choice, err := chooser(f).Choose(fmt.Sprintf("You are already logged in to %s%s.", siteURL, who), []choose.Option{
				{Label: "Log in again"},
				{Label: "Keep the current login"},
			}, 1)
			if err != nil && !errors.Is(err, choose.ErrCanceled) {
				return err
			}
			if err != nil || choice != 0 {
				infof(f, "Kept the current login to %s.", siteURL)
				return nil
			}
		}
	}

	client := wpapi.New(wpapi.Config{SiteURL: siteURL, UserAgent: "sitechorus/" + version.Version, Transport: d.transport, Sleep: d.sleep})
	disc, err := client.Discover(ctx)
	if err != nil {
		return err
	}
	root := client.Root()
	header := wpapi.AuthHeaderAuthorization
	if !disc.Authentication.AuthorizationHeader {
		header = wpapi.AuthHeaderSiteChorus
		infof(f, "This site's host removes the Authorization header, so sitechorus sends the token in X-SiteChorus-Authorization instead.")
	}

	metaURL := disc.Authentication.OAuthMetadata
	if metaURL == "" {
		metaURL = root.URL("/oauth/metadata", nil)
	}
	oc := oauthClient(d)
	md, err := oc.Metadata(ctx, metaURL)
	if err != nil {
		return loginError(siteURL, err)
	}
	if md.RevocationEndpoint == "" {
		md.RevocationEndpoint = root.URL("/oauth/revoke", nil)
	}
	for _, endpoint := range []string{metaURL, md.DeviceAuthorizationEndpoint, md.TokenEndpoint, md.RevocationEndpoint} {
		if !sites.SameHost(endpoint, root.String()) {
			return &wpapi.Error{
				Message: "The site names a login address on another host, so sitechorus stopped to keep your login safe.",
				Exit:    rungrad.ExitAPI,
				Code:    wpapi.CodeLoginFailed,
			}
		}
	}

	device, err := oc.StartDevice(ctx, md.DeviceAuthorizationEndpoint, oauth.DeviceRequest{
		ClientID: oauth.ClientID, Scopes: scopes, DeviceName: d.deviceName(), ClientVersion: version.Version,
	})
	if err != nil {
		return loginError(siteURL, err)
	}
	f.RegisterSecret(device.DeviceCode)
	// The address and code go to stderr in every output mode: without them
	// nobody can approve the login.
	// The address carries the code when the site sends one, so it opens the
	// approval with the code filled in; the Code line stays for the person
	// to compare.
	open := device.VerificationURIComplete
	if open == "" {
		open = device.VerificationURI
	}
	tell(f, fmt.Sprintf("Approve this login in your browser:\n  %s\n  Code: %s\n", open, device.UserCode))
	// until is when the code stops working, as the login prints it; zero
	// when the site sent no expires_in.
	var until time.Time
	if device.ExpiresIn > 0 {
		now := d.local(d.clock())
		until = codeDeadline(now, device.ExpiresIn)
		tell(f, codeExpiry(now, device.ExpiresIn)+"\n")
	}
	noBrowser, _ := cmd.Flags().GetBool("no-browser")
	if !noBrowser && !f.Flags.NoPrompt {
		if err := f.OpenBrowser(ctx, open); err != nil {
			tell(f, "The browser did not open. Open the address above yourself.\n")
		}
	}
	tok, err := oc.PollDevice(ctx, md.TokenEndpoint, device, oauth.PollOptions{ClientID: oauth.ClientID, OnSecret: f.RegisterSecret})
	if err != nil {
		if codeExpired(err) {
			return expiredCode(until)
		}
		return loginError(siteURL, err)
	}

	site := sites.Site{
		Name: name, URL: siteURL, RESTRoot: root.String(),
		TokenEndpoint: md.TokenEndpoint, RevocationEndpoint: md.RevocationEndpoint, AuthHeader: string(header),
	}
	me, err := checkNewLogin(ctx, d, site, header, root, tok)
	if err != nil {
		_ = oc.Revoke(ctx, md.RevocationEndpoint, oauth.ClientID, tok.RefreshToken)
		return err
	}

	now := d.clock().UTC()
	stamp := now.Format(timeLayout)
	newEntry := credstore.Entry{
		Token:        tok.AccessToken,
		DisplayName:  me.DisplayName,
		ValidatedAt:  stamp,
		RefreshToken: tok.RefreshToken,
		ExpiresAt:    credstore.ExpiryAfter(now, tok.ExpiresIn),
		Scope:        strings.Join(tok.Scopes(), " "),
		ClientID:     oauth.ClientID,
		User:         &credstore.User{ID: me.UserID, DisplayName: me.DisplayName},
		LoggedInAt:   stamp,
	}
	if me.Authentication.Connection != nil {
		newEntry.Connection = *me.Authentication.Connection
	}
	use, _ := cmd.Flags().GetBool("use")
	err = store.Update(func(cfg *config.Config, creds *credstore.File) error {
		sites.Put(cfg, site)
		creds.Set(name, newEntry)
		if cfg.CurrentProfile == "" || use {
			cfg.CurrentProfile = name
		}
		return nil
	})
	if err != nil {
		return storeError(err)
	}

	result := loginResult{
		Profile:        name,
		Site:           siteRef{URL: firstNonEmpty(disc.URL, tok.Site.URL, siteURL), Name: firstNonEmpty(tok.Site.Name, disc.Name)},
		User:           userRef{ID: me.UserID, DisplayName: me.DisplayName},
		Scopes:         tok.Scopes(),
		ExpiresAt:      optional(newEntry.ExpiresAt),
		EnvTokenActive: envActive,
	}
	if err := writeResult(f, result, func(w io.Writer) {
		fmt.Fprintf(w, "Logged in to %s (%s) as %s. Scopes: %s.\n", result.Site.Name, result.Site.URL, result.User.DisplayName, strings.Join(result.Scopes, ", "))
		fmt.Fprintf(w, "Saved as the site %q. Use --site %s when you have several.\n", name, name)
	}); err != nil {
		return err
	}
	if envActive {
		infof(f, "SITECHORUS_TOKEN is set, so sitechorus uses that token instead of this login until you unset it.")
	}
	return nil
}

// codeTime is how a login names the moment its code stops working: the
// hour and minute in the person's time zone, such as 10:42.
const codeTime = "15:04"

// codeDeadline is when a login code stops working: now plus the site's
// expires_in in seconds.
func codeDeadline(now time.Time, expiresIn int) time.Time {
	return now.Add(time.Duration(expiresIn) * time.Second)
}

// codeExpiry says until when a login code works, from the site's
// expires_in in seconds: "The code works until 10:42, about 10 minutes.",
// in the person's time zone. It never starts with "Code:", the line tools
// read the code from.
func codeExpiry(now time.Time, expiresIn int) string {
	minutes := max(int(math.Round(float64(expiresIn)/60)), 1)
	about := "about 1 minute"
	if minutes > 1 {
		about = fmt.Sprintf("about %d minutes", minutes)
	}
	return fmt.Sprintf("The code works until %s, %s.", codeDeadline(now, expiresIn).Format(codeTime), about)
}

// codeExpired reports whether a device login ended because its code ran
// out before anyone approved it: the CLI's own deadline, or the site's
// expired_token.
func codeExpired(err error) bool {
	return errors.Is(err, oauth.ErrDeadline) || oauth.ErrorCode(err) == oauth.ErrExpiredToken
}

// expiredCode is the error of a login whose code ran out before anyone
// approved it. It says when, at the time the login printed, or only that
// the code expired when the site named no time. Its next step has no
// command: whether to log in again is the person's choice, so an agent
// that follows it tells them and waits instead of starting a new login.
func expiredCode(until time.Time) error {
	message := "The code expired before anyone approved the login."
	if !until.IsZero() {
		message = fmt.Sprintf("The code expired at %s before anyone approved the login.", until.Format(codeTime))
	}
	return &wpapi.Error{
		Message: message,
		Exit:    rungrad.ExitAuth,
		Code:    wpapi.CodeLoginExpired,
		Next:    &wpapi.NextStep{Text: "Tell the person that nobody approved the code in time. Start a new login only when they ask for one."},
	}
}

// meAnswer is the part of GET /me the CLI reads.
type meAnswer struct {
	UserID         int64  `json:"user_id"`
	DisplayName    string `json:"display_name"`
	Authentication struct {
		Method    string   `json:"method"`
		Scopes    []string `json:"scopes"`
		ExpiresAt *string  `json:"expires_at"`
		Client    *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"client"`
		Connection *string `json:"connection"`
	} `json:"authentication"`
}

// checkNewLogin asks GET /me with the new access token and checks that the
// site sees a token login of this CLI.
func checkNewLogin(ctx context.Context, d deps, site sites.Site, header wpapi.AuthHeader, root wpapi.Root, tok *oauth.Token) (*meAnswer, error) {
	client := clientFor(d, siteLogin{SiteURL: site.URL, AuthHeader: header}, tok.AccessToken)
	client.SetRoot(root)
	resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: "/me"})
	if err != nil {
		return nil, err
	}
	var me meAnswer
	if err := json.Unmarshal(resp.Body, &me); err != nil || me.Authentication.Method != "token" ||
		me.Authentication.Client == nil || me.Authentication.Client.ID != oauth.ClientID {
		return nil, &wpapi.Error{
			Message: "The site did not confirm the new login, so sitechorus did not save it. Try again.",
			Exit:    rungrad.ExitAPI,
			Code:    wpapi.CodeLoginFailed,
		}
	}
	return &me, nil
}

// loginError explains a failed device login.
func loginError(siteURL string, err error) error {
	var oe *oauth.Error
	var ne *oauth.NetworkError
	var ie *oauth.InsecureError
	switch {
	case codeExpired(err):
		return expiredCode(time.Time{})
	case oauth.ErrorCode(err) == oauth.ErrAccessDenied:
		return &wpapi.Error{Message: "The login was denied in the browser.", Exit: rungrad.ExitForbidden, Code: wpapi.CodeLoginDenied}
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &ie):
		return httpsRequired()
	case errors.As(err, &ne):
		return &wpapi.Error{Message: fmt.Sprintf("Could not reach %s (%s).", siteURL, ne.Reason()), Exit: rungrad.ExitAPI, Code: wpapi.CodeNetworkError, Err: err}
	case errors.As(err, &oe) && oe.Status == http.StatusTooManyRequests:
		return &wpapi.Error{Message: fmt.Sprintf("%s is receiving too many login requests. Wait a moment and try again.", siteURL), Exit: rungrad.ExitRateLimited, Code: oauth.ErrTemporarilyBusy, Status: oe.Status}
	case errors.As(err, &oe) && oe.Status >= 500:
		return &wpapi.Error{Message: fmt.Sprintf("The site had a problem with the login and answered with HTTP %d. Try again later.", oe.Status), Exit: rungrad.ExitAPI, Code: wpapi.CodeLoginFailed, Status: oe.Status}
	case errors.As(err, &oe):
		e := &wpapi.Error{Message: "The site refused the login.", Exit: rungrad.ExitAPI, Code: wpapi.CodeLoginFailed, Status: oe.Status}
		if oe.Description != "" {
			e.Message = "The site refused the login: " + strings.TrimSuffix(oe.Description, ".") + "."
		}
		if oe.Code == "invalid_scope" {
			e.Exit = rungrad.ExitUsage
		}
		if oe.Code != "" {
			e.Details = map[string]any{"error": oe.Code}
		}
		return e
	}
	return err
}

// logoutResult is the --json result of logout, also under --dry-run.
type logoutResult struct {
	Action       string  `json:"action"`
	DryRun       bool    `json:"dry_run"`
	Changed      bool    `json:"changed"`
	Profile      string  `json:"profile"`
	Connection   *string `json:"connection"`
	Revoked      bool    `json:"revoked"`
	RemovedLocal bool    `json:"removed_local"`
}

func logoutCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "logout",
		Short: "Log out of a site",
		Long: "End the login to the selected site on the site itself, then remove its tokens from this computer. The saved site stays, so `sitechorus login` logs in to it again.\n\n" +
			"If the site cannot be reached, nothing is removed. --local removes the login from this computer without asking the site, for sites that are gone. A token in SITECHORUS_TOKEN is not stored, so there is nothing to log out from; unset the variable instead.",
		Examples:       []string{"sitechorus logout", "sitechorus logout --site shop", "sitechorus logout --local --dry-run"},
		Related:        []string{"sitechorus login", "sitechorus sites remove"},
		OutputModes:    machineModes,
		Mutates:        true,
		RequiresAuth:   true,
		AuthResolution: rungrad.AuthResolutionHandler,
		Args:           cobra.NoArgs,
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().Bool("local", false, "Only remove the login from this computer; do not contact the site")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			sel, err := selectSite(inputFrom(f))
			if err != nil {
				return err
			}
			if !sel.Saved || !sel.Entry.LoggedIn() {
				if sel.EnvToken != "" {
					return &wpapi.Error{
						Message: "sitechorus is using the token in SITECHORUS_TOKEN, and there is no saved login to log out from. Unset SITECHORUS_TOKEN to stop using it.",
						Exit:    rungrad.ExitUsage,
						Code:    wpapi.CodeEnvironmentToken,
					}
				}
				return wpapi.NotLoggedInTo(sel.Site.URL)
			}
			f.RegisterSecret(sel.Entry.Token)
			f.RegisterSecret(sel.Entry.RefreshToken)
			local, _ := cmd.Flags().GetBool("local")
			result := logoutResult{Action: "logout", DryRun: f.DryRun(), Changed: true, Profile: sel.Site.Name, Connection: optional(sel.Entry.Connection)}
			if f.DryRun() {
				err := writeResult(f, result, func(w io.Writer) {
					if local {
						fmt.Fprintf(w, "Would remove the login to %s (saved as %s) from this computer, without contacting the site.\n", sel.Site.URL, sel.Site.Name)
					} else {
						fmt.Fprintf(w, "Would end the login to %s on the site%s and remove it from this computer (saved as %s).\n", sel.Site.URL, connectionNote(sel.Entry), sel.Site.Name)
					}
				})
				if err == nil {
					infof(f, "Nothing was changed.")
				}
				return err
			}
			if !local {
				if err := revokeLogin(cmd.Context(), d, sel.Site, sel.Entry); err != nil {
					return logoutError(sel.Site.URL, err, "Run `sitechorus logout --local` to remove the login from this computer only.")
				}
				result.Revoked = true
			}
			if err := storeFor(f).Update(func(_ *config.Config, creds *credstore.File) error {
				creds.Delete(sel.Site.Name)
				return nil
			}); err != nil {
				return storeError(err)
			}
			result.RemovedLocal = true
			err = writeResult(f, result, func(w io.Writer) {
				if local {
					fmt.Fprintf(w, "Removed the login to %s from this computer. The site was not told.\n", sel.Site.URL)
				} else {
					fmt.Fprintf(w, "Logged out of %s.\n", sel.Site.URL)
				}
			})
			if err == nil && sel.EnvToken != "" {
				infof(f, "SITECHORUS_TOKEN is still set, so commands keep using that token.")
			}
			return err
		},
	}
}

func connectionNote(e credstore.Entry) string {
	if e.Connection == "" {
		return ""
	}
	return " (connection " + e.Connection + ")"
}

// revokeLogin ends a stored login's connection on the site. Revoking the
// refresh token ends the whole connection.
func revokeLogin(ctx context.Context, d deps, site sites.Site, entry credstore.Entry) error {
	endpoint := loginEndpoint(site, site.RevocationEndpoint, "/oauth/revoke")
	if endpoint == "" {
		return &oauth.Error{Status: http.StatusBadRequest, Description: "the site's login address is unknown"}
	}
	token := entry.RefreshToken
	if token == "" {
		token = entry.Token
	}
	return oauthClient(d).Revoke(ctx, endpoint, oauth.ClientID, token)
}

// logoutError explains a failed revocation; nothing was removed.
func logoutError(siteURL string, err error, hint string) error {
	var oe *oauth.Error
	var ie *oauth.InsecureError
	e := &wpapi.Error{
		Message: fmt.Sprintf("Could not reach %s to end the login there, so nothing was removed.", siteURL),
		Exit:    rungrad.ExitAPI,
		Code:    wpapi.CodeLogoutFailed,
		Hint:    hint,
		Err:     err,
	}
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &ie):
		return httpsRequired()
	case errors.As(err, &oe):
		e.Status = oe.Status
		if oe.Status == http.StatusTooManyRequests {
			e.Message = fmt.Sprintf("%s is receiving too many login requests, so nothing was removed. Wait a moment and try again.", siteURL)
			e.Exit = rungrad.ExitRateLimited
		} else if oe.Status < 500 {
			e.Message = fmt.Sprintf("%s did not end the login, so nothing was removed.", siteURL)
		}
		if oe.Code != "" {
			e.Details = map[string]any{"error": oe.Code}
		}
	}
	return e
}

const timeLayout = "2006-01-02T15:04:05Z07:00"

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
