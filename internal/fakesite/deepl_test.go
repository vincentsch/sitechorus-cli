package fakesite

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// send is sendAs with the answer's status.
func send(t *testing.T, site, method, path, body string) (int, map[string]any) {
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
	return resp.StatusCode, v
}

// refusal is an error answer's code, message and first field problem.
func refusal(v map[string]any) (code, message, field string) {
	code, _ = v["code"].(string)
	message, _ = v["message"].(string)
	data, _ := v["data"].(map[string]any)
	details, _ := data["details"].(map[string]any)
	if errs, _ := details["errors"].([]any); len(errs) > 0 {
		field, _ = errs[0].(map[string]any)["field"].(string)
	}
	return code, message, field
}

func deeplView(t *testing.T, site string) map[string]any {
	t.Helper()
	return get(t, site, "/sources/deepl")
}

// DeepL starts without a key: not ready, with the plugin's next step, no
// plan and no notes. A dry run checks only the key's form and contacts
// nobody; a real save has DeepL check the key first and stores nothing
// when it refuses the key or does not answer. A saved key shows its last
// four characters and plan, never itself, and each save, replacement and
// removal is an activity entry without the key.
func TestDeepLKeys(t *testing.T) {
	srv := Start(t, Options{})
	site := srv.Site
	none := deeplView(t, srv.URL)
	if none["ready"] != false || none["reason"] != "no_key" || none["next_step"] != "Add your key in Translation sources." ||
		fmt.Sprint(none["key"]) != "map[ends_with:<nil> plan:<nil> saved:false saved_at:<nil> state:none]" ||
		none["plan_usage"] != nil || fmt.Sprint(none["notes"]) != "map[]" || none["unit"] != "characters" || none["paid"] != true ||
		none["checked_at"] != nil {
		t.Fatalf("DeepL without a key: %v", none)
	}
	if caps := none["capabilities"].(map[string]any); caps["strings"] != true || caps["media"] != true || caps["languages"] != nil {
		t.Fatalf("capabilities: %v", caps)
	}

	// A dry run checks the key's form only.
	for _, bad := range []string{`""`, `"   "`, `"abc def"`, `"` + strings.Repeat("k", 513) + `"`} {
		status, v := send(t, srv.URL, "PATCH", "/sources/deepl?dry_run=true", `{"api_key":`+bad+`}`)
		code, message, field := refusal(v)
		if status != 400 || code != "sitechorus_deepl_key_invalid" || field != "api_key" ||
			message != "Paste the DeepL API key as your DeepL account shows it, under API keys." {
			t.Fatalf("key %s: %d %v", bad, status, v)
		}
	}
	dry := sendAs(t, srv.URL, "PATCH", "/sources/deepl?dry_run=true", `{"api_key":"`+DeepLFreeKey+`"}`)
	if dry["changed"] != true || fmt.Sprint(dry["summary"]) != "[Would save the DeepL key ending in 3f9a.]" || fmt.Sprint(dry["fields"]) != "[api_key]" || dry["source"].(map[string]any)["key"].(map[string]any)["saved"] != false {
		t.Fatalf("dry run: %v", dry)
	}
	if site.ProviderCalls() != 0 {
		t.Fatalf("dry runs called DeepL %d times", site.ProviderCalls())
	}

	// DeepL refuses another key, and nothing is stored when it does not
	// answer.
	status, v := send(t, srv.URL, "PATCH", "/sources/deepl", `{"api_key":"0000-not-a-key"}`)
	if code, message, _ := refusal(v); status != 400 || code != "sitechorus_deepl_key_invalid" ||
		message != "DeepL did not accept this key. Copy it again from your DeepL account, under API keys." {
		t.Fatalf("refused key: %d %v", status, v)
	}
	site.SetDeepLUnreachable(true)
	status, v = send(t, srv.URL, "PATCH", "/sources/deepl", `{"api_key":"`+DeepLFreeKey+`","monthly_cap":5}`)
	if code, message, _ := refusal(v); status != 409 || code != "sitechorus_deepl_unreachable" || message != "DeepL did not answer. Try again in a minute." {
		t.Fatalf("unreachable: %d %v", status, v)
	}
	site.SetDeepLUnreachable(false)
	if after := deeplView(t, srv.URL); after["reason"] != "no_key" || after["usage"].(map[string]any)["cap"] != nil {
		t.Fatalf("a refused key stored something: %v", after)
	}
	if site.ProviderCalls() != 2 {
		t.Fatalf("provider calls: %d", site.ProviderCalls())
	}

	saved := sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"api_key":" `+DeepLFreeKey+` "}`)
	view := saved["source"].(map[string]any)
	if saved["changed"] != true || fmt.Sprint(saved["summary"]) != "[Saved the DeepL key ending in 3f9a.]" || view["ready"] != true || view["reason"] != nil {
		t.Fatalf("saved: %v", saved)
	}
	if key := view["key"].(map[string]any); key["saved"] != true || key["ends_with"] != "3f9a" || key["plan"] != "free" || key["state"] != "ok" || key["saved_at"] == nil {
		t.Fatalf("key: %v", key)
	}
	if plan := view["plan_usage"].(map[string]any); fmt.Sprintf("%v %v %v %v", plan["used"], plan["limit"], plan["left"], plan["unit"]) != "20000 500000 480000 characters" {
		t.Fatalf("plan: %v", plan)
	}
	notes := view["notes"].(map[string]any)
	for id, want := range map[string]string{
		"de":    "For German, DeepL follows your glossary, the form of address and your other notes.",
		"es":    "For Spanish, DeepL follows your notes.",
		"empty": "DeepL does not translate into Empty.",
	} {
		if note, _ := notes[id].(map[string]any); note["sentence"] != want {
			t.Errorf("notes of %s: %v", id, notes[id])
		}
	}
	if _, ok := notes["en"]; ok {
		t.Errorf("notes of the main language: %v", notes)
	}
	if languages, _ := view["capabilities"].(map[string]any)["languages"].([]any); len(languages) == 0 {
		t.Errorf("no languages after the key check: %v", view["capabilities"])
	}

	replaced := sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"api_key":"`+DeepLPaidKey+`"}`)
	if plan := replaced["source"].(map[string]any)["plan_usage"].(map[string]any); plan["limit"] != nil || plan["left"] != nil {
		t.Fatalf("paid plan: %v", plan)
	}
	if key := replaced["source"].(map[string]any)["key"].(map[string]any); key["ends_with"] != "7c2e" || key["plan"] != "paid" {
		t.Fatalf("paid key: %v", key)
	}

	// A removal changes something only while a key is saved.
	if dry := sendAs(t, srv.URL, "PATCH", "/sources/deepl?dry_run=true", `{"api_key":null}`); dry["changed"] != true ||
		dry["source"].(map[string]any)["key"].(map[string]any)["saved"] != true {
		t.Fatalf("removal dry run: %v", dry)
	}
	removed := sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"api_key":null}`)
	if removed["changed"] != true || removed["source"].(map[string]any)["reason"] != "no_key" || removed["source"].(map[string]any)["plan_usage"] != nil {
		t.Fatalf("removed: %v", removed)
	}
	if again := sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"api_key":null}`); again["changed"] != false {
		t.Fatalf("removal without a key: %v", again)
	}

	var changes []string
	for _, e := range get(t, srv.URL, "/activity?kind=settings")["items"].([]any) {
		entry := e.(map[string]any)
		if entry["action"] == "source_key_changed" {
			changes = append(changes, fmt.Sprint(entry["message"], " ", entry["details"]))
		}
	}
	if want := []string{
		"Removed the DeepL key. map[change:removed source:deepl]",
		"Replaced the DeepL key. map[change:replaced source:deepl]",
		"Added a DeepL key. map[change:added source:deepl]",
	}; !slices.Equal(changes, want) {
		t.Fatalf("activity: %q", changes)
	}
	if got := site.DeepLKeysReceived(); !slices.Contains(got, DeepLFreeKey) || !slices.Contains(got, DeepLPaidKey) {
		t.Fatalf("keys received: %d", len(got))
	}
	activity, _ := json.Marshal(get(t, srv.URL, "/activity"))
	if strings.Contains(string(activity), "3f9a:fx") || strings.Contains(string(activity), DeepLPaidKey) {
		t.Fatal("the activity log holds a key")
	}
}

