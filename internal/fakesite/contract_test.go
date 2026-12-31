package fakesite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

type openAPI struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
}

type operation struct {
	Responses map[string]struct {
		Content map[string]struct {
			Schema schema `json:"schema"`
		} `json:"content"`
	} `json:"responses"`
}

type schema struct {
	Ref        string            `json:"$ref"`
	Type       any               `json:"type"`
	Required   []string          `json:"required"`
	Properties map[string]schema `json:"properties"`
	Items      *schema           `json:"items"`
	AnyOf      []schema          `json:"anyOf"`
	OneOf      []schema          `json:"oneOf"`
	// AdditionalProperties is the schema of an object's other fields, such
	// as DeepL's notes per language; false and true carry none.
	AdditionalProperties json.RawMessage `json:"additionalProperties"`
}

// allows reports whether a value is of a type the schema names, if it
// names any.
func (s schema) allows(value any) bool {
	names, _ := s.Type.([]any)
	if name, ok := s.Type.(string); ok {
		names = []any{name}
	}
	if len(names) == 0 {
		return true
	}
	for _, name := range names {
		ok := false
		switch value.(type) {
		case nil:
			ok = name == "null"
		case string:
			ok = name == "string"
		case bool:
			ok = name == "boolean"
		case json.Number, float64, int:
			ok = name == "integer" || name == "number"
		case []any:
			ok = name == "array"
		case map[string]any:
			ok = name == "object"
		}
		if ok {
			return true
		}
	}
	return false
}

// others is the schema of an object's fields beyond its properties, such
// as each language of DeepL's notes, or nil when it has none.
func (s schema) others() *schema {
	if len(s.AdditionalProperties) == 0 || s.AdditionalProperties[0] != '{' {
		return nil
	}
	var other schema
	if err := json.Unmarshal(s.AdditionalProperties, &other); err != nil {
		return nil
	}
	return &other
}

func loadOpenAPI(t *testing.T) openAPI {
	t.Helper()
	var doc openAPI
	if err := json.Unmarshal(openAPIDocument, &doc); err != nil {
		t.Fatalf("vendored openapi.json: %v", err)
	}
	return doc
}

// routeProblems checks the fake's routes against an OpenAPI document. A
// route the document lacks must be a planned route; a planned route the
// document already has must be marked built, so it is checked for real.
func routeProblems(doc openAPI, served []routeDef, later []laterRoute) (problems, planned []string) {
	seen := map[string]bool{}
	isPlanned := func(method, pattern string) bool {
		for _, p := range later {
			if p.method == method && p.pattern == pattern {
				return p.planned
			}
		}
		return false
	}
	for _, r := range served {
		seen[r.method+" "+r.pattern] = true
		_, listed := doc.Paths[r.pattern][strings.ToLower(r.method)]
		switch {
		case isPlanned(r.method, r.pattern) && listed:
			problems = append(problems, fmt.Sprintf("%s %s is planned, but the OpenAPI document has it now: mark it built in laterRoutes", r.method, r.pattern))
		case isPlanned(r.method, r.pattern):
			planned = append(planned, r.method+" "+r.pattern)
		case !listed:
			problems = append(problems, fmt.Sprintf("the fake serves %s %s, which the OpenAPI document does not list", r.method, r.pattern))
		}
	}
	for _, p := range later {
		if !seen[p.method+" "+p.pattern] {
			problems = append(problems, fmt.Sprintf("%s %s is in laterRoutes, but the fake does not serve it", p.method, p.pattern))
		}
	}
	return problems, planned
}

func TestRoutesExistInOpenAPI(t *testing.T) {
	problems, planned := routeProblems(loadOpenAPI(t), routes, laterRoutes)
	for _, p := range problems {
		t.Error(p)
	}
	for _, p := range laterRoutes {
		if p.planned {
			t.Errorf("planned, not checked against the OpenAPI document (%s): %s %s", p.plugin, p.method, p.pattern)
		}
	}
	if len(planned) != 0 {
		t.Errorf("planned routes served: %v", planned)
	}
}

// Once the plugin builds a planned route, the vendored document lists it and
// the check fails until the route is marked built. No route is planned at
// the moment, so the test plans one of its own.
func TestPlannedRouteInOpenAPIFails(t *testing.T) {
	doc := loadOpenAPI(t)
	served := append(append([]routeDef{}, routes...), routeDef{method: "GET", pattern: "/example/planned"})
	later := append(append([]laterRoute{}, laterRoutes...), laterRoute{"GET", "/example/planned", "plugin example", "", true})
	if problems, planned := routeProblems(doc, served, later); len(problems) != 0 || len(planned) != 1 {
		t.Fatalf("before the document lists it: problems %v, planned %v", problems, planned)
	}
	doc.Paths["/example/planned"] = map[string]operation{"get": {}}
	problems, _ := routeProblems(doc, served, later)
	if len(problems) != 1 || !strings.Contains(problems[0], "GET /example/planned is planned, but the OpenAPI document has it now") {
		t.Fatalf("problems: %v", problems)
	}
}

