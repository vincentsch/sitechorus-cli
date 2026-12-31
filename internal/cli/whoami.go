package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

func whoamiCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "whoami",
		Short: "Show who you are logged in as",
		Long: "Ask the site who the current login belongs to: the site, the WordPress user, the scopes, how sitechorus is logged in (a saved login or the token in SITECHORUS_TOKEN) and when the access token expires.\n\n" +
			"A saved login is renewed first when it is about to expire. `sitechorus auth status` answers from this computer only, without asking the site.",
		Examples:     []string{"sitechorus whoami", "sitechorus whoami --site shop --json"},
		Related:      []string{"sitechorus auth status", "sitechorus login"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, disc, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			resp, err := client.Do(cmd.Context(), wpapi.Request{Method: http.MethodGet, Route: "/me"})
			if err != nil {
				return err
			}
			if disc == nil {
				discResp, err := client.Do(cmd.Context(), wpapi.Request{Method: http.MethodGet, Route: "/"})
				if err != nil {
					return err
				}
				disc = &wpapi.Discovery{}
				_ = json.Unmarshal(discResp.Body, disc)
			}
			model, err := wpapi.DecodeJSON(resp.Body)
			if err != nil {
				return err
			}
			result, ok := model.(map[string]any)
			if !ok {
				return &wpapi.Error{Message: "The site's answer about the login has an unexpected shape.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
			}
			cred := f.Credential()
			login, _ := cred.Extra.(siteLogin)
			var me meAnswer
			_ = json.Unmarshal(resp.Body, &me)
			result["profile"] = optional(login.Profile)
			result["site"] = siteRef{URL: firstNonEmpty(disc.URL, login.SiteURL), Name: disc.Name}
			result["credential_source"] = login.Source
			now := d.clock()
			return writeResult(f, result, func(w io.Writer) {
				site := firstNonEmpty(disc.URL, login.SiteURL)
				if disc.Name != "" {
					site = disc.Name + " (" + site + ")"
				}
				fmt.Fprintf(w, "Site: %s\n", site)
				fmt.Fprintf(w, "User: %s\n", me.DisplayName)
				fmt.Fprintf(w, "Scopes: %s\n", scopeList(me.Authentication.Scopes))
				if login.Source == sourceEnvironment {
					fmt.Fprintln(w, "Logged in with: the token in SITECHORUS_TOKEN")
				} else {
					fmt.Fprintf(w, "Logged in with: the saved login %s\n", login.Profile)
				}
				if me.Authentication.ExpiresAt != nil {
					fmt.Fprintf(w, "Access token expires: %s\n", describeExpiry(*me.Authentication.ExpiresAt, now))
				} else {
					fmt.Fprintln(w, "Access token expires: never")
				}
			})
		},
	}
}

func authCommand(d deps) *rungrad.Command {
	auth := &rungrad.Command{
		Use:      "auth",
		Short:    "Check the login and manage tokens for scripts",
		Long:     "Check how sitechorus is logged in, and create, list and revoke personal access tokens for CI and scripts.",
		Examples: []string{"sitechorus auth status", "sitechorus auth token create --name deploy --scopes read,write", "sitechorus auth token list"},
		Related:  []string{"sitechorus login", "sitechorus whoami"},
	}
	token := &rungrad.Command{
		Use:   "token",
		Short: "Create, list and revoke personal access tokens",
		Long: "Personal access tokens are for CI and scripts, which cannot keep a login that renews itself. Create one with `sitechorus auth token create`, list yours with `sitechorus auth token list` and revoke one with `sitechorus auth token revoke <id>`.\n\n" +
			"A new token is shown once, in the output of create. Hand it to the person to store as a secret, such as a CI secret, and use it only through SITECHORUS_TOKEN.",
		Examples: []string{"sitechorus auth token create --name deploy", "sitechorus auth token list", "sitechorus auth token revoke <id> --dry-run"},
		Related:  []string{"sitechorus auth token create", "sitechorus auth token list", "sitechorus auth token revoke"},
	}
	token.AddCommand(tokenCreateCommand(d), tokenListCommand(d), withIdempotencyKey(tokenRevokeCommand(d)))
	auth.AddCommand(authStatusCommand(d), token)
	return auth
}

