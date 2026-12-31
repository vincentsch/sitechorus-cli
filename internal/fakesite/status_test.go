package fakesite

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// attentionKinds lists the kinds of Needs attention in order.
func attentionKinds(t *testing.T, site string) []string {
	t.Helper()
	rows, _ := get(t, site, "/status")["attention"].([]any)
	kinds := []string{}
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		kinds = append(kinds, fmt.Sprintf("%v:%v", row["kind"], row["edition"]))
	}
	return kinds
}

// A saved change of a language's notes offers to translate it again until
// someone dismisses the offer or a run translates it again; a run with a
// failed item has a row until someone dismisses it.
func TestNeedsAttentionRowsComeAndGo(t *testing.T) {
	srv := Start(t, Options{})
	if got := fmt.Sprint(attentionKinds(t, srv.URL)); got != "[]" {
		t.Fatalf("fresh site: %s", got)
	}
	if status := get(t, srv.URL, "/status"); status["setup"] != nil {
		t.Fatalf("setup with German live: %v", status["setup"])
	}
	// A dry run offers nothing; the real change does.
	notes := `{"translation_notes":{"de":{"form_of_address":"formal"}}}`
	sendAs(t, srv.URL, "PATCH", "/settings?dry_run=true", notes)
	if got := fmt.Sprint(attentionKinds(t, srv.URL)); got != "[]" {
		t.Fatalf("after the dry run: %s", got)
	}
	sendAs(t, srv.URL, "PATCH", "/settings", notes)
	if got := fmt.Sprint(attentionKinds(t, srv.URL)); got != "[notes_changed:de]" {
		t.Fatalf("after the change: %s", got)
	}

	srv.Site.FailItem(14, "es", "sitechorus_html_removed", "WordPress removed HTML.")
	started := sendAs(t, srv.URL, "POST", "/jobs", `{"selection":{"ids":[14,21]},"editions":["es"],"source":"manual"}`)
	id := started["job"].(map[string]any)["id"].(string)
	get(t, srv.URL, "/jobs/"+id)
	if got := fmt.Sprint(attentionKinds(t, srv.URL)); got != "[run_failed_items:es notes_changed:de]" {
		t.Fatalf("after the run: %s", got)
	}
	if got := sendAs(t, srv.URL, "POST", "/jobs/"+id+"/dismiss", ""); got["changed"] != true {
		t.Fatalf("dismiss: %v", got)
	}
	if got := sendAs(t, srv.URL, "POST", "/jobs/"+id+"/dismiss", ""); got["changed"] != false || fmt.Sprint(got["summary"]) != "[Nothing to dismiss.]" {
		t.Fatalf("second dismiss: %v", got)
	}

	// A run that translates German again answers the offer.
	again := sendAs(t, srv.URL, "POST", "/jobs?dry_run=true", `{"selection":{"ids":[43]},"editions":["de"],"source":"wordpress-ai","again":true}`)
	estimate := again["estimate"].(map[string]any)
	if estimate["operation"] != "again" {
		t.Fatalf("again estimate: %v", estimate)
	}
	sendAs(t, srv.URL, "POST", "/jobs", fmt.Sprintf(`{"selection":{"ids":[43]},"editions":["de"],"source":"wordpress-ai","again":true,"confirm_estimate":%q}`, estimate["id"]))
	if got := fmt.Sprint(attentionKinds(t, srv.URL)); got != "[]" {
		t.Fatalf("after the again run: %s", got)
	}
}

// Translating again keeps the parts edited by hand unless the run includes
// them, and an estimate says how many there are.
func TestTranslateAgainKeepsHandEdits(t *testing.T) {
	srv := Start(t, Options{})
	for _, tc := range []struct {
		body         string
		parts, hand  float64
		operation    any
		includeEdits any
	}{
		{`{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai","again":true}`, 2, 1, "again", false},
		{`{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai","again":true,"include_edited":true}`, 3, 1, "again", true},
		{`{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai"}`, 0, 0, "run", false},
	} {
		est := sendAs(t, srv.URL, "POST", "/jobs/estimate", tc.body)
		if est["segments"] != tc.parts || est["edited_by_hand"] != tc.hand || est["operation"] != tc.operation || est["include_edited"] != tc.includeEdits || est["existing"] != 1.0 {
			t.Errorf("%s: %v", tc.body, est)
		}
	}
}

