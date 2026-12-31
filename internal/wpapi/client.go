// Package wpapi is the client for the SiteChorus plugin's REST API. It finds a
// site's API root, builds request URLs for both permalink styles, sends the
// token, retries safely, adds idempotency keys, asks for dry runs, follows
// pagination and turns error answers into exit codes.
package wpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AuthHeader selects the header that carries the token.
type AuthHeader string

const (
	// AuthHeaderAuthorization sends Authorization: Bearer <token>.
	AuthHeaderAuthorization AuthHeader = "authorization"
	// AuthHeaderSiteChorus sends X-SiteChorus-Authorization: Bearer <token>,
	// for hosts that strip the Authorization header.
	AuthHeaderSiteChorus AuthHeader = "x-sitechorus"
)

// ParseAuthHeader reads an auth header setting; empty means the default.
func ParseAuthHeader(s string) (AuthHeader, error) {
	switch AuthHeader(strings.ToLower(strings.TrimSpace(s))) {
	case "", AuthHeaderAuthorization:
		return AuthHeaderAuthorization, nil
	case AuthHeaderSiteChorus:
		return AuthHeaderSiteChorus, nil
	}
	return "", UsageError("", fmt.Sprintf("%q is not a known auth header setting. Use authorization or x-sitechorus.", s))
}

const (
	defaultTimeout = 30 * time.Second
	// defaultEstimateTimeout is how long an estimate (POST /jobs/estimate)
	// may take. With UnSpar one estimate may ask it several times in turn,
	// within the one request.
	defaultEstimateTimeout = 5 * time.Minute
	// localeParam asks WordPress to answer in the language of the logged-in
	// person (localeUser) rather than the site's, as the block editor does.
	localeParam = "_locale"
	localeUser  = "user"
	// maxBodyBytes bounds how much of an answer the client reads.
	maxBodyBytes = 64 << 20
	// probeAuthorization is the non-Bearer value discovery sends, so the
	// discovery document can say whether the Authorization header arrived.
	probeAuthorization = "SiteChorus-Probe"
)

// Config sets up a Client.
type Config struct {
	// SiteURL is the site address, normalized by NormalizeSiteURL.
	SiteURL string
	// Token is the access token or personal access token; empty for
	// anonymous calls.
	Token      string
	AuthHeader AuthHeader
	UserAgent  string
	// Transport overrides the HTTP transport (tests).
	Transport http.RoundTripper
	// Timeout bounds each attempt; zero means 30 seconds.
	Timeout time.Duration
	// EstimateTimeout bounds the wait for an estimate (POST /jobs/estimate),
	// which is sent once; zero means 5 minutes.
	EstimateTimeout time.Duration
	// Sleep waits between attempts; nil uses a real timer.
	Sleep func(context.Context, time.Duration) error
	// Jitter spreads backoff waits; nil uses random jitter.
	Jitter func(time.Duration) time.Duration
	// Now is the clock for Retry-After dates; nil uses time.Now.
	Now func() time.Time
	// Renew, when set, is called once when the site refuses the token with
	// 401 sitechorus_invalid_token. It gets the refused token and returns a
	// new one; the request is then sent once more.
	Renew func(ctx context.Context, rejected string) (string, error)
}

// Client talks to one site's SiteChorus API.
type Client struct {
	siteURL    string
	token      string
	authHeader AuthHeader
	userAgent  string
	http       *http.Client
	sleep      func(context.Context, time.Duration) error
	jitter     func(time.Duration) time.Duration
	now        func() time.Time
	renew      func(context.Context, string) (string, error)
	root       Root
	// estimateTimeout bounds the wait for an estimate's answer.
	estimateTimeout time.Duration

	mu         sync.Mutex
	requestIDs []string
	// login caches the discovery document read with the login.
	login *loginDiscovery
}

