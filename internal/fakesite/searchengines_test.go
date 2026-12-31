package fakesite

import (
	"fmt"
	"strings"
	"testing"
)

// IndexNow is off until a person turns it on. Turning it on makes the key
// and tells search engines about launches and changed pages from then on;
// each request the plugin's background action sends is an activity entry
// of SiteChorus itself, and indexnow.last shows the run's result. Turning
// it off empties the queue and keeps the key.
func TestIndexNowSettingAndRequests(t *testing.T) {
	srv := Start(t, Options{})
	indexnow := func() map[string]any {
		t.Helper()
		return get(t, srv.URL, "/settings")["indexnow"].(map[string]any)
	}
	if off := indexnow(); off["enabled"] != false || off["key_url"] != nil || off["last"] != nil || off["sentence"] != indexNowOff ||
		fmt.Sprint(off["pending"]) != "map[launches:[] pages:0]" {
		t.Fatalf("IndexNow before it is turned on: %v", off)
	}

	dry := sendAs(t, srv.URL, "PATCH", "/settings?dry_run=true", `{"indexnow":{"enabled":true}}`)
	if fmt.Sprint(dry["summary"]) != "[Change these settings: indexnow. SiteChorus would tell search engines about new and changed pages (IndexNow).]" ||
		dry["settings"].(map[string]any)["indexnow"].(map[string]any)["key_url"] != nil {
		t.Fatalf("dry run: %v", dry)
	}
	on := sendAs(t, srv.URL, "PATCH", "/settings", `{"indexnow":{"enabled":true}}`)
	if fmt.Sprint(on["summary"]) != "[Changed whether search engines are told about changes (IndexNow). SiteChorus now tells search engines about new and changed pages (IndexNow).]" {
		t.Fatalf("turned on: %v", on)
	}
	key := srv.URL + "/" + fakeIndexNowKey + ".txt"
	if view := indexnow(); view["enabled"] != true || view["key_url"] != key || view["sentence"] != indexNowOn {
		t.Fatalf("IndexNow on: %v", view)
	}
	if again := sendAs(t, srv.URL, "PATCH", "/settings", `{"indexnow":{"enabled":true}}`); fmt.Sprint(again["summary"]) != "[Nothing changed.]" {
		t.Fatalf("turned on again: %v", again)
	}

	// A launch tells search engines too, in both calls' words, and waits
	// as a launch.
	launch := sendAs(t, srv.URL, "POST", "/editions/es/launch?dry_run=true", "")
	if facts := launch["facts"].(map[string]any); facts["indexnow"] != true || facts["x_default"] != false ||
		!strings.Contains(fmt.Sprint(launch["summary"]), "the sitemap. SiteChorus also tells them through IndexNow a few minutes after the launch.") {
		t.Fatalf("launch dry run: %v", launch)
	}
	launch = sendAs(t, srv.URL, "POST", "/editions/es/launch", "")
	if !strings.Contains(fmt.Sprint(launch["summary"]), "SiteChorus also tells them through IndexNow within a few minutes.") {
		t.Fatalf("launch: %v", launch)
	}
	srv.Site.QueueIndexNow([]int{12, 14})
	if pending := fmt.Sprint(indexnow()["pending"]); pending != "map[launches:[es] pages:2]" {
		t.Fatalf("waiting: %s", pending)
	}

	srv.Site.SendIndexNow(202)
	view := indexnow()
	last, _ := view["last"].(map[string]any)
	if fmt.Sprint(view["pending"]) != "map[launches:[] pages:0]" || last["kind"] != "launch" || last["edition"] != "es" || last["result"] != "accepted" ||
		last["sentence"] != "Told search engines about 1 page of Spanish, which went live." {
		t.Fatalf("after the requests: %v", view)
	}
	entries := get(t, srv.URL, "/activity?kind=search_engines")["items"].([]any)
	if len(entries) != 2 {
		t.Fatalf("activity entries: %v", entries)
	}
	changes, launched := entries[0].(map[string]any), entries[1].(map[string]any)
	if changes["action"] != "search_engines_notified" || changes["kind"] != "search_engines" || changes["user_id"] != float64(0) || changes["channel"] != "system" ||
		changes["edition"] != "" || changes["message"] != "Told search engines about 2 new or changed pages (IndexNow)." ||
		fmt.Sprint(changes["details"].(map[string]any)["count"]) != "2" || changes["details"].(map[string]any)["edition"] != nil {
		t.Fatalf("changes entry: %v", changes)
	}
	if launched["edition"] != "es" || launched["message"] != "Told search engines about 1 page of Spanish, which went live (IndexNow)." {
		t.Fatalf("launch entry: %v", launched)
	}
	if other := get(t, srv.URL, "/activity?kind=languages")["items"].([]any); len(other) == 0 || strings.Contains(fmt.Sprint(other), "search_engines") {
		t.Fatalf("languages entries: %v", other)
	}

	// A refusal is shown and logged; the addresses are not sent again.
	srv.Site.QueueIndexNow([]int{12})
	srv.Site.SendIndexNow(403)
	refused := indexnow()["last"].(map[string]any)
	if refused["result"] != "refused" || !strings.HasPrefix(fmt.Sprint(refused["sentence"]), "IndexNow could not read the key file at "+key+".") {
		t.Fatalf("refused: %v", refused)
	}
	if entry := get(t, srv.URL, "/activity?kind=search_engines&limit=1")["items"].([]any)[0].(map[string]any); entry["action"] != "search_engines_refused" ||
		!strings.HasPrefix(fmt.Sprint(entry["message"]), "IndexNow refused 1 address. IndexNow could not read the key file") {
		t.Fatalf("refused entry: %v", entry)
	}
	// IndexNow asking to wait keeps everything queued.
	srv.Site.QueueIndexNow([]int{14})
	srv.Site.SendIndexNow(429)
	if view := indexnow(); fmt.Sprint(view["pending"]) != "map[launches:[] pages:1]" || view["last"].(map[string]any)["result"] != "waiting" {
		t.Fatalf("waiting: %v", view)
	}

	off := sendAs(t, srv.URL, "PATCH", "/settings", `{"indexnow":{"enabled":false}}`)
	if fmt.Sprint(off["summary"]) != "[Changed whether search engines are told about changes (IndexNow). SiteChorus no longer tells search engines about changes (IndexNow).]" {
		t.Fatalf("turned off: %v", off)
	}
	if view := indexnow(); fmt.Sprint(view["pending"]) != "map[launches:[] pages:0]" || view["key_url"] != nil || view["sentence"] != indexNowOff {
		t.Fatalf("IndexNow off: %v", view)
	}
	sendAs(t, srv.URL, "PATCH", "/settings", `{"indexnow":{"enabled":true}}`)
	if indexnow()["key_url"] != key {
		t.Fatal("turning IndexNow on again made a new key")
	}

	for body, message := range map[string]string{
		`{"indexnow":true}`:                         `Send "indexnow" as {"enabled": true} or {"enabled": false}.`,
		`{"indexnow":{"enabled":"yes"}}`:            `Send "indexnow" as {"enabled": true} or {"enabled": false}.`,
		`{"indexnow":{"enabled":true,"key":"abc"}}`: `Only "enabled" can be changed.`,
	} {
		refusal := sendAs(t, srv.URL, "PATCH", "/settings", body)
		errs, _ := refusal["data"].(map[string]any)["details"].(map[string]any)["errors"].([]any)
		if refusal["code"] != "sitechorus_invalid_setting" || refusal["message"] != message || len(errs) != 1 || errs[0].(map[string]any)["field"] != "indexnow" {
			t.Errorf("%s: %v", body, refusal)
		}
	}
}

