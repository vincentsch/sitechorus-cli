// Package sites keeps the saved sites. A saved site is a profile in rungrad's
// config.yaml: one connection to one site as one WordPress user. rungrad's
// profile only has base_url, defaults and services, so the API root, the
// login endpoints and the header that carries the token live in those maps.
package sites

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/vincentsch/rungrad/config"
)

// Keys inside a profile's services and defaults maps.
const (
	keyRESTRoot           = "rest_root"
	keyTokenEndpoint      = "token_endpoint"
	keyRevocationEndpoint = "revocation_endpoint"
	keyAuthHeader         = "auth_header"
)

// Site is one saved site.
type Site struct {
	Name string
	// URL is the site address the person logged in to.
	URL string
	// RESTRoot is the SiteChorus API root found at login.
	RESTRoot string
	// TokenEndpoint and RevocationEndpoint come from the site's OAuth
	// metadata at login.
	TokenEndpoint      string
	RevocationEndpoint string
	// AuthHeader is "authorization" or "x-sitechorus"; empty means
	// "authorization".
	AuthHeader string
}

// nameRE is rungrad's rule for profile names.
var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// CheckName reports whether name can be used for a saved site.
func CheckName(name string) error {
	if !nameRE.MatchString(name) {
		return fmt.Errorf("%q cannot be used as a site name. Use letters, digits, dots, dashes and underscores, starting with a letter or digit, at most 64 characters", name)
	}
	return nil
}

var nameUnsafe = regexp.MustCompile(`[^a-z0-9-]+`)

// NameFor derives a site name from a site address: the host in lower case
// with dots turned into dashes, and the port added when it is not the
// default for the scheme (example.com becomes example-com, 127.0.0.1:8123
// becomes 127-0-0-1-8123).
func NameFor(siteURL string) string {
	u, err := url.Parse(siteURL)
	if err != nil {
		return ""
	}
	host, port := u.Hostname(), u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	name := strings.ToLower(host)
	if port != "" {
		name += "-" + port
	}
	name = strings.Trim(nameUnsafe.ReplaceAllString(strings.ReplaceAll(name, ".", "-"), "-"), "-")
	if len(name) > 64 {
		name = strings.Trim(name[:64], "-")
	}
	return name
}

// Get returns the saved site called name.
func Get(cfg config.Config, name string) (Site, bool) {
	p, ok := cfg.Profiles[name]
	if !ok {
		return Site{}, false
	}
	return Site{
		Name:               name,
		URL:                p.BaseURL,
		RESTRoot:           p.Services[keyRESTRoot],
		TokenEndpoint:      p.Services[keyTokenEndpoint],
		RevocationEndpoint: p.Services[keyRevocationEndpoint],
		AuthHeader:         p.Defaults[keyAuthHeader],
	}, true
}

// Put saves s under s.Name, keeping any other settings of an existing
// profile.
func Put(cfg *config.Config, s Site) {
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]config.Profile{}
	}
	p := cfg.Profiles[s.Name]
	p.BaseURL = s.URL
	p.Services = setOrDelete(p.Services, keyRESTRoot, s.RESTRoot)
	p.Services = setOrDelete(p.Services, keyTokenEndpoint, s.TokenEndpoint)
	p.Services = setOrDelete(p.Services, keyRevocationEndpoint, s.RevocationEndpoint)
	p.Defaults = setOrDelete(p.Defaults, keyAuthHeader, s.AuthHeader)
	cfg.Profiles[s.Name] = p
}

func setOrDelete(m map[string]string, key, value string) map[string]string {
	if value == "" {
		delete(m, key)
		if len(m) == 0 {
			return nil
		}
		return m
	}
	if m == nil {
		m = map[string]string{}
	}
	m[key] = value
	return m
}

// Delete forgets the saved site called name and clears current_profile when
// it pointed there.
func Delete(cfg *config.Config, name string) {
	delete(cfg.Profiles, name)
	if cfg.CurrentProfile == name {
		cfg.CurrentProfile = ""
	}
}

// Rename moves the saved site from to the name to, and current_profile with
// it. It refuses a name that is already taken.
func Rename(cfg *config.Config, from, to string) error {
	p, ok := cfg.Profiles[from]
	if !ok {
		return fmt.Errorf("there is no saved site called %q", from)
	}
	if _, taken := cfg.Profiles[to]; taken {
		return fmt.Errorf("there is already a saved site called %q", to)
	}
	delete(cfg.Profiles, from)
	cfg.Profiles[to] = p
	if cfg.CurrentProfile == from {
		cfg.CurrentProfile = to
	}
	return nil
}

// Names returns the saved site names in order.
func Names(cfg config.Config) []string {
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// FindByURL returns the first saved site, by name, whose address is
// siteURL.
func FindByURL(cfg config.Config, siteURL string) (Site, bool) {
	for _, name := range Names(cfg) {
		if s, _ := Get(cfg, name); sameSite(s.URL, siteURL) {
			return s, true
		}
	}
	return Site{}, false
}

func sameSite(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, "/"), strings.TrimRight(b, "/"))
}

// SameHost reports whether two addresses share scheme and host, so a login
// endpoint named by a site's metadata stays on that site.
func SameHost(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil || ua.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(hostPort(ua), hostPort(ub))
}

func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}