// New builds a client. Call Discover, or SetRoot with a known root, before
// Do.
func New(cfg Config) *Client {
	c := &Client{
		siteURL:    cfg.SiteURL,
		token:      cfg.Token,
		authHeader: cfg.AuthHeader,
		userAgent:  cfg.UserAgent,
		sleep:      cfg.Sleep,
		jitter:     cfg.Jitter,
		now:        cfg.Now,
		renew:      cfg.Renew,
	}
	if c.authHeader == "" {
		c.authHeader = AuthHeaderAuthorization
	}
	if c.userAgent == "" {
		c.userAgent = "sitechorus"
	}
	if c.sleep == nil {
		c.sleep = sleepContext
	}
	if c.jitter == nil {
		c.jitter = randomJitter
	}
	if c.now == nil {
		c.now = time.Now
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	c.estimateTimeout = cfg.EstimateTimeout
	if c.estimateTimeout == 0 {
		c.estimateTimeout = defaultEstimateTimeout
	}
	c.http = &http.Client{Transport: cfg.Transport, Timeout: timeout, CheckRedirect: checkRedirect}
	return c
}

// SiteURL returns the site address the client was built for.
func (c *Client) SiteURL() string { return c.siteURL }

// Root returns the API root found by Discover or set by SetRoot.
func (c *Client) Root() Root { return c.root }

// SetRoot uses a known API root instead of discovering it.
func (c *Client) SetRoot(r Root) { c.root = r }

// Request is one call to the API.
type Request struct {
	Method string
	// Route is relative to the API root, such as "/editions/fr".
	Route string
	Query []Param
	// Body is a JSON document, or nil for none.
	Body []byte
	// IdempotencyKey overrides the generated key of a write.
	IdempotencyKey string
	// DryRun asks the plugin to report what a write would do.
	DryRun bool
}

// Response is a successful answer.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	// RequestID is the plugin's X-SiteChorus-Request-Id; empty when it sent
	// none.
	RequestID string
	// IdempotencyKey is the key the write carried; empty for reads.
	IdempotencyKey string
	// Replayed is true when the plugin answered a repeated write with the
	// first result (Idempotent-Replayed: true).
	Replayed bool
	// Attempts counts the requests sent, including retries.
	Attempts int
	// Waits lists the pauses before each retry.
	Waits []time.Duration
}

// Do sends a request to the API root with the token and returns the answer,
// or an *Error. Every request asks for the logged-in person's language
// (_locale=user), alike on every attempt. Writes carry an idempotency key
// that stays the same across retries. Requests that issue or end
// credentials are sent once, and so is an estimate, which waits for its
// answer longer than other requests.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	if c.root.IsZero() {
		return nil, errors.New("wpapi: the API root is not known yet")
	}
	method := strings.ToUpper(req.Method)
	write := IsWrite(method)
	query, body := SetParam(req.Query, localeParam, localeUser), req.Body
	if req.DryRun && write {
		query = SetParam(query, "dry_run", "true")
		var err error
		if body, err = dryRunBody(body); err != nil {
			return nil, err
		}
	}
	target := c.root.URL(req.Route, query)
	if c.token != "" {
		if err := c.checkTokenTransport(target); err != nil {
			return nil, err
		}
	}
	once := IssuesSecrets(method, req.Route)
	key := ""
	if write && !once {
		key = req.IdempotencyKey
		if key == "" {
			key = NewIdempotencyKey()
		}
	}
	attempts, timeout := defaultMaxAttempts, time.Duration(0)
	if once {
		attempts = 1
	}
	estimate := isEstimate(method, req.Route)
	if estimate {
		// A second attempt would only meet the first one still at work on
		// the site, so an estimate gets one attempt and time instead.
		attempts, timeout = 1, c.estimateTimeout
	}
	resp, err := c.send(ctx, method, target, c.header(key), body, attempts, timeout, true)
	if c.renew != nil && c.token != "" && isInvalidToken(err) {
		// The site refused the token, which means it did nothing with the
		// request, so it is safe to send again with a renewed token.
		token, renewErr := c.renew(ctx, c.token)
		if renewErr != nil {
			return nil, renewErr
		}
		c.token = token
		resp, err = c.send(ctx, method, target, c.header(key), body, attempts, timeout, true)
	}
	if estimate && timedOut(ctx, err) {
		return nil, estimateTimedOut(timeout, err)
	}
	if err != nil {
		return nil, err
	}
	resp.IdempotencyKey = key
	resp.Replayed = strings.EqualFold(strings.TrimSpace(resp.Header.Get("Idempotent-Replayed")), "true")
	return resp, nil
}

// noteRequestID keeps the plugin's ID of one answered attempt.
func (c *Client) noteRequestID(header http.Header) {
	id := strings.TrimSpace(header.Get(RequestIDHeader))
	if id == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requestIDs = append(c.requestIDs, id)
}

// RequestIDs lists the plugin's IDs of every attempt Do sent so far, in
// order, including retries and the repeat after a renewed token. Attempts
// the plugin answered without an ID, or that got no answer, are left out.
func (c *Client) RequestIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.requestIDs...)
}