// A site that asks search engines not to index it sends nothing, and one
// where another plugin tells search engines leaves that to it: both say
// so when IndexNow is turned on and in the setting's sentence.
func TestIndexNowWarnings(t *testing.T) {
	discouraged := Start(t, Options{DiscouragesSearchEngines: true})
	on := sendAs(t, discouraged.URL, "PATCH", "/settings", `{"indexnow":{"enabled":true}}`)
	if summary := fmt.Sprint(on["summary"]); !strings.HasSuffix(summary, indexNowDiscouraged+"]") {
		t.Fatalf("discouraged: %s", summary)
	}
	launch := sendAs(t, discouraged.URL, "POST", "/editions/es/launch", "")
	if launch["facts"].(map[string]any)["indexnow"] != false || strings.Contains(fmt.Sprint(launch["summary"]), "IndexNow") {
		t.Fatalf("a launch on a discouraged site: %v", launch)
	}
	if view := get(t, discouraged.URL, "/settings")["indexnow"].(map[string]any); view["sentence"] != indexNowDiscouraged || fmt.Sprint(view["pending"]) != "map[launches:[] pages:0]" {
		t.Fatalf("discouraged view: %v", view)
	}

	sender := Start(t, Options{IndexNowSender: "Yoast SEO"})
	on = sendAs(t, sender.URL, "PATCH", "/settings?dry_run=true", `{"indexnow":{"enabled":true}}`)
	if summary := fmt.Sprint(on["summary"]); !strings.HasSuffix(summary, "SiteChorus leaves that to Yoast SEO and tells them only when a language goes live.]") {
		t.Fatalf("another sender: %s", summary)
	}
	if view := get(t, sender.URL, "/settings")["indexnow"].(map[string]any); view["other_sender"] != "Yoast SEO" || view["sentence"] != indexNowOff {
		t.Fatalf("another sender's view: %v", view)
	}
}

