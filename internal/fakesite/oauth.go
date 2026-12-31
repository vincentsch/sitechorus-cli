package fakesite

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Lifetimes from the plugin's api.md.
const (
	accessLifetime      = time.Hour
	refreshIdleLifetime = 30 * 24 * time.Hour
	refreshMaxLifetime  = 90 * 24 * time.Hour
	// reuseGrace is how long a rotated refresh token still yields a new
	// pair instead of ending the connection.
	reuseGrace     = 30 * time.Second
	deviceLifetime = 600
	deviceInterval = 5
)

// builtinClients are the plugin's public clients.
var builtinClients = map[string]string{
	"sitechorus-cli": "SiteChorus CLI",
	"sitechorus-mcp": "SiteChorus MCP",
}

type deviceState int

const (
	devicePending deviceState = iota
	deviceApproved
	deviceDenied
	deviceUsed
)

type deviceGrant struct {
	code, userCode, clientID string
	scopes                   []string
	expiresAt                time.Time
	state                    deviceState
	// pendingPolls counts the polls answered authorization_pending.
	pendingPolls int
}

type connection struct {
	id, kind, name, clientID string
	scopes                   []string
	createdAt, loginAt       time.Time
	expiresAt                *time.Time
	revoked                  bool
}

type accessToken struct {
	conn      *connection
	expiresAt *time.Time
}

type refreshToken struct {
	conn     *connection
	lastUsed time.Time
	// rotatedAt is set once the token was exchanged.
	rotatedAt *time.Time
}

// now is the fake's clock: Options.Now, or the real time, moved on by
// Advance.
func (s *Site) now() time.Time {
	base := time.Now()
	if s.opts.Now != nil {
		base = s.opts.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return base.Add(s.offset).UTC()
}

// Advance moves the fake's clock on, so tokens and device codes expire.
func (s *Site) Advance(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.offset += d
}

// ApproveDevices approves every pending device login, as if the person
// clicked Approve. With scopes, the person narrowed the request to them.
func (s *Site) ApproveDevices(scopes ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.state == devicePending {
			d.state = deviceApproved
			if len(scopes) > 0 {
				d.scopes = intersect(d.scopes, scopes)
			}
		}
	}
}

// DenyDevices denies every pending device login.
func (s *Site) DenyDevices() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.state == devicePending {
			d.state = deviceDenied
		}
	}
}

// ApproveAfterPolls makes each device login approve itself after it was
// polled n times with authorization_pending, so a test can watch the CLI
// wait. A negative n turns this off.
func (s *Site) ApproveAfterPolls(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approveAfter = n
}

// TokenAccepted reports whether the fake accepts token for API requests.
func (s *Site) TokenAccepted(token string) bool {
	if _, ok := s.opts.Tokens[token]; ok {
		return !s.opts.RejectTokens
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.access[token]
	return ok && a.valid(now)
}

// RefreshAccepted reports whether a refresh token would still be exchanged
// (it is current and its connection is active).
func (s *Site) RefreshAccepted(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, ok := s.refresh[token]
	return ok && !rt.conn.revoked && rt.rotatedAt == nil
}

// GrantCount counts the token requests of one grant type, such as
// refresh_token.
func (s *Site) GrantCount(grantType string) int {
	n := 0
	for _, r := range s.RequestsFor("POST", "/oauth/token") {
		if form, err := url.ParseQuery(string(r.Body)); err == nil && form.Get("grant_type") == grantType {
			n++
		}
	}
	return n
}

func (a *accessToken) valid(now time.Time) bool {
	return !a.conn.revoked && (a.expiresAt == nil || now.Before(*a.expiresAt))
}

// secret makes a token that is unique per site and repeatable from run to
// run, so golden files stay stable.
func (s *Site) secret(prefix string) string {
	s.seq++
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", s.prefix, prefix, s.seq)))
	return prefix + base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Site) userCode() string {
	s.seq++
	if len(s.devices) == 0 {
		return "WDJB-MJHT"
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|user|%d", s.prefix, s.seq)))
	const letters = "BCDFGHJKLMNPQRSTVWXZ"
	var b strings.Builder
	for i := 0; i < 8; i++ {
		if i == 4 {
			b.WriteByte('-')
		}
		b.WriteByte(letters[int(sum[i])%len(letters)])
	}
	return b.String()
}

func (s *Site) newConnection(kind, name, clientID string, scopes []string, now time.Time) *connection {
	s.seq++
	c := &connection{
		id: fmt.Sprintf("01JC0NNECT10N%013d", s.seq), kind: kind, name: name, clientID: clientID,
		scopes: scopes, createdAt: now, loginAt: now,
	}
	s.conns[c.id] = c
	return c
}

// issuePair issues an access and a refresh token in conn. The caller holds
// s.mu.
func (s *Site) issuePair(r *http.Request, conn *connection, now time.Time) map[string]any {
	access, refresh := s.secret("sc_at_"), s.secret("sc_rt_")
	exp := now.Add(accessLifetime)
	s.access[access] = &accessToken{conn: conn, expiresAt: &exp}
	s.refresh[refresh] = &refreshToken{conn: conn, lastUsed: now}
	return map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessLifetime / time.Second),
		"refresh_token": refresh,
		"scope":         strings.Join(conn.scopes, " "),
		"site":          map[string]any{"url": s.baseURL(r) + "/", "name": "Fixture Site", "api_root": s.root(r)},
	}
}

