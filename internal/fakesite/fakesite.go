// Package fakesite is an httptest fake of the SiteChorus plugin's API for
// tests and the conformance fixture. It follows the plugin's contract
// (api.md and the vendored testdata/openapi.json), not its business rules:
// it keeps enough state for the CLI's flows, and refusals come from a few
// representative fixtures. It is never part of the sitechorus binary.
package fakesite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// FixtureToken is the personal access token the fake accepts by default.
const FixtureToken = "sc_pat_test"

// Scopes the plugin knows.
var AllScopes = []string{"read", "write", "translate", "manage"}

// Mount names served by NewServer next to the main site, each a complete fake
// site under its own path.
const (
	MountSignedOut   = "signed-out"   // every token is answered 401 sitechorus_invalid_token
	MountReadOnly    = "read-only"    // the fixture token holds only read
	MountBroken      = "broken"       // every request answers 500
	MountRateLimited = "rate-limited" // every request answers 429 without Retry-After
	MountPlain       = "plain"        // plain permalinks: only ?rest_route= answers
	MountOlder       = "older"        // a plugin before the agent workflow (Options.Legacy)
)

// Fault is an injected answer. A Fault with Drop closes the connection
// without answering; one with Raw sends that body as text/html; one with
// OAuthError answers in the OAuth error shape with Message as its
// description; otherwise the fake answers with WordPress's error shape.
type Fault struct {
	Status     int
	Code       string
	Message    string
	Details    map[string]any
	RetryAfter string
	Raw        string
	Drop       bool
	OAuthError string
}

// Options configure one fake site.
type Options struct {
	// Plain serves only ?rest_route= addresses, like a site without pretty
	// permalinks.
	Plain bool
	// RESTPrefix replaces wp-json in pretty addresses.
	RESTPrefix string
	// NoLinkHeader leaves out the home page's Link rel="https://api.w.org/".
	NoLinkHeader bool
	// StripAuthorization drops the Authorization header before the plugin
	// sees it, like some hosts do.
	StripAuthorization bool
	// Tokens maps each accepted token to its scopes. Nil accepts
	// FixtureToken with every scope.
	Tokens map[string][]string
	// RejectTokens answers every token with 401 sitechorus_invalid_token.
	RejectTokens bool
	// Always answers every request with this fault.
	Always *Fault
	// APIVersion overrides the API major version in discovery.
	APIVersion int
	// Now is the fake's clock for token and device code lifetimes; nil uses
	// the real time. Site.Advance moves it on.
	Now func() time.Time
	// Legacy behaves like the plugin before the agent workflow (0.1.0): the
	// planned routes answer 404 sitechorus_route_not_found, discovery has no
	// feature flags or limits, and answers carry no next steps, request IDs
	// or dry-run summaries.
	Legacy bool
	// Features overrides discovery's feature flags: a value replaces the
	// fake's own, and nil leaves the flag out, as older plugins do.
	Features map[string]any
	// RunPaidWithoutConfirmation is the site setting that lets runs with a
	// paid source start without a confirmed estimate.
	RunPaidWithoutConfirmation bool
	// Unbuilt names plugin work, such as WorkThemeTexts (the Work…
	// constants in planned.go), whose later routes answer 404
	// sitechorus_route_not_found, like a plugin that has the agent workflow
	// but not those features yet.
	Unbuilt []string
	// NoCompleteVerificationURI leaves verification_uri_complete out of
	// the device authorization, as a site may.
	NoCompleteVerificationURI bool
	// NoDeviceExpiry leaves expires_in out of the device authorization, so
	// the login code's lifetime is unknown.
	NoDeviceExpiry bool
	// NeverScanned is a site whose theme and plugin texts were never
	// scanned: GET /strings lists nothing and names the scan as the next
	// step, and a scan collects the fixture's texts.
	NeverScanned bool
	// IndexNowSender names another plugin that already tells search
	// engines about new and changed pages, such as "Yoast SEO": SiteChorus
	// then tells them only about launches.
	IndexNowSender string
	// DiscouragesSearchEngines is a site that asks search engines not to
	// index it (Settings, Reading): SiteChorus sends nothing to IndexNow.
	DiscouragesSearchEngines bool
}

