package wpapi

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Namespace is the plugin's REST namespace. Every request stays inside it.
const Namespace = "sitechorus/v1"

// Param is one query parameter. A list of them keeps the order the caller
// gave, which plain url.Values would sort.
type Param struct {
	Key   string
	Value string
}

// NormalizeSiteURL turns what a person typed into a site address: https:// is
// added when no scheme is given, and the trailing slash, query and fragment
// are dropped. A WordPress site in a subdirectory keeps its path.
func NormalizeSiteURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", UsageError(CodeInvalidPath, "The site address is empty.")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", UsageError(CodeInvalidPath, fmt.Sprintf("%q is not a site address. Use one like https://example.com.", raw))
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", UsageError(CodeInvalidPath, fmt.Sprintf("%q is not a web address. Use one that starts with https://.", raw))
	}
	if u.User != nil {
		return "", UsageError(CodeInvalidPath, "The site address cannot contain a user name or password.")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.RawQuery, u.Fragment, u.RawFragment = "", "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

// Root is the SiteChorus API root of one site. It is either a path root
// (https://example.com/wp-json/sitechorus/v1) or, on sites with plain
// permalinks, a rest_route root (https://example.com/?rest_route=/sitechorus/v1).
type Root struct {
	// base is the root without its rest_route parameter.
	base *url.URL
	// restRoute is the decoded rest_route value; empty for path roots.
	restRoute string
	// otherQuery holds any other query parameters of a rest_route root, still
	// encoded and in their original order.
	otherQuery string
}

// ParseRoot reads an API root such as the discovery document's api.root.
func ParseRoot(raw string) (Root, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return Root{}, fmt.Errorf("the API root %q is not an http or https address", raw)
	}
	u.Fragment, u.RawFragment = "", ""
	r := Root{}
	if u.RawQuery != "" {
		var rest []string
		found := false
		for _, part := range strings.Split(u.RawQuery, "&") {
			key, value, _ := strings.Cut(part, "=")
			if k, err := url.QueryUnescape(key); err == nil && k == "rest_route" && !found {
				v, err := url.QueryUnescape(value)
				if err != nil {
					return Root{}, fmt.Errorf("the API root %q has an unreadable rest_route", raw)
				}
				r.restRoute, found = "/"+strings.Trim(v, "/"), true
				continue
			}
			if part != "" {
				rest = append(rest, part)
			}
		}
		if found {
			r.otherQuery = strings.Join(rest, "&")
			u.RawQuery = ""
		}
	}
	if r.restRoute == "" {
		if u.RawQuery != "" {
			return Root{}, fmt.Errorf("the API root %q has a query but no rest_route", raw)
		}
		u.Path = strings.TrimRight(u.Path, "/")
		u.RawPath = ""
	}
	r.base = u
	return r, nil
}

// String returns the root as an address.
func (r Root) String() string {
	if r.base == nil {
		return ""
	}
	if r.restRoute == "" {
		return r.base.String()
	}
	return r.URL("", nil)
}

// IsZero reports whether the root is unset.
func (r Root) IsZero() bool { return r.base == nil }

// Host returns the root's host with its port.
func (r Root) Host() string {
	if r.base == nil {
		return ""
	}
	return r.base.Host
}