// response is a handler answer with extra headers.
type response struct {
	header http.Header
	body   any
}

func noStore(v any) response {
	h := http.Header{}
	h.Set("Cache-Control", "no-store")
	return response{header: h, body: v}
}

type oauthError struct {
	Error       string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

func oauthFail(status int, code, description string) (int, any) {
	return status, noStore(oauthError{Error: code, Description: description})
}

// form reads a form-encoded body, or a JSON one when allowJSON is set.
func form(r *http.Request, body []byte, allowJSON bool) (url.Values, bool) {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case ct == "application/x-www-form-urlencoded":
		v, err := url.ParseQuery(string(body))
		return v, err == nil
	case ct == "application/json" && allowJSON:
		var m map[string]any
		if json.Unmarshal(body, &m) != nil {
			return nil, false
		}
		v := url.Values{}
		for k, x := range m {
			if str, ok := x.(string); ok {
				v.Set(k, str)
			}
		}
		return v, true
	}
	return nil, false
}

func (s *Site) oauthMetadata(r *http.Request, c *call) (int, any) {
	return 200, noStore(map[string]any{
		"issuer":                                s.baseURL(r),
		"authorization_endpoint":                s.baseURL(r) + "/wp-admin/admin.php?page=sitechorus-authorize",
		"token_endpoint":                        s.routeURL(r, "/oauth/token"),
		"device_authorization_endpoint":         s.routeURL(r, "/oauth/device"),
		"registration_endpoint":                 s.routeURL(r, "/oauth/register"),
		"revocation_endpoint":                   s.routeURL(r, "/oauth/revoke"),
		"scopes_supported":                      AllScopes,
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (s *Site) startDevice(r *http.Request, c *call) (int, any) {
	f, ok := form(r, c.raw, true)
	if !ok {
		return oauthFail(400, "invalid_request", "Send the request form-encoded.")
	}
	clientID := f.Get("client_id")
	if _, known := builtinClients[clientID]; !known {
		return oauthFail(401, "invalid_client", "This tool is not known to the site.")
	}
	scopes := AllScopes
	if raw := strings.TrimSpace(f.Get("scope")); raw != "" {
		scopes = strings.Fields(raw)
		for _, sc := range scopes {
			if !contains(AllScopes, sc) {
				return oauthFail(400, "invalid_scope", fmt.Sprintf("%q is not a scope this site knows.", sc))
			}
		}
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := &deviceGrant{code: s.secret("sc_dc_"), userCode: s.userCode(), clientID: clientID, scopes: scopes, expiresAt: now.Add(deviceLifetime * time.Second)}
	s.devices[d.code] = d
	verify := s.baseURL(r) + "/wp-admin/admin.php?page=sitechorus-connect"
	answer := map[string]any{
		"device_code":               d.code,
		"user_code":                 d.userCode,
		"verification_uri":          verify,
		"verification_uri_complete": verify + "&user_code=" + d.userCode,
		"expires_in":                deviceLifetime,
		"interval":                  deviceInterval,
	}
	if s.opts.NoCompleteVerificationURI {
		delete(answer, "verification_uri_complete")
	}
	if s.opts.NoDeviceExpiry {
		delete(answer, "expires_in")
	}
	return 200, noStore(answer)
}

func (s *Site) token(r *http.Request, c *call) (int, any) {
	f, ok := form(r, c.raw, false)
	if !ok {
		return oauthFail(400, "invalid_request", "Send the request form-encoded.")
	}
	clientID := f.Get("client_id")
	if _, known := builtinClients[clientID]; !known {
		return oauthFail(401, "invalid_client", "This tool is not known to the site.")
	}
	switch f.Get("grant_type") {
	case "urn:ietf:params:oauth:grant-type:device_code":
		return s.deviceToken(r, f.Get("device_code"), clientID)
	case "refresh_token":
		return s.refreshToken(r, f.Get("refresh_token"), clientID)
	}
	return oauthFail(400, "unsupported_grant_type", "This grant type is not supported.")
}

func (s *Site) deviceToken(r *http.Request, code, clientID string) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[code]
	if !ok || d.clientID != clientID || d.state == deviceUsed {
		return oauthFail(400, "invalid_grant", "This code is not valid.")
	}
	if !now.Before(d.expiresAt) {
		return oauthFail(400, "expired_token", "The code expired.")
	}
	if d.state == devicePending && s.approveAfter >= 0 && d.pendingPolls >= s.approveAfter {
		d.state = deviceApproved
	}
	switch d.state {
	case devicePending:
		d.pendingPolls++
		return oauthFail(400, "authorization_pending", "The login has not been approved yet.")
	case deviceDenied:
		d.state = deviceUsed
		return oauthFail(400, "access_denied", "The login was denied.")
	}
	d.state = deviceUsed
	device := "CLI"
	conn := s.newConnection("oauth", device, clientID, d.scopes, now)
	return 200, noStore(s.issuePair(r, conn, now))
}

func (s *Site) refreshToken(r *http.Request, token, clientID string) (int, any) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, ok := s.refresh[token]
	if !ok || rt.conn.revoked || rt.conn.clientID != clientID {
		return oauthFail(400, "invalid_grant", "This refresh token is not valid.")
	}
	if now.Sub(rt.lastUsed) > refreshIdleLifetime || now.Sub(rt.conn.loginAt) > refreshMaxLifetime {
		return oauthFail(400, "invalid_grant", "This login has expired.")
	}
	if rt.rotatedAt != nil {
		if now.Sub(*rt.rotatedAt) > reuseGrace {
			// A rotated refresh token used again after the grace period
			// ends the whole connection.
			rt.conn.revoked = true
			return oauthFail(400, "invalid_grant", "This refresh token was already used.")
		}
		return 200, noStore(s.issuePair(r, rt.conn, now))
	}
	rotated := now
	rt.rotatedAt = &rotated
	return 200, noStore(s.issuePair(r, rt.conn, now))
}

func (s *Site) revoke(r *http.Request, c *call) (int, any) {
	f, ok := form(r, c.raw, false)
	if !ok || f.Get("token") == "" {
		return oauthFail(400, "invalid_request", "Name the token to revoke.")
	}
	token := f.Get("token")
	s.mu.Lock()
	defer s.mu.Unlock()
	var conn *connection
	if a, ok := s.access[token]; ok {
		conn = a.conn
	} else if rt, ok := s.refresh[token]; ok {
		conn = rt.conn
	}
	if conn != nil && conn.kind != "personal" {
		if f.Get("client_id") == "" {
			return oauthFail(400, "invalid_request", "Name the client.")
		}
		if f.Get("client_id") != conn.clientID {
			conn = nil
		}
	}
	if conn != nil {
		conn.revoked = true
	}
	return 200, noStore(map[string]any{})
}

// createToken is POST /tokens: a personal access token for the caller.
func (s *Site) createToken(r *http.Request, c *call) (int, any) {
	for key := range c.body {
		if key != "name" && key != "scopes" && key != "expires_in_days" {
			return apiError(400, "sitechorus_invalid_parameter", fmt.Sprintf("%s is not a field of this request.", key), map[string]any{"params": map[string]any{key: "Unknown field."}})
		}
	}
	name, _ := c.body["name"].(string)
	if strings.TrimSpace(name) == "" || len(name) > 100 {
		return apiError(400, "sitechorus_invalid_token_name", "Give the token a name of 1 to 100 characters.", nil)
	}
	rawScopes, ok := c.body["scopes"].([]any)
	if !ok || len(rawScopes) == 0 {
		return apiError(400, "sitechorus_invalid_parameter", "scopes must be a list of scopes.", map[string]any{"params": map[string]any{"scopes": "Use a list such as [\"read\"]."}})
	}
	var scopes []string
	for _, x := range rawScopes {
		sc, ok := x.(string)
		if !ok || !contains(AllScopes, sc) {
			return apiError(400, "sitechorus_invalid_scope", fmt.Sprintf("%v is not a scope this site knows.", x), nil)
		}
		if !c.caller.has(sc) {
			return apiError(400, "sitechorus_invalid_scope", fmt.Sprintf("You cannot give a token the %s scope.", sc), map[string]any{"scope": sc})
		}
		scopes = append(scopes, sc)
	}
	days := 90
	if v, present := c.body["expires_in_days"]; present {
		n, ok := v.(float64)
		if !ok || n != math.Trunc(n) || n < 1 || n > 365 {
			return apiError(400, "sitechorus_invalid_expiry", "expires_in_days must be a whole number from 1 to 365.", nil)
		}
		days = int(n)
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	conn := s.newConnection("personal", name, "", scopes, now)
	exp := now.Add(time.Duration(days) * 24 * time.Hour)
	conn.expiresAt = &exp
	token := s.secret("sc_pat_")
	s.access[token] = &accessToken{conn: conn, expiresAt: &exp}
	return 201, map[string]any{"token": token, "token_type": "Bearer", "connection": conn.view()}
}

func (c *connection) view() map[string]any {
	var client any
	if name, ok := builtinClients[c.clientID]; ok {
		client = map[string]any{"id": c.clientID, "name": name}
	}
	var expires any
	if c.expiresAt != nil {
		expires = c.expiresAt.Format(time.RFC3339)
	}
	return map[string]any{
		"id": c.id, "kind": c.kind, "name": c.name, "user_id": 1, "client": client, "scopes": c.scopes,
		"created_at": c.createdAt.Format(time.RFC3339), "expires_at": expires,
		"last_used_at": nil, "last_used_from": nil,
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func intersect(a, b []string) []string {
	var out []string
	for _, v := range a {
		if contains(b, v) {
			out = append(out, v)
		}
	}
	return out
}