// A cap, a quality or automatic updates change something only when the
// value differs; the answer names the changed fields and says what the
// change did, or for a dry run would do. UnSpar's key is not removed with
// null, and sources without a key refuse one.
func TestSourceChangesSayWhetherAnythingChanged(t *testing.T) {
	srv := Start(t, Options{})
	first := sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"monthly_cap":100000}`)
	if first["changed"] != true || first["action"] != "update_source" || fmt.Sprint(first["summary"]) != "[Set the monthly cap of DeepL to 100,000 characters.]" ||
		fmt.Sprint(first["fields"]) != "[monthly_cap]" {
		t.Fatalf("first cap: %v", first)
	}
	if same := sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"monthly_cap":100000}`); same["changed"] != false ||
		fmt.Sprint(same["summary"]) != "[Nothing changed.]" || fmt.Sprint(same["fields"]) != "[]" {
		t.Fatalf("same cap: %v", same)
	}
	if dry := sendAs(t, srv.URL, "PATCH", "/sources/deepl?dry_run=true", `{"monthly_cap":200000}`); dry["changed"] != true ||
		fmt.Sprint(dry["summary"]) != "[Would set the monthly cap of DeepL to 200,000 characters.]" || dry["source"].(map[string]any)["usage"].(map[string]any)["cap"] != float64(200000) {
		t.Fatalf("cap dry run: %v", dry)
	}
	if quality := sendAs(t, srv.URL, "PATCH", "/sources/unspar", `{"quality":"economy"}`); quality["changed"] != false {
		t.Fatalf("same quality: %v", quality)
	}
	if auto := sendAs(t, srv.URL, "PATCH", "/sources/wordpress-ai", `{"auto_update":false}`); auto["changed"] != false {
		t.Fatalf("automatic updates already off: %v", auto)
	}
	status, v := send(t, srv.URL, "PATCH", "/sources/unspar", `{"api_key":null}`)
	if code, message, field := refusal(v); status != 400 || code != "sitechorus_invalid_setting" || field != "api_key" ||
		message != "UnSpar's key is not removed this way. Disconnect UnSpar instead." {
		t.Fatalf("UnSpar's key removed: %d %v", status, v)
	}
	status, v = send(t, srv.URL, "PATCH", "/sources/wordpress-ai", `{"api_key":"x"}`)
	if code, message, _ := refusal(v); status != 400 || code != "sitechorus_invalid_setting" || message != "WordPress AI does not take a key here." {
		t.Fatalf("a key for WordPress AI: %d %v", status, v)
	}
}

