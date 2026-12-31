// Package oauth is the client for the SiteChorus plugin's own OAuth server:
// its metadata, the device login (RFC 8628), refreshing tokens and revoking
// them (RFC 7009). The requests are form-encoded, answers use the RFC error
// shape, and every request is sent once: they issue or end secrets, so a
// retry is never automatic.
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ClientID is the plugin's built-in public client for this CLI.
const ClientID = "sitechorus-cli"

// DeviceGrant is the grant type of the device login.
const DeviceGrant = "urn:ietf:params:oauth:grant-type:device_code"

// OAuth error codes the CLI acts on.
const (
	ErrAuthorizationPending = "authorization_pending"
	ErrSlowDown             = "slow_down"
	ErrAccessDenied         = "access_denied"
	ErrExpiredToken         = "expired_token"
	ErrInvalidGrant         = "invalid_grant"
	ErrTemporarilyBusy      = "temporarily_unavailable"
)

const (
	defaultTimeout = 30 * time.Second
	maxBodyBytes   = 1 << 20
	// slowDownStep and maxInterval follow RFC 8628: slow_down adds five
	// seconds to the polling interval; sitechorus never waits longer than a
	// minute between polls.
	slowDownStep = 5 * time.Second
	maxInterval  = 60 * time.Second
)

// Config sets up a Client.
type Config struct {
	UserAgent string
	// Transport overrides the HTTP transport (tests).
	Transport http.RoundTripper
	// Timeout bounds each request; zero means 30 seconds.
	Timeout time.Duration
	// Sleep waits between polls; nil uses a real timer.
	Sleep func(context.Context, time.Duration) error
	// Now is the clock for the login deadline; nil uses time.Now.
	Now func() time.Time
	// IsDevelopmentHost reports hosts that may receive secrets over plain
	// HTTP. Nil allows none.
	IsDevelopmentHost func(host string) bool
}

// Client talks to one site's OAuth endpoints.
type Client struct {
	http      *http.Client
	userAgent string
	sleep     func(context.Context, time.Duration) error
	now       func() time.Time
	devHost   func(string) bool
}

