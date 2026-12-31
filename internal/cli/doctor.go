package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/version"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// Check outcomes.
const (
	checkPass = "pass"
	checkWarn = "warn"
	checkFail = "fail"
	checkSkip = "skip"
)

// htaccessFix is the line that makes Apache pass the Authorization header
// on to PHP.
const htaccessFix = `SetEnvIf Authorization "(.*)" HTTP_AUTHORIZATION=$1`

type doctorCheck struct {
	ID      string  `json:"id"`
	Status  string  `json:"status"`
	Message string  `json:"message"`
	Fix     *string `json:"fix"`
	// login marks a check whose failure means there is no usable login.
	login bool
}

type doctorReport struct {
	Site   *string       `json:"site"`
	OK     bool          `json:"ok"`
	Checks []doctorCheck `json:"checks"`
}

func doctorCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "doctor",
		Short: "Check the site and the login, and explain how to fix problems",
		Long: "Check that the site answers, that SiteChorus is active with an API version this sitechorus knows, which permalink style the site uses, that the Authorization header reaches WordPress (tested live on every run), that the site uses HTTPS or is a development host, and that the login is there, not expired, renewable and which scopes it has.\n\n" +
			"Each check passes, warns, fails or is skipped, with a plain fix for problems. doctor runs its own checks instead of the normal login, so it also explains a missing or broken login, and it never renews one. It exits 0 when nothing failed (warnings included), 3 when there is no usable login and 2 when another check failed.",
		Examples:       []string{"sitechorus doctor", "sitechorus doctor --site shop --json"},
		Related:        []string{"sitechorus auth status", "sitechorus whoami", "sitechorus login"},
		OutputModes:    machineModes,
		RequiresAuth:   true,
		AuthResolution: rungrad.AuthResolutionHandler,
		Args:           cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			sel, err := selectSite(inputFrom(f))
			if err != nil {
				return err
			}
			if sel.Site.URL == "" {
				return wpapi.NotLoggedIn("Set the site's address with --site-url or SITECHORUS_SITE_URL to use the token in SITECHORUS_TOKEN.")
			}
			f.RegisterSecret(sel.EnvToken)
			f.RegisterSecret(sel.Entry.Token)
			f.RegisterSecret(sel.Entry.RefreshToken)
			report := runChecks(cmd.Context(), d, sel)
			if err := writeResult(f, report, func(w io.Writer) { writeReport(w, report) }); err != nil {
				return err
			}
			return doctorExit(report, sel.Site.URL)
		},
	}
}

