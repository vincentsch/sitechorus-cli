package fakesite

// laterRoute is a route an older plugin lacks: the fake's oldest plugin
// (Options.Legacy) has none of them, and Options.Unbuilt leaves out the
// routes of one piece of plugin work. The fake serves every one of them by
// default, so the CLI is built and tested against the plugin as it is now
// and against the older ones it still has to work with.
//
// A planned route is one the plugin has not built yet: the vendored OpenAPI
// document does not list it. Its request fields come from the plugin's
// planning documents or from a proposal in the CLI's
// planning notes (api-proposals.md). A built route is checked against the
// document like any other. No route is planned at the moment.
type laterRoute struct {
	method, pattern string
	// plugin names the plugin work that adds the route.
	plugin string
	// proposal names the section of api-proposals.md that records what the
	// CLI proposed for the route, or "" when the plugin's documents define
	// the whole request.
	proposal string
	// planned marks a route the plugin has not built yet.
	planned bool
}

// laterRoutes lists every route the fake serves that an older plugin
// lacks. The contract test fails when a planned route appears in the
// OpenAPI document: mark it built here, and the route is checked like any
// other.
var laterRoutes = []laterRoute{
	{"GET", "/content/{kind}/{id}/segments", WorkPartsAndSync, "GET /content/{kind}/{id}/segments", false},
	{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", WorkPartsAndSync, "PUT /content/{kind}/{id}/translations/{edition}/segments", false},
	{"GET", "/content/{kind}/{id}/sync", WorkPartsAndSync, "GET /content/{kind}/{id}/sync", false},
	{"POST", "/content/{kind}/{id}/sync", WorkPartsAndSync, "Sync writes", false},
	{"POST", "/content/{kind}/{id}/mark-up-to-date", WorkPartsAndSync, "Sync writes", false},
	{"POST", "/content/{kind}/{id}/conflicts", WorkPartsAndSync, "Sync writes", false},
	{"GET", "/coverage", WorkPartsAndSync, "GET /coverage?by=edition|type", false},
	{"POST", "/jobs/estimate", WorkRunsAndSources, "The estimate and the job", false},
	{"POST", "/jobs", WorkRunsAndSources, "The estimate and the job", false},
	{"GET", "/jobs", WorkRunsAndSources, "GET /jobs, POST /jobs/{id}/cancel", false},
	{"GET", "/jobs/{id}", WorkRunsAndSources, "The estimate and the job", false},
	{"POST", "/jobs/{id}/cancel", WorkRunsAndSources, "GET /jobs, POST /jobs/{id}/cancel", false},
	{"GET", "/sources", WorkRunsAndSources, "Sources", false},
	{"PATCH", "/sources/{id}", WorkRunsAndSources, "Sources", false},
	{"POST", "/sources/{id}/test", WorkRunsAndSources, "Sources", false},
	{"GET", "/menus", WorkMenusAndSiteTexts, "Menus", false},
	{"POST", "/menus/{id}/translations", WorkMenusAndSiteTexts, "Menus", false},
	{"PUT", "/menus/{id}/texts/{edition}", WorkMenuTexts, "Menus", false},
	{"GET", "/site-texts", WorkMenusAndSiteTexts, "Site texts", false},
	{"PUT", "/site-texts/{edition}", WorkMenusAndSiteTexts, "Site texts", false},
	{"POST", "/switcher/placements", WorkMenusAndSiteTexts, "Language switcher", false},
	{"GET", "/strings", WorkThemeTexts, "Strings", false},
	{"PUT", "/strings/{id}/translations/{edition}", WorkThemeTexts, "Strings", false},
	{"POST", "/strings/scan", WorkThemeTexts, "Strings", false},
	{"GET", "/strings/scan", WorkThemeTexts, "Strings", false},
	{"GET", "/guide", WorkGuide, "", false},
	{"GET", "/sources/{id}", WorkGuide, "", false},
	{"POST", "/imports/polylang", WorkPolylangImport, "Import from Polylang", false},
	{"GET", "/imports/{id}", WorkPolylangImport, "Import from Polylang", false},
	{"PUT", "/content/{kind}/{id}/equivalents", WorkEquivalents, "Equivalents", false},
	{"GET", "/seo/check", WorkSEOCheckAndExport, "SEO check", false},
	{"POST", "/seo/check", WorkSEOCheckAndExport, "SEO check", false},
	{"GET", "/export", WorkSEOCheckAndExport, "Export", false},
	{"PUT", "/editions/{id}/market", WorkMarkets, "", false},
	{"DELETE", "/editions/{id}/market", WorkMarkets, "", false},
	{"POST", "/content/post/{id}/market-page", WorkMarkets, "", false},
	{"POST", "/content/{kind}/{id}/role", WorkMarkets, "", false},
	{"GET", "/status", WorkThemeTexts, "", false},
	{"GET", "/seo/links", WorkImageTexts, "", false},
	{"POST", "/jobs/{id}/dismiss", WorkImageTexts, "", false},
	{"GET", "/seo/images", WorkTranslateAgain, "", false},
	{"POST", "/editions/{id}/dismiss-offer", WorkTranslateAgain, "", false},
	{"GET", "/media/{id}/versions", WorkTranslateAgain, "", false},
	{"PUT", "/media/{id}/versions/{edition}", WorkTranslateAgain, "", false},
	{"DELETE", "/media/{id}/versions/{edition}", WorkTranslateAgain, "", false},
	{"GET", "/seo/titles", WorkIndexNow, "", false},
}

// WorkPartsAndSync is the plugin work that added the parts of a page and
// their sync: fetching and applying parts, what changed since a
// translation, pending updates, marking as up to date, the decisions about
// parts edited by hand, and the coverage counts.
const WorkPartsAndSync = "plugin parts and sync"

// WorkRunsAndSources is the plugin work that added translation runs and
// their sources: estimates, runs and their items, cancelling a run, and
// the sources' settings and checks.
const WorkRunsAndSources = "plugin runs and sources"

// WorkMenusAndSiteTexts is the plugin work that added the versions of
// menus in other languages, the site title and tagline per language, and
// placing the language switcher.
const WorkMenusAndSiteTexts = "plugin menus, site texts and switcher"

// WorkThemeTexts is the plugin work that added the texts of themes and
// plugins (listing, scanning and translating them) and where the site
// stands with its Needs attention list.
const WorkThemeTexts = "plugin theme texts and status"

// WorkGuide is the plugin work that added the site guide, the discovery
// fields that point to it, the update rule sentences and the answers that
// say what happens next. A site with it in Options.Unbuilt answers like the
// plugin before it.
const WorkGuide = "plugin guide and next steps"

// WorkPolylangImport is the plugin work that added the import from
// Polylang and the reads that follow it.
const WorkPolylangImport = "plugin Polylang import"

// WorkEquivalents is the plugin work that added equivalents: pages that
// stand in for each other between markets. A site with it in
// Options.Unbuilt answers its route as missing, as an older plugin does.
const WorkEquivalents = "plugin equivalents"

// WorkSEOCheckAndExport is the plugin work that added the site's check for
// search engines and the export of everything SiteChorus knows. A site with
// it in Options.Unbuilt answers their routes as missing, as an older plugin
// does.
const WorkSEOCheckAndExport = "plugin SEO check and export"

// WorkMarkets is the plugin work that added markets: the market details of
// a language, market pages and leaving a page out of them, adapted
// versions and pages kept in one language. A site with it in
// Options.Unbuilt answers their routes as missing and has no markets
// feature, as an older plugin does.
const WorkMarkets = "plugin markets"

// WorkMenuTexts is the plugin work that added the texts of menu versions:
// untranslated in the menus and the route that sets them.
const WorkMenuTexts = "plugin menu texts"

// WorkImageTexts is the plugin work that added the texts of images to
// runs and coverage, the check of the links in a language's pages, and
// dismissing a run's row in Needs attention.
const WorkImageTexts = "plugin image texts"

// WorkTranslateAgain is the plugin work that added translating again, the
// readers' choices and translator lines, image versions, the check of a
// language's images, the front of addresses and the offer to translate a
// language again. A site with it in Options.Unbuilt answers its routes as
// missing and starts a normal run when asked to translate again, as the
// plugin before it did.
const WorkTranslateAgain = "plugin translating again"

// WorkIndexNow is the plugin work that added IndexNow as a setting, the
// default version for search engines (x-default) in the settings' and the
// launch's sentences, the parts that still have the original's text when
// a translation is marked as up to date, the report of the titles several
// pages of a language share, the summaries of a real settings change and
// of a real strings set, the command in a new menu version's next step,
// what a deleted language takes with it, and the rule that a new
// language's ID has a letter. A site with it in Options.Unbuilt answers
// the titles report as missing, refuses indexnow in the settings as an
// unknown field, and sends none of these fields and sentences, as the
// plugin before it did.
const WorkIndexNow = "plugin IndexNow and shared titles"

// WorkDeepL is the plugin work that added DeepL as a translation source
// (its key, its plan's use in characters and the notes it follows), the
// characters and what is left on the plan in estimates, how long activity
// and old change records are kept, and the activity of a person whose
// data was erased. A site with it in Options.Unbuilt lists no DeepL,
// refuses both settings as unknown fields, and sends no characters or
// allowance in estimates, as the plugin before it did.
const WorkDeepL = "plugin DeepL and how long records are kept"

// WorkSiteWords is the plugin work that put the site's own words into
// more answers: the summary and fields of a change of a source, and the
// note of every estimate, which says why a run would translate nothing. A
// site with it in Options.Unbuilt sends neither, as the plugin before it
// did.
const WorkSiteWords = "plugin words in source changes and estimates"

// WorkMarkup is the plugin work that lets an update carry over what the
// original changed outside its texts (markup), names the slug a moved site
// part got (new_slug), and refuses an update that would take HTML from a
// translation. A site with it in Options.Unbuilt sends no markup, does not
// notice such changes and names no new slug, as the plugin before it did.
const WorkMarkup = "plugin changes outside the texts"

func laterRouteOf(method, pattern string) (laterRoute, bool) {
	for _, p := range laterRoutes {
		if p.method == method && p.pattern == pattern {
			return p, true
		}
	}
	return laterRoute{}, false
}

// unbuilt reports whether this site answers a later route as missing:
// every later route on a legacy site, and those of the plugin work named
// in Options.Unbuilt.
func (s *Site) unbuilt(method, pattern string) bool {
	p, ok := laterRouteOf(method, pattern)
	if !ok {
		return false
	}
	return !s.has(p.plugin)
}

// has reports whether the site's plugin includes a piece of plugin work: a
// legacy site has none of the later work.
func (s *Site) has(work string) bool { return s.opts.has(work) }

// has reports whether a site with these options includes a piece of
// plugin work.
func (o Options) has(work string) bool {
	if o.Legacy {
		return false
	}
	for _, w := range o.Unbuilt {
		if w == work {
			return false
		}
	}
	return true
}
