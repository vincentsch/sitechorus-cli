package wpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// SupportedAPIVersion is the SiteChorus API major version this CLI speaks.
const SupportedAPIVersion = 1

// minimumPluginVersion is the first plugin release with that API version.
const minimumPluginVersion = "0.1.0"

// Discovery is the discovery document a site serves at GET /.
type Discovery struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	PluginVersion string `json:"plugin_version"`
	API           struct {
		Namespace string `json:"namespace"`
		Version   int    `json:"version"`
		Root      string `json:"root"`
		OpenAPI   string `json:"openapi"`
		// Guide is the address of GET /guide; plugins before it send none.
		Guide string `json:"guide"`
	} `json:"api"`
	Permalinks     string `json:"permalinks"`
	Authentication struct {
		Methods             []string `json:"methods"`
		Authenticated       bool     `json:"authenticated"`
		OAuthMetadata       string   `json:"oauth_metadata"`
		AuthorizationHeader bool     `json:"authorization_header"`
	} `json:"authentication"`
	MainEdition string             `json:"main_edition"`
	Editions    []DiscoveryEdition `json:"editions"`
	// Features holds the plugin's feature flags. Plugins before the agent
	// workflow send none.
	Features map[string]json.RawMessage `json:"features"`
	Limits   struct {
		ListLimitMax   int `json:"list_limit_max"`
		SegmentsPerPut int `json:"segments_per_put"`
	} `json:"limits"`
}

// DiscoveryEdition is one edition as the discovery document lists it.
type DiscoveryEdition struct {
	ID         string `json:"id"`
	Language   string `json:"language"`
	Locale     string `json:"locale"`
	Name       string `json:"name"`
	NativeName string `json:"native_name"`
	State      string `json:"state"`
	Main       bool   `json:"main"`
	URL        string `json:"url"`
}

// Feature reads a boolean feature flag. known is false when the document
// has no such flag, or one that is not a boolean.
func (d *Discovery) Feature(name string) (enabled, known bool) {
	raw, ok := d.Features[name]
	if !ok {
		return false, false
	}
	var v bool
	if json.Unmarshal(raw, &v) != nil {
		return false, false
	}
	return v, true
}

// EditionName is the name of an edition, or its ID when the document does
// not list it.
func (d *Discovery) EditionName(id string) string {
	for _, e := range d.Editions {
		if e.ID == id && e.Name != "" {
			return e.Name
		}
	}
	return id
}

// loginDiscovery is the discovery document read with the login, with its
// raw JSON.
type loginDiscovery struct {
	doc  *Discovery
	body []byte
}

// DiscoveryWithLogin reads GET / with the login once per client and keeps
// the answer. Unlike Discover, which probes without a token, this document
// lists the hidden editions the person may see and the plugin's feature
// flags and limits.
func (c *Client) DiscoveryWithLogin(ctx context.Context) (*Discovery, []byte, error) {
	c.mu.Lock()
	cached := c.login
	c.mu.Unlock()
	if cached != nil {
		return cached.doc, cached.body, nil
	}
	resp, err := c.Do(ctx, Request{Method: http.MethodGet, Route: "/"})
	if err != nil {
		return nil, nil, err
	}
	var d Discovery
	if err := json.Unmarshal(resp.Body, &d); err != nil {
		return nil, nil, invalidResponse()
	}
	c.mu.Lock()
	c.login = &loginDiscovery{doc: &d, body: resp.Body}
	c.mu.Unlock()
	return &d, resp.Body, nil
}

// Discover finds the site's SiteChorus API. It tries
// {site}/wp-json/sitechorus/v1/, then the REST address the home page names in
// its Link rel="https://api.w.org/" header, then
// {site}/?rest_route=/sitechorus/v1/. The discovery document's api.root
// becomes the root for every later request.
func (c *Client) Discover(ctx context.Context) (*Discovery, error) {
	site := strings.TrimRight(c.siteURL, "/")
	pretty := site + "/wp-json/" + Namespace + "/"
	if d, err := c.fetchDiscovery(ctx, pretty); d != nil || err != nil {
		return c.accept(d, err)
	}
	link, err := c.restLink(ctx, site+"/")
	if err != nil {
		return nil, err
	}
	if link != "" && link != pretty {
		if d, err := c.fetchDiscovery(ctx, link); d != nil || err != nil {
			return c.accept(d, err)
		}
	}
	if plain := site + "/?rest_route=/" + Namespace + "/"; link != plain {
		if d, err := c.fetchDiscovery(ctx, plain); d != nil || err != nil {
			return c.accept(d, err)
		}
	}
	return nil, &Error{
		Message: "SiteChorus is not active on this site.",
		Exit:    exitNotFound,
		Code:    CodeSiteChorusNotFound,
		Hint:    "Check the address, and that the SiteChorus plugin is installed and active on " + site + ".",
	}
}

