package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/cli"
	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
	"github.com/vincentsch/sitechorus-cli/internal/mcp"
)

var clock = func() time.Time { return time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC) }

func startFake(t *testing.T) *fakesite.Server {
	t.Helper()
	return fakesite.Start(t, fakesite.Options{Now: clock})
}

func loggedIn(srv *fakesite.Server) map[string]string {
	return map[string]string{"SITECHORUS_SITE_URL": srv.URL, "SITECHORUS_TOKEN": fakesite.FixtureToken}
}

// runner runs sitechorus commands in process with only env and an empty
// config folder, as the server does.
func runner(t *testing.T, env map[string]string) mcp.Runner {
	t.Helper()
	dir := t.TempDir()
	return mcp.AppRunner(cli.New, func(f *rungrad.Factory) {
		f.LookupEnv = func(k string) (string, bool) { v, ok := env[k]; return v, ok }
		f.UserConfigDir = func() (string, error) { return dir, nil }
	})
}

// connect starts a server with env and returns a client connected to it.
func connect(t *testing.T, env map[string]string) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := mcp.NewServer(mcp.Options{Run: runner(t, env), Version: "test"})
	serverSide, clientSide := sdk.NewInMemoryTransports()
	ss, err := server.Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		ss.Wait()
	})
	return cs
}

// callTool calls a tool and returns its result and its JSON.
func callTool(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (*sdk.CallToolResult, map[string]any) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) == 0 {
		t.Fatalf("%s: no content", name)
	}
	text := res.Content[0].(*sdk.TextContent).Text
	var v map[string]any
	_ = json.Unmarshal([]byte(text), &v)
	return res, v
}

// ok calls a tool that must succeed.
func ok(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, v := callTool(t, cs, name, args)
	if res.IsError {
		t.Fatalf("%s %v failed: %s", name, args, res.Content[0].(*sdk.TextContent).Text)
	}
	return v
}

// refused calls a tool that must fail and returns its error object.
func refused(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, v := callTool(t, cs, name, args)
	if !res.IsError {
		t.Fatalf("%s %v succeeded: %s", name, args, res.Content[0].(*sdk.TextContent).Text)
	}
	if v == nil {
		t.Fatalf("%s: the error is not a JSON object: %s", name, res.Content[0].(*sdk.TextContent).Text)
	}
	return v
}

func nextStepText(t *testing.T, e map[string]any) string {
	t.Helper()
	next, _ := e["next_step"].(map[string]any)
	if next == nil {
		t.Fatalf("no next_step in %v", e)
	}
	text, _ := next["text"].(string)
	cliStep, _ := next["cli"].(string)
	return text + " " + cliStep
}

// writes counts the requests that may change the site.
func writes(site *fakesite.Site) int {
	n := 0
	for _, r := range site.Requests() {
		if r.Method != "GET" && r.Route != "" && !strings.HasPrefix(r.Route, "/oauth") && r.Query.Get("dry_run") == "" && r.Header.Get("X-SiteChorus-Dry-Run") == "" {
			n++
		}
	}
	return n
}

func bodies(t *testing.T, site *fakesite.Site, method, route string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, r := range site.RequestsFor(method, route) {
		var body map[string]any
		if len(r.Body) > 0 {
			if err := json.Unmarshal(r.Body, &body); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, body)
	}
	return out
}

var allTools = []string{
	"sitechorus_get_status", "sitechorus_list_editions", "sitechorus_create_edition", "sitechorus_launch_edition",
	"sitechorus_get_coverage", "sitechorus_list_content", "sitechorus_get_content", "sitechorus_get_segments",
	"sitechorus_apply_segments", "sitechorus_get_sync", "sitechorus_mark_up_to_date", "sitechorus_resolve_conflict",
	"sitechorus_estimate_job", "sitechorus_create_job", "sitechorus_get_job", "sitechorus_cancel_job",
	"sitechorus_list_sources", "sitechorus_link_translations", "sitechorus_list_strings", "sitechorus_set_string",
	"sitechorus_place_switcher",
}