// x-default names one of the site's languages, "none", or null for the
// main language. A hidden one gets a sentence on both calls; deleting it
// sets x-default back to the main language and says so.
func TestXDefault(t *testing.T) {
	srv := Start(t, Options{})
	dry := sendAs(t, srv.URL, "PATCH", "/settings?dry_run=true", `{"x_default":"es"}`)
	if fmt.Sprint(dry["summary"]) != "[Change these settings: x_default. Spanish is hidden. Pages get no x-default link until Spanish goes live.]" {
		t.Fatalf("dry run: %v", dry["summary"])
	}
	set := sendAs(t, srv.URL, "PATCH", "/settings", `{"x_default":"es"}`)
	if fmt.Sprint(set["summary"]) != "[Changed the default version for search engines. Spanish is hidden. Pages get no x-default link until Spanish goes live.]" ||
		set["settings"].(map[string]any)["x_default"] != "es" {
		t.Fatalf("real call: %v", set)
	}
	// A change that does not name x_default says nothing about it.
	if other := sendAs(t, srv.URL, "PATCH", "/settings?dry_run=true", `{"glossary":[]}`); strings.Contains(fmt.Sprint(other["summary"]), "x-default") {
		t.Fatalf("other change: %v", other["summary"])
	}
	launch := sendAs(t, srv.URL, "POST", "/editions/es/launch?dry_run=true", "")
	if launch["facts"].(map[string]any)["x_default"] != true || !strings.Contains(fmt.Sprint(launch["summary"]),
		"Spanish is the default version for search engines (x-default), so after the launch, pages with a version in Spanish name it as the default.") {
		t.Fatalf("launch: %v", launch)
	}
	if none := sendAs(t, srv.URL, "PATCH", "/settings", `{"x_default":"none"}`); fmt.Sprint(none["summary"]) != "[Changed the default version for search engines.]" {
		t.Fatalf("none: %v", none["summary"])
	}
	refusal := sendAs(t, srv.URL, "PATCH", "/settings", `{"x_default":"xx"}`)
	if refusal["code"] != "sitechorus_invalid_setting" || refusal["message"] != `Choose one of your languages for x-default, or "none" to leave it out.` {
		t.Fatalf("unknown language: %v", refusal)
	}

	sendAs(t, srv.URL, "PATCH", "/settings", `{"x_default":"es"}`)
	gone := sendAs(t, srv.URL, "DELETE", "/editions/es?delete_content=true&dry_run=true", "")
	if !strings.HasSuffix(fmt.Sprint(gone["summary"]), "The default version for search engines goes back to English, the main language.]") {
		t.Fatalf("delete dry run: %v", gone["summary"])
	}
	gone = sendAs(t, srv.URL, "DELETE", "/editions/es?delete_content=true", "")
	if !strings.HasSuffix(fmt.Sprint(gone["summary"]), "The default version for search engines went back to English, the main language.]") {
		t.Fatalf("delete: %v", gone["summary"])
	}
	if after := get(t, srv.URL, "/settings"); after["x_default"] != nil {
		t.Fatalf("x_default after the delete: %v", after["x_default"])
	}
}