// A check answers the plugin's SourceTested shape with each source's own
// sentence; a dry run contacts nobody.
func TestSourceChecks(t *testing.T) {
	srv := Start(t, Options{})
	site := srv.Site
	dry := sendAs(t, srv.URL, "POST", "/sources/deepl/test?dry_run=true", "")
	if dry["action"] != "test_source" || dry["ok"] != nil || dry["message"] != nil || dry["changed"] != false ||
		fmt.Sprint(dry["summary"]) != "[Check that DeepL is ready, contacting its provider if it has one, and store the result.]" {
		t.Fatalf("dry run: %v", dry)
	}
	check := func(id string) (bool, string) {
		t.Helper()
		v := sendAs(t, srv.URL, "POST", "/sources/"+id+"/test", "")
		if v["action"] != "test_source" || v["changed"] != true || v["source"].(map[string]any)["id"] != id {
			t.Fatalf("check of %s: %v", id, v)
		}
		ok, _ := v["ok"].(bool)
		message, _ := v["message"].(string)
		return ok, message
	}
	for id, want := range map[string]string{
		"deepl":        "Add your key in Translation sources.",
		"wordpress-ai": "WordPress AI is ready: a short test prompt was answered.",
		"unspar":       "UnSpar is ready.",
		"manual":       "By hand is ready.",
	} {
		if ok, message := check(id); message != want || ok != (id != "deepl") {
			t.Errorf("%s: %v %q", id, ok, message)
		}
	}
	calls := site.ProviderCalls()
	site.SetDeepLKey(DeepLFreeKey)
	if ok, message := check("deepl"); !ok || message != "DeepL accepted the key. 480,000 characters left on your DeepL plan." {
		t.Fatalf("free key: %v %q", ok, message)
	}
	site.SetDeepLKey(DeepLPaidKey)
	if ok, message := check("deepl"); !ok || message != "DeepL accepted the key. Your DeepL plan has no character limit." {
		t.Fatalf("paid key: %v %q", ok, message)
	}
	if site.ProviderCalls() != calls+2 {
		t.Fatalf("provider calls: %d, want %d", site.ProviderCalls(), calls+2)
	}
	site.SetDeepLUnreachable(true)
	if status, v := send(t, srv.URL, "POST", "/sources/deepl/test", ""); status != 409 || v["code"] != "sitechorus_deepl_unreachable" {
		t.Fatalf("unreachable: %d %v", status, v)
	}
	site.SetDeepLUnreachable(false)
	for _, state := range []string{"refused", "unreadable"} {
		site.SetDeepLKeyState(state)
		view := deeplView(t, srv.URL)
		if view["ready"] != false || view["reason"] != "key_"+state || view["next_step"] != "Replace the key in Translation sources." {
			t.Fatalf("%s key: %v", state, view)
		}
		if ok, message := check("deepl"); ok || message != "Replace the key in Translation sources." {
			t.Fatalf("check of a %s key: %v %q", state, ok, message)
		}
	}
}