// URL builds the address for route (such as "/editions/fr") with the query
// parameters in the given order. It is the one place request URLs are built,
// so both root styles work for every request: for a rest_route root the route
// is appended to the rest_route value and the query parameters stay separate.
// Route segments are percent-encoded; slashes between them are kept.
func (r Root) URL(route string, query []Param) string {
	segments := routeSegments(route)
	var b strings.Builder
	if r.restRoute == "" {
		b.WriteString(r.base.String())
		for _, s := range segments {
			b.WriteByte('/')
			b.WriteString(url.PathEscape(s))
		}
		if route == "/" {
			b.WriteByte('/')
		}
		if q := encodeQuery(query); q != "" {
			b.WriteByte('?')
			b.WriteString(q)
		}
		return b.String()
	}
	base := *r.base
	base.RawQuery = ""
	b.WriteString(base.String())
	b.WriteString("?rest_route=")
	b.WriteString(escapeRoute(r.restRoute))
	for _, s := range segments {
		b.WriteByte('/')
		b.WriteString(queryEscapeKeepColon(s))
	}
	if route == "/" {
		b.WriteByte('/')
	}
	if r.otherQuery != "" {
		b.WriteByte('&')
		b.WriteString(r.otherQuery)
	}
	if q := encodeQuery(query); q != "" {
		b.WriteByte('&')
		b.WriteString(q)
	}
	return b.String()
}

func routeSegments(route string) []string {
	var out []string
	for _, s := range strings.Split(route, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func escapeRoute(route string) string {
	parts := strings.Split(route, "/")
	for i, p := range parts {
		parts[i] = queryEscapeKeepColon(p)
	}
	return strings.Join(parts, "/")
}

// queryEscapeKeepColon escapes a rest_route segment for a query value. Colons
// stay readable; WordPress decodes either form.
func queryEscapeKeepColon(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "%3A", ":")
}

func encodeQuery(query []Param) string {
	parts := make([]string, 0, len(query))
	for _, p := range query {
		parts = append(parts, url.QueryEscape(p.Key)+"="+url.QueryEscape(p.Value))
	}
	return strings.Join(parts, "&")
}

// SetParam returns query with every key parameter replaced by one key=value.
func SetParam(query []Param, key, value string) []Param {
	out := make([]Param, 0, len(query)+1)
	for _, p := range query {
		if p.Key != key {
			out = append(out, p)
		}
	}
	return append(out, Param{Key: key, Value: value})
}

var versionSegment = regexp.MustCompile(`^v[0-9]+$`)

// ParseRoute confines a path a person typed to the SiteChorus namespace and
// splits off its query. It accepts "/editions", "editions",
// "/sitechorus/v1/editions" and "/wp-json/sitechorus/v1/editions", and refuses
// full addresses, "." and ".." segments, other namespaces and a rest_route
// parameter.
func ParseRoute(input string) (string, []Param, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return "", nil, invalidPath("Give a path inside the SiteChorus API, such as /editions.")
	}
	pathPart, rawQuery, _ := strings.Cut(raw, "?")
	if strings.Contains(pathPart, "#") {
		return "", nil, invalidPath("A path cannot contain #.")
	}
	if strings.Contains(pathPart, "://") || strings.HasPrefix(pathPart, "//") || strings.Contains(pathPart, "\\") {
		return "", nil, invalidPath("Give a path inside the SiteChorus API, such as /editions, not a full address.")
	}
	if u, err := url.Parse(pathPart); err != nil || u.Scheme != "" || u.Host != "" {
		return "", nil, invalidPath("Give a path inside the SiteChorus API, such as /editions, not a full address.")
	}
	var segments []string
	for _, s := range strings.Split(pathPart, "/") {
		if s == "" {
			continue
		}
		decoded, err := url.PathUnescape(s)
		if err != nil {
			return "", nil, invalidPath(fmt.Sprintf("The path segment %q is not encoded correctly.", s))
		}
		if decoded == "." || decoded == ".." {
			return "", nil, invalidPath("A path cannot contain . or .. segments.")
		}
		if strings.ContainsAny(decoded, "/\\") {
			return "", nil, invalidPath("A path segment cannot contain an encoded slash.")
		}
		if hasControl(decoded) {
			return "", nil, invalidPath("A path cannot contain control characters.")
		}
		segments = append(segments, decoded)
	}
	if len(segments) > 0 && segments[0] == "wp-json" {
		segments = segments[1:]
		if !(len(segments) >= 2 && segments[0] == "sitechorus" && segments[1] == "v1") {
			return "", nil, otherNamespace()
		}
	}
	if len(segments) >= 2 && versionSegment.MatchString(segments[1]) && segments[0] != "editions" {
		if segments[0] != "sitechorus" || segments[1] != "v1" {
			return "", nil, otherNamespace()
		}
		segments = segments[2:]
	} else if len(segments) == 1 && segments[0] == "sitechorus" {
		return "", nil, otherNamespace()
	}
	query, err := parseQuery(rawQuery)
	if err != nil {
		return "", nil, err
	}
	return "/" + strings.Join(segments, "/"), query, nil
}