// A site before translating again ignores again and include_edited, and
// its estimates name no operation; its new routes are missing.
func TestOlderSiteIgnoresTranslatingAgain(t *testing.T) {
	srv := Start(t, Options{Unbuilt: []string{WorkTranslateAgain}})
	est := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[42]},"editions":["de"],"source":"wordpress-ai","again":true,"include_edited":true}`)
	if _, ok := est["operation"]; ok || est["segments"] != 0.0 {
		t.Fatalf("estimate: %v", est)
	}
	for _, path := range []string{"/seo/images?edition=de", "/media/70/versions"} {
		if got := get(t, srv.URL, path); got["code"] != "sitechorus_route_not_found" {
			t.Errorf("%s: %v", path, got)
		}
	}
}

// The reader choices are stored as the plugin stores them, and every
// language view and the parts' notes carry the lines they give.
func TestReaderChoicesGiveTranslatorLines(t *testing.T) {
	srv := Start(t, Options{})
	sendAs(t, srv.URL, "PATCH", "/settings", `{"translation_notes":{"de":{"form_of_address":"informal","readers":"Austria","measurements":"as_written","local_facts":"keep"},"es":{"readers":"everywhere"}}}`)
	notes := get(t, srv.URL, "/settings")["translation_notes"].(map[string]any)
	if got, _ := json.Marshal(notes); string(got) != `{"de":{"form_of_address":"informal","instructions":"","local_facts":"keep","measurements":"as_written","readers":"Austria"}}` {
		t.Fatalf("stored notes: %s", got)
	}
	lines, _ := json.Marshal(get(t, srv.URL, "/editions/de")["translator_lines"])
	if string(lines) != `["Address the reader in the informal form.","The readers live in this country or region: Austria.","Keep every measurement and unit exactly as the original writes it.","Translate facts that hold only in one country as the original states them, without adding hints.","Write numbers, dates and times the way readers of the target language write them."]` {
		t.Fatalf("lines: %s", lines)
	}
	// A language without a note gets the default lines: readers in many
	// countries, the original's measurements with converted values, and
	// facts of one country explained.
	spanish, _ := get(t, srv.URL, "/editions/es")["translator_lines"].([]any)
	if len(spanish) != 5 || spanish[0] != "The readers live in many countries, so do not assume they live where the original was written." {
		t.Fatalf("Spanish lines: %v", spanish)
	}
	refused := sendAs(t, srv.URL, "PATCH", "/settings", `{"translation_notes":{"de":{"readers":"","measurements":"metric"}}}`)
	errs := refused["data"].(map[string]any)["details"].(map[string]any)["errors"].([]any)
	if refused["code"] != "sitechorus_invalid_setting" || len(errs) != 2 {
		t.Fatalf("refusal: %v", refused)
	}
}

// A language with market details of its own has readers in the market's
// country and converted measurements in the market's units, unless its
// note names another place.
func TestMarketDetailsGiveTranslatorLines(t *testing.T) {
	srv := Start(t, Options{})
	srv.Site.AddMarketLanguage(true)
	lines, _ := json.Marshal(get(t, srv.URL, "/editions/de-at")["translator_lines"])
	if !strings.HasPrefix(string(lines), `["The readers live in this country or region: Austria.","The readers use metric units.","Keep the original's measurements, `) {
		t.Fatalf("lines: %s", lines)
	}
	sendAs(t, srv.URL, "PATCH", "/settings", `{"translation_notes":{"de-at":{"readers":"Vienna","measurements":"as_written"}}}`)
	lines, _ = json.Marshal(get(t, srv.URL, "/editions/de-at")["translator_lines"])
	if !strings.HasPrefix(string(lines), `["The readers live in this country or region: Vienna.","Keep every measurement and unit exactly as the original writes it.",`) {
		t.Fatalf("lines with a note: %s", lines)
	}
}