// authStatus is the --json result of auth status.
type authStatus struct {
	Profile                  *string   `json:"profile"`
	SiteURL                  *string   `json:"site_url"`
	CredentialSource         *string   `json:"credential_source"`
	Scopes                   *[]string `json:"scopes"`
	AccessExpiresAt          *string   `json:"access_expires_at"`
	RefreshExpiresAtEstimate *string   `json:"refresh_expires_at_estimate"`
}

func authStatusCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "status",
		Short: "Show the login sitechorus would use, without asking the site",
		Long: "Show the selected site, where the login comes from and what this computer knows about it. It reads only local files: it sends nothing to the site and never renews a login.\n\n" +
			"For a saved login it shows the scopes, when the access token expires (it renews by itself) and about when the login runs out if it is not used: 30 days after its last renewal, and at most 90 days after the login. For a token in SITECHORUS_TOKEN, scopes and expiry are not known here; `sitechorus whoami` asks the site. It exits 3 when there is no login.",
		Examples:       []string{"sitechorus auth status", "sitechorus auth status --site shop --json"},
		Related:        []string{"sitechorus whoami", "sitechorus sites list"},
		OutputModes:    machineModes,
		RequiresAuth:   true,
		AuthResolution: rungrad.AuthResolutionHandler,
		Args:           cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			sel, err := selectSite(inputFrom(f))
			if err != nil {
				return err
			}
			f.RegisterSecret(sel.EnvToken)
			f.RegisterSecret(sel.Entry.Token)
			f.RegisterSecret(sel.Entry.RefreshToken)
			status := authStatus{Profile: optional(sel.Site.Name), SiteURL: optional(sel.Site.URL)}
			now := d.clock()
			var missing error
			switch {
			case sel.EnvToken != "" && sel.Site.URL == "":
				return wpapi.NotLoggedIn("Set the site's address with --site-url or SITECHORUS_SITE_URL to use the token in SITECHORUS_TOKEN.")
			case sel.EnvToken != "":
				status.CredentialSource = optional(sourceEnvironment)
			case sel.Entry.LoggedIn():
				status.CredentialSource = optional(sourceStored)
				scopes := strings.Fields(sel.Entry.Scope)
				status.Scopes = &scopes
				status.AccessExpiresAt = optional(sel.Entry.ExpiresAt)
				if t, ok := sel.Entry.RefreshExpiresEstimate(); ok {
					status.RefreshExpiresAtEstimate = optional(t.UTC().Format(time.RFC3339))
				}
			default:
				missing = wpapi.NotLoggedInTo(sel.Site.URL)
			}
			err = writeResult(f, status, func(w io.Writer) {
				site := sel.Site.URL
				if sel.Site.Name != "" {
					site = sel.Site.Name + " (" + sel.Site.URL + ")"
				}
				fmt.Fprintf(w, "Site: %s\n", site)
				switch {
				case sel.EnvToken != "":
					fmt.Fprintln(w, "Login: the token in SITECHORUS_TOKEN")
					fmt.Fprintln(w, "Scopes and expiry: not known without asking the site. Run `sitechorus whoami`.")
				case sel.Entry.LoggedIn():
					fmt.Fprintln(w, "Login: saved on this computer")
					fmt.Fprintf(w, "Scopes: %s\n", scopeList(strings.Fields(sel.Entry.Scope)))
					if sel.Entry.ExpiresAt != "" {
						fmt.Fprintf(w, "Access token: %s, renewed by itself when needed\n", accessExpiry(sel.Entry.ExpiresAt, now))
					}
					if status.RefreshExpiresAtEstimate != nil {
						fmt.Fprintf(w, "Login runs out: about %s unless it is used before\n", *status.RefreshExpiresAtEstimate)
					}
				default:
					fmt.Fprintln(w, "Login: none")
				}
			})
			if err != nil {
				return err
			}
			return missing
		},
	}
}

