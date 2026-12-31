package wpapi

import (
	"errors"
	"strings"
	"testing"
)

func TestRootURL(t *testing.T) {
	query := []Param{{"limit", "50"}, {"cursor", "abc"}}
	for _, tc := range []struct {
		root, route string
		query       []Param
		want        string
	}{
		{"https://example.com/wp-json/sitechorus/v1", "/editions", query, "https://example.com/wp-json/sitechorus/v1/editions?limit=50&cursor=abc"},
		{"https://example.com/?rest_route=/sitechorus/v1", "/editions", query, "https://example.com/?rest_route=/sitechorus/v1/editions&limit=50&cursor=abc"},
		{"https://example.com/index.php?rest_route=/sitechorus/v1", "/editions/de", nil, "https://example.com/index.php?rest_route=/sitechorus/v1/editions/de"},
		{"https://example.com/index.php?rest_route=%2Fsitechorus%2Fv1", "/editions", nil, "https://example.com/index.php?rest_route=/sitechorus/v1/editions"},
		{"https://example.com/wp-json/sitechorus/v1/", "/", nil, "https://example.com/wp-json/sitechorus/v1/"},
		{"https://example.com/?rest_route=/sitechorus/v1", "/", nil, "https://example.com/?rest_route=/sitechorus/v1/"},
		{"https://example.com/blog/wp-json/sitechorus/v1", "/editions/a b", []Param{{"q", "x&y"}}, "https://example.com/blog/wp-json/sitechorus/v1/editions/a%20b?q=x%26y"},
		{"https://example.com/?rest_route=/sitechorus/v1", "/editions/a&b", []Param{{"dry_run", "true"}}, "https://example.com/?rest_route=/sitechorus/v1/editions/a%26b&dry_run=true"},
		{"https://example.com/?lang=de&rest_route=/sitechorus/v1", "/me", nil, "https://example.com/?rest_route=/sitechorus/v1/me&lang=de"},
	} {
		root, err := ParseRoot(tc.root)
		if err != nil {
			t.Fatalf("ParseRoot(%q): %v", tc.root, err)
		}
		if got := root.URL(tc.route, tc.query); got != tc.want {
			t.Errorf("%s + %s:\n got %s\nwant %s", tc.root, tc.route, got, tc.want)
		}
	}
	for _, bad := range []string{"ftp://example.com/x", "/wp-json/sitechorus/v1", "https://example.com/?page=2"} {
		if _, err := ParseRoot(bad); err == nil {
			t.Errorf("ParseRoot(%q) accepted a root it cannot use", bad)
		}
	}
}

func TestNormalizeSiteURL(t *testing.T) {
	for in, want := range map[string]string{
		"example.com":               "https://example.com",
		"https://Example.com/":      "https://example.com",
		"http://localhost:8080/":    "http://localhost:8080",
		"example.com/blog/?x=1#top": "https://example.com/blog",
	} {
		got, err := NormalizeSiteURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeSiteURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://example.com", "https://user:pw@example.com"} {
		if _, err := NormalizeSiteURL(bad); err == nil {
			t.Errorf("NormalizeSiteURL(%q) accepted a bad address", bad)
		}
	}
}