// DeepL's estimates count characters and say what is left on the plan;
// the cap, the reservation and the spending count characters, and a
// used-up plan makes every item fail with the plugin's next step. Other
// sources answer null for both.
func TestDeepLCountsCharacters(t *testing.T) {
	srv := Start(t, Options{})
	site := srv.Site
	status, v := send(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21]},"editions":["de"],"source":"deepl"}`)
	if data, _ := v["data"].(map[string]any); status != 409 || v["code"] != "sitechorus_source_unavailable" || v["message"] != "DeepL is not ready, so nothing was started." ||
		fmt.Sprint(data["details"]) != "map[reason:no_key source:deepl]" || data["next_step"].(map[string]any)["text"] != "Add your key in Translation sources." {
		t.Fatalf("DeepL without a key: %d %v", status, v)
	}
	site.SetDeepLKey(DeepLFreeKey)
	status, est := send(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21,23]},"editions":["de","es"],"source":"deepl"}`)
	chars, _ := est["characters"].(float64)
	words, _ := est["words"].(float64)
	if status != 201 || chars <= words || words == 0 || est["unit"] != "characters" || est["cost"] != nil || est["paid"] != true {
		t.Fatalf("estimate: %d %v", status, est)
	}
	if allowance := est["allowance"].(map[string]any); fmt.Sprintf("%v %v %v %v", allowance["used"], allowance["limit"], allowance["left"], allowance["unit"]) != "20000 500000 480000 characters" {
		t.Fatalf("allowance: %v", allowance)
	}
	want := fmt.Sprintf("2 posts, %s, %s. DeepL counts characters against your plan. Your DeepL plan has 480,000 characters left.", plural(int(words), "word"), aboutCharacters(int(chars)))
	if est["sentence"] != want {
		t.Fatalf("sentence:\n%v\nwant:\n%s", est["sentence"], want)
	}
	other := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`)
	if v, ok := other["characters"]; !ok || v != nil || other["allowance"] != nil {
		t.Fatalf("WordPress AI's estimate: %v", other)
	}

	// The cap counts characters.
	sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"monthly_cap":10}`)
	status, refused := send(t, srv.URL, "POST", "/jobs", fmt.Sprintf(`{"selection":{"ids":[21,23]},"editions":["de","es"],"source":"deepl","confirm_estimate":%q}`, est["id"]))
	if status != 409 || refused["code"] != "sitechorus_spending_cap_reached" || !strings.Contains(fmt.Sprint(refused["message"]), "your monthly cap of 10 characters. Used or reserved this month: 0 characters.") {
		t.Fatalf("cap: %d %v", status, refused)
	}
	sendAs(t, srv.URL, "PATCH", "/sources/deepl", `{"monthly_cap":null}`)
	started := sendAs(t, srv.URL, "POST", "/jobs", fmt.Sprintf(`{"selection":{"ids":[21,23]},"editions":["de","es"],"source":"deepl","confirm_estimate":%q}`, est["id"]))
	if started["reserved"] != chars {
		t.Fatalf("reserved %v, want %v", started["reserved"], chars)
	}
	id := started["job"].(map[string]any)["id"].(string)
	var job map[string]any
	for range 5 {
		job = get(t, srv.URL, "/jobs/"+id)
	}
	if job["status"] != "done" || job["spent"] != chars || job["cost_sentence"] != fmt.Sprintf("%s, %s.", plural(int(words), "word"), plural(int(chars), "character")) {
		t.Fatalf("run: %v", job)
	}
	if usage := deeplView(t, srv.URL)["usage"].(map[string]any); usage["spent"] != chars {
		t.Fatalf("usage: %v", usage)
	}

	// A plan with fewer characters left than the run needs warns; a used-up
	// plan fails every item.
	site.SetDeepLUsedUp(true)
	est = sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[14]},"editions":["es"],"source":"deepl"}`)
	if !strings.HasSuffix(fmt.Sprint(est["sentence"]), "but your DeepL plan has 0 left. DeepL stops translating when they run out.") {
		t.Fatalf("used-up estimate: %v", est["sentence"])
	}
	started = sendAs(t, srv.URL, "POST", "/jobs", fmt.Sprintf(`{"selection":{"ids":[14]},"editions":["es"],"source":"deepl","confirm_estimate":%q}`, est["id"]))
	id = started["job"].(map[string]any)["id"].(string)
	for range 3 {
		job = get(t, srv.URL, "/jobs/"+id)
	}
	item := job["items"].([]any)[0].(map[string]any)
	failure := item["error"].(map[string]any)
	if job["status"] != "failed" || failure["code"] != "sitechorus_source_failed" || failure["message"] != "Your DeepL plan has no characters left." ||
		failure["details"].(map[string]any)["reason"] != "quota_exceeded" ||
		failure["next_step"].(map[string]any)["text"] != "Retry the failed items when your plan has characters again, or change your plan in your DeepL account." {
		t.Fatalf("used-up plan: %v", job)
	}
	if _, ok := failure["next_step"].(map[string]any)["cli"]; ok {
		t.Fatalf("the used-up plan's step has a command: %v", failure["next_step"])
	}
}

// A run into a language DeepL does not translate into is refused before
// anything is sent.
func TestDeepLRefusesLanguagesItLacks(t *testing.T) {
	srv := Start(t, Options{})
	srv.Site.SetDeepLKey(DeepLFreeKey)
	status, v := send(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21]},"editions":["de","empty"],"source":"deepl"}`)
	if status != 409 || v["code"] != "sitechorus_unsupported_language" || v["message"] != "DeepL does not translate into Empty." {
		t.Fatalf("%d %v", status, v)
	}
}