func parseQuery(raw string) ([]Param, error) {
	var out []Param
	if raw == "" {
		return nil, nil
	}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		key, err1 := url.QueryUnescape(k)
		value, err2 := url.QueryUnescape(v)
		if err1 != nil || err2 != nil {
			return nil, invalidPath(fmt.Sprintf("The query part %q is not encoded correctly.", part))
		}
		if err := CheckQueryKey(key); err != nil {
			return nil, err
		}
		out = append(out, Param{Key: key, Value: value})
	}
	return out, nil
}

// CheckQueryKey refuses query parameters that would leave the namespace.
func CheckQueryKey(key string) error {
	if strings.EqualFold(strings.TrimSpace(key), "rest_route") {
		return invalidPath("The rest_route parameter cannot be set; give the route as the path.")
	}
	return nil
}

func hasControl(s string) bool {
	for _, c := range s {
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

func invalidPath(message string) *Error {
	return UsageError(CodeInvalidPath, message)
}

func otherNamespace() *Error {
	return invalidPath("sitechorus api only reaches the SiteChorus API (" + Namespace + "). Give a path such as /editions.")
}

// normalRoute lower-cases a route and drops its trailing slash, the way
// WordPress matches routes.
func normalRoute(route string) string {
	return strings.ToLower("/" + strings.Trim(route, "/"))
}

// IsWrite reports whether method changes something.
func IsWrite(method string) bool {
	switch strings.ToUpper(method) {
	case "GET", "HEAD", "OPTIONS":
		return false
	}
	return true
}

// IssuesSecrets reports whether a request hands out or ends credentials. Such
// requests are sent once and never retried automatically.
func IssuesSecrets(method, route string) bool {
	if !IsWrite(method) {
		return false
	}
	switch normalRoute(route) {
	case "/tokens", "/oauth/token", "/oauth/device", "/oauth/revoke":
		return true
	}
	return false
}

// RefusedRawWrite explains why the raw api commands do not send a write to a
// login route, or returns nil. Those routes use form encoding, take neither a
// dry run nor an idempotency key, and issue secrets.
func RefusedRawWrite(method, route string) error {
	if !IsWrite(method) {
		return nil
	}
	const intro = "This route handles logins and tokens, so sitechorus api does not send to it. "
	switch normalRoute(route) {
	case "/oauth/device", "/oauth/token", "/oauth/register":
		return &Error{Message: intro + "Run `sitechorus login <url>` instead.", Exit: exitUsage, Code: CodeRefusedRoute}
	case "/oauth/revoke":
		return &Error{Message: intro + "Run `sitechorus logout` instead.", Exit: exitUsage, Code: CodeRefusedRoute}
	case "/tokens":
		return &Error{Message: intro + "Run `sitechorus auth token create` instead.", Exit: exitUsage, Code: CodeRefusedRoute}
	}
	return nil
}

// IsDevelopmentHost reports whether host is one the plugin accepts tokens
// from over plain HTTP: localhost, 127.0.0.1, *.test and *.local.
func IsDevelopmentHost(host string) bool {
	h := host
	if hostOnly, _, err := net.SplitHostPort(host); err == nil {
		h = hostOnly
	}
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	return h == "localhost" || h == "127.0.0.1" || strings.HasSuffix(h, ".test") || strings.HasSuffix(h, ".local")
}