var readTools = map[string]bool{
	"sitechorus_get_status": true, "sitechorus_list_editions": true, "sitechorus_get_coverage": true,
	"sitechorus_list_content": true, "sitechorus_get_content": true, "sitechorus_get_segments": true,
	"sitechorus_get_sync": true, "sitechorus_get_job": true, "sitechorus_list_sources": true,
	"sitechorus_list_strings": true,
}

func TestToolsListWithoutLogin(t *testing.T) {
	cs := connect(t, nil)
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		a := tool.Annotations
		if a == nil {
			t.Fatalf("%s has no annotations", tool.Name)
		}
		if a.ReadOnlyHint != readTools[tool.Name] {
			t.Errorf("%s: read-only %v, want %v", tool.Name, a.ReadOnlyHint, readTools[tool.Name])
		}
		schema, _ := json.Marshal(tool.InputSchema)
		if !strings.Contains(string(schema), `"site"`) {
			t.Errorf("%s takes no site", tool.Name)
		}
		if !readTools[tool.Name] && !strings.Contains(string(schema), `"dry_run"`) {
			t.Errorf("write tool %s takes no dry_run", tool.Name)
		}
		if tool.Description == "" {
			t.Errorf("%s has no description", tool.Name)
		}
	}
	want := append([]string{}, allTools...)
	sort.Strings(names)
	sort.Strings(want)
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("tools\n got %v\nwant %v", names, want)
	}
	for _, tool := range list.Tools {
		switch tool.Name {
		case "sitechorus_estimate_job":
			if tool.Annotations.ReadOnlyHint {
				t.Error("the estimate is stored, so sitechorus_estimate_job is not read-only")
			}
		case "sitechorus_create_job", "sitechorus_resolve_conflict":
			first := strings.SplitN(tool.Description, ". ", 2)[0]
			if !strings.Contains(first, "money") || !strings.Contains(first, "confirm_estimate") {
				t.Errorf("%s: the first sentence must name the money and the estimate: %q", tool.Name, first)
			}
		}
	}
}