// Each language's notes fit the contract's schema of a notes entry.
func TestDeepLNotesFitTheContract(t *testing.T) {
	doc := loadOpenAPI(t)
	entry := doc.Components.Schemas["Source"].Properties["notes"].others()
	if entry == nil {
		t.Fatal("the contract's notes have no schema per language")
	}
	srv := Start(t, Options{})
	srv.Site.SetDeepLKey(DeepLFreeKey)
	notes := deeplView(t, srv.URL)["notes"].(map[string]any)
	if len(notes) != 3 {
		t.Fatalf("notes: %v", notes)
	}
	for id, note := range notes {
		for _, problem := range checkRequired(doc, *entry, note, "$.notes."+id) {
			t.Error(problem)
		}
	}
}

// How long activity and old change records are kept: both 1_year at
// first, one value of each list, refused with the plugin's sentences, and
// a change says so in its summary and the activity log.
func TestRecordKeepingSettings(t *testing.T) {
	srv := Start(t, Options{})
	settings := get(t, srv.URL, "/settings")
	if settings["keep_activity"] != "1_year" || settings["keep_old_change_records"] != "1_year" {
		t.Fatalf("defaults: %v %v", settings["keep_activity"], settings["keep_old_change_records"])
	}
	status, v := send(t, srv.URL, "PATCH", "/settings?dry_run=true", `{"keep_activity":"3_months","keep_old_change_records":"2_years"}`)
	errs, _ := v["data"].(map[string]any)["details"].(map[string]any)["errors"].([]any)
	if status != 400 || v["code"] != "sitechorus_invalid_setting" || len(errs) != 2 ||
		fmt.Sprint(errs[0].(map[string]any)["field"], ": ", errs[0].(map[string]any)["message"]) != "keep_activity: Choose how long activity is kept: one of 90_days, 1_year, 2_years, forever." ||
		fmt.Sprint(errs[1].(map[string]any)["field"], ": ", errs[1].(map[string]any)["message"]) != "keep_old_change_records: Choose how long old change records are kept: one of 3_months, 1_year, forever." {
		t.Fatalf("refused: %d %v", status, v)
	}
	dry := sendAs(t, srv.URL, "PATCH", "/settings?dry_run=true", `{"keep_activity":"2_years"}`)
	if fmt.Sprint(dry["summary"]) != "[Change these settings: keep_activity.]" || dry["settings"].(map[string]any)["keep_activity"] != "2_years" {
		t.Fatalf("dry run: %v", dry)
	}
	done := sendAs(t, srv.URL, "PATCH", "/settings", `{"keep_activity":"2_years","keep_old_change_records":"forever"}`)
	if fmt.Sprint(done["summary"]) != "[Changed how long activity is kept and how long old change records are kept.]" || fmt.Sprint(done["fields"]) != "[keep_activity keep_old_change_records]" {
		t.Fatalf("change: %v", done)
	}
	if same := sendAs(t, srv.URL, "PATCH", "/settings", `{"keep_activity":"2_years"}`); same["changed"] != false {
		t.Fatalf("same value: %v", same)
	}
	latest := get(t, srv.URL, "/activity?limit=1")["items"].([]any)[0].(map[string]any)
	if latest["action"] != "settings_changed" || latest["kind"] != "settings" {
		t.Fatalf("activity: %v", latest)
	}
}