// Request is one request as the fake received it.
type Request struct {
	Method string
	// URL is the path and query as sent.
	URL string
	// Route is the SiteChorus route, such as "/editions"; empty when the
	// request was not for the SiteChorus namespace.
	Route string
	// Query holds the query parameters without rest_route.
	Query  url.Values
	Header http.Header
	Body   []byte
}

// Site is one fake WordPress site with SiteChorus.
type Site struct {
	opts   Options
	prefix string
	// seo is the state of the SEO check.
	seo seoCheck
	// reusedParts and reusedWords are the texts of earlier runs every
	// estimate with work reuses (ReuseTexts).
	reusedParts, reusedWords int
	// indexLeft is how many pages the link and image index still has to
	// read (BuildIndex); -1 before it has listed them, 0 when it is done.
	indexLeft int

	mu       sync.Mutex
	editions []edition
	objects  []*object
	groupSeq int
	keys     map[string]*keyRecord
	faults   []queuedFault
	requests []Request
	reqSeq   int
	hook     func(Request)

	// Translation runs and sources.
	sources       []*source
	jobs          map[string]*job
	jobSeq        int
	itemSeq       int
	noRunWords    bool
	jobStep       int
	jobRetryAfter string
	failing       map[string]map[string]any
	providerCalls int
	// dismissed holds the runs whose row someone dismissed from Needs
	// attention; offers the languages offered to be translated again.
	dismissed map[string]bool
	offers    map[string]bool

	// The media library, and the parts whose HTML WordPress filters out
	// when they are saved, by post, edition and part key.
	images       []*image
	htmlFiltered map[string][]string

	// Settings, the activity log, and the site's other texts.
	settings   settings
	activity   []*activityEntry
	strings    []*siteString
	scan       stringScan
	menus      []*menu
	siteTexts  map[string]map[string]string
	switcher   []map[string]any
	imports    map[string]*polylangImport
	importSeq  int
	importFail map[string]any
	// importProblems are the verification problems of the next import.
	importProblems []any
	// noPolylang marks a site without Polylang data; importFinished one
	// whose import finished.
	noPolylang, importFinished bool
	// menuItemSeq numbers the items of new menu versions.
	menuItemSeq int
	// indexnow is the IndexNow key, queue and last result; host the host
	// of the last request, which the fake's IndexNow requests name.
	indexnow indexNow
	host     string

	// OAuth state.
	offset       time.Duration
	seq          int
	approveAfter int
	devices      map[string]*deviceGrant
	conns        map[string]*connection
	access       map[string]*accessToken
	refresh      map[string]*refreshToken
}

type queuedFault struct {
	method, route string
	fault         Fault
}

// NewSite builds a fake site served at the root of its server.
func NewSite(opts Options) *Site {
	if opts.RESTPrefix == "" {
		opts.RESTPrefix = "wp-json"
	}
	if opts.Tokens == nil {
		opts.Tokens = map[string][]string{FixtureToken: AllScopes}
	}
	if opts.APIVersion == 0 {
		opts.APIVersion = 1
	}
	texts := seedStrings()
	if opts.NeverScanned {
		texts = nil
	}
	return &Site{
		opts: opts, editions: seedEditions(), objects: seedObjects(), keys: map[string]*keyRecord{}, approveAfter: -1,
		sources: seedSources(opts.has(WorkDeepL)), jobs: map[string]*job{}, failing: map[string]map[string]any{}, jobStep: 2,
		dismissed: map[string]bool{}, offers: map[string]bool{}, images: seedImages(), htmlFiltered: map[string][]string{},
		settings: seedSettings(opts.RunPaidWithoutConfirmation, opts.has(WorkDeepL)), activity: seedActivity(), strings: texts, scan: seedScan(opts.NeverScanned), menus: seedMenus(),
		siteTexts: seedSiteTexts(), imports: map[string]*polylangImport{},
		devices: map[string]*deviceGrant{}, conns: map[string]*connection{fixtureConnection: seedConnection()},
		access: map[string]*accessToken{}, refresh: map[string]*refreshToken{},
	}
}