func TestEveryToolAgainstTheFakeSite(t *testing.T) {
	srv := startFake(t)
	cs := connect(t, loggedIn(srv))
	doc := ok(t, cs, "sitechorus_get_segments", map[string]any{"id": 21, "edition": "es"})
	translate(doc, "ES ")
	estimate := ok(t, cs, "sitechorus_estimate_job", map[string]any{"ids": []int{23}, "editions": []string{"es"}, "source": "manual"})
	estimateID := estimate["estimate"].(map[string]any)["id"].(string)
	// The run stays queued, so it can still be stopped: the site refuses to
	// stop a run that ended.
	srv.Site.SetJobStep(0)
	// The run of a free source gets an ID of its own, which only the answer
	// to its start names.
	started, stop := map[string]any{}, map[string]any{"dry_run": true}

	for _, tc := range []struct {
		tool string
		args map[string]any
		// key must be in the answer.
		key string
	}{
		{"sitechorus_get_status", nil, "editions"},
		{"sitechorus_list_editions", nil, "items"},
		{"sitechorus_create_edition", map[string]any{"id": "fr", "language": "fr", "locale": "fr_FR", "name": "French"}, "edition"},
		{"sitechorus_launch_edition", map[string]any{"id": "fr", "confirm": true}, "edition"},
		{"sitechorus_get_coverage", map[string]any{"edition": "de"}, "items"},
		{"sitechorus_list_content", map[string]any{"edition": "es", "status": "missing", "limit": 2}, "next_cursor"},
		{"sitechorus_get_content", map[string]any{"id": 12}, "translations"},
		{"sitechorus_get_segments", map[string]any{"id": 40, "edition": "de", "only": "changed"}, "batch_id"},
		{"sitechorus_apply_segments", map[string]any{"id": 21, "edition": "es", "document": doc, "status": "publish"}, "applied"},
		{"sitechorus_get_sync", map[string]any{"id": 40, "edition": "de"}, "diff"},
		{"sitechorus_mark_up_to_date", map[string]any{"id": 12, "edition": "de", "confirm": true}, ""},
		{"sitechorus_resolve_conflict", map[string]any{"id": 40, "edition": "de", "part": "blocks/3/p", "resolution": "keep", "confirm": true}, ""},
		{"sitechorus_create_job", map[string]any{"ids": []int{23}, "editions": []string{"es"}, "source": "manual", "confirm_estimate": estimateID}, "job"},
		{"sitechorus_get_job", started, "items"},
		{"sitechorus_cancel_job", stop, ""},
		{"sitechorus_list_sources", nil, "items"},
		{"sitechorus_link_translations", map[string]any{"kind": "post", "members": []map[string]any{{"id": 23}, {"id": 22, "edition": "de"}}}, ""},
		{"sitechorus_list_strings", map[string]any{"edition": "de", "status": "untranslated"}, "items"},
		{"sitechorus_set_string", map[string]any{"id": "102", "edition": "de", "text": "Suche"}, ""},
		{"sitechorus_place_switcher", map[string]any{"location": "header", "dry_run": true}, ""},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			v := ok(t, cs, tc.tool, tc.args)
			if tc.key != "" {
				if _, found := v[tc.key]; !found {
					t.Fatalf("no %s in %v", tc.key, v)
				}
			}
			if job, _ := v["job"].(map[string]any); tc.tool == "sitechorus_create_job" {
				started["id"], stop["id"] = job["id"], job["id"]
			}
		})
	}
	// The real calls reached the site.
	res := ok(t, cs, "sitechorus_get_sync", map[string]any{"id": 21, "edition": "es"})
	if res["status"] != "up_to_date" {
		t.Fatalf("after apply_segments: %v", res["status"])
	}
	editions := ok(t, cs, "sitechorus_list_editions", nil)
	launched := false
	for _, e := range editions["items"].([]any) {
		e := e.(map[string]any)
		if e["id"] == "fr" && e["state"] == "live" {
			launched = true
		}
	}
	if !launched {
		t.Fatalf("fr was not created and launched: %v", editions)
	}
}

// translate gives every part of a segments document a translated text that
// keeps its placeholders.
func translate(doc map[string]any, prefix string) {
	for _, s := range doc["segments"].([]any) {
		part := s.(map[string]any)
		if text, isText := part["text"].(string); isText {
			part["text"] = prefix + text
		}
	}
}

func TestConfirmationTools(t *testing.T) {
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"sitechorus_launch_edition", map[string]any{"id": "es"}},
		{"sitechorus_mark_up_to_date", map[string]any{"id": 12, "edition": "de"}},
		{"sitechorus_resolve_conflict", map[string]any{"id": 40, "edition": "de", "part": "blocks/3/p", "resolution": "keep"}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			srv := startFake(t)
			cs := connect(t, loggedIn(srv))
			e := refused(t, cs, tc.tool, tc.args)
			if e["code"] != "cli_confirmation_required" || !strings.Contains(nextStepText(t, e), "dry_run: true") || !strings.Contains(nextStepText(t, e), "confirm: true") {
				t.Fatalf("refusal: %v", e)
			}
			if n := len(srv.Site.Requests()); n != 0 {
				t.Fatalf("%d requests sent without confirm", n)
			}
			with := func(extra map[string]any) map[string]any {
				args := map[string]any{}
				for k, v := range tc.args {
					args[k] = v
				}
				for k, v := range extra {
					args[k] = v
				}
				return args
			}
			preview := ok(t, cs, tc.tool, with(map[string]any{"dry_run": true}))
			if preview["dry_run"] != true {
				t.Fatalf("dry run: %v", preview)
			}
			if n := writes(srv.Site); n != 0 {
				t.Fatalf("the dry run sent %d writes", n)
			}
			ok(t, cs, tc.tool, with(map[string]any{"confirm": true}))
			if n := writes(srv.Site); n == 0 {
				t.Fatal("the confirmed call sent nothing")
			}
		})
	}
}