// Deleting a language removes what it leaves in the settings and the
// media library, and says so on both calls.
func TestDeleteTakesTheLanguagesNotesAndImageTexts(t *testing.T) {
	srv := Start(t, Options{})
	sendAs(t, srv.URL, "PATCH", "/settings", `{"suggestion":{"enabled":true,"home_when_missing":false,"texts":{"de":{"message":"Diese Seite gibt es auf Deutsch."}}},"bases":{"de":{"search":"suche"}}}`)
	want := "Its notes for translators, its texts for the language suggestion, and its texts on 1 image"
	dry := sendAs(t, srv.URL, "DELETE", "/editions/de?reassign_to=en&dry_run=true", "")
	if !strings.HasSuffix(fmt.Sprint(dry["summary"]), want+" are deleted with it.]") {
		t.Fatalf("dry run: %v", dry["summary"])
	}
	done := sendAs(t, srv.URL, "DELETE", "/editions/de?reassign_to=en", "")
	if !strings.HasSuffix(fmt.Sprint(done["summary"]), want+" were deleted with it.]") {
		t.Fatalf("real call: %v", done["summary"])
	}
	settings := get(t, srv.URL, "/settings")
	suggestion := settings["suggestion"].(map[string]any)
	for name, value := range map[string]any{"translation_notes": settings["translation_notes"], "bases": settings["bases"], "suggestion texts": suggestion["texts"]} {
		if strings.Contains(fmt.Sprint(value), "de:") {
			t.Errorf("%s still name German: %v", name, value)
		}
	}
	if versions := fmt.Sprint(get(t, srv.URL, "/media/70/versions")); strings.Contains(versions, "de:") {
		t.Errorf("image versions still name German: %s", versions)
	}
}

// The titles report lists the titles several published pages of a
// language share, in title order with their pages in ID order, and says
// when the pages come from originals with different titles.
func TestSharedTitles(t *testing.T) {
	srv := Start(t, Options{})
	if empty := get(t, srv.URL, "/seo/titles?edition=de"); empty["sentence"] != "No two published German pages share a title." || len(empty["items"].([]any)) != 0 {
		t.Fatalf("no shared titles: %v", empty)
	}
	srv.Site.RetitlePost(41, "Kontakt")
	srv.Site.RetitlePost(45, "hallo welt")
	report := get(t, srv.URL, "/seo/titles?edition=de")
	if report["titles"] != float64(2) || report["pages"] != float64(4) ||
		report["sentence"] != "2 titles are each used by more than one published German page (4 pages). For 1 of them, the pages come from English originals with different titles." {
		t.Fatalf("report: %v", report)
	}
	items := report["items"].([]any)
	hallo, kontakt := items[0].(map[string]any), items[1].(map[string]any)
	if hallo["title"] != "Hallo Welt" || hallo["originals_differ"] != true || kontakt["title"] != "Kontakt" || kontakt["originals_differ"] != false {
		t.Fatalf("items: %v", items)
	}
	pages := kontakt["pages"].([]any)
	if fmt.Sprint(pages[0].(map[string]any)["original"]) != "<nil>" || fmt.Sprint(pages[1].(map[string]any)["original"]) != "map[id:40 title:Watering tomatoes]" ||
		pages[0].(map[string]any)["type"] != "page" || pages[1].(map[string]any)["url"] != srv.URL+"/?p=41" {
		t.Fatalf("Kontakt's pages: %v", pages)
	}
	first := get(t, srv.URL, "/seo/titles?edition=de&limit=1")
	cursor, _ := first["next_cursor"].(string)
	second := get(t, srv.URL, "/seo/titles?edition=de&limit=1&cursor="+cursor)
	if len(first["items"].([]any)) != 1 || cursor == "" || second["items"].([]any)[0].(map[string]any)["title"] != "Kontakt" || second["next_cursor"] != nil || second["titles"] != float64(2) {
		t.Fatalf("pages: %v then %v", first, second)
	}
	// The main language's sentence leaves the originals out.
	srv.Site.RetitlePost(23, "Plum cake")
	if main := get(t, srv.URL, "/seo/titles?edition=en"); main["sentence"] != "1 title is used by more than one published English page (2 pages)." {
		t.Fatalf("main language: %v", main["sentence"])
	}
	if missing := get(t, srv.URL, "/seo/titles?edition=xx"); missing["code"] != "sitechorus_edition_not_found" {
		t.Fatalf("unknown language: %v", missing)
	}
}