// Server is a running fake: the main site at the root, and the standard
// mounts under /signed-out, /read-only, /broken, /rate-limited, /plain and
// /older.
type Server struct {
	*httptest.Server
	Site   *Site
	mounts map[string]*Site
}

// NewServer starts a fake with main site options opts. Close it when done.
func NewServer(opts Options) *Server {
	s := &Server{Site: NewSite(opts), mounts: map[string]*Site{
		MountSignedOut:   NewSite(Options{RejectTokens: true}),
		MountReadOnly:    NewSite(Options{Tokens: map[string][]string{FixtureToken: {"read"}}}),
		MountBroken:      NewSite(Options{Always: &Fault{Status: 500, Code: "sitechorus_request_failed", Message: "The site could not handle the request."}}),
		MountRateLimited: NewSite(Options{Always: &Fault{Status: 429, Raw: "Too many requests."}}),
		MountPlain:       NewSite(Options{Plain: true}),
		MountOlder:       NewSite(Options{Legacy: true}),
	}}
	for name, site := range s.mounts {
		site.prefix = "/" + name
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Start starts a fake for a test and closes it when the test ends.
func Start(t testing.TB, opts Options) *Server {
	t.Helper()
	s := NewServer(opts)
	t.Cleanup(s.Close)
	return s
}

// Mount returns a mounted site by name.
func (s *Server) Mount(name string) *Site { return s.mounts[name] }

// MountURL returns the site address of a mount.
func (s *Server) MountURL(name string) string { return s.URL + "/" + name }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	first := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0]
	if site, ok := s.mounts[first]; ok {
		site.ServeHTTP(w, r)
		return
	}
	s.Site.ServeHTTP(w, r)
}

// QueueFaults makes the next requests for method and route answer with the
// faults, one per request. Empty method or route match any.
func (s *Site) QueueFaults(method, route string, faults ...Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range faults {
		s.faults = append(s.faults, queuedFault{method: strings.ToUpper(method), route: route, fault: f})
	}
}

// ClearFaults drops the faults still queued.
func (s *Site) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = nil
}

// Requests returns every request received so far.
func (s *Site) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// RequestsFor returns the requests for one method and SiteChorus route.
func (s *Site) RequestsFor(method, route string) []Request {
	var out []Request
	for _, r := range s.Requests() {
		if r.Method == strings.ToUpper(method) && r.Route == route {
			out = append(out, r)
		}
	}
	return out
}

// BeforeAnswer calls hook with each request after it is recorded and
// before the site answers it, so a test can change the site, or queue a
// fault, between two requests of one command.
func (s *Site) BeforeAnswer(hook func(Request)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hook = hook
}

// ResetRequests forgets the recorded requests.
func (s *Site) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
}