// The erasure leaves a person's entries in their channel without the
// person, tool or connection, and says what it did in one entry.
func TestErasedPersonsActivity(t *testing.T) {
	srv := Start(t, Options{})
	site := srv.Site
	for _, e := range []ActivityEntry{
		{UserID: 7, Channel: "admin", Action: "edition_launched", Edition: "es", Message: "Made Spanish live."},
		{UserID: 7, Channel: "cli", Action: "settings_changed", Message: "Changed how long old change records are kept."},
		{UserID: 7, Channel: "api", Client: "claude-code", Action: "translation_copied", Edition: "es", Message: `Copied "Contact" into Spanish as a draft.`},
		{UserID: 7, Channel: "automatic", Action: "job_finished", Message: "Finished the automatic translation."},
		{UserID: 1, Channel: "admin", Action: "edition_hidden", Edition: "es", Message: "Hid Spanish."},
	} {
		site.AddActivity(e)
	}
	site.EraseUser(7)
	items := get(t, srv.URL, "/activity?limit=6")["items"].([]any)
	erased := items[0].(map[string]any)
	if erased["action"] != "personal_data_erased" || erased["kind"] != "settings" || erased["user_id"] != float64(1) ||
		erased["message"] != "Erased the personal data SiteChorus kept about a user: 4 activity entries anonymised, 1 connected tool ended." ||
		fmt.Sprint(erased["details"]) != "map[activity_entries:4 connected_tools:1 personal_access_tokens:0 runs:0]" {
		t.Fatalf("erasure: %v", erased)
	}
	if kept := items[1].(map[string]any); kept["user_id"] != float64(1) {
		t.Fatalf("another person's entry: %v", kept)
	}
	var channels []string
	for _, raw := range items[2:] {
		e := raw.(map[string]any)
		if e["user_id"] != float64(0) || e["client"] != "" || e["connection"] != "" {
			t.Errorf("erased entry: %v", e)
		}
		channels = append(channels, e["channel"].(string))
	}
	if fmt.Sprint(channels) != "[automatic api cli admin]" {
		t.Fatalf("channels: %v", channels)
	}
}