// Marking a translation as up to date counts the parts that still have
// the original's text and names them first in the summary, in the dry
// run's and the real call's words; the mark goes ahead all the same.
func TestMarkingNamesPartsStillInTheOriginal(t *testing.T) {
	srv := Start(t, Options{})
	sendAs(t, srv.URL, "POST", "/content/post/50/translations", `{"edition":"de"}`)
	dry := sendAs(t, srv.URL, "POST", "/content/post/50/mark-up-to-date?dry_run=true", `{"edition":"de"}`)
	same := dry["same_as_original"].(map[string]any)
	parts := same["parts"].([]any)
	if same["count"] != float64(231) || len(parts) != 20 || fmt.Sprint(parts[0]) != "map[key:title text:Complete garden guide]" ||
		fmt.Sprint(parts[1]) != "map[key:blocks/0/p text:Step 1: read <1>the notes</1> first.]" {
		t.Fatalf("dry run: %v", same)
	}
	summary := dry["summary"].([]any)
	if summary[0] != `231 parts still have the same text as the English original, such as "Complete garden guide". Check them side by side before you mark the translation as up to date.` {
		t.Fatalf("dry run summary: %v", summary)
	}
	done := sendAs(t, srv.URL, "POST", "/content/post/50/mark-up-to-date", `{"edition":"de"}`)
	if first := done["summary"].([]any)[0]; first != `231 parts still had the same text as the English original, such as "Complete garden guide". Marking did not change them: edit them side by side, or translate the page again.` ||
		done["needs_update"] != false {
		t.Fatalf("real call: %v", done)
	}

	// One part, in its own sentence: a translation made part by part that
	// kept both paragraphs in English, after the original's second
	// paragraph changed.
	sendAs(t, srv.URL, "PUT", "/content/post/23/translations/de/segments", ryeBread)
	srv.Site.EditPart(23, "blocks/1/p", "Read <1>the whole story</1> on the blog, with every step of the dough and the oven explained.")
	one := sendAs(t, srv.URL, "POST", "/content/post/23/mark-up-to-date?dry_run=true", `{"edition":"de"}`)
	if fmt.Sprint(one["same_as_original"]) != "map[count:1 parts:[map[key:blocks/0/p text:Rye bread: the first paragraph.]]]" ||
		one["summary"].([]any)[0] != `1 part still has the same text as the English original: "Rye bread: the first paragraph.". Check it side by side before you mark the translation as up to date.` {
		t.Fatalf("one part: %v", one)
	}
	if got := htmlExcerpt("Read <1>the whole story</1> on the blog, with every step of the dough and the oven explained.", 60); got != "Read the whole story on the blog, with every step of the dou…" {
		t.Fatalf("excerpt: %q", got)
	}

	// Nothing counts for a translation without known texts, nor between
	// two variants of one language.
	if none := sendAs(t, srv.URL, "POST", "/content/post/12/mark-up-to-date?dry_run=true", `{"edition":"de"}`); fmt.Sprint(none["same_as_original"]) != "map[count:0 parts:[]]" ||
		strings.Contains(fmt.Sprint(none["summary"]), "same text") {
		t.Fatalf("no known texts: %v", none)
	}
	sendAs(t, srv.URL, "POST", "/editions", `{"id":"en-gb","language":"en-GB","locale":"en_GB","name":"British English"}`)
	sendAs(t, srv.URL, "POST", "/content/post/21/translations", `{"edition":"en-gb"}`)
	if variant := sendAs(t, srv.URL, "POST", "/content/post/21/mark-up-to-date?dry_run=true", `{"edition":"en-gb"}`); fmt.Sprint(variant["same_as_original"]) != "map[count:0 parts:[]]" {
		t.Fatalf("a variant: %v", variant)
	}
}