// New builds a client.
func New(cfg Config) *Client {
	c := &Client{userAgent: cfg.UserAgent, sleep: cfg.Sleep, now: cfg.Now, devHost: cfg.IsDevelopmentHost}
	if c.userAgent == "" {
		c.userAgent = "sitechorus"
	}
	if c.sleep == nil {
		c.sleep = sleepContext
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.devHost == nil {
		c.devHost = func(string) bool { return false }
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	// A login endpoint has no reason to redirect, and following one could
	// carry a code or token somewhere else, so redirects are answers.
	c.http = &http.Client{
		Transport:     cfg.Transport,
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c
}

// Error is an answer from the OAuth server that is not a success: an RFC
// error, or any other status.
type Error struct {
	// Code is the RFC error code, such as invalid_grant; empty when the
	// answer was not an OAuth error.
	Code        string
	Description string
	Status      int
	// RetryAfter is the server's requested wait, or zero.
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("oauth: %s (HTTP %d)", e.Code, e.Status)
	}
	return fmt.Sprintf("oauth: HTTP %d", e.Status)
}

// NetworkError is a request that got no answer.
type NetworkError struct {
	Host string
	Err  error
}

func (e *NetworkError) Error() string { return "could not reach " + e.Host + ": " + e.Reason() }

func (e *NetworkError) Unwrap() error { return e.Err }

// Reason is the cause in a few words, without the request address.
func (e *NetworkError) Reason() string {
	var urlErr *url.Error
	if errors.As(e.Err, &urlErr) {
		return urlErr.Err.Error()
	}
	return e.Err.Error()
}

// InsecureError means an endpoint uses plain HTTP on a host that is not a
// development host, so no secret was sent.
type InsecureError struct{ Endpoint string }

func (e *InsecureError) Error() string { return "the login endpoint does not use HTTPS" }

// ErrorCode returns the RFC error code of err, or "".
func ErrorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Metadata is the server metadata (RFC 8414) the CLI uses.
type Metadata struct {
	Issuer                      string   `json:"issuer"`
	TokenEndpoint               string   `json:"token_endpoint"`
	DeviceAuthorizationEndpoint string   `json:"device_authorization_endpoint"`
	RevocationEndpoint          string   `json:"revocation_endpoint"`
	ScopesSupported             []string `json:"scopes_supported"`
	GrantTypesSupported         []string `json:"grant_types_supported"`
}

// Metadata reads the server metadata at address.
func (c *Client) Metadata(ctx context.Context, address string) (*Metadata, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	body, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var m Metadata
	if err := json.Unmarshal(body, &m); err != nil || m.TokenEndpoint == "" || m.DeviceAuthorizationEndpoint == "" {
		return nil, &Error{Status: http.StatusOK, Description: "the metadata is incomplete"}
	}
	return &m, nil
}

// DeviceRequest starts a device login.
type DeviceRequest struct {
	ClientID      string
	Scopes        []string
	DeviceName    string
	ClientVersion string
}

// DeviceAuthorization is the answer that starts a device login.
type DeviceAuthorization struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// StartDevice asks the server for a device code and the code the person
// approves in the browser.
func (c *Client) StartDevice(ctx context.Context, endpoint string, r DeviceRequest) (*DeviceAuthorization, error) {
	form := url.Values{"client_id": {r.ClientID}}
	if len(r.Scopes) > 0 {
		form.Set("scope", strings.Join(r.Scopes, " "))
	}
	if r.DeviceName != "" {
		form.Set("device_name", r.DeviceName)
	}
	if r.ClientVersion != "" {
		form.Set("client_version", r.ClientVersion)
	}
	body, err := c.postForm(ctx, endpoint, form)
	if err != nil {
		return nil, err
	}
	var d DeviceAuthorization
	if err := json.Unmarshal(body, &d); err != nil || d.DeviceCode == "" || d.UserCode == "" || d.VerificationURI == "" {
		return nil, &Error{Status: http.StatusOK, Description: "the device login answer is incomplete"}
	}
	return &d, nil
}

// Token is a token answer.
type Token struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	Site         struct {
		URL     string `json:"url"`
		Name    string `json:"name"`
		APIRoot string `json:"api_root"`
	} `json:"site"`
}

// Scopes returns the granted scopes as a list.
func (t *Token) Scopes() []string { return strings.Fields(t.Scope) }

// PollOptions control PollDevice.
type PollOptions struct {
	ClientID string
	// OnSecret is called with each token as soon as it arrives, so it can be
	// registered for redaction before anything else happens.
	OnSecret func(string)
}

// ErrDeadline means the device code ran out before the person approved.
var ErrDeadline = errors.New("oauth: the device code expired")

// PollDevice waits for the person to approve the login and returns the
// tokens. authorization_pending waits for the interval, slow_down adds five
// seconds (at most 60), and a 429 waits for Retry-After. access_denied,
// expired_token and the code's deadline end the wait with an error.
func (c *Client) PollDevice(ctx context.Context, endpoint string, d *DeviceAuthorization, opts PollOptions) (*Token, error) {
	interval := time.Duration(d.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if interval > maxInterval {
		interval = maxInterval
	}
	expiresIn := time.Duration(d.ExpiresIn) * time.Second
	if expiresIn <= 0 {
		expiresIn = 10 * time.Minute
	}
	deadline := c.now().Add(expiresIn)
	form := url.Values{"grant_type": {DeviceGrant}, "device_code": {d.DeviceCode}, "client_id": {opts.ClientID}}
	wait := interval
	for {
		if !c.now().Add(wait).Before(deadline) {
			return nil, ErrDeadline
		}
		if err := c.sleep(ctx, wait); err != nil {
			return nil, err
		}
		wait = interval
		body, err := c.postForm(ctx, endpoint, form)
		if err == nil {
			return decodeToken(body, opts.OnSecret)
		}
		var oe *Error
		if !errors.As(err, &oe) {
			return nil, err
		}
		switch {
		case oe.Code == ErrAuthorizationPending:
		case oe.Code == ErrSlowDown:
			interval += slowDownStep
			if interval > maxInterval {
				interval = maxInterval
			}
			wait = interval
		case oe.Status == http.StatusTooManyRequests:
			if oe.RetryAfter > wait {
				wait = oe.RetryAfter
			}
		default:
			return nil, err
		}
	}
}

// Refresh exchanges a refresh token for a new pair. It is sent once.
func (c *Client) Refresh(ctx context.Context, endpoint, clientID, refreshToken string, onSecret func(string)) (*Token, error) {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {clientID}}
	body, err := c.postForm(ctx, endpoint, form)
	if err != nil {
		return nil, err
	}
	return decodeToken(body, onSecret)
}

// Revoke ends the connection token belongs to. The server answers 200 for
// tokens it does not know too.
func (c *Client) Revoke(ctx context.Context, endpoint, clientID, token string) error {
	form := url.Values{"token": {token}}
	if clientID != "" {
		form.Set("client_id", clientID)
	}
	_, err := c.postForm(ctx, endpoint, form)
	return err
}

func decodeToken(body []byte, onSecret func(string)) (*Token, error) {
	var t Token
	if err := json.Unmarshal(body, &t); err != nil {
		return nil, &Error{Status: http.StatusOK, Description: "the token answer is not JSON"}
	}
	if onSecret != nil {
		onSecret(t.AccessToken)
		onSecret(t.RefreshToken)
	}
	if t.AccessToken == "" || !strings.EqualFold(t.TokenType, "bearer") || strings.ContainsAny(t.AccessToken, " \r\n") {
		return nil, &Error{Status: http.StatusOK, Description: "the token answer is incomplete"}
	}
	return &t, nil
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "https" && !c.devHost(req.URL.Host) {
		return nil, &InsecureError{Endpoint: req.URL.Scheme + "://" + req.URL.Host}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req)
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &NetworkError{Host: req.URL.Scheme + "://" + req.URL.Host, Err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, &NetworkError{Host: req.URL.Scheme + "://" + req.URL.Host, Err: err}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return body, nil
	}
	e := &Error{Status: resp.StatusCode}
	var rfc struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &rfc) == nil {
		e.Code, e.Description = rfc.Error, rfc.Description
	}
	if secs, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && secs > 0 {
		e.RetryAfter = time.Duration(secs) * time.Second
		if e.RetryAfter > maxInterval {
			e.RetryAfter = maxInterval
		}
	}
	return nil, e
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