// header holds the token and the idempotency key of a request.
func (c *Client) header(key string) http.Header {
	header := http.Header{}
	if c.token != "" {
		value := "Bearer " + c.token
		if c.authHeader == AuthHeaderSiteChorus {
			header.Set("X-SiteChorus-Authorization", value)
		} else {
			header.Set("Authorization", value)
		}
	}
	if key != "" {
		header.Set("Idempotency-Key", key)
	}
	return header
}

func isInvalidToken(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusUnauthorized && e.Code == CodeInvalidToken
}

// send performs up to attempts tries of one request and returns a 2xx
// answer or an *Error. A timeout above zero bounds each try instead of the
// client's limit. With record, the request ID of every answered try is
// kept for RequestIDs.
func (c *Client) send(ctx context.Context, method, target string, header http.Header, body []byte, attempts int, timeout time.Duration, record bool) (*Response, error) {
	hc := c.http
	if timeout > 0 && timeout != hc.Timeout {
		// http.Client.Timeout bounds every request of a client, so a
		// longer wait for one request needs a client of its own.
		own := *c.http
		own.Timeout = timeout
		hc = &own
	}
	var waits []time.Duration
	for attempt := 1; ; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, method, target, bodyReader(body))
		if err != nil {
			return nil, &Error{Message: "The request could not be built.", Exit: exitUsage, Code: CodeInvalidPath, Err: err}
		}
		for k, v := range header {
			httpReq.Header[k] = append([]string(nil), v...)
		}
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("User-Agent", c.userAgent)
		if body != nil {
			httpReq.Header.Set("Content-Type", "application/json")
		}
		httpResp, err := hc.Do(httpReq)
		var wait time.Duration
		retry := false
		var failure *Error
		var resp *Response
		if err != nil {
			failure = transportError(target, err)
			if retryableTransport(err) {
				retry, wait = true, backoffWait(attempt, c.jitter)
			}
		} else {
			if record {
				c.noteRequestID(httpResp.Header)
			}
			data, readErr := io.ReadAll(io.LimitReader(httpResp.Body, maxBodyBytes))
			httpResp.Body.Close()
			switch {
			case readErr != nil:
				failure = transportError(target, readErr)
				retry, wait = true, backoffWait(attempt, c.jitter)
			case httpResp.StatusCode >= 200 && httpResp.StatusCode < 300:
				resp = &Response{Status: httpResp.StatusCode, Header: httpResp.Header, Body: data, RequestID: strings.TrimSpace(httpResp.Header.Get(RequestIDHeader))}
			default:
				failure = apiError(httpResp.StatusCode, httpResp.Header, data, c.siteURL)
				retry, wait = c.retryForStatus(httpResp, failure, attempt)
			}
		}
		if resp != nil {
			resp.Attempts, resp.Waits = attempt, waits
			return resp, nil
		}
		if !retry || attempt >= attempts {
			return nil, failure
		}
		if err := c.sleep(ctx, wait); err != nil {
			return nil, failure
		}
		waits = append(waits, wait)
	}
}

// retryForStatus decides whether an error answer is worth another try: 5xx
// with backoff, 429 only with a usable Retry-After, and a write still in
// progress after its Retry-After.
func (c *Client) retryForStatus(resp *http.Response, failure *Error, attempt int) (bool, time.Duration) {
	status := resp.StatusCode
	switch {
	case retryableStatus(status):
		return true, backoffWait(attempt, c.jitter)
	case status == http.StatusTooManyRequests,
		status == http.StatusConflict && failure.Code == codeIdempotencyInProgress:
		wait, ok := retryAfter(resp.Header, c.now())
		return ok, wait
	}
	return false, 0
}

// dryRunBody sets dry_run to true in a JSON object body. WordPress reads
// JSON body parameters before query parameters, so a body that says
// "dry_run": false would otherwise turn the preview into a real change.
// Bodies that are not objects carry no parameters and are sent unchanged.
func dryRunBody(body []byte) ([]byte, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return body, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, UsageError("", "The request body is not valid JSON.")
	}
	object, ok := value.(map[string]any)
	if !ok {
		return body, nil
	}
	object["dry_run"] = true
	return json.Marshal(object)
}

func bodyReader(body []byte) io.Reader {
	if body == nil {
		return nil
	}
	return bytes.NewReader(body)
}

// checkTokenTransport refuses to send a token over plain HTTP to a host the
// plugin would refuse it from anyway, so the token never crosses the network
// unencrypted.
func (c *Client) checkTokenTransport(target string) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme == "https" || IsDevelopmentHost(u.Host) {
		return nil
	}
	return &Error{
		Message: "This site's API address uses plain HTTP, so sitechorus did not send your token.",
		Exit:    exitForbidden,
		Code:    CodeHTTPSRequired,
		Hint:    "This site only accepts tokens over HTTPS.",
	}
}