// scopeHelp says what each scope allows, in the words of the site's guide
// and of the plugin's API documentation.
const scopeHelp = "What each scope allows:\n\n" +
	"- read reads everything SiteChorus shows (languages, content and its translation state, parts and what changed, coverage and status, runs and estimates, sources with this month's spending, theme and plugin texts and the scan's state, menus, site texts, media texts, the language switcher's placement, what a page tells search engines, the SEO check's findings, settings without secrets, imports, activity and your own connections) and changes nothing.\n" +
	"- write changes translations without a translation source: sends parts, copies a page, links and unlinks, moves an unlinked page or term to another language, leaves an original untranslated, marks as up to date, settles a decision with keep or text, applies or discards a waiting update, translates menus, site texts, media texts and theme and plugin texts, and ends your own connections. It never starts a run and never spends money.\n" +
	"- translate starts, estimates, cancels and retries runs with any source, including paid ones, still bound by an estimate the person approved and by the monthly cap, and reads the UnSpar team's balance. Translating one page with a source, updating it with a source and settling a decision with take are runs too. Also starts the SEO check, which is free and changes nothing on the site.\n" +
	"- manage covers languages (add, change, launch, hide, reorder and delete) and their market details, settings, translation sources (change, test, add, replace or remove the DeepL key, and connect and disconnect UnSpar), the strings scan, the switcher's placement, imports, the export of what SiteChorus knows about your content, personal access tokens and every connected tool."

// tokenCreated is the plugin's answer to POST /tokens.
type tokenCreated struct {
	Token string `json:"token"`
}

func tokenCreateCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "create",
		Short: "Create a personal access token for CI and scripts",
		Long: "Create a personal access token on the site for CI and scripts, which cannot keep a login that renews itself. Use it with SITECHORUS_SITE_URL and SITECHORUS_TOKEN.\n\n" +
			"The token is shown once, in this command's output only, and the site never shows it again, so store it right away. This is the only command that prints a token. Creating one needs the manage scope.\n\n" +
			"A coding agent gives the new token to the person in its reply, with the advice to store it as a secret such as a CI secret, and never writes it to a file or a log. To show that it works, use it only through SITECHORUS_TOKEN. " +
			"This command takes no --idempotency-key: a repeat makes a second token. List the tokens with `sitechorus auth token list` and revoke one with `sitechorus auth token revoke <id>`.\n\n" +
			scopeHelp + "\n\n" +
			"A token never does more than the WordPress role of the person who creates it allows.",
		Examples: []string{
			"sitechorus auth token create --name deploy",
			"sitechorus auth token create --name ci --scopes read,write --expires-in-days 30 --json",
		},
		Related:        []string{"sitechorus auth token list", "sitechorus auth status"},
		OutputModes:    machineModes,
		Mutates:        true,
		RequiresAuth:   true,
		AuthResolution: rungrad.AuthResolutionHandler,
		Args:           cobra.NoArgs,
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().String("name", "", "A name to recognise the token by, such as \"Deploy script\" (required)")
			cmd.Flags().String("scopes", "read", "Scopes of the token, as a comma list of read, write, translate and manage")
			cmd.Flags().Int("expires-in-days", 90, "Days until the token expires, 1 to 365")
			_ = cmd.MarkFlagRequired("name")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			name, _ := cmd.Flags().GetString("name")
			if l := len([]rune(strings.TrimSpace(name))); l == 0 || l > 100 {
				return usageError("Give the token a name of 1 to 100 characters.")
			}
			rawScopes, _ := cmd.Flags().GetString("scopes")
			scopes, err := parseScopes(rawScopes)
			if err != nil {
				return err
			}
			days, _ := cmd.Flags().GetInt("expires-in-days")
			if days < 1 || days > 365 {
				return usageError("--expires-in-days must be from 1 to 365.")
			}
			in := inputFrom(f)
			if f.DryRun() {
				sel, err := selectSite(in)
				if err != nil {
					return err
				}
				f.RegisterSecret(sel.EnvToken)
				f.RegisterSecret(sel.Entry.Token)
				f.RegisterSecret(sel.Entry.RefreshToken)
				if !sel.HasCredential() {
					return wpapi.NotLoggedInTo(sel.Site.URL)
				}
				return writeTokenPreview(f, name, scopes, days)
			}
			cred, err := resolveCredential(cmd.Context(), d, in, f.RegisterSecret)
			if err != nil {
				return err
			}
			login := cred.Extra.(siteLogin)
			client := clientFor(d, login, cred.Token)
			if login.Root.IsZero() {
				if _, err := client.Discover(cmd.Context()); err != nil {
					return err
				}
			} else {
				client.SetRoot(login.Root)
			}
			body, _ := json.Marshal(map[string]any{"name": name, "scopes": scopes, "expires_in_days": days})
			resp, err := client.Do(cmd.Context(), wpapi.Request{Method: http.MethodPost, Route: "/tokens", Body: body})
			if err != nil {
				return err
			}
			model, err := wpapi.DecodeJSON(resp.Body)
			if err != nil {
				return err
			}
			var created tokenCreated
			if json.Unmarshal(resp.Body, &created) != nil || created.Token == "" {
				return &wpapi.Error{Message: "The site's answer does not contain the new token.", Exit: rungrad.ExitAPI, Code: wpapi.CodeInvalidResponse}
			}
			// The new token is deliberately not registered for redaction while
			// the result is written: showing it there, once, is the point of
			// this command. Anything after that, including an error from
			// writing the result, must not carry it.
			writeErr := writeResult(f, model, func(w io.Writer) {
				fmt.Fprintln(w, created.Token)
			})
			f.RegisterSecret(created.Token)
			if writeErr != nil {
				return tokenNotShown(writeErr)
			}
			infof(f, "Store this token now; the site does not show it again. Use it with SITECHORUS_SITE_URL=%s and SITECHORUS_TOKEN set to the token.", login.SiteURL)
			return nil
		},
	}
}