// ServeHTTP answers like WordPress with SiteChorus: the home page, the REST
// index addresses for both permalink styles, and the SiteChorus routes.
func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	path := strings.TrimPrefix(r.URL.Path, s.prefix)
	if path == "" {
		path = "/"
	}
	query := r.URL.Query()
	restRoute, isREST := "", false
	if rr, ok := query["rest_route"]; ok && (path == "/" || path == "/index.php") {
		restRoute, isREST = rr[len(rr)-1], true
		query.Del("rest_route")
	} else if !s.opts.Plain && (path == "/"+s.opts.RESTPrefix || strings.HasPrefix(path, "/"+s.opts.RESTPrefix+"/")) {
		restRoute, isREST = strings.TrimPrefix(path, "/"+s.opts.RESTPrefix), true
	}
	route := ""
	if isREST {
		if lower := strings.ToLower(restRoute); lower == "/"+namespace || strings.HasPrefix(lower, "/"+namespace+"/") {
			route = "/" + strings.Trim(restRoute[len(namespace)+1:], "/")
		}
	}
	recorded := Request{Method: r.Method, URL: r.URL.RequestURI(), Route: route, Query: query, Header: r.Header.Clone(), Body: body}
	s.record(recorded, r.Host)
	s.beforeAnswer(recorded)
	if isREST && route != "" && !s.opts.Legacy {
		w.Header().Set(requestIDHeader, s.nextRequestID())
	}

	if f := s.takeFault(r.Method, route); f != nil {
		s.writeFault(w, *f)
		return
	}
	switch {
	case !isREST && path == "/":
		s.serveHome(w, r)
	case !isREST:
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "<!doctype html><title>Page not found</title><h1>Nothing here</h1>")
	case route == "":
		writeJSON(w, http.StatusNotFound, nil, wpError{Code: "rest_no_route", Message: "No route was found matching the URL and request method.", Data: errorData{Status: 404, Details: map[string]any{}}})
	default:
		s.serveAPI(w, r, route, query, body)
	}
}

const namespace = "sitechorus/v1"

// requestIDHeader carries the ID of each request, as the plugin sends it.
const requestIDHeader = "X-SiteChorus-Request-Id"

func (s *Site) nextRequestID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqSeq++
	return fmt.Sprintf("01JREQ%020d", s.reqSeq)
}

func (s *Site) beforeAnswer(r Request) {
	s.mu.Lock()
	hook := s.hook
	s.mu.Unlock()
	if hook != nil {
		hook(r)
	}
}

func (s *Site) record(r Request, host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
	s.host = host
}

func (s *Site) takeFault(method, route string) *Fault {
	if s.opts.Always != nil {
		f := *s.opts.Always
		return &f
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, q := range s.faults {
		if (q.method == "" || q.method == method) && (q.route == "" || q.route == route) {
			s.faults = append(s.faults[:i], s.faults[i+1:]...)
			f := q.fault
			return &f
		}
	}
	return nil
}

func (s *Site) writeFault(w http.ResponseWriter, f Fault) {
	if f.Drop {
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				conn.Close()
				return
			}
		}
		panic(http.ErrAbortHandler)
	}
	if f.RetryAfter != "" {
		w.Header().Set("Retry-After", f.RetryAfter)
	}
	if f.OAuthError != "" {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, f.Status, nil, oauthError{Error: f.OAuthError, Description: f.Message})
		return
	}
	if f.Raw != "" || f.Code == "" {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.WriteHeader(f.Status)
		fmt.Fprint(w, f.Raw)
		return
	}
	details := f.Details
	if details == nil {
		details = map[string]any{}
	}
	writeJSON(w, f.Status, nil, wpError{Code: f.Code, Message: f.Message, Data: errorData{Status: f.Status, Details: details}})
}

// baseURL is the site address as the request reached it.
func (s *Site) baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + s.prefix
}

// root is the API root the discovery document names.
func (s *Site) root(r *http.Request) string {
	if s.opts.Plain {
		return s.baseURL(r) + "/?rest_route=/" + namespace
	}
	return s.baseURL(r) + "/" + s.opts.RESTPrefix + "/" + namespace
}

// routeURL is the address of a route under the root.
func (s *Site) routeURL(r *http.Request, route string) string {
	return s.root(r) + route
}

func (s *Site) serveHome(w http.ResponseWriter, r *http.Request) {
	if !s.opts.NoLinkHeader {
		index := s.baseURL(r) + "/" + s.opts.RESTPrefix + "/"
		if s.opts.Plain {
			index = s.baseURL(r) + "/?rest_route=/"
		}
		w.Header().Add("Link", fmt.Sprintf(`<%s>; rel="https://api.w.org/"`, index))
	}
	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	fmt.Fprint(w, "<!doctype html><title>Fixture Site</title><h1>Fixture Site</h1>")
}