// A saved theme or plugin text says on the real call whether visitors see
// it; removing it and saving the same text say so too.
func TestStringSavedSaysWhoSeesIt(t *testing.T) {
	srv := Start(t, Options{})
	saved := sendAs(t, srv.URL, "PUT", "/strings/102/translations/de", `{"text":"Suche"}`)
	if fmt.Sprint(saved["summary"]) != `[Saved "Suche" as the German text of "Search". Visitors of German see it wherever the theme or plugin shows this text.]` {
		t.Fatalf("saved: %v", saved["summary"])
	}
	if same := sendAs(t, srv.URL, "PUT", "/strings/102/translations/de", `{"text":"Suche"}`); fmt.Sprint(same["summary"]) != "[Nothing changed.]" {
		t.Fatalf("same text: %v", same["summary"])
	}
	if removed := sendAs(t, srv.URL, "PUT", "/strings/102/translations/de", `{"text":""}`); fmt.Sprint(removed["summary"]) != `[Removed the German translation of "Search". The language pack's text or the original shows instead.]` {
		t.Fatalf("removed: %v", removed["summary"])
	}
	if hidden := sendAs(t, srv.URL, "PUT", "/strings/102/translations/es", `{"text":"Buscar"}`); !strings.HasSuffix(fmt.Sprint(hidden["summary"]), "Spanish is hidden, so visitors see it once Spanish goes live.]") {
		t.Fatalf("hidden language: %v", hidden["summary"])
	}
}

// A plugin before IndexNow answers the titles report as missing, refuses
// indexnow as an unknown setting, and sends none of the newer fields and
// sentences.
func TestOlderPluginWithoutIndexNow(t *testing.T) {
	srv := Start(t, Options{Unbuilt: []string{WorkIndexNow}})
	if missing := get(t, srv.URL, "/seo/titles?edition=de"); missing["code"] != "sitechorus_route_not_found" {
		t.Fatalf("titles: %v", missing)
	}
	if refused := sendAs(t, srv.URL, "PATCH", "/settings", `{"indexnow":{"enabled":true}}`); refused["code"] != "sitechorus_unknown_field" {
		t.Fatalf("indexnow: %v", refused)
	}
	if _, ok := get(t, srv.URL, "/settings")["indexnow"]; ok {
		t.Fatal("the settings name indexnow")
	}
	if changed := sendAs(t, srv.URL, "PATCH", "/settings", `{"glossary":[]}`); changed["summary"] != nil {
		t.Fatalf("a real change has a summary: %v", changed)
	}
	if dry := sendAs(t, srv.URL, "PATCH", "/settings?dry_run=true", `{"x_default":"es"}`); fmt.Sprint(dry["summary"]) != "[Change the settings: x_default.]" {
		t.Fatalf("dry run: %v", dry["summary"])
	}
	marked := sendAs(t, srv.URL, "POST", "/content/post/40/mark-up-to-date", `{"edition":"de"}`)
	if _, ok := marked["same_as_original"]; ok {
		t.Fatalf("mark: %v", marked)
	}
	if saved := sendAs(t, srv.URL, "PUT", "/strings/102/translations/de", `{"text":"Suche"}`); saved["summary"] != nil {
		t.Fatalf("saved text: %v", saved)
	}
	facts := sendAs(t, srv.URL, "POST", "/editions/es/launch?dry_run=true", "")["facts"].(map[string]any)
	if _, ok := facts["indexnow"]; ok {
		t.Fatalf("launch facts: %v", facts)
	}
}