func runChecks(ctx context.Context, d deps, sel selection) doctorReport {
	site := sel.Site.URL
	report := doctorReport{Site: optional(site)}
	add := func(c doctorCheck) { report.Checks = append(report.Checks, c) }
	fix := func(s string) *string { return &s }
	now := d.clock()

	client := wpapi.New(wpapi.Config{SiteURL: site, UserAgent: "sitechorus/" + version.Version, Transport: d.transport, Sleep: d.sleep})
	disc, derr := client.Discover(ctx)
	var de *wpapi.Error
	errors.As(derr, &de)
	reachable := derr == nil || (de != nil && (de.Code == wpapi.CodeSiteChorusNotFound || de.Code == wpapi.CodeUnsupportedAPIVersion))
	active := derr == nil

	if reachable {
		add(doctorCheck{ID: "site", Status: checkPass, Message: site + " answered."})
	} else {
		add(doctorCheck{ID: "site", Status: checkFail, Message: errorMessage(derr), Fix: fix("Check the address and your connection, and that the site is up.")})
	}
	switch {
	case active:
		add(doctorCheck{ID: "sitechorus", Status: checkPass, Message: fmt.Sprintf("SiteChorus %s is active, with API version %d.", disc.PluginVersion, disc.API.Version)})
	case !reachable:
		add(doctorCheck{ID: "sitechorus", Status: checkSkip, Message: "Not checked, because the site did not answer."})
	default:
		hint := de.Hint
		if hint == "" {
			hint = "Install and activate the SiteChorus plugin."
		}
		add(doctorCheck{ID: "sitechorus", Status: checkFail, Message: de.Message, Fix: fix(hint)})
	}
	switch {
	case !active:
		add(doctorCheck{ID: "permalinks", Status: checkSkip, Message: "Not checked, because the SiteChorus API was not found."})
	case disc.Permalinks == "plain":
		add(doctorCheck{ID: "permalinks", Status: checkPass, Message: "The site uses plain permalinks. sitechorus reaches the API through ?rest_route=, which works."})
	default:
		add(doctorCheck{ID: "permalinks", Status: checkPass, Message: "The site uses pretty permalinks."})
	}

	// The token the live checks use: never renewed here, so an expired
	// stored access token is not sent.
	token, header := sel.EnvToken, wpapi.AuthHeaderAuthorization
	if token == "" && sel.Entry.LoggedIn() && !expired(sel.Entry.ExpiresAt, now) {
		token = sel.Entry.Token
	}
	if h, err := wpapi.ParseAuthHeader(sel.Site.AuthHeader); err == nil {
		header = h
	}
	me := func(h wpapi.AuthHeader) (*meAnswer, error) {
		c := wpapi.New(wpapi.Config{SiteURL: site, Token: token, AuthHeader: h, UserAgent: "sitechorus/" + version.Version, Transport: d.transport, Sleep: d.sleep})
		c.SetRoot(client.Root())
		resp, err := c.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: "/me"})
		if err != nil {
			return nil, err
		}
		var m meAnswer
		if json.Unmarshal(resp.Body, &m) != nil {
			return nil, &wpapi.Error{Message: "The site's answer about the login has an unexpected shape.", Exit: rungrad.ExitAPI}
		}
		return &m, nil
	}

	var liveMe *meAnswer
	var liveErr error
	switch {
	case !active:
		add(doctorCheck{ID: "authorization_header", Status: checkSkip, Message: "Not checked, because the SiteChorus API was not found."})
	case disc.Authentication.AuthorizationHeader:
		add(doctorCheck{ID: "authorization_header", Status: checkPass, Message: "The Authorization header reaches WordPress."})
	default:
		header = wpapi.AuthHeaderSiteChorus
		htaccess := fix("To let the header through on Apache, add this line to the site's .htaccess: " + htaccessFix)
		switch {
		case token == "":
			add(doctorCheck{ID: "authorization_header", Status: checkWarn, Message: "The host removes the Authorization header before WordPress sees it. Without a login, sitechorus could not test its fallback header X-SiteChorus-Authorization.", Fix: htaccess})
		default:
			liveMe, liveErr = me(wpapi.AuthHeaderSiteChorus)
			var le *wpapi.Error
			switch {
			case liveErr == nil:
				add(doctorCheck{ID: "authorization_header", Status: checkWarn, Message: "The host removes the Authorization header before WordPress sees it. sitechorus sends the token in X-SiteChorus-Authorization instead, which works.", Fix: htaccess})
			case errors.As(liveErr, &le) && le.Status == http.StatusUnauthorized:
				add(doctorCheck{ID: "authorization_header", Status: checkWarn, Message: "The host removes the Authorization header before WordPress sees it. The fallback header X-SiteChorus-Authorization could not be confirmed, because the site refused the login.", Fix: htaccess})
			default:
				add(doctorCheck{ID: "authorization_header", Status: checkFail, Message: "The host removes the Authorization header, and the fallback header X-SiteChorus-Authorization did not work either: " + errorMessage(liveErr), Fix: htaccess})
			}
		}
	}

	if u, err := url.Parse(site); err == nil && u.Scheme == "https" {
		add(doctorCheck{ID: "https", Status: checkPass, Message: "The site uses HTTPS."})
	} else if err == nil && wpapi.IsDevelopmentHost(u.Host) {
		add(doctorCheck{ID: "https", Status: checkPass, Message: "The site uses plain HTTP, which SiteChorus allows on a development host."})
	} else {
		add(doctorCheck{ID: "https", Status: checkFail, Message: "The site uses plain HTTP. SiteChorus only accepts tokens over HTTPS.", Fix: fix("Use the site's https:// address, and log in with it: sitechorus login " + strings.Replace(site, "http://", "https://", 1))})
	}

	loginFix := fix("Run `sitechorus login " + site + "`.")
	switch {
	case sel.EnvToken != "":
		add(doctorCheck{ID: "login", Status: checkPass, Message: "sitechorus uses the token in SITECHORUS_TOKEN."})
		add(doctorCheck{ID: "login_expiry", Status: checkSkip, Message: "sitechorus does not know when the token in SITECHORUS_TOKEN expires.", login: true})
		add(doctorCheck{ID: "login_renewal", Status: checkSkip, Message: "Tokens in SITECHORUS_TOKEN are not renewed.", login: true})
	case sel.Entry.LoggedIn():
		add(doctorCheck{ID: "login", Status: checkPass, Message: "There is a saved login (" + sel.Site.Name + ").", login: true})
		switch {
		case sel.Entry.ExpiresAt == "":
			add(doctorCheck{ID: "login_expiry", Status: checkSkip, Message: "The saved login does not say when its access token expires.", login: true})
		case expired(sel.Entry.ExpiresAt, now):
			add(doctorCheck{ID: "login_expiry", Status: checkPass, Message: "The access token expired at " + sel.Entry.ExpiresAt + ". It is renewed by itself on the next command.", login: true})
		default:
			add(doctorCheck{ID: "login_expiry", Status: checkPass, Message: "The access token expires at " + sel.Entry.ExpiresAt + ".", login: true})
		}
		if until, ok := sel.Entry.RefreshExpiresEstimate(); !ok {
			add(doctorCheck{ID: "login_renewal", Status: checkFail, Message: "The saved login cannot be renewed.", Fix: loginFix, login: true})
		} else if !now.Before(until) {
			add(doctorCheck{ID: "login_renewal", Status: checkFail, Message: "The login has probably run out (about " + until.UTC().Format(time.RFC3339) + ").", Fix: loginFix, login: true})
		} else {
			add(doctorCheck{ID: "login_renewal", Status: checkPass, Message: "The login can be renewed until about " + until.UTC().Format(time.RFC3339) + ", and longer when it is used.", login: true})
		}
	default:
		add(doctorCheck{ID: "login", Status: checkFail, Message: "You are not logged in to " + site + ".", Fix: loginFix, login: true})
		add(doctorCheck{ID: "login_expiry", Status: checkSkip, Message: "Not checked, because there is no login.", login: true})
		add(doctorCheck{ID: "login_renewal", Status: checkSkip, Message: "Not checked, because there is no login.", login: true})
	}

	switch {
	case !active:
		add(doctorCheck{ID: "scopes", Status: checkSkip, Message: "Not checked, because the SiteChorus API was not found.", login: true})
	case token == "" && sel.Entry.LoggedIn():
		add(doctorCheck{ID: "scopes", Status: checkPass, Message: "Scopes of the saved login: " + scopeList(strings.Fields(sel.Entry.Scope)) + ".", login: true})
	case token == "":
		add(doctorCheck{ID: "scopes", Status: checkSkip, Message: "Not checked, because there is no login.", login: true})
	default:
		if liveMe == nil && liveErr == nil {
			liveMe, liveErr = me(header)
		}
		var le *wpapi.Error
		switch {
		case liveErr == nil:
			add(doctorCheck{ID: "scopes", Status: checkPass, Message: "The site accepts the login. Scopes: " + scopeList(liveMe.Authentication.Scopes) + ".", login: true})
		case errors.As(liveErr, &le) && le.Exit == rungrad.ExitAuth:
			add(doctorCheck{ID: "scopes", Status: checkFail, Message: "The site no longer accepts this login.", Fix: loginFix, login: true})
		default:
			add(doctorCheck{ID: "scopes", Status: checkFail, Message: "The login could not be checked: " + errorMessage(liveErr), login: false})
		}
	}
	report.OK = true
	for _, c := range report.Checks {
		if c.Status == checkFail {
			report.OK = false
		}
	}
	return report
}

