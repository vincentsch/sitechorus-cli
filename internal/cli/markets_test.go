package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// marketSite starts a fake site with German (Austria), a hidden language
// for Austria that shows the German pages as market pages, and posts and
// pages as the kinds of market pages.
func marketSite(t *testing.T, opts fakesite.Options) *fakesite.Server {
	t.Helper()
	srv := startRunsFake(t, opts)
	srv.Site.AddMarketLanguage(true)
	srv.Site.SetMarketPageTypes([]string{"page", "post"}, nil)
	return srv
}

// TestMarketsGoldenOutput records the commands of market languages in one
// session, in human and JSON form: the market details in the language
// lists, changing and clearing them, the content policy that shows market
// pages, a page left out of the market and taken back, an adapted
// version, the roles, equivalents, the reads that show all of it, and the
// refusals, also from a plugin without markets.
func TestMarketsGoldenOutput(t *testing.T) {
	srv := marketSite(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	older := startRunsFake(t, fakesite.Options{Unbuilt: []string{fakesite.WorkMarkets}})
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
	}{
		{"editions-list", site, []string{"editions", "list"}, 0},
		{"editions-show", site, []string{"editions", "show", "de-at"}, 0},
		{"editions-show-json", site, []string{"editions", "show", "de-at", "--json"}, 0},
		{"market-set-currency-dry-run", site, []string{"editions", "market", "set", "de-at", "--currency", "CHF", "--dry-run"}, 0},
		{"market-set-data-dry-run-json", site, []string{"editions", "market", "set", "de-at", "--data", "hotline=+43 1 999", "--data", "vat_rate:=20", "--remove-data", "partner_tag", "--dry-run", "--json"}, 0},
		{"market-set-units", site, []string{"editions", "market", "set", "de-at", "--units", "imperial"}, 0},
		{"editions-show-after-units", site, []string{"editions", "show", "de-at"}, 0},
		{"error-market-set-no-country", site, []string{"editions", "market", "set", "de", "--units", "metric"}, 1},
		{"error-market-set-nothing", site, []string{"editions", "market", "set", "de-at"}, 1},
		{"error-market-set-currency-json", site, []string{"editions", "market", "set", "de-at", "--currency", "euro", "--json"}, 1},
		{"error-market-set-data-form", site, []string{"editions", "market", "set", "de-at", "--data", "Hotline"}, 1},
		{"market-set-remove-missing", site, []string{"editions", "market", "set", "de-at", "--remove-data", "fax"}, 0},
		{"error-market-clear-shown-json", site, []string{"editions", "market", "clear", "de-at", "--dry-run", "--json"}, 1},
		{"error-market-clear-shown", site, []string{"editions", "market", "clear", "de-at"}, 1},
		{"editions-update-policy-dry-run", site, []string{"editions", "update", "de-at", "--content-policy", "fallback", "--dry-run"}, 0},
		{"error-editions-update-policy-market", site, []string{"editions", "update", "de", "--content-policy", "market_pages", "--dry-run"}, 1},
		{"content-list-market-pages", site, []string{"content", "list", "--edition", "de-at", "--status", "market_page"}, 0},
		{"content-list-market-pages-json", site, []string{"content", "list", "--edition", "de-at", "--status", "market_page", "--limit", "1", "--json"}, 0},
		{"content-list-any", site, []string{"content", "list", "--edition", "de-at", "--status", "any"}, 0},
		{"leave-out-dry-run", site, []string{"market-pages", "leave-out", "12", "--edition", "de-at", "--dry-run"}, 0},
		{"leave-out", site, []string{"market-pages", "leave-out", "12", "--edition", "de-at"}, 0},
		{"content-show-left-out", site, []string{"content", "show", "12"}, 0},
		{"content-show-left-out-json", site, []string{"content", "show", "12", "--json"}, 0},
		{"leave-out-undo-json", site, []string{"market-pages", "leave-out", "12", "--edition", "de-at", "--undo", "--json"}, 0},
		{"adaptation-dry-run", site, []string{"translations", "add", "12", "--edition", "de-at", "--role", "adaptation", "--dry-run"}, 0},
		{"adaptation", site, []string{"translations", "add", "12", "--edition", "de-at", "--role", "adaptation"}, 0},
		{"error-adaptation-source", site, []string{"translations", "add", "15", "--edition", "de-at", "--role", "adaptation", "--source", "unspar"}, 1},
		{"content-show-adapted", site, []string{"content", "show", "12"}, 0},
		{"set-role-adaptation-dry-run", site, []string{"set-role", "13", "adaptation", "--dry-run"}, 0},
		{"set-role-market-only", site, []string{"set-role", "14", "market_only"}, 0},
		{"content-show-market-only", site, []string{"content", "show", "14"}, 0},
		{"content-list-left-untranslated", site, []string{"content", "list", "--edition", "de", "--status", "left_untranslated"}, 0},
		{"set-role-none-json", site, []string{"set-role", "14", "none", "--json"}, 0},
		{"error-set-role-word", site, []string{"set-role", "14", "copy"}, 1},
		{"equivalents-set-dry-run", site, []string{"equivalents", "set", "14", "de=20", "--dry-run"}, 0},
		{"equivalents-set", site, []string{"equivalents", "set", "14", "de=20"}, 0},
		{"content-show-equivalents", site, []string{"content", "show", "14"}, 0},
		{"equivalents-remove", site, []string{"equivalents", "set", "14", "de=none"}, 0},
		{"coverage", site, []string{"coverage"}, 0},
		{"content-list-source-edition", site, []string{"content", "list", "--edition", "de", "--status", "missing", "--source-edition", "en"}, 0},
		{"error-older-market-set", loggedIn(older.URL), []string{"editions", "market", "set", "de", "--country", "DE"}, 5},
		{"error-older-leave-out-json", loggedIn(older.URL), []string{"market-pages", "leave-out", "12", "--edition", "de", "--json"}, 5},
		{"error-older-set-role", loggedIn(older.URL), []string{"set-role", "14", "market_only"}, 5},
		{"error-older-adaptation", loggedIn(older.URL), []string{"translations", "add", "12", "--edition", "es", "--role", "adaptation", "--dry-run"}, 5},
	}
	for _, step := range steps {
		res := run(t, step.env, step.args...)
		if res.Exit != step.exit {
			t.Fatalf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", step.golden, res.Exit, step.exit, res.Stdout, res.Stderr)
		}
		testutil.AssertRedacted(t, res, token)
		if strings.HasSuffix(step.golden, "-json") {
			if step.exit == 0 {
				assertOneJSONValue(t, res.Stdout)
			} else {
				assertOneJSONValue(t, res.Stderr)
			}
		}
		out := "$ sitechorus " + strings.Join(step.args, " ") + "\n--- stdout\n" + res.Stdout + "--- stderr\n" + res.Stderr
		out = strings.ReplaceAll(out, srv.URL, fakeHost)
		out = strings.ReplaceAll(out, older.URL, "http://older-fake-site.test")
		golden(t, "markets-"+step.golden+".txt", out)
	}
}

