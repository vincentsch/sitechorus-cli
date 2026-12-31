package wpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Codes for errors the CLI raises itself. Plugin errors keep the plugin's own
// sitechorus_* codes.
const (
	CodeNotLoggedIn           = "cli_not_logged_in"
	CodeNetworkError          = "cli_network_error"
	CodeInvalidPath           = "cli_invalid_path"
	CodeRefusedRoute          = "cli_refused_route"
	CodeSiteChorusNotFound    = "cli_sitechorus_not_found"
	CodeUnsupportedAPIVersion = "cli_unsupported_api_version"
	CodeUnsafeRedirect        = "cli_unsafe_redirect"
	CodeHTTPSRequired         = "cli_https_required"
	CodeInvalidResponse       = "cli_invalid_response"
	CodeNotAList              = "cli_not_a_list"
	CodeNoSiteSelected        = "cli_no_site_selected"
	CodeSiteNotFound          = "cli_site_not_found"
	CodeSiteExists            = "cli_site_exists"
	CodeLoginEnded            = "cli_login_ended"
	CodeRenewalFailed         = "cli_login_renewal_failed"
	CodeLoginDenied           = "cli_login_denied"
	CodeLoginExpired          = "cli_login_expired"
	CodeLoginFailed           = "cli_login_failed"
	CodeLoginExists           = "cli_login_exists"
	CodeLogoutFailed          = "cli_logout_failed"
	CodeEnvironmentToken      = "cli_environment_token"
	CodeFileError             = "cli_file_error"
	CodeBusy                  = "cli_busy"
	CodeChecksFailed          = "cli_checks_failed"
	CodeTokenNotShown         = "cli_token_not_shown"
	CodeNotLinked             = "cli_not_linked"
	CodeFeatureUnavailable    = "cli_feature_unavailable"
	CodeInvalidSegments       = "cli_invalid_segments"
	CodeJQFailed              = "cli_jq_failed"
	CodeTemplateFailed        = "cli_template_failed"
	// CodeEstimateTimeout is an estimate whose answer did not come in time.
	CodeEstimateTimeout = "cli_estimate_timeout"
)

// CodeInvalidToken is the plugin's answer to a token it does not accept.
const CodeInvalidToken = "sitechorus_invalid_token"

// Plugin error codes the client treats specially.
const (
	codeInsufficientScope     = "sitechorus_insufficient_scope"
	codeHTTPSRequired         = "sitechorus_https_required"
	codeIdempotencyInProgress = "sitechorus_idempotency_in_progress"
)

// Exit codes, matching rungrad's contract.
const (
	exitUsage       = 1
	exitAPI         = 2
	exitAuth        = 3
	exitForbidden   = 4
	exitNotFound    = 5
	exitRateLimited = 6
)

// Error is a failed call. It carries the exit code and the fields of the JSON
// error envelope. It never holds a token, a header value or a request body.
type Error struct {
	Message string
	Exit    int
	// Code is the plugin's error code, or a cli_* code for errors the CLI
	// raises itself.
	Code string
	// Status is the HTTP status the plugin answered with; zero for errors the
	// CLI raises itself.
	Status int
	// Details is the plugin's data.details, or extra data for CLI errors.
	Details any
	// Hint names the next step, when there is a concrete one. It is
	// shown as the next step when Next is not set.
	Hint string
	// Next is the plugin's data.next_step, or the CLI's own next step.
	Next *NextStep
	// RequestID is the plugin's ID of the failing request, when it sent one.
	RequestID string
	// Lines follow the message for people only, such as the problems of a
	// refusal that its message does not name. Machine output keeps the
	// message as it came; the problems are in Details there.
	Lines []string
	// Err is the underlying cause, kept for errors.Is and never rendered.
	Err error
}

func (e *Error) Error() string { return e.Message }

// ExitCode implements rungrad's exit-code contract.
func (e *Error) ExitCode() int { return e.Exit }

func (e *Error) Unwrap() error { return e.Err }

// ErrorDetails returns the envelope fields beyond error and exit_code.
func (e *Error) ErrorDetails() any {
	out := map[string]any{}
	if e.Code != "" {
		out["code"] = e.Code
	}
	if e.Status != 0 {
		out["status"] = e.Status
	}
	if e.Details != nil {
		out["details"] = e.Details
	}
	if e.Hint != "" {
		out["hint"] = e.Hint
	}
	if next := e.NextStep(); next != nil {
		out["next_step"] = next
	}
	if e.RequestID != "" {
		out["request_id"] = e.RequestID
	}
	return out
}