// Each case is one request to the fake; its answer must carry every field
// the OpenAPI document marks required for that route and status.
func TestResponsesCarryRequiredFields(t *testing.T) {
	doc := loadOpenAPI(t)
	srv := Start(t, Options{})
	readOnly := srv.MountURL(MountReadOnly)
	// A token of its own to end for real: ending it leaves the test's own
	// requests logged in.
	token := createToken(t, srv.URL)
	// A run item that fails as WordPress filters its HTML, and a part
	// whose HTML WordPress removes when it is applied.
	srv.Site.FailItemWith(14, "es", "sitechorus_html_removed", "WordPress removed HTML from this page when it saved the translation.", map[string]any{"tags": []string{"script"}, "filtered": "Contact"})
	srv.Site.FilterHTML(23, "es", "title", "script")
	// German pages that share titles: "Kontakt" with one original, and
	// "Hallo Welt" with two originals of different titles.
	srv.Site.RetitlePost(41, "Kontakt")
	srv.Site.RetitlePost(45, "Hallo Welt")
	// Search engines are told about the waiting pages and launches when
	// the activity log of that kind is read, as the plugin's background
	// action would do a few minutes after the change.
	srv.Site.BeforeAnswer(func(r Request) {
		if r.Route == "/activity" && r.Query.Get("kind") == "search_engines" {
			srv.Site.QueueIndexNow([]int{12, 14})
			srv.Site.SendIndexNow(202)
		}
	})
	// A site with markets: German (Austria) has market details and shows
	// pages and posts as market pages, a run waits for its source, and the
	// links of some pages are still being read.
	markets := Start(t, Options{})
	markets.Site.AddMarketLanguage(true)
	markets.Site.SetMarketPageTypes([]string{"page", "post"}, nil)
	markets.Site.ShowImages(23, 71)
	markets.Site.BuildIndex(3)
	run := `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`
	_, estimated := send(t, markets.URL, "POST", "/jobs/estimate", run)
	_, started := send(t, markets.URL, "POST", "/jobs", strings.Replace(run, "{", `{"confirm_estimate":"`+estimated["id"].(string)+`",`, 1))
	pausedRun, _ := started["job"].(map[string]any)["id"].(string)
	markets.Site.PauseRun(pausedRun, markets.Site.now().Add(time.Hour))
	// A site whose SEO check stops before it is done.
	failing := Start(t, Options{})
	failing.Site.FailNextSEOCheck()
	unavailable := Start(t, Options{})
	unavailable.Site.SetSEOCheckUnavailable(true)
	// A site whose original changed outside its texts, with a site part
	// that cannot keep its slug in another language, and a page whose HTML
	// the person may not publish.
	outside := Start(t, Options{})
	outside.Site.ChangeMarkup(42, "changed", "link", "our pruning guide")
	outside.Site.ChangeMarkup(42, "added", "image", "roses.jpg")
	outside.Site.FilterPageHTML(40, "de", "iframe")
	outside.Site.MakeSitePart(20, "Header", "de-header")
	outside.Site.MakeSitePart(22, "Header", "")
	noTexts := `{"batch_id":"01JBATCH0000000000000000001","source_fingerprint":"` + fingerprintOf(outside.Site.findObject("post", 42)) + `","segments":[]}`
	for _, tc := range []struct {
		method, pattern, site, path, body string
		status                            int
	}{
		{"GET", "/", "", "/", "", 200},
		{"GET", "/me", "", "/me", "", 200},
		{"GET", "/openapi.json", "", "/openapi.json", "", 200},
		{"GET", "/editions", "", "/editions?limit=2", "", 200},
		{"GET", "/editions", "", "/editions?limit=500", "", 400},
		{"GET", "/editions", "", "/editions?cursor=nope", "", 400},
		{"GET", "/editions/{id}", "", "/editions/de", "", 200},
		{"GET", "/editions/{id}", "", "/editions/missing", "", 404},
		{"POST", "/editions", "", "/editions?dry_run=true", `{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`, 200},
		{"POST", "/editions", "", "/editions", `{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`, 201},
		{"POST", "/editions", "", "/editions", `{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`, 409},
		{"POST", "/editions", "", "/editions", `{"id":"it"}`, 400},
		// A new language's ID needs a letter and is not reserved, on the
		// dry run and the real call.
		{"POST", "/editions", "", "/editions?dry_run=true", `{"id":"123","language":"it","locale":"it_IT","name":"Italian"}`, 400},
		{"POST", "/editions", "", "/editions", `{"id":"default","language":"it","locale":"it_IT","name":"Italian"}`, 400},
		{"POST", "/editions", readOnly, "/editions", `{"id":"it"}`, 403},
		{"GET", "/me", "", "/me#anonymous", "", 401},
		{"PATCH", "/editions/{id}", "", "/editions/de?dry_run=true", `{"name":"Deutsch","address":{"mode":"prefix","prefix":"deutsch"}}`, 200},
		{"PATCH", "/editions/{id}", "", "/editions/de", `{"name":"German"}`, 200},
		{"PATCH", "/editions/{id}", "", "/editions/de", `{"address":{"mode":"root"}}`, 400},
		{"PATCH", "/editions/{id}", "", "/editions/missing", `{"name":"x"}`, 404},
		{"POST", "/editions/{id}/launch", "", "/editions/es/launch?dry_run=true", "", 200},
		{"POST", "/editions/{id}/hide", "", "/editions/de/hide?dry_run=true", "", 200},
		// The real calls answer their facts and summary too.
		{"POST", "/editions/{id}/launch", "", "/editions/es/launch", "", 200},
		{"POST", "/editions/{id}/hide", "", "/editions/es/hide", "", 200},
		{"POST", "/editions/reorder", "", "/editions/reorder?dry_run=true", `{"editions":["en","es","de","fr","empty"]}`, 200},
		{"POST", "/editions/reorder", "", "/editions/reorder", `{"editions":["en","de"]}`, 400},
		{"DELETE", "/editions/{id}", "", "/editions/de?dry_run=true", "", 409},
		{"DELETE", "/editions/{id}", "", "/editions/de?reassign_to=en&dry_run=true", "", 200},
		{"DELETE", "/editions/{id}", "", "/editions/de?delete_content=true&dry_run=true", "", 200},
		{"DELETE", "/editions/{id}", "", "/editions/en?dry_run=true", "", 409},
		{"DELETE", "/editions/{id}", "", "/editions/empty", "", 200},
		{"GET", "/content", "", "/content?limit=3", "", 200},
		{"GET", "/content", "", "/content?edition=de&status=missing", "", 200},
		{"GET", "/content", "", "/content?status=missing", "", 400},
		{"GET", "/content", "", "/content?edition=xx", "", 404},
		{"GET", "/content/{kind}/{id}", "", "/content/post/13", "", 200},
		{"GET", "/content/{kind}/{id}", "", "/content/term/7", "", 200},
		{"GET", "/content/{kind}/{id}", "", "/content/post/999", "", 404},
		{"POST", "/content/{kind}/{id}/translations", "", "/content/post/23/translations?dry_run=true", `{"edition":"de","method":"copy"}`, 200},
		{"POST", "/content/{kind}/{id}/translations", "", "/content/post/23/translations", `{"edition":"de","method":"copy","status":"draft"}`, 201},
		{"POST", "/content/{kind}/{id}/translations", "", "/content/post/23/translations", `{"edition":"de"}`, 409},
		{"POST", "/content/{kind}/{id}/translations", "", "/content/term/7/translations", `{"edition":"de"}`, 409},
		{"POST", "/content/{kind}/{id}/translations", "", "/content/post/23/translations", `{"method":"copy"}`, 400},
		{"POST", "/groups", "", "/groups?dry_run=true", `{"members":[{"kind":"post","id":21},{"kind":"post","id":22,"edition":"de"}]}`, 200},
		{"POST", "/groups", "", "/groups", `{"members":[{"kind":"post","id":21},{"kind":"post","id":22,"edition":"de"}]}`, 201},
		{"POST", "/groups", "", "/groups", `{"members":[{"kind":"term","id":5},{"kind":"term","id":7,"edition":"es"}]}`, 200},
		{"POST", "/groups", "", "/groups", `{"members":[{"kind":"post","id":21}]}`, 400},
		{"POST", "/groups", readOnly, "/groups", `{"members":[]}`, 403},
		{"DELETE", "/groups/{group}/members/{kind}/{id}", "", "/groups/01JGR0VP000000000000000001/members/post/13?dry_run=true", "", 200},
		{"DELETE", "/groups/{group}/members/{kind}/{id}", "", "/groups/01JGR0VP000000000000000001/members/post/12", "", 200},
		{"DELETE", "/groups/{group}/members/{kind}/{id}", "", "/groups/01JGR0VP000000000000000003/members/term/8", "", 404},
		{"GET", "/settings", "", "/settings", "", 200},
		{"PATCH", "/settings", "", "/settings?dry_run=true", `{"translatable_post_types":null}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"glossary":[{"term":"compost","translations":{"de":"Kompost"}}]}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"glossary":[{"term":"a"},{"term":"A"}],"translation_notes":{"xx":{}}}`, 400},
		{"PATCH", "/settings", "", "/settings", `{"translated_now":{}}`, 400},
		{"PATCH", "/settings", readOnly, "/settings", `{"glossary":[]}`, 403},
		// IndexNow and the default version for search engines: dry runs
		// and real calls, a hidden language as x-default, the refusals,
		// a launch that tells search engines, the requests' entries in the
		// activity log, and both turned back.
		{"PATCH", "/settings", "", "/settings?dry_run=true", `{"indexnow":{"enabled":true}}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"indexnow":{"enabled":true}}`, 200},
		{"PATCH", "/settings", "", "/settings?dry_run=true", `{"x_default":"fr"}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"x_default":"fr"}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"x_default":"xx"}`, 400},
		{"PATCH", "/settings", "", "/settings", `{"indexnow":{"enabled":true,"key":"x"}}`, 400},
		{"PATCH", "/settings", "", "/settings", `{"indexnow":true}`, 400},
		{"GET", "/settings", "", "/settings", "", 200},
		{"POST", "/editions/{id}/launch", "", "/editions/fr/launch?dry_run=true", "", 200},
		{"POST", "/editions/{id}/launch", "", "/editions/fr/launch", "", 200},
		{"GET", "/activity", "", "/activity?kind=search_engines", "", 200},
		{"GET", "/activity", "", "/activity?kind=nope", "", 400},
		{"GET", "/settings", "", "/settings", "", 200},
		{"PATCH", "/settings", "", "/settings", `{"x_default":"none","indexnow":{"enabled":false}}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"x_default":null}`, 200},
		{"GET", "/activity", "", "/activity?limit=2", "", 200},
		{"GET", "/activity", "", "/activity?cursor=nope", "", 400},
		{"GET", "/activity", "", "/activity?limit=0", "", 400},
		{"GET", "/connections", "", "/connections", "", 200},
		{"GET", "/connections", "", "/connections?cursor=nope", "", 400},
		{"DELETE", "/connections/{id}", "", "/connections/" + fixtureConnection + "?dry_run=true", "", 200},
		{"DELETE", "/connections/{id}", "", "/connections/" + token, "", 200},
		{"DELETE", "/connections/{id}", "", "/connections/01JC0NNECT10N9999999999999", "", 404},
		{"GET", "/sources/{id}", "", "/sources/wordpress-ai", "", 200},
		{"GET", "/sources/{id}", "", "/sources/nope", "", 404},
		{"GET", "/content/{kind}/{id}/segments", "", "/content/post/40/segments?edition=de", "", 200},
		// Parts that create a German draft of a published original: the
		// dry run, then the real call, then the same parts published.
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", "", "/content/post/23/translations/de/segments?dry_run=true", ryeBread, 200},
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", "", "/content/post/23/translations/de/segments", ryeBread, 200},
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", "", "/content/post/23/translations/de/segments", strings.Replace(ryeBread, "{", `{"status":"publish",`, 1), 200},
		// Marking it as up to date while its paragraphs still have the
		// original's text.
		{"POST", "/content/{kind}/{id}/mark-up-to-date", "", "/content/post/23/mark-up-to-date?dry_run=true", `{"edition":"de"}`, 200},
		{"POST", "/content/{kind}/{id}/mark-up-to-date", "", "/content/post/23/mark-up-to-date", `{"edition":"de"}`, 200},
		{"GET", "/coverage", "", "/coverage", "", 200},
		{"GET", "/coverage", "", "/coverage?by=type", "", 200},
		{"GET", "/strings", "", "/strings?edition=de&limit=2", "", 200},
		{"GET", "/strings", "", "/strings", "", 200},
		{"GET", "/strings/scan", "", "/strings/scan", "", 200},
		{"POST", "/strings/scan", "", "/strings/scan?dry_run=true", "", 200},
		{"POST", "/strings/scan", "", "/strings/scan", "", 202},
		{"POST", "/strings/scan", "", "/strings/scan", "", 202},
		{"GET", "/strings", "", "/strings?edition=de", "", 200},
		{"GET", "/strings/scan", "", "/strings/scan", "", 200},
		{"GET", "/strings/scan", "", "/strings/scan", "", 200},
		{"GET", "/strings/scan", "", "/strings/scan", "", 200},
		{"GET", "/strings", "", "/strings?edition=de&context=button", "", 200},
		// Setting a text: one with text and one with plural forms, each as
		// a dry run and for real, and the refusals around plural forms.
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/102/translations/de?dry_run=true", `{"text":"Suche"}`, 200},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/102/translations/de", `{"text":"Suche"}`, 200},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/105/translations/de?dry_run=true", `{"plural":["%s Kommentar","%s Kommentare"]}`, 200},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/105/translations/de", `{"plural":["%s Kommentar","%s Kommentare"]}`, 200},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/105/translations/de", `{"text":"%s Kommentar"}`, 400},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/105/translations/de", `{"plural":["%s Kommentar"]}`, 400},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/102/translations/de", `{"plural":["Suche","Suchen"]}`, 400},
		{"PUT", "/strings/{id}/translations/{edition}", "", "/strings/999/translations/de", `{"text":"x"}`, 404},
		// Menus: the list, a main menu's new version and the texts of a
		// version, each write as a dry run and for real, and refusals.
		{"GET", "/menus", "", "/menus", "", 200},
		{"POST", "/menus/{id}/translations", "", "/menus/5/translations?dry_run=true", `{"edition":"de"}`, 200},
		{"POST", "/menus/{id}/translations", "", "/menus/5/translations", `{"edition":"de"}`, 201},
		{"POST", "/menus/{id}/translations", "", "/menus/5/translations", `{"edition":"de"}`, 409},
		{"POST", "/menus/{id}/translations", "", "/menus/99/translations", `{"edition":"de"}`, 404},
		{"PUT", "/menus/{id}/texts/{edition}", "", "/menus/6/texts/de?dry_run=true", `{"items":[{"item":72,"title":"Datenschutz"}]}`, 200},
		{"PUT", "/menus/{id}/texts/{edition}", "", "/menus/7/texts/de", `{"items":[{"item":72,"title":"Datenschutz"},{"item":73,"description":"Schreiben Sie uns"}]}`, 200},
		{"PUT", "/menus/{id}/texts/{edition}", "", "/menus/6/texts/de", `{"items":[{"item":61,"title":"Impressum"},{"item":72,"colour":"red"}]}`, 400},
		{"PUT", "/menus/{id}/texts/{edition}", "", "/menus/6/texts/es", `{"items":[{"item":72,"title":"Privacidad"}]}`, 404},
		{"GET", "/menus", "", "/menus", "", 200},
		{"POST", "/content/{kind}/{id}/conflicts", "", "/content/post/40/conflicts?dry_run=true", `{"edition":"de","key":"blocks/3/p","resolution":"keep"}`, 200},
		{"POST", "/content/{kind}/{id}/conflicts", "", "/content/post/40/conflicts", `{"edition":"de","key":"blocks/3/p","resolution":"keep"}`, 200},
		{"POST", "/content/{kind}/{id}/conflicts", "", "/content/post/40/conflicts", `{"edition":"de","key":"blocks/3/p","resolution":"keep"}`, 404},
		{"POST", "/content/{kind}/{id}/mark-up-to-date", "", "/content/post/40/mark-up-to-date?dry_run=true", `{"edition":"de"}`, 200},
		{"POST", "/content/{kind}/{id}/mark-up-to-date", "", "/content/post/40/mark-up-to-date", `{"edition":"de"}`, 200},
		{"GET", "/content/{kind}/{id}", "", "/content/post/44", "", 200},
		{"GET", "/sources", "", "/sources", "", 200},
		// The paid path: an estimate (run 1), its read, a dry run (run 2),
		// the start, the run, and the refusals around them.
		{"POST", "/jobs/estimate", "", "/jobs/estimate", `{"selection":{"ids":[21,23]},"editions":["de"],"source":"wordpress-ai"}`, 201},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000001", "", 200},
		{"POST", "/jobs", "", "/jobs?dry_run=true", `{"selection":{"ids":[14]},"editions":["de"],"source":"wordpress-ai"}`, 200},
		{"POST", "/jobs/{id}/cancel", "", "/jobs/01JJ0B00000000000000000002/cancel", "", 404},
		{"POST", "/jobs", "", "/jobs", `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai","confirm_estimate":"01JJ0B00000000000000000001"}`, 409},
		{"POST", "/jobs", "", "/jobs", `{"selection":{"ids":[21,23]},"editions":["de"],"source":"wordpress-ai","confirm_estimate":"01JJ0B00000000000000000001"}`, 202},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000001", "", 200},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000001", "", 200},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B99999999999999999999", "", 404},
		{"GET", "/jobs", "", "/jobs", "", 200},
		{"GET", "/jobs", "", "/jobs?status=estimated", "", 400},
		{"GET", "/site-texts", "", "/site-texts", "", 200},
		{"PUT", "/site-texts/{edition}", "", "/site-texts/de?dry_run=true", `{"texts":{"blogname":"Fixture Garten"}}`, 200},
		{"PUT", "/site-texts/{edition}", "", "/site-texts/de", `{"texts":{"blogname":"Fixture Garten"}}`, 200},
		{"PUT", "/site-texts/{edition}", "", "/site-texts/de", `{"blogname":"Fixture Garten"}`, 400},
		{"POST", "/imports/polylang", "", "/imports/polylang?dry_run=true", "", 200},
		{"POST", "/imports/polylang", "", "/imports/polylang", "", 202},
		{"GET", "/imports/{id}", "", "/imports/01JIMP00000000000000000001", "", 200},
		{"GET", "/imports/{id}", "", "/imports/01JIMP00000000000000000001", "", 200},
		{"GET", "/imports/{id}", "", "/imports/01JIMP00000000000000000001", "", 200},
		// Translating again: an estimate (run 3), a dry run with the parts
		// edited by hand (run 4), and the refusals.
		{"POST", "/jobs/estimate", "", "/jobs/estimate", `{"selection":{"ids":[41,43]},"editions":["de"],"source":"wordpress-ai","again":true}`, 201},
		{"POST", "/jobs", "", "/jobs?dry_run=true", `{"selection":{"filter":{"edition":"de","status":"any"}},"editions":["de"],"source":"unspar","again":true,"include_edited":true}`, 200},
		{"POST", "/jobs", "", "/jobs", `{"selection":{"ids":[41]},"editions":["de"],"source":"manual","again":true}`, 409},
		{"POST", "/jobs", "", "/jobs", `{"selection":{"ids":[41]},"editions":["de"],"source":"manual","include_edited":true}`, 400},
		// The texts of images: an estimate (run 5), a dry run (run 6), and
		// the refusals, with translating again among them.
		{"POST", "/jobs/estimate", "", "/jobs/estimate", `{"selection":{"media":{"ids":[71,74]}},"editions":["de","es"],"source":"wordpress-ai"}`, 201},
		{"POST", "/jobs", "", "/jobs?dry_run=true", `{"selection":{"media":{"filter":{"edition":"de","status":"missing"}}},"editions":["de"],"source":"unspar"}`, 200},
		{"POST", "/jobs", "", "/jobs", `{"selection":{"media":{"ids":[71]}},"editions":["de"],"source":"wordpress-ai","again":true}`, 400},
		{"POST", "/jobs/estimate", "", "/jobs/estimate", `{"selection":{"media":{"ids":[71]}},"editions":["de"],"source":"manual"}`, 409},
		// A run of By hand with one failed item (run 7), read until it ends.
		{"POST", "/jobs", "", "/jobs", `{"selection":{"ids":[14,21]},"editions":["es"],"source":"manual"}`, 202},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000007", "", 200},
		// Where the site stands: the run's row, and German offered to be
		// translated again since the glossary changed above.
		{"GET", "/status", "", "/status", "", 200},
		{"POST", "/jobs/{id}/dismiss", "", "/jobs/01JJ0B00000000000000000007/dismiss?dry_run=true", "", 200},
		{"POST", "/jobs/{id}/dismiss", "", "/jobs/01JJ0B00000000000000000007/dismiss", "", 200},
		{"POST", "/jobs/{id}/dismiss", "", "/jobs/01JJ0B00000000000000000007/dismiss", "", 200},
		{"POST", "/jobs/{id}/dismiss", "", "/jobs/01JJ0B99999999999999999999/dismiss", "", 404},
		{"POST", "/editions/{id}/dismiss-offer", "", "/editions/de/dismiss-offer?dry_run=true", "", 200},
		{"POST", "/editions/{id}/dismiss-offer", "", "/editions/de/dismiss-offer", "", 200},
		{"POST", "/editions/{id}/dismiss-offer", "", "/editions/de/dismiss-offer", "", 200},
		{"POST", "/editions/{id}/dismiss-offer", "", "/editions/xx/dismiss-offer", "", 404},
		// The estimates start: translating again, then the texts of
		// images, each read until it ends.
		{"POST", "/jobs", "", "/jobs", `{"selection":{"ids":[41,43]},"editions":["de"],"source":"wordpress-ai","again":true,"confirm_estimate":"01JJ0B00000000000000000003"}`, 202},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000003", "", 200},
		{"POST", "/jobs", "", "/jobs", `{"selection":{"media":{"ids":[71,74]}},"editions":["de","es"],"source":"wordpress-ai","confirm_estimate":"01JJ0B00000000000000000005"}`, 202},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000005", "", 200},
		{"GET", "/jobs/{id}", "", "/jobs/01JJ0B00000000000000000005", "", 200},
		{"GET", "/jobs", "", "/jobs", "", 200},
		{"GET", "/status", "", "/status", "", 200},
		// Links and images of a language.
		{"GET", "/seo/links", "", "/seo/links?edition=de", "", 200},
		{"GET", "/seo/links", "", "/seo/links?edition=es", "", 200},
		{"GET", "/seo/links", "", "/seo/links?edition=xx", "", 404},
		{"GET", "/seo/images", "", "/seo/images?edition=es&limit=2", "", 200},
		{"GET", "/seo/images", "", "/seo/images?edition=en", "", 200},
		{"GET", "/seo/images", "", "/seo/images?edition=es&cursor=nope", "", 400},
		{"GET", "/seo/images", "", "/seo/images?edition=xx", "", 404},
		// Titles that several published pages of a language share.
		{"GET", "/seo/titles", "", "/seo/titles?edition=de", "", 200},
		{"GET", "/seo/titles", "", "/seo/titles?edition=de&limit=1", "", 200},
		{"GET", "/seo/titles", "", "/seo/titles?edition=en", "", 200},
		{"GET", "/seo/titles", "", "/seo/titles?edition=de&cursor=nope", "", 400},
		{"GET", "/seo/titles", "", "/seo/titles?edition=xx", "", 404},
		// Image versions: reads, a version set as a dry run and for real,
		// each refusal, and removing it.
		{"GET", "/media/{id}/versions", "", "/media/70/versions", "", 200},
		{"GET", "/media/{id}/versions", "", "/media/73/versions", "", 200},
		{"GET", "/media/{id}/versions", "", "/media/999/versions", "", 404},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/es?dry_run=true", `{"image":74}`, 200},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/es", `{"image":74}`, 200},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/es", `{"image":74}`, 200},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/de", `{"image":71}`, 400},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/de", `{"image":75}`, 400},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/de", `{"image":999}`, 400},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/73/versions/es", `{"image":72}`, 409},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/72/versions/es", `{"image":74}`, 409},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/en", `{"image":74}`, 409},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/xx", `{"image":74}`, 404},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/999/versions/de", `{"image":74}`, 404},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/71/versions/de", `{"image":72}`, 200},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/70/versions/es", `{"image":72}`, 200},
		{"PUT", "/media/{id}/versions/{edition}", "", "/media/70/versions/fr", `{"image":74}`, 409},
		{"DELETE", "/media/{id}/versions/{edition}", "", "/media/71/versions/es?dry_run=true", "", 200},
		{"DELETE", "/media/{id}/versions/{edition}", "", "/media/71/versions/es", "", 200},
		{"DELETE", "/media/{id}/versions/{edition}", "", "/media/71/versions/es", "", 200},
		{"DELETE", "/media/{id}/versions/{edition}", "", "/media/999/versions/es", "", 404},
		// The readers' choices and the front of addresses, and their
		// refusals.
		{"PATCH", "/settings", "", "/settings?dry_run=true", `{"translation_notes":{"de":{"form_of_address":"informal","readers":"Austria","measurements":"readers_first","local_facts":"keep"}}}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"translation_notes":{"de":{"form_of_address":"informal","readers":"Austria","measurements":"readers_first","local_facts":"keep"}}}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"translation_notes":{"de":{"readers":"","measurements":"metric","local_facts":"maybe"}}}`, 400},
		{"PATCH", "/settings", "", "/settings", `{"bases":{"de":{"front":"artikel","search":"suche"}}}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"bases":{"de":{"front":"beitraege"}}}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"bases":{"en":{"front":"x"},"de":{"front":"Feed!"}}}`, 400},
		{"GET", "/settings", "", "/settings", "", 200},
		{"GET", "/editions/{id}", "", "/editions/de", "", 200},
		// Parts whose HTML WordPress removes are refused one by one.
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", "", "/content/post/23/translations/es/segments", ryeBread, 409},
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", "", "/content/post/23/translations/es/segments", `{"segments":[]}`, 400},
		// Translation sources: a cap, checks, and DeepL's key saved as a
		// dry run and for real, refused, used in an estimate and removed.
		{"PATCH", "/sources/{id}", "", "/sources/wordpress-ai?dry_run=true", `{"monthly_cap":50000}`, 200},
		{"PATCH", "/sources/{id}", "", "/sources/wordpress-ai", `{"monthly_cap":50000}`, 200},
		{"PATCH", "/sources/{id}", "", "/sources/unspar", `{"api_key":null}`, 400},
		{"PATCH", "/sources/{id}", "", "/sources/manual", `{"api_key":"x"}`, 400},
		{"PATCH", "/sources/{id}", "", "/sources/nope", `{"monthly_cap":1}`, 404},
		{"POST", "/sources/{id}/test", "", "/sources/wordpress-ai/test?dry_run=true", "", 200},
		{"POST", "/sources/{id}/test", "", "/sources/wordpress-ai/test", "", 200},
		{"POST", "/sources/{id}/test", "", "/sources/unspar/test", "", 200},
		{"POST", "/sources/{id}/test", "", "/sources/deepl/test", "", 200},
		{"PATCH", "/sources/{id}", "", "/sources/deepl?dry_run=true", `{"api_key":"` + DeepLFreeKey + `"}`, 200},
		{"PATCH", "/sources/{id}", "", "/sources/deepl?dry_run=true", `{"api_key":"two words"}`, 400},
		{"PATCH", "/sources/{id}", "", "/sources/deepl", `{"api_key":"0000-not-a-key"}`, 400},
		{"PATCH", "/sources/{id}", "", "/sources/deepl", `{"api_key":"` + DeepLFreeKey + `","monthly_cap":100000}`, 200},
		{"GET", "/sources/{id}", "", "/sources/deepl", "", 200},
		{"GET", "/sources", "", "/sources", "", 200},
		{"POST", "/sources/{id}/test", "", "/sources/deepl/test?dry_run=true", "", 200},
		{"POST", "/sources/{id}/test", "", "/sources/deepl/test", "", 200},
		{"POST", "/jobs/estimate", "", "/jobs/estimate", `{"selection":{"ids":[21,23]},"editions":["es"],"source":"deepl"}`, 201},
		{"POST", "/jobs", "", "/jobs?dry_run=true", `{"selection":{"media":{"ids":[71,74]}},"editions":["es"],"source":"deepl"}`, 200},
		{"PATCH", "/sources/{id}", "", "/sources/deepl", `{"api_key":null}`, 200},
		{"PATCH", "/sources/{id}", "", "/sources/deepl", `{"api_key":null}`, 200},
		// Runs with nothing to do, as a dry run and for real: a selection
		// that matches nothing, with a free and a paid source, and a page
		// whose translation is up to date.
		{"POST", "/jobs", "", "/jobs?dry_run=true", nothingMissing("wordpress-ai"), 200},
		{"POST", "/jobs", "", "/jobs", nothingMissing("wordpress-ai"), 200},
		{"POST", "/jobs", "", "/jobs?dry_run=true", nothingMissing("manual"), 200},
		{"POST", "/jobs", "", "/jobs", nothingMissing("manual"), 200},
		{"POST", "/jobs/estimate", "", "/jobs/estimate", nothingMissing("wordpress-ai"), 201},
		{"POST", "/content/{kind}/{id}/sync", "", "/content/post/42/sync?dry_run=true", `{"edition":"de","source":"wordpress-ai"}`, 200},
		{"POST", "/content/{kind}/{id}/sync", "", "/content/post/42/sync", `{"edition":"de","source":"wordpress-ai"}`, 200},
		{"POST", "/content/{kind}/{id}/sync", "", "/content/post/42/sync", `{"edition":"de","source":"manual"}`, 200},
		// How long records are kept.
		{"PATCH", "/settings", "", "/settings?dry_run=true", `{"keep_activity":"2_years"}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"keep_activity":"2_years","keep_old_change_records":"forever"}`, 200},
		{"PATCH", "/settings", "", "/settings", `{"keep_activity":"1_week"}`, 400},
		// Markets: the market details of a language, its content policy,
		// market pages, the roles of versions and equivalents.
		{"GET", "/", markets.URL, "/", "", 200},
		{"GET", "/editions/{id}", markets.URL, "/editions/de-at", "", 200},
		{"GET", "/editions", markets.URL, "/editions", "", 200},
		{"PUT", "/editions/{id}/market", markets.URL, "/editions/de-at/market?dry_run=true", `{"country":"AT","currency":"EUR","units":"metric","data":{"hotline":"+43 1 999"}}`, 200},
		{"PUT", "/editions/{id}/market", markets.URL, "/editions/de/market", `{"country":"CH","currency":null,"units":"metric","data":{}}`, 200},
		{"PUT", "/editions/{id}/market", markets.URL, "/editions/de/market", `{"country":"Austria","units":"metric"}`, 400},
		{"PUT", "/editions/{id}/market", markets.URL, "/editions/missing/market", `{"country":"AT","units":"metric"}`, 404},
		{"DELETE", "/editions/{id}/market", markets.URL, "/editions/de-at/market", "", 409},
		{"DELETE", "/editions/{id}/market", markets.URL, "/editions/de/market?dry_run=true", "", 200},
		{"DELETE", "/editions/{id}/market", markets.URL, "/editions/de/market", "", 200},
		{"DELETE", "/editions/{id}/market", markets.URL, "/editions/de/market", "", 200},
		{"PATCH", "/editions/{id}", markets.URL, "/editions/de?dry_run=true", `{"content_policy":"market_pages"}`, 409},
		{"PATCH", "/editions/{id}", markets.URL, "/editions/de?dry_run=true", `{"content_policy":"fallback"}`, 200},
		{"PATCH", "/editions/{id}", markets.URL, "/editions/de?dry_run=true", `{"content_policy":"elsewhere"}`, 400},
		{"GET", "/content", markets.URL, "/content?edition=de-at&status=market_page", "", 200},
		{"GET", "/content", markets.URL, "/content?edition=de-at&source_edition=en", "", 200},
		{"GET", "/content/{kind}/{id}", markets.URL, "/content/post/12", "", 200},
		{"GET", "/coverage", markets.URL, "/coverage", "", 200},
		{"POST", "/editions/{id}/launch", markets.URL, "/editions/de-at/launch?dry_run=true", "", 200},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/12/market-page?dry_run=true", `{"edition":"de-at","shown":false}`, 200},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/12/market-page", `{"edition":"de-at","shown":false}`, 200},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/12/market-page", `{"edition":"de-at","shown":true}`, 200},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/13/market-page", `{"edition":"de-at","shown":false}`, 409},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/12/market-page", `{"edition":"de","shown":false}`, 409},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/12/market-page", `{"edition":"de-at"}`, 400},
		{"POST", "/content/post/{id}/market-page", markets.URL, "/content/post/999/market-page", `{"edition":"de-at","shown":false}`, 404},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/13/role?dry_run=true", `{"role":"adaptation"}`, 200},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/13/role", `{"role":"adaptation"}`, 200},
		{"GET", "/content/{kind}/{id}", markets.URL, "/content/post/13", "", 200},
		{"GET", "/content/{kind}/{id}/sync", markets.URL, "/content/post/12/sync?edition=de", "", 200},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/13/role", `{"role":"translation"}`, 200},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/14/role", `{"role":"market_only"}`, 200},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/14/role", `{"role":null}`, 200},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/12/role", `{"role":"adaptation"}`, 409},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/12/role", `{"role":"market_only"}`, 409},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/term/5/role", `{"role":"market_only"}`, 409},
		{"POST", "/content/{kind}/{id}/role", markets.URL, "/content/post/14/role", `{"role":"copy"}`, 400},
		{"POST", "/content/{kind}/{id}/translations", markets.URL, "/content/post/23/translations?dry_run=true", `{"edition":"de","role":"adaptation"}`, 200},
		{"POST", "/content/{kind}/{id}/translations", markets.URL, "/content/post/23/translations", `{"edition":"de","role":"adaptation"}`, 201},
		{"PUT", "/content/{kind}/{id}/equivalents", markets.URL, "/content/post/14/equivalents?dry_run=true", `{"de":20}`, 200},
		{"PUT", "/content/{kind}/{id}/equivalents", markets.URL, "/content/post/14/equivalents", `{"de":20}`, 200},
		{"GET", "/content/{kind}/{id}", markets.URL, "/content/post/14", "", 200},
		{"PUT", "/content/{kind}/{id}/equivalents", markets.URL, "/content/post/14/equivalents", `{"de":null}`, 200},
		{"PUT", "/content/{kind}/{id}/equivalents", markets.URL, "/content/post/14/equivalents", `{}`, 400},
		{"PUT", "/content/{kind}/{id}/equivalents", markets.URL, "/content/term/5/equivalents", `{"de":9}`, 409},
		{"PUT", "/content/{kind}/{id}/equivalents", markets.URL, "/content/post/14/equivalents", `{"missing":20}`, 404},
		// The settings of market pages, a run of one page with its images,
		// a paused run and the Needs attention row it makes.
		{"GET", "/settings", markets.URL, "/settings", "", 200},
		{"PATCH", "/settings", markets.URL, "/settings?dry_run=true", `{"market_page_post_types":["page"],"market_page_taxonomies":["category"]}`, 200},
		{"PATCH", "/settings", markets.URL, "/settings", `{"market_page_post_types":["attachment"]}`, 400},
		{"POST", "/jobs", markets.URL, "/jobs?dry_run=true", `{"selection":{"ids":[23]},"editions":["es"],"source":"wordpress-ai"}`, 200},
		{"GET", "/jobs/{id}", markets.URL, "/jobs/" + pausedRun, "", 200},
		{"GET", "/jobs", markets.URL, "/jobs", "", 200},
		{"GET", "/status", markets.URL, "/status", "", 200},
		{"GET", "/seo/links", markets.URL, "/seo/links?edition=de", "", 200},
		{"GET", "/seo/images", markets.URL, "/seo/images?edition=de", "", 200},
		{"GET", "/export", markets.URL, "/export", "", 200},
		// The SEO check: never checked, started, running, done, and one
		// that stopped before it was done.
		{"GET", "/seo/check", "", "/seo/check", "", 200},
		{"POST", "/seo/check", "", "/seo/check?dry_run=true", "", 200},
		{"POST", "/seo/check", "", "/seo/check", "", 202},
		{"POST", "/seo/check", "", "/seo/check", "", 200},
		{"GET", "/seo/check", "", "/seo/check", "", 200},
		{"GET", "/seo/check", "", "/seo/check", "", 200},
		{"GET", "/seo/check", "", "/seo/check", "", 200},
		{"GET", "/seo/check", "", "/seo/check", "", 200},
		{"POST", "/seo/check", failing.URL, "/seo/check", "", 202},
		{"GET", "/seo/check", failing.URL, "/seo/check", "", 200},
		{"GET", "/seo/check", failing.URL, "/seo/check", "", 200},
		{"GET", "/seo/check", failing.URL, "/seo/check", "", 200},
		{"GET", "/seo/check", failing.URL, "/seo/check", "", 200},
		{"POST", "/seo/check", unavailable.URL, "/seo/check", "", 409},
		// Changes outside the texts and changed parts, in the parts, in the
		// report and in an update that has no texts, and the refusal of an
		// update that would take HTML from the page.
		{"GET", "/content/{kind}/{id}/segments", outside.URL, "/content/post/42/segments?edition=de&only=changed", "", 200},
		{"GET", "/content/{kind}/{id}/sync", outside.URL, "/content/post/42/sync?edition=de", "", 200},
		{"GET", "/content/{kind}/{id}/sync", outside.URL, "/content/post/40/sync?edition=de", "", 200},
		{"GET", "/content/{kind}/{id}", outside.URL, "/content/post/42", "", 200},
		{"POST", "/content/{kind}/{id}/sync", outside.URL, "/content/post/42/sync?dry_run=true", `{"edition":"de"}`, 200},
		{"POST", "/content/{kind}/{id}/sync", outside.URL, "/content/post/40/sync", `{"edition":"de"}`, 400},
		{"POST", "/content/{kind}/{id}/sync", outside.URL, "/content/post/42/sync?dry_run=true", `{"edition":"de","source":"wordpress-ai"}`, 200},
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", outside.URL, "/content/post/42/translations/de/segments?dry_run=true", noTexts, 200},
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", outside.URL, "/content/post/42/translations/de/segments", noTexts, 200},
		{"PUT", "/content/{kind}/{id}/translations/{edition}/segments", outside.URL, "/content/post/40/translations/de/segments", noTexts, 409},
		// Moves of site parts, which name the slug they get.
		{"POST", "/groups", outside.URL, "/groups?dry_run=true", `{"members":[{"kind":"post","id":22},{"kind":"post","id":20,"edition":"es"}]}`, 200},
		{"DELETE", "/editions/{id}", outside.URL, "/editions/de?reassign_to=es&dry_run=true", "", 200},
		{"GET", "/export", "", "/export", "", 200},
		{"GET", "/export", readOnly, "/export", "", 403},
	} {
		site := srv.URL
		if tc.site != "" {
			site = tc.site
		}
		path, anonymous := strings.CutSuffix(tc.path, "#anonymous")
		req, _ := http.NewRequest(tc.method, site+"/wp-json/sitechorus/v1"+path, strings.NewReader(tc.body))
		// Every route takes _locale and ignores it, as the plugin does for
		// token logins; the CLI sends it on every request.
		query := req.URL.Query()
		query.Set("_locale", "user")
		req.URL.RawQuery = query.Encode()
		if !anonymous {
			req.Header.Set("Authorization", "Bearer "+FixtureToken)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Errorf("%s %s: status %d, want %d: %s", tc.method, tc.path, resp.StatusCode, tc.status, body)
			continue
		}
		op := doc.Paths[tc.pattern][strings.ToLower(tc.method)]
		answer, ok := op.Responses[strconv.Itoa(tc.status)]
		if !ok {
			t.Errorf("%s %s: the OpenAPI document lists no %d answer", tc.method, tc.pattern, tc.status)
			continue
		}
		var value any
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		if err := dec.Decode(&value); err != nil {
			t.Errorf("%s %s: answer is not JSON: %s", tc.method, tc.path, body)
			continue
		}
		for _, problem := range checkRequired(doc, answer.Content["application/json"].Schema, value, "$") {
			t.Errorf("%s %s (%d): %s", tc.method, tc.path, tc.status, problem)
		}
	}
}