// A change of the address words replaces the named language's whole entry
// and keeps the words it replaced.
func TestAddressWordsReplaceTheWholeEntry(t *testing.T) {
	srv := Start(t, Options{})
	sendAs(t, srv.URL, "PATCH", "/settings", `{"bases":{"de":{"front":"artikel","search":"suche"}}}`)
	sendAs(t, srv.URL, "PATCH", "/settings", `{"bases":{"de":{"front":"beitraege"}}}`)
	got := get(t, srv.URL, "/settings")
	bases, _ := json.Marshal(got["bases"])
	previous, _ := json.Marshal(got["bases_previous"])
	if string(bases) != `{"de":{"front":"beitraege"}}` || string(previous) != `{"de":{"front":["artikel"],"search":["suche"]}}` {
		t.Fatalf("bases %s, previous %s", bases, previous)
	}
	if front := got["bases_main"].(map[string]any)["front"]; fmt.Sprint(front) != "[blog]" {
		t.Fatalf("bases_main: %v", got["bases_main"])
	}
	sendAs(t, srv.URL, "PATCH", "/settings", `{"bases":{"de":null}}`)
	if bases := get(t, srv.URL, "/settings")["bases"]; fmt.Sprint(bases) != "map[]" {
		t.Fatalf("after removing: %v", bases)
	}
}

// An image version is refused with the reason the plugin gives.
func TestImageVersionRefusals(t *testing.T) {
	srv := Start(t, Options{})
	for _, tc := range []struct {
		path, body, code, reason string
	}{
		{"/media/71/versions/de", `{"image":71}`, "sitechorus_invalid_media_version", "same_image"},
		{"/media/71/versions/de", `{"image":75}`, "sitechorus_invalid_media_version", "not_image"},
		{"/media/71/versions/de", `{"image":404}`, "sitechorus_invalid_media_version", "not_image"},
		{"/media/73/versions/es", `{"image":72}`, "sitechorus_invalid_media_version", "chained"},
		{"/media/71/versions/de", `{"image":73}`, "sitechorus_invalid_media_version", "taken"},
		{"/media/71/versions/en", `{"image":74}`, "sitechorus_main_edition_media_versions", ""},
		{"/media/404/versions/de", `{"image":74}`, "sitechorus_object_not_found", ""},
	} {
		got := sendAs(t, srv.URL, "PUT", tc.path, tc.body)
		details, _ := got["data"].(map[string]any)["details"].(map[string]any)
		if got["code"] != tc.code || tc.reason != "" && details["reason"] != tc.reason {
			t.Errorf("%s %s: %v", tc.path, tc.body, got)
		}
	}
}

// The automatic translation of new pages and posts is off on every
// language until a person turns it on, and has no sentence for the main
// language.
func TestAutomaticTranslationOfNewPages(t *testing.T) {
	srv := Start(t, Options{})
	srv.Site.SetAutoTranslateNew("de", "unspar", time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC))
	items := get(t, srv.URL, "/editions")["items"].([]any)
	for _, raw := range items {
		e := raw.(map[string]any)
		auto := e["auto_translate_new"].(map[string]any)
		want := map[string]string{
			"en": "<nil>",
			"de": "New pages and posts in English are translated into German with UnSpar a few minutes after they are published.",
			"es": "New pages and posts in English are not translated into Spanish automatically.",
		}[e["id"].(string)]
		if want != "" && fmt.Sprint(auto["sentence"]) != want {
			t.Errorf("%s: %v", e["id"], auto)
		}
	}
	site := get(t, srv.URL, "/status")["site"].(map[string]any)
	if got := fmt.Sprint(site["auto_translate_new"]); got == "[]" {
		t.Fatalf("status: %v", got)
	}
}