// NextStep is what to do about an error: always a sentence, and a command,
// a route or a documentation address when there is one. The plugin sends it
// as data.next_step.
type NextStep struct {
	Text string `json:"text"`
	CLI  string `json:"cli,omitempty"`
	// WPCLI is the step as a WP-CLI command, run on the server. Where it
	// stands alone, without CLI, only the server's own process can take
	// the step, such as `wp sitechorus seo check --again`.
	WPCLI string `json:"wp_cli,omitempty"`
	API   any    `json:"api,omitempty"`
	Docs  string `json:"docs,omitempty"`
	// Link is the wp-admin screen where a person takes the step, or a page
	// of the documentation when the step is outside wp-admin.
	Link *StepLink `json:"link,omitempty"`
	// CommandOnly says that people see the command without the sentence,
	// because the sentence tells an agent what to do or only repeats the
	// command. Steps from the site never have it.
	CommandOnly bool `json:"-"`
}

// StepLink is a next step's link: a label and an address.
type StepLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Line is the next step in one line, as lists show it: the command when
// there is one, else the sentence.
func (n *NextStep) Line() string {
	if n.CLI != "" {
		return n.CLI
	}
	return n.Text
}

// Lines are an error's next step for people: "Next:" with the sentence and
// "Run:" with the command. A step that has only one of them, or is
// CommandOnly, is a single "Next:" line; an empty one has none. A WP-CLI
// command without a sitechorus one follows as "On the server:", and the
// link as "In wp-admin:" (or "See:" for a page outside wp-admin).
func (n *NextStep) Lines() []string {
	var lines []string
	switch {
	case n.Text != "" && n.CLI != "" && !n.CommandOnly:
		lines = []string{"Next: " + n.Text, "Run: " + n.CLI}
	case n.Line() != "":
		lines = []string{"Next: " + n.Line()}
	}
	return append(lines, n.ExtraLines()...)
}

// ExtraLines are the parts of a step that people take outside sitechorus:
// the WP-CLI command when the step has no sitechorus command, and the
// link.
func (n *NextStep) ExtraLines() []string {
	var lines []string
	if n.CLI == "" && n.WPCLI != "" {
		lines = append(lines, "On the server: "+n.WPCLI)
	}
	if n.Link != nil && n.Link.URL != "" {
		if strings.Contains(n.Link.URL, "/wp-admin/") {
			lines = append(lines, "In wp-admin: "+n.Link.URL)
		} else {
			lines = append(lines, "See: "+n.Link.URL)
		}
	}
	return lines
}

// NextStep returns the error's next step: Next, or the hint as a sentence.
func (e *Error) NextStep() *NextStep {
	if e.Next != nil && (e.Next.Text != "" || e.Next.CLI != "" || e.Next.WPCLI != "") {
		return e.Next
	}
	if e.Hint != "" {
		return &NextStep{Text: e.Hint}
	}
	return nil
}

// UsageError is a CLI error for a bad invocation (exit 1).
func UsageError(code, message string) *Error {
	return &Error{Message: message, Exit: exitUsage, Code: code}
}

// NotLoggedIn is the error for site commands run without a credential.
// With a hint, the hint is the next step; without one, the next step is
// the login command for a site sitechorus does not know yet.
func NotLoggedIn(hint string) *Error {
	e := &Error{
		Message: "You are not logged in to a site. Run `sitechorus login <url>`.",
		Exit:    exitAuth,
		Code:    CodeNotLoggedIn,
		Hint:    hint,
	}
	if hint == "" {
		e.Next = LoginStep("")
	}
	return e
}

// NotLoggedInTo is the error for a known site without a login.
func NotLoggedInTo(siteURL string) *Error {
	return &Error{
		Message: fmt.Sprintf("You are not logged in to %s. Run `sitechorus login %s`.", siteURL, siteURL),
		Exit:    exitAuth,
		Code:    CodeNotLoggedIn,
		Next:    LoginStep(siteURL),
	}
}

// addressPlaceholder stands for a site's address in a login command when
// sitechorus does not know it. It is one word, as the skill file writes
// it, so a command that holds it splits into the same arguments as one
// with a real address.
const addressPlaceholder = "<address>"