// TestMarketCommandsSendExactRequests checks the method, route and body of
// each market command, and the query of the reads that take
// --source-edition.
func TestMarketCommandsSendExactRequests(t *testing.T) {
	for _, tc := range []struct {
		args          []string
		method, route string
		body          string
	}{
		{[]string{"editions", "market", "set", "de-at", "--currency", "chf"}, "PUT", "/editions/de-at/market", `{"country":"AT","currency":"CHF","data":{"hotline":"+43 1 234 56 78","partner_tag":"at-2026"},"units":"metric"}`},
		{[]string{"editions", "market", "set", "de-at", "--currency", "none", "--units", "imperial", "--data", "vat_rate:=20", "--remove-data", "partner_tag"}, "PUT", "/editions/de-at/market", `{"country":"AT","currency":null,"data":{"hotline":"+43 1 234 56 78","vat_rate":20},"units":"imperial"}`},
		{[]string{"editions", "market", "set", "es", "--country", "mx", "--currency", "MXN", "--data", "hotline=55 1234"}, "PUT", "/editions/es/market", `{"country":"MX","currency":"MXN","data":{"hotline":"55 1234"},"units":"metric"}`},
		{[]string{"editions", "update", "de-at", "--content-policy", "fallback"}, "PATCH", "/editions/de-at", `{"content_policy":"fallback"}`},
		{[]string{"market-pages", "leave-out", "12", "--edition", "de-at"}, "POST", "/content/post/12/market-page", `{"edition":"de-at","shown":false}`},
		{[]string{"market-pages", "leave-out", "12", "--edition", "de-at", "--undo"}, "POST", "/content/post/12/market-page", `{"edition":"de-at","shown":true}`},
		{[]string{"set-role", "13", "adaptation"}, "POST", "/content/post/13/role", `{"role":"adaptation"}`},
		{[]string{"set-role", "14", "market_only"}, "POST", "/content/post/14/role", `{"role":"market_only"}`},
		{[]string{"set-role", "13", "translation"}, "POST", "/content/post/13/role", `{"role":"translation"}`},
		{[]string{"set-role", "14", "none"}, "POST", "/content/post/14/role", `{"role":null}`},
		{[]string{"translations", "add", "12", "--edition", "de-at", "--role", "adaptation"}, "POST", "/content/post/12/translations", `{"edition":"de-at","method":"copy","role":"adaptation","status":"draft"}`},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			srv := marketSite(t, fakesite.Options{})
			res := run(t, loggedIn(srv.URL), tc.args...)
			if res.Exit != 0 {
				t.Fatalf("exit %d: %s", res.Exit, res.Stderr)
			}
			var writes []fakesite.Request
			for _, r := range srv.Site.Requests() {
				if r.Method != "GET" {
					writes = append(writes, r)
				}
			}
			if len(writes) != 1 {
				t.Fatalf("%d writes, want 1", len(writes))
			}
			w := writes[0]
			if w.Method != tc.method || w.Route != tc.route {
				t.Fatalf("sent %s %s, want %s %s", w.Method, w.Route, tc.method, tc.route)
			}
			if got := requestBody(t, w.Body); got != tc.body {
				t.Fatalf("body %s\nwant %s", got, tc.body)
			}
		})
	}
	t.Run("source-edition", func(t *testing.T) {
		srv := marketSite(t, fakesite.Options{})
		site := loggedIn(srv.URL)
		if res := run(t, site, "content", "list", "--edition", "de", "--status", "missing", "--source-edition", "en, de-at", "--json"); res.Exit != 0 {
			t.Fatalf("content list: exit %d %s", res.Exit, res.Stderr)
		}
		lists := srv.Site.RequestsFor("GET", "/content")
		if got := lists[len(lists)-1].Query.Get("source_edition"); got != "en,de-at" {
			t.Fatalf("content list sent source_edition %q", got)
		}
		// The offer to translate a language again selects with the
		// language of the originals, as --again with --source-edition does.
		for _, tc := range []struct {
			args   []string
			status string
		}{
			{[]string{"translate", "--edition", "de", "--status", "missing", "--source-edition", "en"}, "missing"},
			{[]string{"translate", "--edition", "de", "--again", "--source-edition", "en"}, "any"},
		} {
			if res := run(t, site, with(tc.args, "--source", "wordpress-ai", "--dry-run", "--json")...); res.Exit != 0 {
				t.Fatalf("%v: exit %d %s", tc.args, res.Exit, res.Stderr)
			}
			estimates := bodies(t, srv.Site, "POST", "/jobs/estimate")
			if len(estimates) == 0 {
				t.Fatal("translate sent no estimate")
			}
			selection, _ := estimates[len(estimates)-1]["selection"].(map[string]any)
			filter, _ := selection["filter"].(map[string]any)
			if filter["source_edition"] != "en" || filter["status"] != tc.status || filter["edition"] != "de" {
				t.Fatalf("%v sent the filter %v", tc.args, filter)
			}
		}
		for _, args := range [][]string{
			{"translate", "--kind", "media", "--edition", "de", "--status", "missing", "--source-edition", "en", "--source", "unspar", "--dry-run"},
			{"content", "list", "--edition", "de", "--source-edition", " , "},
		} {
			if res := run(t, site, args...); res.Exit != 1 || !strings.Contains(res.Stderr, "--source-edition") {
				t.Errorf("%v: exit %d %s", args, res.Exit, res.Stderr)
			}
		}
	})
}

