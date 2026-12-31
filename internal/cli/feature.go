package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// codeRouteNotFound is the plugin's answer for a route it does not have.
const codeRouteNotFound = "sitechorus_route_not_found"

// feature is something a site's plugin may not offer yet.
type feature struct {
	// flag is the discovery document's features key, or "" when the plugin
	// sends no flag for it.
	flag string
	// flagged says that the flag came with the feature: a plugin that does
	// not send it lacks the feature, so nothing is sent.
	flagged bool
	// what completes "This site's SiteChorus cannot … yet."
	what string
}

var (
	featureCopy          = feature{what: "copy pages into other languages"}
	featureParts         = feature{flag: "segments", what: "fetch and apply the parts of a page"}
	featureDiff          = feature{flag: "segments", what: "show what changed in a page"}
	featureSync          = feature{flag: "segments", what: "apply or drop pending updates"}
	featureMarkCurrent   = feature{flag: "segments", what: "mark translations as up to date"}
	featureDecisions     = feature{flag: "segments", what: "settle decisions about parts edited by hand"}
	featureCoverage      = feature{flag: "coverage", what: "report translation coverage"}
	featureRuns          = feature{flag: "jobs", what: "run translations with a source"}
	featureJobs          = feature{flag: "jobs", what: "follow translation runs"}
	featureSources       = feature{flag: "jobs", what: "manage translation sources"}
	featureSettings      = feature{what: "show or change its settings"}
	featureActivity      = feature{what: "show its activity log"}
	featureStrings       = feature{what: "translate strings"}
	featureMenus         = feature{what: "translate menus"}
	featureMenuTexts     = feature{what: "set the texts of menu versions"}
	featureSiteTexts     = feature{what: "translate the site title and tagline"}
	featureSwitcher      = feature{what: "place the language switcher"}
	featureEquivalents   = feature{what: "set equivalents for markets"}
	featureSEO           = feature{what: "check what search engines see"}
	featureImport        = feature{what: "import from Polylang"}
	featureExport        = feature{what: "export its data"}
	featureAttention     = feature{what: "show what needs attention"}
	featureLinks         = feature{what: "count the links in a language's pages"}
	featureImages        = feature{what: "check the images of a language's pages"}
	featureTitles        = feature{what: "list the titles several pages share"}
	featureDismissRun    = feature{what: "dismiss a run from Needs attention"}
	featureDismissOffer  = feature{what: "dismiss the offer to translate a language again"}
	featureMediaVersions = feature{what: "give images versions in other languages"}
	featureAgain         = feature{what: "translate again"}
	featureMarkets       = feature{flag: "markets", flagged: true, what: "keep market details for its languages"}
	featureMarketPages   = feature{flag: "markets", flagged: true, what: "show market pages"}
	featureRoles         = feature{flag: "markets", flagged: true, what: "keep adapted versions or posts kept only in their own language"}
	featureSEOCheckAgain = feature{what: "start a new SEO check"}
)

// checkFeature stops before any request when the site's discovery
// document switches the feature off. A missing flag means "try the route",
// because older plugins send no flags, unless the flag came with the
// feature.
func checkFeature(ctx context.Context, client *wpapi.Client, ft feature) error {
	if ft.flag == "" {
		return nil
	}
	disc, _, err := client.DiscoveryWithLogin(ctx)
	if err != nil {
		return err
	}
	if on, known := disc.Feature(ft.flag); known && !on || !known && ft.flagged {
		return featureUnavailable(disc.PluginVersion, ft, "")
	}
	return nil
}

// featureError turns the plugin's "no such route" answer into the plain
// message that the site cannot do this yet. Every other error, including
// a missing object or a permission problem, stays as it is.
func featureError(ctx context.Context, client *wpapi.Client, ft feature, err error) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Status != http.StatusNotFound || e.Code != codeRouteNotFound {
		return err
	}
	version := ""
	if disc, _, derr := client.DiscoveryWithLogin(ctx); derr == nil {
		version = disc.PluginVersion
	}
	return featureUnavailable(version, ft, e.RequestID)
}

func featureUnavailable(version string, ft feature, requestID string) error {
	site := "This site's SiteChorus"
	if version != "" {
		site = fmt.Sprintf("This site's SiteChorus (%s)", version)
	}
	details := map[string]any{"plugin_version": version}
	if ft.flag != "" {
		details["feature"] = ft.flag
	}
	return &wpapi.Error{
		Message:   fmt.Sprintf("%s cannot %s yet. Update the plugin to use this command.", site, ft.what),
		Exit:      rungrad.ExitNotFound,
		Code:      wpapi.CodeFeatureUnavailable,
		Details:   details,
		Next:      &wpapi.NextStep{Text: "Update the SiteChorus plugin on the site, then run the command again."},
		RequestID: requestID,
	}
}

// featureDo sends one request for a feature: the flag check first, then
// the request, with "no such route" reported as the feature missing.
func featureDo(ctx context.Context, client *wpapi.Client, ft feature, req wpapi.Request) (*wpapi.Response, error) {
	if err := checkFeature(ctx, client, ft); err != nil {
		return nil, err
	}
	resp, err := client.Do(ctx, req)
	if err != nil {
		return nil, featureError(ctx, client, ft, err)
	}
	return resp, nil
}