func TestCreateJobRefusesAPaidSourceWithoutAnEstimate(t *testing.T) {
	srv := startFake(t)
	cs := connect(t, loggedIn(srv))
	for _, dryRun := range []bool{false, true} {
		e := refused(t, cs, "sitechorus_create_job", map[string]any{"editions": []string{"de"}, "status": "missing", "source": "wordpress-ai", "dry_run": dryRun})
		if e["code"] != "cli_confirmation_required" || !strings.Contains(nextStepText(t, e), "sitechorus_estimate_job") {
			t.Fatalf("refusal: %v", e)
		}
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")) + len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
		t.Fatalf("%d estimates or starts sent", n)
	}
	// A free source starts as the command does.
	v := ok(t, cs, "sitechorus_create_job", map[string]any{"ids": []int{21}, "editions": []string{"es"}, "source": "manual"})
	if v["job"] == nil {
		t.Fatalf("free run: %v", v)
	}
}

func TestEstimateThenCreateJob(t *testing.T) {
	srv := startFake(t)
	cs := connect(t, loggedIn(srv))
	selection := map[string]any{"editions": []string{"de"}, "status": "missing", "type": "post", "source": "wordpress-ai"}
	est := ok(t, cs, "sitechorus_estimate_job", selection)
	estimate := est["estimate"].(map[string]any)
	if estimate["paid"] != true {
		t.Fatalf("estimate: %v", estimate)
	}
	id := estimate["id"].(string)
	if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
		t.Fatalf("the estimate started %d runs", n)
	}
	args := map[string]any{"confirm_estimate": id, "idempotency_key": "translate-de-missing"}
	for k, v := range selection {
		args[k] = v
	}
	job := ok(t, cs, "sitechorus_create_job", args)["job"].(map[string]any)
	starts := bodies(t, srv.Site, "POST", "/jobs")
	if len(starts) != 1 || starts[0]["confirm_estimate"] != id || job["id"] != id {
		t.Fatalf("starts %v, job %v", starts, job["id"])
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs/estimate")); n != 1 {
		t.Fatalf("%d estimates, want only the one the person saw", n)
	}
	if key := srv.Site.RequestsFor("POST", "/jobs")[0].Header.Get("Idempotency-Key"); key != "translate-de-missing" {
		t.Fatalf("idempotency key %q", key)
	}
	ok(t, cs, "sitechorus_get_job", map[string]any{"id": id})
}