// requestBody is a request body with sorted keys and no spaces.
func requestBody(t *testing.T, body []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("body is not JSON: %v\n%s", err, body)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

// TestMarketWritesTakeDryRunAndKey checks that each market write sends a
// dry run with --dry-run, and the idempotency key on its one real write.
func TestMarketWritesTakeDryRunAndKey(t *testing.T) {
	for _, args := range [][]string{
		{"editions", "market", "set", "de-at", "--units", "imperial"},
		{"market-pages", "leave-out", "12", "--edition", "de-at"},
		{"set-role", "14", "market_only"},
		{"translations", "add", "12", "--edition", "de-at", "--role", "adaptation"},
		{"editions", "update", "de-at", "--content-policy", "fallback"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			srv := marketSite(t, fakesite.Options{})
			res := run(t, loggedIn(srv.URL), with(args, "--dry-run", "--idempotency-key", "task-1")...)
			if res.Exit != 0 || !strings.Contains(res.Stderr, "Nothing was changed.") {
				t.Fatalf("dry run: exit %d %s", res.Exit, res.Stderr)
			}
			for _, r := range srv.Site.Requests() {
				if r.Method != "GET" && r.Query.Get("dry_run") != "true" {
					t.Fatalf("%s %s was not a dry run", r.Method, r.URL)
				}
			}
			srv.Site.ResetRequests()
			if res := run(t, loggedIn(srv.URL), with(args, "--idempotency-key", "task-1")...); res.Exit != 0 {
				t.Fatalf("exit %d %s", res.Exit, res.Stderr)
			}
			keys := 0
			for _, r := range srv.Site.Requests() {
				if r.Method != "GET" {
					if r.Header.Get("Idempotency-Key") != "task-1" {
						t.Fatalf("%s %s sent key %q", r.Method, r.URL, r.Header.Get("Idempotency-Key"))
					}
					keys++
				}
			}
			if keys != 1 {
				t.Fatalf("%d real writes", keys)
			}
		})
	}
	// Clearing needs a language whose policy does not show market pages.
	srv := marketSite(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	if res := run(t, site, "editions", "update", "de-at", "--content-policy", "fallback"); res.Exit != 0 {
		t.Fatalf("policy: exit %d %s", res.Exit, res.Stderr)
	}
	srv.Site.ResetRequests()
	if res := run(t, site, "editions", "market", "clear", "de-at", "--dry-run"); res.Exit != 0 || !strings.Contains(res.Stderr, "Nothing was changed.") {
		t.Fatalf("clear dry run: exit %d %s%s", res.Exit, res.Stdout, res.Stderr)
	}
	if res := run(t, site, "editions", "market", "clear", "de-at", "--idempotency-key", "task-2"); res.Exit != 0 {
		t.Fatalf("clear: exit %d %s", res.Exit, res.Stderr)
	}
	deletes := srv.Site.RequestsFor("DELETE", "/editions/de-at/market")
	if len(deletes) != 2 || deletes[0].Query.Get("dry_run") != "true" || deletes[1].Header.Get("Idempotency-Key") != "task-2" {
		t.Fatalf("clear sent %v", deletes)
	}
	if res := run(t, site, "editions", "show", "de-at"); res.Exit != 0 || strings.Contains(res.Stdout, "Market:") {
		t.Fatalf("the market details are still there: exit %d\n%s", res.Exit, res.Stdout)
	}
}

// TestMarketAddressTakenByAnotherPage gives a post of German (Austria) the
// address a German post would get there: the reads say which post has it,
// and the refusal to show the German one names both by their IDs, which
// the site's message does not.
func TestMarketAddressTakenByAnotherPage(t *testing.T) {
	srv := marketSite(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	holder := srv.Site.AddPosts("de-at", "Servus", 1)[0]
	srv.Site.RetitlePost(holder, "Hallo Welt")

	res := run(t, site, "content", "show", "12")
	if want := fmt.Sprintf(`left_untranslated (not shown: another page has its address: "Hallo Welt" (post %d))`, holder); res.Exit != 0 || !strings.Contains(res.Stdout, want) {
		t.Fatalf("show: exit %d, want %q in\n%s%s", res.Exit, want, res.Stdout, res.Stderr)
	}
	res = run(t, site, "content", "list", "--edition", "de-at", "--status", "left_untranslated")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "left_untranslated (another page has its address in the market)") {
		t.Fatalf("list: exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}

	args := []string{"market-pages", "leave-out", "12", "--edition", "de-at", "--undo"}
	want := fmt.Sprintf(`Error: /at/hallo-welt/ is already the address of "Hallo Welt" in German (Austria), so "Hallo Welt" cannot be shown there. Link the two as versions of each other, or change the address of one of them.
The address of post 13 is taken by post %d.
Next: Change the address of one of them, then try again.
`, holder)
	res = run(t, site, args...)
	if res.Exit != 1 || res.Stdout != "" || res.Stderr != want {
		t.Fatalf("undo: exit %d\n%s\n%s\nwant\n%s", res.Exit, res.Stdout, res.Stderr, want)
	}
	res = run(t, site, with(args, "--json")...)
	e := decodeObject(t, res.Stderr)
	conflicts, _ := e["details"].(map[string]any)["conflicts"].([]any)
	if res.Exit != 1 || e["code"] != "sitechorus_slug_taken" || len(conflicts) != 1 || strings.Contains(res.Stderr, "is taken by") {
		t.Fatalf("undo --json: exit %d\n%s", res.Exit, res.Stderr)
	}
}

// TestTakenAddressesOfSeveral checks the refusal of a move with several
// taken addresses, whose message names none of them, and one whose details
// do not have the form the site documents.
func TestTakenAddressesOfSeveral(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	refusal := func(conflicts ...any) fakesite.Fault {
		return fakesite.Fault{Status: 409, Code: "sitechorus_slug_taken", Message: "Several addresses are taken.", Details: map[string]any{"conflicts": conflicts}}
	}
	conflict := func(kind string, id, by int) any {
		return map[string]any{"object": map[string]any{"kind": kind, "id": id}, "slug": "x", "edition": "en", "conflicts_with": map[string]any{"kind": kind, "id": by}}
	}
	var many []any
	for i := range mostTaken + 3 {
		many = append(many, conflict("post", 100+i, 200+i))
	}
	for _, tc := range []struct {
		fault    fakesite.Fault
		lines    int
		contains string
	}{
		{refusal(conflict("post", 13, 77), conflict("term", 8, 9)), 2, "Error: Several addresses are taken.\nThe address of post 13 is taken by post 77.\nThe address of term 8 is taken by term 9.\n"},
		{refusal(many...), mostTaken, "The address of post 119 is taken by post 219.\nand 3 more\n"},
		{refusal("post 13"), 0, "Error: Several addresses are taken.\n"},
	} {
		srv.Site.QueueFaults("DELETE", "/editions/de", tc.fault)
		res := run(t, site, "editions", "delete", "de", "--reassign-to", "en", "--confirm")
		if res.Exit != 1 || !strings.Contains(res.Stderr, tc.contains) || strings.Count(res.Stderr, "is taken by") != tc.lines {
			t.Errorf("exit %d, want %d lines and %q in\n%s", res.Exit, tc.lines, tc.contains, res.Stderr)
		}
	}
}

// TestWhyAPageIsLeftUntranslated checks the words of every reason, in one
// object's detail and in a list. The fake site has no page for some of
// them, so its answer gets the reason the site documents.
func TestWhyAPageIsLeftUntranslated(t *testing.T) {
	srv := marketSite(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	if res := run(t, site, "market-pages", "leave-out", "12", "--edition", "de-at"); res.Exit != 0 {
		t.Fatal(res.Stderr)
	}
	show := run(t, site, "api", "get", "/content/post/12", "--json")
	list := run(t, site, "api", "get", "/content", "--field", "edition=de-at", "--field", "status=left_untranslated", "--json")
	const by, reason, holder = `"left_untranslated_by":"market"`, `"market_reason":"left_out"`, `"taken_by":null`
	for _, tc := range []struct {
		by, reason, taken string
		show, list        string
	}{
		{`"market"`, `"left_out"`, `null`, "(not shown: it was left out)", "(left out of the market)"},
		{`"market"`, `"type"`, `null`, "(not shown: its kind is not shown there)", "(its kind is not shown in the market)"},
		{`"market"`, `"empty"`, `null`, "(not shown: the archive lists nothing there yet)", "(its archive lists nothing in the market yet)"},
		{`"market"`, `"address"`, `{"kind":"post","id":77,"edition":"de-at","title":"Impressum"}`, `(not shown: another page has its address: "Impressum" (post 77))`, "(another page has its address in the market)"},
		{`"market"`, `"address"`, `null`, "(not shown: another page has its address)", "(another page has its address in the market)"},
		{`"item"`, `null`, `null`, "(left untranslated here)", "(left untranslated here)"},
		{`"type"`, `null`, `null`, "(its kind is kept in its own language)", "(its kind is kept in its own language)"},
		{`"market_only"`, `null`, `null`, "(kept only in its own language)", "(kept only in English)"},
	} {
		words := strings.NewReplacer(by, `"left_untranslated_by":`+tc.by, reason, `"market_reason":`+tc.reason, holder, `"taken_by":`+tc.taken)
		srv.Site.QueueFaults("GET", "/content/post/12", fakesite.Fault{Status: 200, Raw: words.Replace(compact(t, show.Stdout))})
		if res := run(t, site, "content", "show", "12"); res.Exit != 0 || !strings.Contains(res.Stdout, "left_untranslated "+tc.show+"\n") {
			t.Errorf("%s %s: show: exit %d, want %q in\n%s%s", tc.by, tc.reason, res.Exit, tc.show, res.Stdout, res.Stderr)
		}
		srv.Site.QueueFaults("GET", "/content", fakesite.Fault{Status: 200, Raw: words.Replace(compact(t, list.Stdout))})
		if res := run(t, site, "content", "list", "--edition", "de-at", "--status", "left_untranslated"); res.Exit != 0 || !strings.Contains(res.Stdout, "left_untranslated "+tc.list) {
			t.Errorf("%s %s: list: exit %d, want %q in\n%s%s", tc.by, tc.reason, res.Exit, tc.list, res.Stdout, res.Stderr)
		}
	}
}

func compact(t *testing.T, s string) string {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, []byte(s)); err != nil {
		t.Fatalf("%v\n%s", err, s)
	}
	return out.String()
}

// TestAnEquivalentWithoutATitle shows a post whose equivalent the caller
// may not read: its title is null in the site's answer.
func TestAnEquivalentWithoutATitle(t *testing.T) {
	srv := marketSite(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	if res := run(t, site, "equivalents", "set", "14", "de=20"); res.Exit != 0 {
		t.Fatal(res.Stderr)
	}
	srv.Site.HideTitle("post", 20)
	res := run(t, site, "content", "show", "14")
	if res.Exit != 0 || !strings.Contains(res.Stdout, "Equivalents:\n  de: post 20 (a post you may not read), publish, ") {
		t.Fatalf("exit %d\n%s%s", res.Exit, res.Stdout, res.Stderr)
	}
	res = run(t, site, "content", "show", "14", "--json")
	equivalent := decodeObject(t, res.Stdout)["equivalents"].(map[string]any)["de"].(map[string]any)
	if title, has := equivalent["title"]; !has || title != nil {
		t.Fatalf("--json: %v", equivalent)
	}
}