// LoginStep is the next step of an error that needs a new login, as the
// skill file tells an agent to log in: start the login without a browser,
// pass on its link and code, and keep it running until the person
// approves; or, when the agent cannot keep a command running, ask the
// person to log in in their own terminal. The commands name the site's
// address when sitechorus knows it, and the placeholder otherwise. It is
// built from what this computer knows, before any request.
func LoginStep(siteURL string) *NextStep {
	if siteURL == "" {
		siteURL = addressPlaceholder
	}
	return &NextStep{
		Text: "Start this login and keep it running: give the person the link and the code it prints, and wait until they approve. " +
			"If you cannot keep a command running for a few minutes, ask the person to run `sitechorus login " + siteURL + "` in their own terminal instead. " +
			"Do not read the site another way meanwhile.",
		CLI:         "sitechorus login " + siteURL + " --no-browser",
		CommandOnly: true,
	}
}

// ExitCodeForStatus maps an HTTP status to the CLI's exit code.
func ExitCodeForStatus(status int) int {
	switch {
	case status == http.StatusUnauthorized:
		return exitAuth
	case status == http.StatusForbidden:
		return exitForbidden
	case status == http.StatusNotFound:
		return exitNotFound
	case status == http.StatusTooManyRequests:
		return exitRateLimited
	case status >= 400 && status < 500:
		return exitUsage
	default:
		return exitAPI
	}
}

// wpError is WordPress's error shape.
type wpError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Status    int       `json:"status"`
		Details   any       `json:"details"`
		NextStep  *NextStep `json:"next_step"`
		RequestID string    `json:"request_id"`
	} `json:"data"`
}

func parseWPError(body []byte) (wpError, bool) {
	var e wpError
	if err := json.Unmarshal(body, &e); err != nil {
		return wpError{}, false
	}
	return e, e.Code != "" && e.Message != ""
}

// RequestIDHeader carries the plugin's ID of each request.
const RequestIDHeader = "X-SiteChorus-Request-Id"

// apiError turns an error response into an Error. siteURL feeds the login
// hint.
func apiError(status int, header http.Header, body []byte, siteURL string) *Error {
	e := &Error{Exit: ExitCodeForStatus(status), Status: status, RequestID: strings.TrimSpace(header.Get(RequestIDHeader))}
	if wp, ok := parseWPError(body); ok {
		e.Message = strings.TrimSpace(wp.Message)
		e.Code = wp.Code
		e.Details = wp.Data.Details
		e.Hint = hintFor(wp.Code, wp.Data.Details, siteURL)
		e.Next = wp.Data.NextStep
		if e.Next == nil && wp.Code == codeInsufficientScope {
			e.Next = &NextStep{Text: "Log in again and allow the permission this needs.", CLI: scopeLogin(wp.Data.Details, siteURL)}
		}
		if e.RequestID == "" {
			e.RequestID = wp.Data.RequestID
		}
		return e
	}
	switch {
	case status == http.StatusTooManyRequests:
		e.Message = "The site is receiving too many requests. Wait a moment and try again."
	case status >= 500:
		e.Message = fmt.Sprintf("The site had a problem and answered with HTTP %d. Try again later.", status)
	default:
		e.Message = fmt.Sprintf("The site answered with HTTP %d.", status)
	}
	return e
}

// defaultScopes are the scopes `sitechorus login` asks for without
// --scope. manage is asked for only when named.
var defaultScopes = []string{"read", "write", "translate"}

func hintFor(code string, details any, siteURL string) string {
	switch code {
	case codeInsufficientScope:
		return "Log in again with: " + scopeLogin(details, siteURL)
	case codeHTTPSRequired:
		return "This site only accepts tokens over HTTPS."
	}
	return ""
}

// scopeLogin is the login command that asks for the scope a refusal names.
func scopeLogin(details any, siteURL string) string {
	scopes := append([]string(nil), defaultScopes...)
	if m, ok := details.(map[string]any); ok {
		if need, ok := m["scope"].(string); ok && need != "" && !contains(scopes, need) {
			scopes = append(scopes, need)
		}
	}
	site := siteURL
	if site == "" {
		site = "<url>"
	}
	return "sitechorus login " + site + " --scope " + strings.Join(scopes, ",")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