func TestParseRouteConfinesPaths(t *testing.T) {
	for in, want := range map[string]string{
		"/editions":                         "/editions",
		"editions/de":                       "/editions/de",
		"/sitechorus/v1/editions":           "/editions",
		"/wp-json/sitechorus/v1/editions/":  "/editions",
		"/editions/v2":                      "/editions/v2",
		"/":                                 "/",
		"/oauth/metadata":                   "/oauth/metadata",
		"/editions/caf%C3%A9":               "/editions/café",
		"/content/post/12/translations?x=1": "/content/post/12/translations",
	} {
		route, _, err := ParseRoute(in)
		if err != nil || route != want {
			t.Errorf("ParseRoute(%q) = %q, %v; want %q", in, route, err, want)
		}
	}
	_, query, err := ParseRoute("/editions?limit=50&cursor=a%2Bb")
	if err != nil || len(query) != 2 || query[0] != (Param{"limit", "50"}) || query[1] != (Param{"cursor", "a+b"}) {
		t.Fatalf("query = %v, %v", query, err)
	}
	for _, bad := range []string{
		"https://other.example/x", "//other.example/x", "http:/x",
		"/editions/../me", "/editions/%2e%2e/me", "/a/./b", "/editions%2F..%2Fme",
		"/wp/v2/posts", "/wp-json/wp/v2/users", "/sitechorus/v2/editions", "/sitechorus",
		"/editions?rest_route=/wp/v2/users", "", "/editions#x",
	} {
		_, _, err := ParseRoute(bad)
		var e *Error
		if !errors.As(err, &e) || e.Exit != 1 || e.Code != CodeInvalidPath {
			t.Errorf("ParseRoute(%q) = %v; want exit 1 %s", bad, err, CodeInvalidPath)
		}
	}
}

func TestLoginRoutesAreRefusedAndSentOnce(t *testing.T) {
	for _, tc := range []struct {
		method, route string
		refused, once bool
		points        string
	}{
		{"POST", "/tokens", true, true, "auth token create"},
		{"POST", "/Tokens/", true, true, "auth token create"},
		{"POST", "/oauth/token", true, true, "sitechorus login"},
		{"POST", "/oauth/device", true, true, "sitechorus login"},
		{"POST", "/oauth/register", true, false, "sitechorus login"},
		{"POST", "/oauth/revoke", true, true, "sitechorus logout"},
		{"GET", "/oauth/metadata", false, false, ""},
		{"GET", "/oauth/clients", false, false, ""},
		{"DELETE", "/oauth/clients/01J", false, false, ""},
		{"DELETE", "/connections/01J", false, false, ""},
		{"GET", "/connections", false, false, ""},
		{"POST", "/editions", false, false, ""},
	} {
		err := RefusedRawWrite(tc.method, tc.route)
		if (err != nil) != tc.refused {
			t.Errorf("%s %s refused = %v, want %v", tc.method, tc.route, err, tc.refused)
		}
		if err != nil {
			var e *Error
			if !errors.As(err, &e) || e.Exit != 1 || !strings.Contains(e.Message, tc.points) {
				t.Errorf("%s %s: %v does not point to %q", tc.method, tc.route, err, tc.points)
			}
		}
		if got := IssuesSecrets(tc.method, tc.route); got != tc.once {
			t.Errorf("IssuesSecrets(%s %s) = %v, want %v", tc.method, tc.route, got, tc.once)
		}
	}
}

func TestExitCodeForStatus(t *testing.T) {
	for status, want := range map[int]int{400: 1, 409: 1, 422: 1, 401: 3, 403: 4, 404: 5, 429: 6, 500: 2, 502: 2, 503: 2, 504: 2} {
		if got := ExitCodeForStatus(status); got != want {
			t.Errorf("status %d: exit %d, want %d", status, got, want)
		}
	}
}

func TestIdempotencyKeys(t *testing.T) {
	a, b := NewIdempotencyKey(), NewIdempotencyKey()
	if a == b || !strings.HasPrefix(a, "sitechorus-") || len(a) != len("sitechorus-")+36 || a[len("sitechorus-")+14] != '4' {
		t.Fatalf("keys %q %q are not sitechorus- prefixed UUIDv4s", a, b)
	}
	if CheckIdempotencyKey("my-key-1") != nil || CheckIdempotencyKey("") == nil || CheckIdempotencyKey("has space") == nil || CheckIdempotencyKey(strings.Repeat("k", 256)) == nil {
		t.Fatal("idempotency key validation does not follow the plugin's rule")
	}
}

func TestDevelopmentHosts(t *testing.T) {
	for host, want := range map[string]bool{"localhost": true, "127.0.0.1:8080": true, "shop.test": true, "site.local": true, "example.com": false, "test.example.com": false} {
		if got := IsDevelopmentHost(host); got != want {
			t.Errorf("IsDevelopmentHost(%q) = %v", host, got)
		}
	}
}