var errUnsafeRedirect = errors.New("redirect refused")

// checkRedirect follows redirects only while nothing can leak or change
// meaning: a request with a token may only move to HTTPS on the same host,
// and a write may not turn into a different method (301, 302 and 303 make a
// POST a GET and drop its body).
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	first := via[0]
	if req.Method != first.Method {
		return errUnsafeRedirect
	}
	carriesToken := strings.HasPrefix(first.Header.Get("Authorization"), "Bearer ") ||
		first.Header.Get("X-SiteChorus-Authorization") != ""
	if !carriesToken {
		return nil
	}
	if !strings.EqualFold(req.URL.Host, first.URL.Host) {
		return errUnsafeRedirect
	}
	if first.URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errUnsafeRedirect
	}
	return nil
}

func transportError(target string, err error) *Error {
	host := target
	if u, perr := url.Parse(target); perr == nil {
		host = u.Scheme + "://" + u.Host
	}
	if errors.Is(err, errUnsafeRedirect) {
		return &Error{
			Message: fmt.Sprintf("%s sent the request on to another address, so sitechorus stopped to keep the request and your token safe.", host),
			Exit:    exitAPI,
			Code:    CodeUnsafeRedirect,
			Hint:    "Use the site's final address, as shown in its WordPress settings.",
			Err:     err,
		}
	}
	reason := err.Error()
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		reason = urlErr.Err.Error()
	}
	return &Error{
		Message: fmt.Sprintf("Could not reach %s (%s).", host, reason),
		Exit:    exitAPI,
		Code:    CodeNetworkError,
		Err:     err,
	}
}

// isEstimate reports whether a request asks for a new estimate, which may
// ask a paid source for prices several times before it answers.
func isEstimate(method, route string) bool {
	return strings.EqualFold(method, http.MethodPost) && normalRoute(route) == "/jobs/estimate"
}

// timedOut reports whether err is the client's own time limit running out
// while the caller still waited, rather than the caller giving up or the
// site answering.
func timedOut(ctx context.Context, err error) bool {
	var e *Error
	return err != nil && ctx.Err() == nil && errors.As(err, &e) && e.Code == CodeNetworkError && errors.Is(e.Err, context.DeadlineExceeded)
}

// estimateTimedOut is the error of an estimate whose answer did not come
// within its time: nothing was started, but the site may still be at work
// on it, and no command can show an estimate that never answered.
func estimateTimedOut(limit time.Duration, err error) *Error {
	return &Error{
		Message: fmt.Sprintf("Stopped waiting for the estimate after %s. Nothing was started, and the site may still be working on it.", waitWords(limit)),
		Exit:    exitAPI,
		Code:    CodeEstimateTimeout,
		Details: map[string]any{"waited_seconds": int(limit.Round(time.Second) / time.Second)},
		Next:    &NextStep{Text: "Ask for a smaller selection, which answers sooner."},
		Err:     err,
	}
}

// waitWords says how long the client waited: "5 minutes", "1 minute",
// "90 seconds".
func waitWords(d time.Duration) string {
	switch {
	case d == time.Minute:
		return "1 minute"
	case d > time.Minute && d%time.Minute == 0:
		return fmt.Sprintf("%d minutes", d/time.Minute)
	case d >= time.Second:
		return fmt.Sprintf("%d seconds", int(d.Round(time.Second)/time.Second))
	}
	return d.String()
}

// NewIdempotencyKey returns a sitechorus- prefixed random UUIDv4.
func NewIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return "sitechorus-" + h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// CheckIdempotencyKey applies the plugin's rule: 1 to 255 visible ASCII
// characters.
func CheckIdempotencyKey(key string) error {
	if len(key) == 0 || len(key) > 255 {
		return UsageError("", "An idempotency key must have 1 to 255 characters.")
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return UsageError("", "An idempotency key may only contain visible ASCII characters, without spaces.")
		}
	}
	return nil
}

// DecodeJSON decodes an answer body, keeping numbers exact. An empty body
// decodes to nil.
func DecodeJSON(body []byte) (any, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, invalidResponse()
	}
	if dec.More() {
		return nil, invalidResponse()
	}
	return v, nil
}

func invalidResponse() *Error {
	return &Error{Message: "The site answered with something that is not JSON.", Exit: exitAPI, Code: CodeInvalidResponse}
}