// caller is the login a request carries.
type caller struct {
	token  string
	scopes []string
	// conn is the connection of an issued token; nil for the fixed tokens
	// of Options.Tokens.
	conn      *connection
	expiresAt *time.Time
	// headerArrived reports whether an Authorization header reached the
	// plugin.
	headerArrived bool
}

func (c caller) loggedIn() bool { return c.token != "" }

func (c caller) has(scope string) bool {
	for _, s := range c.scopes {
		if s == scope {
			return true
		}
	}
	return false
}

func bearer(value string) string {
	if len(value) > 7 && strings.EqualFold(value[:7], "bearer ") {
		return strings.TrimSpace(value[7:])
	}
	return ""
}

func (s *Site) authenticate(r *http.Request) (caller, *Fault) {
	c := caller{}
	auth := r.Header.Get("Authorization")
	if s.opts.StripAuthorization {
		auth = ""
	}
	c.headerArrived = auth != ""
	token := bearer(auth)
	if token == "" {
		token = bearer(r.Header.Get("X-SiteChorus-Authorization"))
	}
	if token == "" {
		return c, nil
	}
	invalid := &Fault{Status: 401, Code: "sitechorus_invalid_token", Message: "Your login is no longer valid. Log in again."}
	if s.opts.RejectTokens {
		return c, invalid
	}
	if scopes, ok := s.opts.Tokens[token]; ok {
		c.token, c.scopes = token, scopes
		return c, nil
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.access[token]
	if !ok || !a.valid(now) {
		return c, invalid
	}
	c.token, c.scopes, c.conn, c.expiresAt = token, a.conn.scopes, a.conn, a.expiresAt
	return c, nil
}

// scope requirements of a route.
const (
	scopeNone  = ""
	scopeLogin = "login"
)

type handler func(s *Site, r *http.Request, c *call) (int, any)

type routeDef struct {
	method  string
	pattern string // OpenAPI form, such as /editions/{id}
	scope   string
	write   bool
	// protocol marks the OAuth endpoints: they ignore bearer tokens, read
	// the raw body, and take part in neither dry runs nor idempotency.
	protocol bool
	// issuesSecret marks POST /tokens: a write that ignores dry_run and
	// Idempotency-Key.
	issuesSecret bool
	handle       handler
	match        *regexp.Regexp
}

// routes lists every route the fake serves. The contract test checks each
// against the vendored OpenAPI document.
var routes = buildRoutes([]routeDef{
	{method: "GET", pattern: "/", scope: scopeNone, handle: (*Site).discovery},
	{method: "GET", pattern: "/me", scope: scopeLogin, handle: (*Site).me},
	{method: "GET", pattern: "/openapi.json", scope: scopeNone, handle: (*Site).openAPI},
	{method: "GET", pattern: "/guide", scope: scopeNone, handle: (*Site).guide},
	{method: "GET", pattern: "/connections", scope: "read", handle: (*Site).listConnections},
	{method: "DELETE", pattern: "/connections/{id}", scope: "write", write: true, handle: (*Site).endConnection},
	{method: "GET", pattern: "/editions", scope: "read", handle: (*Site).listEditions},
	{method: "POST", pattern: "/editions", scope: "manage", write: true, handle: (*Site).createEdition},
	{method: "POST", pattern: "/editions/reorder", scope: "manage", write: true, handle: (*Site).reorderEditions},
	{method: "GET", pattern: "/editions/{id}", scope: "read", handle: (*Site).getEdition},
	{method: "PATCH", pattern: "/editions/{id}", scope: "manage", write: true, handle: (*Site).updateEdition},
	{method: "DELETE", pattern: "/editions/{id}", scope: "manage", write: true, handle: (*Site).deleteEdition},
	{method: "PUT", pattern: "/editions/{id}/market", scope: "manage", write: true, handle: (*Site).setMarket},
	{method: "DELETE", pattern: "/editions/{id}/market", scope: "manage", write: true, handle: (*Site).clearMarket},
	{method: "POST", pattern: "/editions/{id}/launch", scope: "manage", write: true, handle: (*Site).launchEdition},
	{method: "POST", pattern: "/editions/{id}/hide", scope: "manage", write: true, handle: (*Site).hideEdition},
	{method: "POST", pattern: "/editions/{id}/dismiss-offer", scope: "translate", write: true, handle: (*Site).dismissOffer},
	{method: "GET", pattern: "/content", scope: "read", handle: (*Site).listContent},
	{method: "GET", pattern: "/content/{kind}/{id}", scope: "read", handle: (*Site).showContent},
	{method: "POST", pattern: "/content/{kind}/{id}/translations", scope: "write", write: true, handle: (*Site).copyContent},
	{method: "GET", pattern: "/content/{kind}/{id}/segments", scope: "read", handle: (*Site).getSegments},
	{method: "PUT", pattern: "/content/{kind}/{id}/translations/{edition}/segments", scope: "write", write: true, handle: (*Site).putSegments},
	{method: "GET", pattern: "/content/{kind}/{id}/sync", scope: "read", handle: (*Site).getSync},
	{method: "POST", pattern: "/content/{kind}/{id}/sync", scope: "write", write: true, handle: (*Site).postSync},
	{method: "POST", pattern: "/content/{kind}/{id}/mark-up-to-date", scope: "write", write: true, handle: (*Site).markUpToDate},
	{method: "POST", pattern: "/content/{kind}/{id}/conflicts", scope: "write", write: true, handle: (*Site).resolveConflict},
	{method: "GET", pattern: "/coverage", scope: "read", handle: (*Site).coverage},
	{method: "POST", pattern: "/jobs/estimate", scope: "translate", write: true, handle: (*Site).estimateJob},
	{method: "POST", pattern: "/jobs", scope: "translate", write: true, handle: (*Site).createJob},
	{method: "GET", pattern: "/jobs", scope: "read", handle: (*Site).listJobs},
	{method: "GET", pattern: "/jobs/{id}", scope: "read", handle: (*Site).getJob},
	{method: "POST", pattern: "/jobs/{id}/cancel", scope: "translate", write: true, handle: (*Site).cancelJob},
	{method: "POST", pattern: "/jobs/{id}/dismiss", scope: "translate", write: true, handle: (*Site).dismissRun},
	{method: "GET", pattern: "/status", scope: "read", handle: (*Site).siteStatus},
	{method: "GET", pattern: "/sources", scope: "read", handle: (*Site).listSources},
	{method: "GET", pattern: "/sources/{id}", scope: "read", handle: (*Site).getSource},
	{method: "PATCH", pattern: "/sources/{id}", scope: "manage", write: true, handle: (*Site).updateSource},
	{method: "POST", pattern: "/sources/{id}/test", scope: "manage", write: true, handle: (*Site).testSource},
	{method: "PUT", pattern: "/content/{kind}/{id}/equivalents", scope: "write", write: true, handle: (*Site).setEquivalents},
	{method: "POST", pattern: "/content/post/{id}/market-page", scope: "write", write: true, handle: (*Site).setMarketPage},
	{method: "POST", pattern: "/content/{kind}/{id}/role", scope: "write", write: true, handle: (*Site).setRole},
	{method: "GET", pattern: "/settings", scope: "read", handle: (*Site).getSettings},
	{method: "PATCH", pattern: "/settings", scope: "manage", write: true, handle: (*Site).updateSettings},
	{method: "GET", pattern: "/activity", scope: "read", handle: (*Site).listActivity},
	{method: "GET", pattern: "/strings", scope: "read", handle: (*Site).listStrings},
	{method: "PUT", pattern: "/strings/{id}/translations/{edition}", scope: "write", write: true, handle: (*Site).setString},
	{method: "POST", pattern: "/strings/scan", scope: "manage", write: true, handle: (*Site).scanStrings},
	{method: "GET", pattern: "/strings/scan", scope: "read", handle: (*Site).getStringScan},
	{method: "GET", pattern: "/menus", scope: "read", handle: (*Site).listMenus},
	{method: "POST", pattern: "/menus/{id}/translations", scope: "write", write: true, handle: (*Site).translateMenu},
	{method: "PUT", pattern: "/menus/{id}/texts/{edition}", scope: "write", write: true, handle: (*Site).setMenuTexts},
	{method: "GET", pattern: "/site-texts", scope: "read", handle: (*Site).getSiteTexts},
	{method: "PUT", pattern: "/site-texts/{edition}", scope: "write", write: true, handle: (*Site).setSiteTexts},
	{method: "POST", pattern: "/switcher/placements", scope: "manage", write: true, handle: (*Site).placeSwitcher},
	{method: "GET", pattern: "/seo/check", scope: "read", handle: (*Site).seoCheck},
	{method: "POST", pattern: "/seo/check", scope: "translate", write: true, handle: (*Site).startSEOCheck},
	{method: "GET", pattern: "/seo/links", scope: "read", handle: (*Site).seoLinks},
	{method: "GET", pattern: "/seo/images", scope: "read", handle: (*Site).seoImages},
	{method: "GET", pattern: "/seo/titles", scope: "read", handle: (*Site).seoTitles},
	{method: "GET", pattern: "/media/{id}/versions", scope: "read", handle: (*Site).getMediaVersions},
	{method: "PUT", pattern: "/media/{id}/versions/{edition}", scope: "write", write: true, handle: (*Site).setMediaVersion},
	{method: "DELETE", pattern: "/media/{id}/versions/{edition}", scope: "write", write: true, handle: (*Site).removeMediaVersion},
	{method: "POST", pattern: "/imports/polylang", scope: "manage", write: true, handle: (*Site).startImport},
	{method: "GET", pattern: "/imports/{id}", scope: "read", handle: (*Site).getImport},
	{method: "GET", pattern: "/export", scope: "manage", handle: (*Site).export},
	{method: "POST", pattern: "/groups", scope: "write", write: true, handle: (*Site).linkGroup},
	{method: "DELETE", pattern: "/groups/{group}/members/{kind}/{id}", scope: "write", write: true, handle: (*Site).unlinkMember},
	{method: "GET", pattern: "/oauth/metadata", protocol: true, handle: (*Site).oauthMetadata},
	{method: "POST", pattern: "/oauth/device", protocol: true, handle: (*Site).startDevice},
	{method: "POST", pattern: "/oauth/token", protocol: true, handle: (*Site).token},
	{method: "POST", pattern: "/oauth/revoke", protocol: true, handle: (*Site).revoke},
	{method: "POST", pattern: "/tokens", scope: "manage", write: true, issuesSecret: true, handle: (*Site).createToken},
})

func buildRoutes(defs []routeDef) []routeDef {
	for i := range defs {
		expr := regexp.MustCompile(`\\\{[a-z_]+\\\}`).ReplaceAllString(regexp.QuoteMeta(defs[i].pattern), `([^/]+)`)
		defs[i].match = regexp.MustCompile(`(?i)^` + expr + `$`)
	}
	return defs
}

// call is one routed API request.
type call struct {
	caller caller
	params []string
	query  url.Values
	body   map[string]any
	raw    []byte
	dryRun bool
	// route is the SiteChorus route as requested.
	route string
}

func (s *Site) serveAPI(w http.ResponseWriter, r *http.Request, route string, query url.Values, body []byte) {
	var def *routeDef
	var params []string
	for i := range routes {
		if s.unbuilt(routes[i].method, routes[i].pattern) {
			continue
		}
		if m := routes[i].match.FindStringSubmatch(route); m != nil && routes[i].method == r.Method {
			def, params = &routes[i], m[1:]
			break
		}
	}
	if def != nil && def.protocol {
		status, out := def.handle(s, r, &call{query: query, raw: body})
		writeJSON(w, status, nil, out)
		return
	}
	who, fault := s.authenticate(r)
	if fault != nil {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		s.writeFault(w, *fault)
		return
	}
	c := &call{caller: who, params: params, query: query, raw: body, route: route}
	answer := func(status int, out any) {
		if text, ok := out.(markdown); ok {
			writeRaw(w, status, http.Header{"Content-Type": {"text/markdown; charset=UTF-8"}}, []byte(text))
			return
		}
		writeJSON(w, status, nil, s.decorate(w, r, c, def, status, out))
	}
	if def == nil {
		answer(apiError(404, "sitechorus_route_not_found", "No route was found matching the URL and request method.", nil))
		return
	}
	switch {
	case def.scope == scopeNone:
	case !who.loggedIn():
		answer(apiError(401, "sitechorus_authentication_required", "You need to log in to do this.", nil))
		return
	case def.scope != scopeLogin && !who.has(def.scope):
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="insufficient_scope", scope=%q`, def.scope))
		answer(apiError(403, "sitechorus_insufficient_scope", insufficientScopeMessage(def.scope), map[string]any{"scope": def.scope}))
		return
	}
	if def.write {
		if len(bytes.TrimSpace(body)) > 0 {
			if err := json.Unmarshal(body, &c.body); err != nil || c.body == nil {
				answer(apiError(400, "sitechorus_invalid_json", "The request body is not valid JSON.", nil))
				return
			}
		}
		if def.issuesSecret {
			answer(def.handle(s, r, c))
			return
		}
		// WordPress reads JSON body parameters before the query string, so
		// a dry_run in the body wins over one in the query.
		if v, ok := c.body["dry_run"]; ok {
			c.dryRun = v == true
		} else {
			c.dryRun = isTrue(query.Get("dry_run"))
		}
		if !c.dryRun {
			if key := r.Header.Get("Idempotency-Key"); key != "" {
				s.idempotent(w, r, def, c, route, key)
				return
			}
		}
	}
	answer(def.handle(s, r, c))
}

func insufficientScopeMessage(scope string) string {
	names := map[string]string{
		"read":      "read this site's languages and content",
		"write":     "change content on this site",
		"translate": "start translations on this site",
		"manage":    "manage languages on this site",
	}
	return "You do not have permission to " + names[scope] + "."
}

func isTrue(v string) bool {
	return v == "true" || v == "1"
}

type wpError struct {
	Code    string    `json:"code"`
	Message string    `json:"message"`
	Data    errorData `json:"data"`
}

type errorData struct {
	Status    int            `json:"status"`
	Details   map[string]any `json:"details"`
	RequestID string         `json:"request_id,omitempty"`
	NextStep  map[string]any `json:"next_step,omitempty"`
}

// apiError is a handler's error answer.
func apiError(status int, code, message string, details map[string]any) (int, any) {
	if details == nil {
		details = map[string]any{}
	}
	return status, wpError{Code: code, Message: message, Data: errorData{Status: status, Details: details}}
}

func writeJSON(w http.ResponseWriter, status int, header http.Header, v any) {
	if resp, ok := v.(response); ok {
		header, v = resp.header, resp.body
	}
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeRaw(w, status, header, b)
}

// markdown is an answer sent as text/markdown instead of JSON.
type markdown string

// withoutKey drops a field from every object of an answer, as a plugin
// that predates the field would send it.
func withoutKey(v any, key string) any {
	switch v.(type) {
	case wpError, response:
		return v
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var plain any
	if dec.Decode(&plain) != nil {
		return v
	}
	var drop func(any)
	drop = func(x any) {
		switch x := x.(type) {
		case map[string]any:
			delete(x, key)
			for _, child := range x {
				drop(child)
			}
		case []any:
			for _, child := range x {
				drop(child)
			}
		}
	}
	drop(plain)
	return plain
}

func writeRaw(w http.ResponseWriter, status int, header http.Header, b []byte) {
	if header.Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	}
	for k, v := range header {
		w.Header()[k] = v
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