// tokenPreview is the dry run of auth token create: the request the real
// call sends, and what it would do in sentences. The site has no dry run
// for tokens, so the CLI writes it without asking the site.
type tokenPreview struct {
	DryRun  bool              `json:"dry_run"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Body    map[string]string `json:"body"`
	Summary []string          `json:"summary"`
}

// writeTokenPreview prints the dry run of auth token create: for people
// the usual dry-run heading and one sentence, with --json the request and
// the sentence in summary. It never shows a token, because none exists.
func writeTokenPreview(f *rungrad.Factory, name string, scopes []string, days int) error {
	scopeWords := "the scope " + scopes[0]
	if len(scopes) > 1 {
		scopeWords = "the scopes " + joinAnd(scopes...)
	}
	summary := []string{fmt.Sprintf("Create a personal access token named %q with %s. It expires in %s and is shown only once.", name, scopeWords, counted(days, "day"))}
	preview := tokenPreview{
		DryRun: true, Method: http.MethodPost, Path: "/tokens",
		Body:    map[string]string{"name": name, "scopes": strings.Join(scopes, ","), "expires_in_days": fmt.Sprint(days)},
		Summary: summary,
	}
	if err := writeResult(f, preview, func(w io.Writer) { writeSummary(w, summary) }); err != nil {
		return err
	}
	infof(f, "Nothing was changed. The site was not asked, because it has no dry run for tokens.")
	return nil
}

// tokenNotShown replaces an error from writing the new token's result. Such
// an error, for example from a --jq expression, may quote the token or part
// of it, so its text is dropped; only its exit code is kept, which is 1 for
// a filter that does not fit the output, as for every command.
func tokenNotShown(err error) error {
	return &wpapi.Error{
		Message: "The token was created, but sitechorus could not print it, so it is lost. Check the --jq or --template expression, end the token on your WordPress profile page and create a new one.",
		Exit:    exitCodeFor(err),
		Code:    wpapi.CodeTokenNotShown,
	}
}

func scopeList(scopes []string) string {
	if len(scopes) == 0 {
		return "none"
	}
	return strings.Join(scopes, ", ")
}

// accessExpiry says when an access token expires, or that it has.
func accessExpiry(at string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return "expiry unknown"
	}
	if !now.Before(t) {
		return "expired at " + at
	}
	return "expires at " + at
}

func describeExpiry(at string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	if !now.Before(t) {
		return at + " (expired)"
	}
	return fmt.Sprintf("%s (in %s)", at, roughDuration(t.Sub(now)))
}

func roughDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < 2*time.Minute:
		return "1 minute"
	case d < time.Hour:
		return fmt.Sprintf("%d minutes", int(d/time.Minute))
	case d < 2*time.Hour:
		return "1 hour"
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d/time.Hour))
	}
	return fmt.Sprintf("%d days", int(d/(24*time.Hour)))
}