func (c *Client) accept(d *Discovery, err error) (*Discovery, error) {
	if err != nil {
		return nil, err
	}
	if d.API.Version != SupportedAPIVersion {
		e := &Error{
			Exit:    exitAPI,
			Code:    CodeUnsupportedAPIVersion,
			Details: map[string]any{"api_version": d.API.Version, "supported_api_version": SupportedAPIVersion},
		}
		if d.API.Version > SupportedAPIVersion {
			e.Message = fmt.Sprintf("This site runs version %d of the SiteChorus API, but this sitechorus only knows version %d.", d.API.Version, SupportedAPIVersion)
			e.Hint = "Update sitechorus to a version made for this site's SiteChorus plugin."
		} else {
			e.Message = fmt.Sprintf("This site runs version %d of the SiteChorus API. sitechorus needs version %d, which comes with SiteChorus %s or later.", d.API.Version, SupportedAPIVersion, minimumPluginVersion)
			e.Hint = "Update the SiteChorus plugin on the site to version " + minimumPluginVersion + " or later."
		}
		return nil, e
	}
	root, err := ParseRoot(d.API.Root)
	if err != nil {
		return nil, &Error{Message: "The site's discovery document names an API address sitechorus cannot use.", Exit: exitAPI, Code: CodeInvalidResponse, Err: err}
	}
	c.root = root
	return d, nil
}

// fetchDiscovery returns the document at target, nil when target is not a
// SiteChorus discovery document, or an error when the site cannot answer.
func (c *Client) fetchDiscovery(ctx context.Context, target string) (*Discovery, error) {
	header := http.Header{}
	header.Set("Authorization", probeAuthorization)
	resp, err := c.send(ctx, http.MethodGet, target, header, nil, defaultMaxAttempts, 0, false)
	if err != nil {
		if e, ok := err.(*Error); ok && e.Status != 0 && !stopsDiscovery(e.Status) {
			return nil, nil
		}
		return nil, err
	}
	var d Discovery
	if json.Unmarshal(resp.Body, &d) != nil || d.API.Root == "" || d.API.Namespace != Namespace {
		return nil, nil
	}
	return &d, nil
}

// stopsDiscovery reports whether an error answer means the site cannot be
// asked at all, rather than that SiteChorus is not at this address.
func stopsDiscovery(status int) bool {
	return status >= 500 || status == http.StatusTooManyRequests ||
		status == http.StatusUnauthorized || status == http.StatusForbidden
}

// restLink reads the home page's Link rel="https://api.w.org/" header and
// returns the SiteChorus discovery address under it, or "".
func (c *Client) restLink(ctx context.Context, home string) (string, error) {
	resp, err := c.send(ctx, http.MethodGet, home, http.Header{}, nil, defaultMaxAttempts, 0, false)
	if err != nil {
		if e, ok := err.(*Error); ok && e.Status != 0 && !stopsDiscovery(e.Status) {
			return "", nil
		}
		return "", err
	}
	for _, value := range resp.Header.Values("Link") {
		if link := apiLink(value); link != "" {
			return namespaceUnder(link), nil
		}
	}
	return "", nil
}

// apiLink finds the rel="https://api.w.org/" target in a Link header value.
func apiLink(header string) string {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "<") {
			continue
		}
		end := strings.Index(part, ">")
		if end < 0 {
			continue
		}
		target, params := part[1:end], part[end+1:]
		for _, p := range strings.Split(params, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "rel") && strings.Trim(strings.TrimSpace(v), `"`) == "https://api.w.org/" {
				return target
			}
		}
	}
	return ""
}

// namespaceUnder turns a WordPress REST index address into the SiteChorus
// discovery address under it, for both permalink styles.
func namespaceUnder(index string) string {
	u, err := url.Parse(index)
	if err != nil || u.Host == "" {
		return ""
	}
	if route := u.Query().Get("rest_route"); route != "" || strings.Contains(u.RawQuery, "rest_route=") {
		q := u.Query()
		q.Del("rest_route")
		u.RawQuery = ""
		out := u.String() + "?rest_route=/" + Namespace + "/"
		if rest := q.Encode(); rest != "" {
			out += "&" + rest
		}
		return out
	}
	u.RawQuery = ""
	return strings.TrimRight(u.String(), "/") + "/" + Namespace + "/"
}