// TestNothingToTranslate covers a selection that matches nothing: the
// estimate and the start both succeed and say so, with a paid source and
// its estimate as with a free source and none, and no run is left behind.
func TestNothingToTranslate(t *testing.T) {
	srv := startFake(t)
	env := loggedIn(srv)
	cs := connect(t, env)
	nothing := func(v map[string]any) map[string]any {
		t.Helper()
		estimate := v["estimate"].(map[string]any)
		if v["changed"] != false || v["job"] != nil || v["note"] != "Nothing matches the selection, so no run was started." ||
			estimate["items"].(map[string]any)["total"] != 0.0 {
			t.Fatalf("answer: %v", v)
		}
		return estimate
	}
	for _, source := range []string{"wordpress-ai", "manual"} {
		args := map[string]any{"editions": []string{"de"}, "status": "missing", "search": "no such title", "source": source}
		estimate := nothing(ok(t, cs, "sitechorus_estimate_job", args))
		if source != "manual" {
			args["confirm_estimate"] = estimate["id"]
		}
		nothing(ok(t, cs, "sitechorus_create_job", args))
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 2 {
		t.Fatalf("%d starts, want one for each source", n)
	}
	got := runner(t, env)(context.Background(), []string{"jobs", "list", "--all", "--json"}, nil)
	var runs struct{ Items []any }
	if err := json.Unmarshal(got.Stdout, &runs); err != nil || runs.Items == nil || len(runs.Items) != 0 {
		t.Fatalf("runs on the site: %v %s", err, got.Stdout)
	}
}

// TestDeepLSource covers DeepL in the tools: its key's facts come without
// the key, and a run with DeepL starts only with the estimate the person
// saw, in characters and with what is left on the plan.
func TestDeepLSource(t *testing.T) {
	srv := startFake(t)
	srv.Site.SetDeepLKey(fakesite.DeepLFreeKey)
	cs := connect(t, loggedIn(srv))
	res, sources := callTool(t, cs, "sitechorus_list_sources", nil)
	var deepl map[string]any
	for _, item := range sources["items"].([]any) {
		if source := item.(map[string]any); source["id"] == "deepl" {
			deepl = source
		}
	}
	if deepl == nil || deepl["unit"] != "characters" || deepl["plan_usage"] == nil {
		t.Fatalf("DeepL: %v", deepl)
	}
	if key := deepl["key"].(map[string]any); key["saved"] != true || key["ends_with"] != "3f9a" || key["plan"] != "free" {
		t.Fatalf("key: %v", key)
	}
	if text := res.Content[0].(*sdk.TextContent).Text; strings.Contains(text, strings.TrimSuffix(fakesite.DeepLFreeKey, ":fx")) {
		t.Fatal("the sources hold DeepL's key")
	}

	selection := map[string]any{"editions": []string{"de"}, "status": "missing", "type": "post", "source": "deepl"}
	if e := refused(t, cs, "sitechorus_create_job", selection); e["code"] != "cli_confirmation_required" {
		t.Fatalf("a run without an estimate: %v", e)
	}
	if n := len(srv.Site.RequestsFor("POST", "/jobs")); n != 0 {
		t.Fatalf("%d starts sent", n)
	}
	estimate := ok(t, cs, "sitechorus_estimate_job", selection)["estimate"].(map[string]any)
	if characters, _ := estimate["characters"].(float64); characters == 0 || estimate["allowance"].(map[string]any)["left"] != 480000.0 {
		t.Fatalf("estimate: %v", estimate)
	}
	selection["confirm_estimate"] = estimate["id"]
	job := ok(t, cs, "sitechorus_create_job", selection)["job"].(map[string]any)
	starts := bodies(t, srv.Site, "POST", "/jobs")
	if len(starts) != 1 || starts[0]["confirm_estimate"] != estimate["id"] || job["id"] != estimate["id"] {
		t.Fatalf("starts %v, job %v", starts, job["id"])
	}
}

func TestResolveConflictTakeWithItsEstimate(t *testing.T) {
	srv := startFake(t)
	cs := connect(t, loggedIn(srv))
	take := map[string]any{"id": 40, "edition": "de", "part": "blocks/3/p", "resolution": "take", "source": "wordpress-ai"}
	with := func(extra map[string]any) map[string]any {
		args := map[string]any{}
		for k, v := range take {
			args[k] = v
		}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	// The dry run needs no confirm and returns the one-part estimate.
	preview := ok(t, cs, "sitechorus_resolve_conflict", with(map[string]any{"dry_run": true}))
	estimate := preview["estimate"].(map[string]any)
	// The plugin's dry run answers the estimate without a run (job: null).
	if estimate["segments"] != 1.0 || preview["job"] != nil {
		t.Fatalf("dry run: %v", preview)
	}
	id := estimate["id"].(string)
	// A confirmed take without the estimate starts nothing.
	srv.Site.ResetRequests()
	e := refused(t, cs, "sitechorus_resolve_conflict", with(map[string]any{"confirm": true}))
	if e["code"] != "cli_confirmation_required" || !strings.Contains(nextStepText(t, e), "confirm_estimate") {
		t.Fatalf("take without estimate: %v", e)
	}
	for _, body := range bodies(t, srv.Site, "POST", "/content/post/40/conflicts") {
		if body["confirm_estimate"] != nil {
			t.Fatalf("a take was started: %v", body)
		}
	}
	srv.Site.ResetRequests()
	ok(t, cs, "sitechorus_resolve_conflict", with(map[string]any{"confirm": true, "confirm_estimate": id}))
	sent := bodies(t, srv.Site, "POST", "/content/post/40/conflicts")
	if len(sent) != 1 || sent[0]["confirm_estimate"] != id || sent[0]["resolution"] != "take" || sent[0]["key"] != "blocks/3/p" {
		t.Fatalf("sent %v", sent)
	}
	// Dropping a part the original removed needs no source and no estimate.
	srv.Site.EditByHand(40, "de", "blocks/9/p", "Entferne gelbe Blätter, von Hand.")
	v := ok(t, cs, "sitechorus_resolve_conflict", map[string]any{"id": 40, "edition": "de", "part": "blocks/9/p", "resolution": "take", "confirm": true})
	if v["estimate"] != nil {
		t.Fatalf("removal made an estimate: %v", v)
	}
}

func TestApplySegmentsMatchesTheCommand(t *testing.T) {
	ctx := context.Background()
	// Two identical sites: one gets the command, the other the tool.
	viaCommand, viaTool := startFake(t), startFake(t)
	run := runner(t, loggedIn(viaCommand))
	got := run(ctx, []string{"segments", "get", "21", "--edition", "es", "--json"}, nil)
	var doc map[string]any
	if err := json.Unmarshal(got.Stdout, &doc); err != nil {
		t.Fatal(err)
	}
	translate(doc, "ES ")
	file, _ := json.Marshal(doc)
	want := run(ctx, []string{"segments", "apply", "21", "--edition", "es", "--file", "-", "--status", "publish", "--json"}, strings.NewReader(string(file)))
	if want.Exit != 0 {
		t.Fatalf("command: %s", want.Stderr)
	}
	cs := connect(t, loggedIn(viaTool))
	res, _ := callTool(t, cs, "sitechorus_apply_segments", map[string]any{"id": 21, "edition": "es", "document": doc, "status": "publish"})
	if res.IsError {
		t.Fatalf("tool: %s", res.Content[0].(*sdk.TextContent).Text)
	}
	gotText := strings.ReplaceAll(res.Content[0].(*sdk.TextContent).Text, viaTool.URL, "SITE")
	wantText := strings.ReplaceAll(strings.TrimSpace(string(want.Stdout)), viaCommand.URL, "SITE")
	if gotText != wantText {
		t.Fatalf("tool and command differ\n--- tool\n%s\n--- command\n%s", gotText, wantText)
	}

	// The local check refuses the same broken document in the same words.
	parts := doc["segments"].([]any)
	parts[0].(map[string]any)["text"] = "<1>broken"
	broken, _ := json.Marshal(doc)
	want = run(ctx, []string{"segments", "apply", "21", "--edition", "es", "--file", "-", "--json"}, strings.NewReader(string(broken)))
	e := refused(t, cs, "sitechorus_apply_segments", map[string]any{"id": 21, "edition": "es", "document": doc})
	var wantErr map[string]any
	if err := json.Unmarshal(want.Stderr, &wantErr); err != nil {
		t.Fatalf("command error: %s", want.Stderr)
	}
	if e["code"] != wantErr["code"] || e["error"] != wantErr["error"] {
		t.Fatalf("tool error %v, command error %v", e, wantErr)
	}

	// The API's own form, without the document's other fields, works too.
	var plain []map[string]any
	for _, p := range parts[1:] {
		p := p.(map[string]any)
		plain = append(plain, map[string]any{"key": p["key"], "hash": p["hash"], "text": p["text"]})
	}
	ok(t, cs, "sitechorus_apply_segments", map[string]any{"id": 21, "edition": "es", "dry_run": true, "document": map[string]any{
		"batch_id": doc["batch_id"], "source_fingerprint": doc["source_fingerprint"], "segments": plain,
	}})
}

func TestErrorsCarryNextStep(t *testing.T) {
	t.Run("without a login", func(t *testing.T) {
		cs := connect(t, nil)
		e := refused(t, cs, "sitechorus_get_status", nil)
		if e["exit_code"] != 3.0 || !strings.Contains(e["error"].(string), "sitechorus login <url>") {
			t.Fatalf("not logged in: %v", e)
		}
		nextStepText(t, e)
	})
	t.Run("a plugin refusal", func(t *testing.T) {
		srv := startFake(t)
		cs := connect(t, loggedIn(srv))
		selection := map[string]any{"editions": []string{"de"}, "status": "missing", "type": "post", "source": "wordpress-ai"}
		id := ok(t, cs, "sitechorus_estimate_job", selection)["estimate"].(map[string]any)["id"]
		srv.Site.Advance(2 * time.Hour)
		selection["confirm_estimate"] = id
		e := refused(t, cs, "sitechorus_create_job", selection)
		if e["code"] != "sitechorus_estimate_expired" || strings.TrimSpace(nextStepText(t, e)) == "" {
			t.Fatalf("expired estimate: %v", e)
		}
	})
	t.Run("a missing object", func(t *testing.T) {
		srv := startFake(t)
		cs := connect(t, loggedIn(srv))
		e := refused(t, cs, "sitechorus_get_content", map[string]any{"id": 9999})
		if e["exit_code"] != 5.0 {
			t.Fatalf("missing post: %v", e)
		}
	})
}

func TestSiteArgumentPicksTheSavedSite(t *testing.T) {
	cs := connect(t, nil)
	e := refused(t, cs, "sitechorus_list_editions", map[string]any{"site": "shop"})
	if !strings.Contains(e["error"].(string), "shop") {
		t.Fatalf("unknown site: %v", e)
	}
}

// The strings tools take what their commands take: context to find texts
// by their gettext context, and plural with one text per form for a text
// with plural forms, which takes exactly one of text and plural.
func TestStringsToolsTakeContextAndPlural(t *testing.T) {
	srv := startFake(t)
	cs := connect(t, loggedIn(srv))
	listed := ok(t, cs, "sitechorus_list_strings", map[string]any{"edition": "de", "context": "button"})
	if items, _ := listed["items"].([]any); len(items) != 2 {
		t.Fatalf("texts by context: %v", listed)
	}
	if got := srv.Site.RequestsFor("GET", "/strings")[0].Query.Get("context"); got != "button" {
		t.Fatalf("sent context %q", got)
	}
	set := ok(t, cs, "sitechorus_set_string", map[string]any{"id": "105", "edition": "de", "plural": []string{"%s Kommentar", "%s Kommentare"}})
	if set["action"] != "translate_string" {
		t.Fatalf("set with plural: %v", set)
	}
	if body := string(srv.Site.RequestsFor("PUT", "/strings/105/translations/de")[0].Body); body != `{"plural":["%s Kommentar","%s Kommentare"]}` {
		t.Fatalf("sent %s", body)
	}
	for _, args := range []map[string]any{
		{"id": "105", "edition": "de", "text": "%s Kommentar", "plural": []string{"%s Kommentar", "%s Kommentare"}},
		{"id": "105", "edition": "de"},
	} {
		if e := refused(t, cs, "sitechorus_set_string", args); e["exit_code"] != float64(1) || !strings.Contains(fmt.Sprint(e["error"]), "--text") || !strings.Contains(fmt.Sprint(e["error"]), "--plural") {
			t.Fatalf("%v: %v", args, e)
		}
	}
	e := refused(t, cs, "sitechorus_set_string", map[string]any{"id": "105", "edition": "de", "text": "%s Kommentar"})
	if e["code"] != "sitechorus_invalid_parameter" || !strings.Contains(nextStepText(t, e), `--plural "<text>" --plural "<text>"`) {
		t.Fatalf("a text for a text with plural forms: %v", e)
	}
}