func expired(at string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, at)
	return err == nil && !now.Before(t)
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// checkLabels name the checks in human output.
var checkLabels = map[string]string{
	"site":                 "Site",
	"sitechorus":           "SiteChorus",
	"permalinks":           "Permalinks",
	"authorization_header": "Authorization header",
	"https":                "HTTPS",
	"login":                "Login",
	"login_expiry":         "Access token",
	"login_renewal":        "Renewal",
	"scopes":               "Scopes",
}

func writeReport(w io.Writer, r doctorReport) {
	if r.Site != nil {
		fmt.Fprintf(w, "Site: %s\n", *r.Site)
	}
	for _, c := range r.Checks {
		fmt.Fprintf(w, "%-4s  %s: %s\n", c.Status, checkLabels[c.ID], c.Message)
		if c.Fix != nil && c.Status != checkPass {
			fmt.Fprintf(w, "      Fix: %s\n", *c.Fix)
		}
	}
}

// doctorExit is 3 when a login check failed, 2 when another check failed,
// and nil otherwise.
func doctorExit(r doctorReport, site string) error {
	loginFailed, otherFailed := false, false
	for _, c := range r.Checks {
		if c.Status != checkFail {
			continue
		}
		if c.login {
			loginFailed = true
		} else {
			otherFailed = true
		}
	}
	switch {
	case loginFailed:
		return &wpapi.Error{
			Message: "There is no usable login for " + site + ".",
			Exit:    rungrad.ExitAuth,
			Code:    wpapi.CodeNotLoggedIn,
			Next:    wpapi.LoginStep(site),
		}
	case otherFailed:
		return &wpapi.Error{Message: "Some checks failed.", Exit: rungrad.ExitAPI, Code: wpapi.CodeChecksFailed}
	}
	return nil
}