// nothingMissing asks for a run with a source and a selection that matches
// nothing.
func nothingMissing(source string) string {
	return `{"selection":{"filter":{"edition":"de","status":"missing","search":"no such title"}},"editions":["de"],"source":"` + source + `"}`
}

// ryeBread is the title of post 23, "Rye bread", translated into German.
var ryeBread = `{"batch_id":"01JBATCH0000000000000000001","segments":[{"key":"title","hash":"` + hashOf("Rye bread") + `","text":"Roggenbrot"}]}`

// createToken creates a personal access token named CI on the site and
// returns the ID of its connection.
func createToken(t *testing.T, site string) string {
	t.Helper()
	req, _ := http.NewRequest("POST", site+"/wp-json/sitechorus/v1/tokens", strings.NewReader(`{"name":"CI","scopes":["read"]}`))
	req.Header.Set("Authorization", "Bearer "+FixtureToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var created struct {
		Connection struct {
			ID string `json:"id"`
		} `json:"connection"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil || resp.StatusCode != 201 || created.Connection.ID == "" {
		t.Fatalf("POST /tokens: %d %v", resp.StatusCode, err)
	}
	return created.Connection.ID
}

// The guide is Markdown: the public variant without a login, the member
// variant with hidden languages and update rules for a login with read.
func TestGuideVariants(t *testing.T) {
	doc := loadOpenAPI(t)
	if _, ok := doc.Paths["/guide"]["get"].Responses["200"].Content["text/markdown"]; !ok {
		t.Fatal("the OpenAPI document no longer answers GET /guide with text/markdown")
	}
	srv := Start(t, Options{})
	get := func(token string) (string, string) {
		req, _ := http.NewRequest("GET", srv.URL+"/wp-json/sitechorus/v1/guide", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.Header.Get("Content-Type"), string(body)
	}
	kind, public := get("")
	if !strings.HasPrefix(kind, "text/markdown") || strings.Contains(public, "`es`") || strings.Contains(public, "Update rule") {
		t.Fatalf("public guide (%s):\n%s", kind, public)
	}
	_, member := get(FixtureToken)
	if !strings.Contains(member, "| `es` | Spanish | hidden |") || !strings.Contains(member, "(`publish`)") {
		t.Fatalf("member guide:\n%s", member)
	}
	older := Start(t, Options{Unbuilt: []string{WorkGuide}})
	req, _ := http.NewRequest("GET", older.URL+"/wp-json/sitechorus/v1/", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var disc map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&disc)
	if _, ok := disc["api"].(map[string]any)["guide"]; ok {
		t.Fatalf("a plugin without the guide links one: %v", disc["api"])
	}
}

// checkRequired walks value along s and reports required fields that are
// missing, following $ref, anyOf, oneOf, object properties, the fields of
// a map with additionalProperties (such as the translations of a content
// row, by language) and array items. A value fits an anyOf or a oneOf when
// it fits one of its schemas; otherwise the problems of the closest one
// are reported.
func checkRequired(doc openAPI, s schema, value any, at string) []string {
	if s.Ref != "" {
		name := strings.TrimPrefix(s.Ref, "#/components/schemas/")
		return checkRequired(doc, doc.Components.Schemas[name], value, at)
	}
	alternatives := s.AnyOf
	if len(alternatives) == 0 {
		alternatives = s.OneOf
	}
	if len(alternatives) > 0 && value != nil {
		var closest []string
		for i, alt := range alternatives {
			if alt.Type == "null" {
				continue
			}
			problems := checkRequired(doc, alt, value, at)
			if len(problems) == 0 {
				return nil
			}
			if i == 0 || closest == nil || len(problems) < len(closest) {
				closest = problems
			}
		}
		return closest
	}
	if !s.allows(value) {
		return []string{fmt.Sprintf("%s is %v, but its type is %v", at, value, s.Type)}
	}
	var problems []string
	switch v := value.(type) {
	case map[string]any:
		for _, field := range s.Required {
			if _, ok := v[field]; !ok {
				problems = append(problems, fmt.Sprintf("%s.%s is required but missing", at, field))
			}
		}
		for name, prop := range s.Properties {
			if child, ok := v[name]; ok && child != nil {
				problems = append(problems, checkRequired(doc, prop, child, at+"."+name)...)
			}
		}
		if other := s.others(); other != nil {
			for name, child := range v {
				if _, named := s.Properties[name]; !named && child != nil {
					problems = append(problems, checkRequired(doc, *other, child, at+"."+name)...)
				}
			}
		}
	case []any:
		if s.Items != nil {
			for i, item := range v {
				problems = append(problems, checkRequired(doc, *s.Items, item, fmt.Sprintf("%s[%d]", at, i))...)
			}
		}
	}
	return problems
}

func TestFakeServesBothURLStyles(t *testing.T) {
	srv := Start(t, Options{})
	plain := srv.MountURL(MountPlain)
	for _, tc := range []struct {
		url    string
		status int
	}{
		{srv.URL + "/wp-json/sitechorus/v1/editions", 200},
		{srv.URL + "/?rest_route=/sitechorus/v1/editions", 200},
		{plain + "/?rest_route=/sitechorus/v1/editions", 200},
		{plain + "/index.php?rest_route=/sitechorus/v1/editions", 200},
		{plain + "/wp-json/sitechorus/v1/editions", 404},
	} {
		req, _ := http.NewRequest("GET", tc.url, nil)
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Errorf("%s: %d, want %d", tc.url, resp.StatusCode, tc.status)
		}
	}
}

func TestMounts(t *testing.T) {
	srv := Start(t, Options{})
	for _, tc := range []struct {
		mount, path string
		status      int
		code        string
	}{
		{MountSignedOut, "/me", 401, "sitechorus_invalid_token"},
		{MountReadOnly, "/editions", 200, ""},
		{MountBroken, "/editions", 500, "sitechorus_request_failed"},
		{MountRateLimited, "/editions", 429, ""},
	} {
		req, _ := http.NewRequest("GET", srv.MountURL(tc.mount)+"/wp-json/sitechorus/v1"+tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status || !strings.Contains(string(body), tc.code) {
			t.Errorf("%s %s: %d %s", tc.mount, tc.path, resp.StatusCode, body)
		}
		if tc.mount == MountRateLimited && resp.Header.Get("Retry-After") != "" {
			t.Errorf("rate-limited mount sent Retry-After")
		}
	}
	if len(srv.Site.Requests()) != 0 {
		t.Fatal("mount requests reached the main site")
	}
}

func TestRequiredFieldCheckFindsGaps(t *testing.T) {
	doc := loadOpenAPI(t)
	list := schema{Ref: "#/components/schemas/EditionList"}
	value := map[string]any{"items": []any{map[string]any{"id": "fr"}}}
	problems := checkRequired(doc, list, value, "$")
	if len(problems) < 2 || !strings.Contains(strings.Join(problems, "\n"), "$.next_cursor is required") {
		t.Fatalf("missing fields not reported: %v", problems)
	}
}

// The fake follows WordPress: a dry_run in the JSON body wins over the query.
func TestBodyDryRunWinsOverQuery(t *testing.T) {
	srv := Start(t, Options{})
	post := func(query, body string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/wp-json/sitechorus/v1/editions"+query, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := post("?dry_run=true", `{"id":"fr","language":"fr","locale":"fr_FR","name":"French","dry_run":false}`); got != 201 {
		t.Fatalf("body dry_run false with query dry_run true: %d, want a real create (201)", got)
	}
	if got := post("", `{"id":"it","language":"it","locale":"it_IT","name":"Italian","dry_run":true}`); got != 200 {
		t.Fatalf("body dry_run true: %d, want a dry run (200)", got)
	}
	if got := post("?dry_run=true", `{"id":"nl","language":"nl","locale":"nl_NL","name":"Dutch"}`); got != 200 {
		t.Fatalf("query dry_run true: %d, want a dry run (200)", got)
	}
}

// The login routes answer with the fields the OpenAPI document requires, in
// the RFC error shape for the OAuth endpoints and WordPress's for POST
// /tokens.
func TestLoginResponsesCarryRequiredFields(t *testing.T) {
	doc := loadOpenAPI(t)
	srv := Start(t, Options{})
	root := srv.URL + "/wp-json/sitechorus/v1"
	call := func(method, pattern, path, contentType, body, bearer string, status int) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(method, root+path, strings.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, status, data)
		}
		if strings.HasPrefix(pattern, "/oauth/") && resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: no Cache-Control: no-store", method, path)
		}
		answer, ok := doc.Paths[pattern][strings.ToLower(method)].Responses[strconv.Itoa(status)]
		if !ok {
			t.Fatalf("%s %s: the OpenAPI document lists no %d answer", method, pattern, status)
		}
		var value map[string]any
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatalf("%s %s: not JSON: %s", method, path, data)
		}
		for _, problem := range checkRequired(doc, answer.Content["application/json"].Schema, value, "$") {
			t.Errorf("%s %s (%d): %s", method, path, status, problem)
		}
		return value
	}
	const form = "application/x-www-form-urlencoded"
	call("GET", "/oauth/metadata", "/oauth/metadata", "", "", "", 200)
	device := call("POST", "/oauth/device", "/oauth/device", form, "client_id=sitechorus-cli&scope=read+write", "", 200)
	call("POST", "/oauth/device", "/oauth/device", form, "client_id=someone-else", "", 401)
	call("POST", "/oauth/device", "/oauth/device", form, "client_id=sitechorus-cli&scope=edit", "", 400)
	poll := "grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code&client_id=sitechorus-cli&device_code=" + device["device_code"].(string)
	if v := call("POST", "/oauth/token", "/oauth/token", form, poll, "", 400); v["error"] != "authorization_pending" {
		t.Fatalf("poll %v", v)
	}
	call("POST", "/oauth/token", "/oauth/token", "application/json", `{"grant_type":"refresh_token"}`, "", 400)
	srv.Site.ApproveDevices("read")
	tokens := call("POST", "/oauth/token", "/oauth/token", form, poll, "", 200)
	if tokens["scope"] != "read" {
		t.Fatalf("the narrowed approval gave %v", tokens["scope"])
	}
	call("POST", "/oauth/token", "/oauth/token", form, poll, "", 400)
	call("POST", "/oauth/token", "/oauth/token", form, "grant_type=refresh_token&client_id=sitechorus-cli&refresh_token="+tokens["refresh_token"].(string), "", 200)
	call("POST", "/oauth/revoke", "/oauth/revoke", form, "client_id=sitechorus-cli&token="+tokens["refresh_token"].(string), "", 200)
	call("POST", "/oauth/revoke", "/oauth/revoke", form, "client_id=sitechorus-cli", "", 400)

	created := call("POST", "/tokens", "/tokens", "application/json", `{"name":"ci","scopes":["read"],"expires_in_days":30}`, FixtureToken, 201)
	call("GET", "/me", "/me", "", "", created["token"].(string), 200)
	call("POST", "/tokens", "/tokens", "application/json", `{"name":"ci","scopes":["read"],"expires_in_days":"30"}`, FixtureToken, 400)
	call("POST", "/tokens", "/tokens", "application/json", `{"name":"ci","scopes":"read"}`, FixtureToken, 400)
	call("POST", "/tokens", "/tokens", "application/json", `{"name":"ci","scopes":["manage"]}`, created["token"].(string), 403)
	call("POST", "/tokens", "/tokens", "application/json", `{"name":"ci","scopes":["read"]}`, "", 401)
}

// The new write routes check scopes, and a repeat with the same
// idempotency key replays the first answer instead of acting again.
func TestWriteRoutesCheckScopesAndReplay(t *testing.T) {
	srv := Start(t, Options{})
	send := func(site, method, path, body, key string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(method, site+"/wp-json/sitechorus/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(data)
	}
	for i, tc := range []struct {
		method, path, body, scope string
	}{
		{"PATCH", "/editions/de", `{"name":"Deutsch"}`, "manage"},
		{"POST", "/editions/es/launch", "", "manage"},
		{"POST", "/editions/de/hide", "", "manage"},
		{"POST", "/editions/reorder", `{"editions":["en","es","de","empty"]}`, "manage"},
		{"DELETE", "/editions/empty", "", "manage"},
		{"POST", "/groups", `{"members":[{"kind":"post","id":21},{"kind":"post","id":22,"edition":"de"}]}`, "write"},
		{"DELETE", "/groups/01JGR0VP000000000000000002/members/post/16", "", "write"},
	} {
		resp, body := send(srv.MountURL(MountReadOnly), tc.method, tc.path, tc.body, "")
		if resp.StatusCode != 403 || !strings.Contains(body, `"scope":"`+tc.scope+`"`) {
			t.Errorf("%s %s with read only: %d %s", tc.method, tc.path, resp.StatusCode, body)
		}
		key := fmt.Sprintf("replay-%d", i)
		first, firstBody := send(srv.URL, tc.method, tc.path, tc.body, key)
		again, againBody := send(srv.URL, tc.method, tc.path, tc.body, key)
		if first.StatusCode >= 300 || again.StatusCode != first.StatusCode || againBody != firstBody || again.Header.Get("Idempotent-Replayed") != "true" {
			t.Errorf("%s %s: first %d, repeat %d replayed %q", tc.method, tc.path, first.StatusCode, again.StatusCode, again.Header.Get("Idempotent-Replayed"))
		}
		if fresh, _ := send(srv.URL, tc.method, tc.path, tc.body, ""); tc.method == "DELETE" && fresh.StatusCode != 404 {
			t.Errorf("%s %s ran twice? A fresh request answered %d", tc.method, tc.path, fresh.StatusCode)
		}
	}
}

// The fake's main site answers like a plugin with the agent workflow:
// request IDs, next steps and dry-run summaries everywhere. The older mount
// sends none of them and does not serve the planned routes.
func TestAgentWorkflowAnswers(t *testing.T) {
	srv := Start(t, Options{})
	send := func(site, method, path, body string) (*http.Response, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, site+"/wp-json/sitechorus/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return resp, v
	}
	resp, v := send(srv.URL, "GET", "/editions/missing", "")
	data := v["data"].(map[string]any)
	if resp.Header.Get(requestIDHeader) == "" || data["request_id"] != resp.Header.Get(requestIDHeader) || data["next_step"] == nil {
		t.Fatalf("error without request ID or next step: %v", v)
	}
	_, v = send(srv.URL, "POST", "/editions/es/launch?dry_run=true", "")
	if summary, _ := v["summary"].([]any); len(summary) == 0 {
		t.Fatalf("dry run without summary: %v", v)
	}
	_, v = send(srv.URL, "GET", "/", "")
	if v["features"] == nil || v["limits"] == nil || v["plugin_version"] != "0.2.0" {
		t.Fatalf("discovery %v", v)
	}

	older := srv.MountURL(MountOlder)
	resp, v = send(older, "GET", "/editions/missing", "")
	data = v["data"].(map[string]any)
	if resp.Header.Get(requestIDHeader) != "" || data["request_id"] != nil || data["next_step"] != nil {
		t.Fatalf("older plugin sent agent fields: %v", v)
	}
	_, v = send(older, "POST", "/editions/es/launch?dry_run=true", "")
	if _, ok := v["summary"]; ok {
		t.Fatal("older plugin sent a summary")
	}
	_, v = send(older, "GET", "/", "")
	if _, ok := v["features"]; ok || v["plugin_version"] != "0.1.0" {
		t.Fatalf("older discovery %v", v)
	}
	for _, p := range laterRoutes {
		path := strings.NewReplacer("{kind}", "post", "{id}", "40", "{edition}", "de").Replace(p.pattern)
		resp, v := send(older, p.method, path+"?edition=de", `{"edition":"de"}`)
		if resp.StatusCode != 404 || v["code"] != "sitechorus_route_not_found" {
			t.Errorf("older %s %s: %d %v", p.method, path, resp.StatusCode, v["code"])
		}
	}
}

// Every planned route of the commands built ahead of the plugin names the
// proposal that records its request, and a site whose plugin lacks the work
// behind a later route answers it as a missing route.
func TestPlannedRoutesNameTheirProposal(t *testing.T) {
	for _, p := range laterRoutes {
		if p.planned && p.proposal == "" {
			t.Errorf("%s %s (%s) names no proposal in api-proposals.md", p.method, p.pattern, p.plugin)
		}
	}
	works := map[string]bool{}
	for _, p := range laterRoutes {
		works[p.plugin] = true
	}
	var unbuilt []string
	for work := range works {
		unbuilt = append(unbuilt, work)
	}
	srv := Start(t, Options{Unbuilt: unbuilt})
	for _, p := range laterRoutes {
		path := strings.NewReplacer("{kind}", "post", "{id}", "40", "{edition}", "de").Replace(p.pattern)
		req, _ := http.NewRequest(p.method, srv.URL+"/wp-json/sitechorus/v1"+path, strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		resp.Body.Close()
		if resp.StatusCode != 404 || v["code"] != "sitechorus_route_not_found" {
			t.Errorf("unbuilt %s %s: %d %v", p.method, path, resp.StatusCode, v["code"])
		}
	}
}

// The settings answer reports only the fields that changed, a refusal names
// every problem at once, and nothing is saved then.
func TestSettingsRefusalsAndChanges(t *testing.T) {
	srv := Start(t, Options{})
	patch := func(body string) (int, map[string]any) {
		req, _ := http.NewRequest("PATCH", srv.URL+"/wp-json/sitechorus/v1/settings", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return resp.StatusCode, v
	}
	status, v := patch(`{"glossary":[{"term":"a"},{"term":"A"}],"translation_notes":{"de":{"form_of_address":"polite"}},"translatable_meta_keys":["_wp_x"]}`)
	errs, _ := v["data"].(map[string]any)["details"].(map[string]any)["errors"].([]any)
	if status != 400 || v["code"] != "sitechorus_invalid_setting" || len(errs) != 3 {
		t.Fatalf("%d %v", status, v)
	}
	status, v = patch(`{"translatable_post_types":["post","page"],"delete_data_on_uninstall":false}`)
	fields, _ := v["fields"].([]any)
	if status != 200 || v["changed"] != true || len(fields) != 1 || fields[0] != "translatable_post_types" {
		t.Fatalf("%d %v", status, v)
	}
	status, v = patch(`{"translatable_post_types":null}`)
	now := v["settings"].(map[string]any)["translated_now"].(map[string]any)["post_types"].([]any)
	if status != 200 || len(now) != 2 || v["settings"].(map[string]any)["translatable_post_types"] != nil {
		t.Fatalf("%d %v", status, v)
	}
}

// An anyOf answer must fit one of its schemas: the launch facts of a real
// launch are checked like any other object.
func TestRequiredFieldCheckFollowsAnyOf(t *testing.T) {
	doc := loadOpenAPI(t)
	changed := schema{Ref: "#/components/schemas/EditionChanged"}
	value := map[string]any{
		"action": "launch", "dry_run": false, "changed": true, "fields": []any{}, "edition": map[string]any{}, "before": map[string]any{},
		"facts": map[string]any{"url": "https://example.com/fr/", "total": 1, "translated": 1, "draft": 0, "missing": 0, "left_untranslated": 0, "market_pages": 0, "terms": map[string]any{"total": 0, "translated": 0, "missing": 0, "left_untranslated": 0, "market_pages": 0}, "content_policy": "hide", "switcher_placed": true, "indexnow": false, "x_default": false, "sentences": []any{}},
	}
	problems := strings.Join(checkRequired(doc, changed, value, "$"), "\n")
	if !strings.Contains(problems, "$.facts.posts is required but missing") {
		t.Fatalf("launch facts without posts not reported: %s", problems)
	}
	value["facts"] = map[string]any{"url": "https://example.com/fr/", "public": 1, "sentences": []any{}}
	if problems := checkRequired(doc, changed, value, "$"); len(problems) > 0 && strings.Contains(strings.Join(problems, ""), "facts") {
		t.Fatalf("hide facts reported: %v", problems)
	}
}

// A site that was never scanned lists no texts and names the scan as the
// next step; a started scan answers queued, then running, then done, and
// the texts it found are listed after it.
func TestStringsScanRunsInTheBackground(t *testing.T) {
	srv := Start(t, Options{NeverScanned: true})
	call := func(method, path string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/wp-json/sitechorus/v1"+path, nil)
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return resp.StatusCode, v
	}
	_, list := call("GET", "/strings")
	next, _ := list["next_step"].(map[string]any)
	if items, _ := list["items"].([]any); len(items) != 0 || list["edition"] != "de" || next["cli"] != "sitechorus strings scan" {
		t.Fatalf("a site never scanned: %v", list)
	}
	if _, scan := call("GET", "/strings/scan"); scan["status"] != "never" {
		t.Fatalf("scan before the first: %v", scan)
	}
	status, started := call("POST", "/strings/scan")
	if status != 202 || started["changed"] != true || started["scan"].(map[string]any)["status"] != "queued" {
		t.Fatalf("start: %d %v", status, started)
	}
	if status, again := call("POST", "/strings/scan"); status != 202 || again["changed"] != false {
		t.Fatalf("a second start while one runs: %d %v", status, again)
	}
	_, waiting := call("GET", "/strings")
	if next, _ := waiting["next_step"].(map[string]any); next["api"].(map[string]any)["path"] != "/strings/scan" {
		t.Fatalf("the list while a scan runs: %v", waiting)
	}
	var seen []string
	for range 4 {
		_, scan := call("GET", "/strings/scan")
		seen = append(seen, scan["status"].(string))
	}
	if strings.Join(seen, ",") != "queued,running,done,done" {
		t.Fatalf("scan states %v", seen)
	}
	_, done := call("GET", "/strings/scan")
	_, after := call("GET", "/strings?edition=de")
	if done["sentence"] != "Found 5 texts." || len(after["items"].([]any)) != 5 || after["next_step"] != nil {
		t.Fatalf("after the scan: %v\n%v", done, after)
	}
	item := after["items"].([]any)[0].(map[string]any)
	if item["shown_to_visitors"] != true || after["counts"].(map[string]any)["all"] != float64(5) {
		t.Fatalf("listed text %v, counts %v", item, after["counts"])
	}
}

// Lists of objects in answers name each object by its title, null for one
// the caller may not read, and linking says what it did on the real call.
func TestAnswersNameObjectsByTitle(t *testing.T) {
	srv := Start(t, Options{})
	srv.Site.HideTitle("post", 20)
	send := func(method, path, body string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/wp-json/sitechorus/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+FixtureToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return v
	}
	// content show names every language's version by its title, null for a
	// missing version. members is a map keyed by language, which the
	// contract test's required-field check does not walk.
	shown := send("GET", "/content/post/13", "")
	members, _ := shown["members"].(map[string]any)
	if len(members) == 0 {
		t.Fatalf("content show without members: %v", shown)
	}
	for edition, raw := range members {
		m := raw.(map[string]any)
		title, ok := m["title"]
		switch {
		case !ok:
			t.Errorf("members.%s has no title: %v", edition, m)
		case m["id"] == nil && title != nil:
			t.Errorf("members.%s is missing but has the title %v", edition, title)
		case m["id"] != nil && title == nil:
			t.Errorf("members.%s exists but has a null title", edition)
		}
	}
	if members["de"].(map[string]any)["title"] != "Hallo Welt" || members["en"].(map[string]any)["title"] != "Hello world" {
		t.Fatalf("member titles: %v", members)
	}
	// Each member also gives its version's WordPress status, null for a
	// missing version, and always null for terms.
	for _, path := range []string{"/content/post/13", "/content/post/15", "/content/term/5"} {
		for edition, raw := range send("GET", path, "")["members"].(map[string]any) {
			m := raw.(map[string]any)
			status, ok := m["post_status"]
			switch {
			case !ok:
				t.Errorf("%s: members.%s has no post_status: %v", path, edition, m)
			case m["id"] == nil && status != nil:
				t.Errorf("%s: members.%s is missing but has the status %v", path, edition, status)
			case strings.Contains(path, "/term/") && status != nil:
				t.Errorf("%s: the term's members.%s has the status %v", path, edition, status)
			case strings.Contains(path, "/post/") && m["id"] != nil && status == nil:
				t.Errorf("%s: members.%s exists but has a null post_status", path, edition)
			}
		}
	}
	garden := send("GET", "/content/post/15", "")["members"].(map[string]any)
	if garden["en"].(map[string]any)["post_status"] != "publish" || garden["de"].(map[string]any)["post_status"] != "draft" {
		t.Fatalf("member statuses of post 15: %v", garden)
	}

	// Every moved entry has group_member: a move that leaves its group
	// names the member already in the target language, every other entry
	// has null. The real call names the same as its dry run.
	deleted := send("DELETE", "/editions/de?reassign_to=en&dry_run=true", "")
	var titles []string
	for _, raw := range deleted["moved"].([]any) {
		m := raw.(map[string]any)
		titles = append(titles, fmt.Sprintf("%v %v", m["type"], m["title"]))
		member, ok := m["group_member"]
		switch {
		case !ok:
			t.Errorf("moved %v has no group_member", m["id"])
		case m["left_group"] == true && member == nil:
			t.Errorf("moved %v left its group but names no member", m["id"])
		case m["left_group"] != true && member != nil:
			t.Errorf("moved %v kept its group but names the member %v", m["id"], member)
		}
		if m["id"] == float64(13) && fmt.Sprint(member) != "map[id:12 title:Hello world]" {
			t.Errorf("post 13 leaves the group of %v", member)
		}
		// Each moved entry says what it is afterwards: a post keeps its
		// status, and one that leaves its group has no role and no original.
		for _, field := range []string{"post_status", "role", "original"} {
			if _, ok := m[field]; !ok {
				t.Errorf("moved %v has no %s", m["id"], field)
			}
		}
		if m["id"] == float64(13) && (m["post_status"] != "publish" || m["role"] != nil || m["original"] != nil) {
			t.Errorf("post 13 after the move: %v", m)
		}
		if m["kind"] == "term" && m["post_status"] != nil {
			t.Errorf("the moved term %v has the status %v", m["id"], m["post_status"])
		}
	}
	if !strings.Contains(strings.Join(titles, "|"), "post Hallo Welt") || !strings.Contains(strings.Join(titles, "|"), "page <nil>") {
		t.Fatalf("moved: %v", titles)
	}
	if summary := fmt.Sprint(deleted["summary"]); summary != "[Delete the language German. Move 7 posts and terms to English. Visitors of English will see the 5 pages and posts that are published. 1 is not published. Its notes for translators and its texts on 1 image are deleted with it.]" {
		t.Fatalf("delete summary %s", summary)
	}
	// Into a hidden language the summary says that visitors see none of
	// them yet, and a translation that keeps its group names its original.
	hidden := send("DELETE", "/editions/de?reassign_to=es&dry_run=true", "")
	if summary := fmt.Sprint(hidden["summary"]); !strings.Contains(summary, "Spanish is hidden, so its visitors will see none of them yet.") {
		t.Fatalf("delete summary into a hidden language %s", summary)
	}
	for _, raw := range hidden["moved"].([]any) {
		if m := raw.(map[string]any); m["id"] == float64(13) && (m["left_group"] != false || m["role"] != "translation" || fmt.Sprint(m["original"]) != "map[id:12 title:Hello world]") {
			t.Fatalf("post 13 moved into Spanish: %v", m)
		}
	}
	trashed := send("DELETE", "/editions/de?delete_content=true&dry_run=true", "")
	for _, list := range []string{"trashed", "deleted_terms"} {
		for _, raw := range trashed[list].([]any) {
			if m := raw.(map[string]any); m["group_member"] != nil {
				t.Errorf("%s entry %v names the member %v", list, m["id"], m["group_member"])
			}
		}
	}

	// Every fake original is published and the fake has no site parts, so
	// its estimates count nothing that coverage leaves out, which the fake
	// answers with null (see estimateOf).
	estimate := send("POST", "/jobs/estimate", `{"selection":{"ids":[21,23]},"editions":["de"],"source":"wordpress-ai"}`)
	if value, ok := estimate["outside_coverage"]; !ok || value != nil {
		t.Fatalf("estimate outside_coverage: %v (present %v)", value, ok)
	}
	linked := send("POST", "/groups", `{"members":[{"kind":"post","id":21},{"kind":"post","id":22,"edition":"de"}]}`)
	summary := fmt.Sprint(linked["summary"])
	member := linked["members"].([]any)[0].(map[string]any)
	if member["title"] != "Plum cake" || member["type"] != "post" || !strings.Contains(summary, `Linked "Plum cake" (English) and "Pflaumenkuchen" (German) as translations of each other.`) || !strings.Contains(summary, "Moved \"Pflaumenkuchen\" from English to German first.") {
		t.Fatalf("link answer: %v", linked)
	}

	// The real delete names the same members as its dry run.
	before := fmt.Sprint(send("DELETE", "/editions/de?reassign_to=en&dry_run=true", "")["moved"])
	if after := fmt.Sprint(send("DELETE", "/editions/de?reassign_to=en", "")["moved"]); after != before {
		t.Fatalf("the real delete moved\n%s\nits dry run\n%s", after, before)
	}
}

// get reads a route of the fake as the fixture token and decodes the
// answer.
func get(t *testing.T, site, path string) map[string]any {
	t.Helper()
	return sendAs(t, site, "GET", path, "")
}

// sendAs sends a request as the fixture token and decodes the answer.
func sendAs(t *testing.T, site, method, path, body string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(method, site+"/wp-json/sitechorus/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+FixtureToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var v map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("%s %s: %d, not JSON: %v", method, path, resp.StatusCode, err)
	}
	return v
}

// Every language view says the language's content policy in the plugin's
// sentence for hide, with the language's own name, next to its update
// rule. The older mount sends neither sentence, but the policy itself.
func TestLanguageViewsSayTheirContentPolicy(t *testing.T) {
	srv := Start(t, Options{})
	items := get(t, srv.URL, "/editions")["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no languages")
	}
	for _, raw := range items {
		e := raw.(map[string]any)
		want := fmt.Sprintf("%[1]s lists show only %[1]s pages. Where a page has no %[1]s version, the switcher links the %[1]s home.", e["name"])
		if e["content_policy"] != "hide" || e["content_policy_text"] != want || e["update_rule_text"] == nil {
			t.Errorf("%v: content_policy %v, content_policy_text %q, want %q", e["id"], e["content_policy"], e["content_policy_text"], want)
		}
	}
	german := get(t, srv.URL, "/editions/de")
	if german["content_policy_text"] != "German lists show only German pages. Where a page has no German version, the switcher links the German home." {
		t.Fatalf("GET /editions/de: %v", german["content_policy_text"])
	}
	launched := sendAs(t, srv.URL, "POST", "/editions/es/launch?dry_run=true", "")
	for _, view := range []string{"edition", "before"} {
		if text := launched[view].(map[string]any)["content_policy_text"]; text != "Spanish lists show only Spanish pages. Where a page has no Spanish version, the switcher links the Spanish home." {
			t.Errorf("the launch's %s: %v", view, text)
		}
	}

	for _, raw := range get(t, srv.MountURL(MountOlder), "/editions")["items"].([]any) {
		e := raw.(map[string]any)
		_, policyText := e["content_policy_text"]
		_, ruleText := e["update_rule_text"]
		if policyText || ruleText || e["content_policy"] != "hide" {
			t.Errorf("older plugin %v: %v", e["id"], e)
		}
	}
}

// The real deletes of a language, of a translation's link and of a
// connection answer their dry run's sentences in the past tense. The older
// mount answers no summary.
func TestRealDeletesSayWhatTheyDid(t *testing.T) {
	srv := Start(t, Options{})
	token := createToken(t, srv.URL)
	for _, tc := range []struct {
		method, path, dryRun, done string
	}{
		{"DELETE", "/groups/01JGR0VP000000000000000001/members/post/12", `[Take "Hello world" out of its translations.]`, `[Took "Hello world" out of its translations.]`},
		{"DELETE", "/editions/de?reassign_to=en", "[Delete the language German. Move 7 posts and terms to English. Visitors of English will see the 5 pages and posts that are published. 1 is not published. Its notes for translators and its texts on 1 image are deleted with it.]", "[Deleted the language German. Moved 7 posts and terms to English. Visitors of English now see the 5 pages and posts that are published. 1 is not published. Its notes for translators and its texts on 1 image were deleted with it.]"},
		{"DELETE", "/editions/es?delete_content=true", "[Delete the language Spanish.]", "[Deleted the language Spanish.]"},
		{"DELETE", "/connections/" + token, `[Disconnect "CI". Its tokens stop working at once.]`, `[Disconnected "CI". Its tokens stopped working.]`},
	} {
		separator := "?"
		if strings.Contains(tc.path, "?") {
			separator = "&"
		}
		if got := fmt.Sprint(sendAs(t, srv.URL, tc.method, tc.path+separator+"dry_run=true", "")["summary"]); got != tc.dryRun {
			t.Errorf("dry run of %s %s: %s, want %s", tc.method, tc.path, got, tc.dryRun)
		}
		if got := fmt.Sprint(sendAs(t, srv.URL, tc.method, tc.path, "")["summary"]); got != tc.done {
			t.Errorf("%s %s: %s, want %s", tc.method, tc.path, got, tc.done)
		}
	}

	if deleted := sendAs(t, srv.MountURL(MountOlder), "DELETE", "/editions/empty", ""); deleted["action"] != "delete" || deleted["summary"] != nil {
		t.Fatalf("older plugin's delete: %v", deleted)
	}
}

// The parts of a page say the language's form of address in the plugin's
// sentence for its value.
func TestPartsSayTheFormOfAddress(t *testing.T) {
	srv := Start(t, Options{})
	notes := get(t, srv.URL, "/content/post/40/segments?edition=de")["notes"].(map[string]any)
	if notes["form_of_address"] != "default" || notes["instructions"] != "" ||
		notes["form_of_address_text"] != "No form of address is set for German. Use the one the German pages already use, and keep it the same throughout." {
		t.Fatalf("notes %v", notes)
	}
	for form, want := range map[string]string{
		"formal":   "Address readers formally in German, as this site asks.",
		"informal": "Address readers informally in German, as this site asks.",
	} {
		if got := notesOf(form, "German", nil)["form_of_address_text"]; got != want {
			t.Errorf("%s: %v, want %q", form, got, want)
		}
	}
}

// The dry run of a decision answers where the translation then stands: the
// status, needs_update and conflicts that the real call then answers, not
// the decisions open before it.
func TestDecisionDryRunAnswersTheStateAfterwards(t *testing.T) {
	srv := Start(t, Options{})
	before := get(t, srv.URL, "/content/post/40/sync?edition=de")
	keep := `{"edition":"de","key":"blocks/3/p","resolution":"keep"}`
	dryRun := sendAs(t, srv.URL, "POST", "/content/post/40/conflicts?dry_run=true", keep)
	done := sendAs(t, srv.URL, "POST", "/content/post/40/conflicts", keep)
	if dryRun["dry_run"] != true || done["dry_run"] != false {
		t.Fatalf("dry run %v, real call %v", dryRun["dry_run"], done["dry_run"])
	}
	for _, field := range []string{"status", "needs_update", "conflicts"} {
		if fmt.Sprint(dryRun[field]) != fmt.Sprint(done[field]) {
			t.Errorf("%s: the dry run answered %v, the real keep %v", field, dryRun[field], done[field])
		}
	}
	if fmt.Sprint(before["conflicts"]) == fmt.Sprint(dryRun["conflicts"]) {
		t.Fatalf("the dry run answers the decisions open before it: %v", dryRun["conflicts"])
	}
}

// Theme texts by context and with plural forms: context matches words of
// the gettext context without regard to case, and counts follow it. A
// text with plural forms takes plural with one text per form; text for it,
// plural for a text without forms and a wrong number of forms are refused
// with the field to send in details.params, and forms where it matters.
func TestStringsByContextAndPluralForms(t *testing.T) {
	srv := Start(t, Options{})
	list := get(t, srv.URL, "/strings?edition=de&context=BUTTON")
	var ids []string
	for _, raw := range list["items"].([]any) {
		ids = append(ids, fmt.Sprint(raw.(map[string]any)["id"]))
	}
	if strings.Join(ids, ",") != "101,103" || list["counts"].(map[string]any)["all"] != float64(2) {
		t.Fatalf("texts by context: %v, counts %v", ids, list["counts"])
	}
	for _, tc := range []struct {
		path, body, field string
		forms             any
	}{
		{"/strings/105/translations/de", `{"text":"%s Kommentar"}`, "plural", float64(2)},
		{"/strings/105/translations/de", `{"plural":["%s Kommentar","%s Kommentare","%s Kommentaren"]}`, "plural", float64(2)},
		{"/strings/102/translations/de", `{"plural":["Suche","Suchen"]}`, "text", nil},
		{"/strings/102/translations/de", `{"text":"Suche","plural":["Suche"]}`, "plural", nil},
	} {
		refused := sendAs(t, srv.URL, "PUT", tc.path, tc.body)
		data, _ := refused["data"].(map[string]any)
		details, _ := data["details"].(map[string]any)
		params, _ := details["params"].(map[string]any)
		if refused["code"] != "sitechorus_invalid_parameter" || params[tc.field] == nil || details["forms"] != tc.forms {
			t.Errorf("%s %s: %v", tc.path, tc.body, refused)
		}
	}
	set := sendAs(t, srv.URL, "PUT", "/strings/105/translations/de", `{"plural":["%s Kommentar","%s Kommentare"]}`)
	translation, _ := set["string"].(map[string]any)["translation"].(map[string]any)
	if set["action"] != "translate_string" || set["files"] == nil || fmt.Sprint(translation["plural"]) != "[%s Kommentar %s Kommentare]" {
		t.Fatalf("set a text with plural forms: %v", set)
	}
}

// Menus in the plugin's shape: a main menu lists its versions, a version
// the texts that are still the main menu's. Making a version lists every
// text it copies, with the main menu's item IDs on a dry run and the
// version's on the real call, and its next step names the route that sets
// them. That route refuses every problem at once and changes nothing.
func TestMenuVersionsAndTheirTexts(t *testing.T) {
	srv := Start(t, Options{})
	menus := get(t, srv.URL, "/menus")["menus"].([]any)
	footer, version := menus[1].(map[string]any), menus[2].(map[string]any)
	if fmt.Sprint(footer["versions"]) != "map[de:7 empty:<nil> es:<nil>]" || footer["untranslated"] != nil || footer["of"] != nil {
		t.Fatalf("main menu %v", footer)
	}
	if version["of"] != float64(6) || version["versions"] != nil || fmt.Sprint(version["untranslated"]) != "[map[field:title item:72 text:Privacy] map[field:description item:73 text:Write to us]]" {
		t.Fatalf("version %v", version)
	}
	untranslated := func(answer map[string]any) string {
		items, _ := answer["items"].(map[string]any)
		var ids []string
		for _, raw := range items["untranslated"].([]any) {
			ids = append(ids, fmt.Sprintf("%v.%v", raw.(map[string]any)["item"], raw.(map[string]any)["field"]))
		}
		return strings.Join(ids, " ")
	}
	// The next step's command names the version's first text on the real
	// call; the dry run, before the items have IDs, writes placeholders.
	dry := sendAs(t, srv.URL, "POST", "/menus/5/translations?dry_run=true", `{"edition":"de"}`)
	dryNext, _ := dry["next_step"].(map[string]any)
	if untranslated(dry) != "54.title 54.attr_title 55.title 55.description" || dry["menu"].(map[string]any)["id"] != nil || dry["summary"] == nil ||
		dryNext["cli"] != "sitechorus menus texts set 5 --edition de --set <item>.<field>=<text>" || !strings.Contains(fmt.Sprint(dryNext["text"]), "replacing <item>.<field> with an item and field") {
		t.Fatalf("dry run %v", dry)
	}
	made := sendAs(t, srv.URL, "POST", "/menus/5/translations", `{"edition":"de"}`)
	next, _ := made["next_step"].(map[string]any)
	if untranslated(made) != "803.title 803.attr_title 804.title 804.description" || fmt.Sprint(next["api"]) != "map[method:PUT path:/menus/5/texts/de]" ||
		next["cli"] != "sitechorus menus texts set 5 --edition de --set 803.title=<text>" || !strings.Contains(fmt.Sprint(next["text"]), "replacing <text> with the German text") {
		t.Fatalf("real call %v", made)
	}
	// An older plugin names the route only.
	older := Start(t, Options{Unbuilt: []string{WorkIndexNow}})
	if old, _ := sendAs(t, older.URL, "POST", "/menus/5/translations", `{"edition":"de"}`)["next_step"].(map[string]any); old["cli"] != nil || old["api"] == nil {
		t.Fatalf("older plugin's next step %v", old)
	}
	if made := sendAs(t, srv.URL, "POST", "/menus/6/translations?dry_run=true", `{"edition":"es"}`); made["next_step"] == nil {
		t.Fatalf("a version of the footer would list its texts: %v", made)
	}

	refused := sendAs(t, srv.URL, "PUT", "/menus/5/texts/de", `{"items":[{"item":51,"title":"x"},{"item":803,"title":"Laden"},{"item":803,"colour":"red"},{"item":804,"title":""}]}`)
	errs, _ := refused["data"].(map[string]any)["details"].(map[string]any)["errors"].([]any)
	if refused["code"] != "sitechorus_invalid_parameter" || len(errs) != 3 {
		t.Fatalf("refused texts %v", refused)
	}
	if after := get(t, srv.URL, "/menus")["menus"].([]any)[3].(map[string]any); !strings.Contains(fmt.Sprint(after["untranslated"]), "text:Shop") {
		t.Fatalf("a refused body changed the version: %v", after)
	}
	changed := sendAs(t, srv.URL, "PUT", "/menus/8/texts/de", `{"items":[{"item":803,"title":"Laden","attr_title":"Unser Gartenladen"}]}`)
	if changed["changed"] != true || fmt.Sprint(changed["summary"]) != `[Changed 2 texts of the German version of "Main menu".]` || strings.Contains(fmt.Sprint(changed["menu"]), "item:803") {
		t.Fatalf("set texts %v", changed)
	}
	for path, code := range map[string]string{
		"/menus/99/texts/de": "sitechorus_menu_not_found",
		"/menus/5/texts/xx":  "sitechorus_edition_not_found",
		"/menus/5/texts/es":  "sitechorus_menu_version_not_found",
		"/menus/5/texts/en":  "sitechorus_menu_version_not_found",
	} {
		if missing := sendAs(t, srv.URL, "PUT", path, `{"items":[]}`); missing["code"] != code {
			t.Errorf("%s: %v", path, missing)
		}
	}
}