// A plugin before DeepL lists no DeepL, refuses both record-keeping
// settings as unknown fields, and sends no characters or allowance.
func TestOlderPluginWithoutDeepL(t *testing.T) {
	srv := Start(t, Options{Unbuilt: []string{WorkDeepL}})
	for _, src := range get(t, srv.URL, "/sources")["items"].([]any) {
		if src.(map[string]any)["id"] == "deepl" {
			t.Fatal("DeepL is listed")
		}
	}
	if status, v := send(t, srv.URL, "GET", "/sources/deepl", ""); status != 404 {
		t.Fatalf("DeepL: %d %v", status, v)
	}
	settings := get(t, srv.URL, "/settings")
	if _, ok := settings["keep_activity"]; ok {
		t.Fatalf("settings: %v", settings)
	}
	if v := sendAs(t, srv.URL, "PATCH", "/settings", `{"keep_activity":"2_years"}`); v["code"] != "sitechorus_unknown_field" {
		t.Fatalf("keep_activity: %v", v)
	}
	est := sendAs(t, srv.URL, "POST", "/jobs/estimate", `{"selection":{"ids":[21]},"editions":["de"],"source":"wordpress-ai"}`)
	if _, ok := est["characters"]; ok {
		t.Fatalf("estimate: %v", est)
	}
	if _, ok := est["allowance"]; ok {
		t.Fatalf("estimate: %v", est)
	}
}

// Counts are rounded as the plugin's Labels::rounded does.
func TestRoundedCount(t *testing.T) {
	for n, want := range map[int]int{0: 0, 7: 7, 19: 19, 20: 20, 25: 30, 99: 100, 793: 790, 9812: 9800, 61230: 61000, 1250: 1300} {
		if got := roundedCount(n); got != want {
			t.Errorf("roundedCount(%d) = %d, want %d", n, got, want)
		}
	}
}

// A oneOf answer must fit one of its schemas: an allowance without left
// is reported, null is not.
func TestRequiredFieldCheckFollowsOneOf(t *testing.T) {
	doc := loadOpenAPI(t)
	allowance := doc.Components.Schemas["Estimate"].Properties["allowance"]
	if len(allowance.OneOf) == 0 {
		t.Fatal("the contract's allowance is no longer a oneOf")
	}
	problems := checkRequired(doc, allowance, map[string]any{"used": 1, "limit": 2, "unit": "characters", "checked_at": "2026-12-16T09:00:00Z"}, "$.allowance")
	if fmt.Sprint(problems) != "[$.allowance.left is required but missing]" {
		t.Fatalf("problems: %v", problems)
	}
	if problems := checkRequired(doc, allowance, nil, "$.allowance"); len(problems) > 0 {
		t.Fatalf("null reported: %v", problems)
	}
}
