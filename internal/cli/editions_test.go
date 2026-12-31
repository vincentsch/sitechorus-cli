package cli

import (
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// assertCancelled checks the answer to a person who said no at a question:
// exit 1, stdout empty, the message, and no next step, because nothing in
// the command line was wrong.
func assertCancelled(t *testing.T, res testutil.Result, message string) {
	t.Helper()
	if res.Exit != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, "Error: "+message+"\n") || strings.Contains(res.Stderr, "Next:") {
		t.Fatalf("declined: exit %d\nstdout: %s\nstderr: %s", res.Exit, res.Stdout, res.Stderr)
	}
}

// runAnswering runs sitechorus as a person at a terminal who types stdin
// into the questions.
func runAnswering(t *testing.T, e env, stdin string, args ...string) testutil.Result {
	t.Helper()
	dir := t.TempDir()
	return runApp(testApp(), testutil.Options{
		Stdin:         strings.NewReader(stdin),
		LookupEnv:     func(k string) (string, bool) { v, ok := e[k]; return v, ok },
		UserConfigDir: func() (string, error) { return dir, nil },
		TerminalSet:   true,
		Terminal:      true,
	}, args...)
}

// TestSiteCommandsGoldenOutput records the editions, content and
// translations commands in one session against one fake site, in human and
// JSON form, with their dry runs and the plugin's refusals. Each step sees
// the changes of the steps before it.
func TestSiteCommandsGoldenOutput(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	readOnly := loggedIn(srv.MountURL(fakesite.MountReadOnly))
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
	}{
		{"editions-list", site, []string{"editions", "list"}, 0},
		{"editions-list-json", site, []string{"editions", "list", "--json"}, 0},
		{"editions-list-page", site, []string{"editions", "list", "--limit", "2"}, 0},
		{"editions-list-all-json", site, []string{"editions", "list", "--limit", "2", "--all", "--json"}, 0},
		{"editions-show", site, []string{"editions", "show", "de"}, 0},
		{"editions-show-json", site, []string{"editions", "show", "de", "--json"}, 0},
		{"error-editions-show-missing-json", site, []string{"editions", "show", "missing", "--json"}, 5},
		{"editions-create-dry-run", site, []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--dry-run"}, 0},
		{"editions-create-dry-run-json", site, []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--dry-run", "--json"}, 0},
		{"editions-create", site, []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--native-name", "Français"}, 0},
		{"editions-create-json", site, []string{"editions", "create", "it", "--language", "it", "--locale", "it_IT", "--name", "Italian", "--prefix", "italiano", "--json"}, 0},
		{"error-editions-create-exists-json", site, []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--json"}, 1},
		{"error-editions-create-scope", readOnly, []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French"}, 4},
		{"editions-update-dry-run", site, []string{"editions", "update", "fr", "--name", "French (France)", "--domain", "fr.example.com", "--dry-run"}, 0},
		{"editions-update", site, []string{"editions", "update", "fr", "--name", "French (France)", "--fallback-edition", "en"}, 0},
		{"editions-update-json", site, []string{"editions", "update", "fr", "--fallback-edition=", "--json"}, 0},
		{"editions-update-unchanged", site, []string{"editions", "update", "fr", "--name", "French (France)"}, 0},
		{"editions-update-unchanged-json", site, []string{"editions", "update", "fr", "--name", "French (France)", "--json"}, 0},
		{"error-editions-update-root", site, []string{"editions", "update", "fr", "--root"}, 1},
		{"editions-launch-dry-run", site, []string{"editions", "launch", "fr", "--dry-run"}, 0},
		{"editions-launch", site, []string{"editions", "launch", "fr"}, 0},
		{"editions-launch-json", site, []string{"editions", "launch", "fr", "--json"}, 0},
		{"editions-hide-dry-run", site, []string{"editions", "hide", "fr", "--dry-run"}, 0},
		{"editions-hide", site, []string{"editions", "hide", "fr"}, 0},
		{"error-editions-hide-main-json", site, []string{"editions", "hide", "en", "--json"}, 1},
		{"editions-reorder-dry-run", site, []string{"editions", "reorder", "en", "fr", "de", "es", "it", "empty", "--dry-run"}, 0},
		{"editions-reorder", site, []string{"editions", "reorder", "en", "fr", "de", "es", "it", "empty"}, 0},
		{"editions-reorder-json", site, []string{"editions", "reorder", "en", "fr", "de", "es", "it", "empty", "--json"}, 0},
		{"error-editions-reorder-incomplete", site, []string{"editions", "reorder", "en", "de"}, 1},
		{"error-editions-reorder-incomplete-json", site, []string{"editions", "reorder", "en", "de", "--json"}, 1},
		{"error-editions-delete-has-content", site, []string{"editions", "delete", "de", "--dry-run"}, 1},
		{"error-editions-delete-main-json", site, []string{"editions", "delete", "en", "--confirm", "--json"}, 1},
		{"error-editions-delete-no-confirm", site, []string{"editions", "delete", "empty"}, 1},
		{"error-editions-delete-no-confirm-json", site, []string{"editions", "delete", "empty", "--json"}, 1},
		{"editions-delete-dry-run", site, []string{"editions", "delete", "de", "--reassign-to", "en", "--dry-run"}, 0},
		{"editions-delete-dry-run-json", site, []string{"editions", "delete", "de", "--reassign-to", "en", "--dry-run", "--json"}, 0},
		{"editions-delete-content-dry-run", site, []string{"editions", "delete", "de", "--delete-content", "--dry-run"}, 0},
		{"editions-delete", site, []string{"editions", "delete", "empty", "--confirm"}, 0},
		{"editions-delete-json", site, []string{"editions", "delete", "it", "--confirm", "--json"}, 0},
		{"content-list", site, []string{"content", "list"}, 0},
		{"content-list-page-json", site, []string{"content", "list", "--limit", "2", "--json"}, 0},
		{"content-list-page", site, []string{"content", "list", "--limit", "2"}, 0},
		{"content-list-all-json", site, []string{"content", "list", "--kind", "post", "--limit", "3", "--all", "--json"}, 0},
		{"content-list-edition", site, []string{"content", "list", "--edition", "de"}, 0},
		{"content-list-missing", site, []string{"content", "list", "--edition", "de", "--status", "missing"}, 0},
		{"content-list-missing-json", site, []string{"content", "list", "--edition", "de", "--status", "missing", "--kind", "term", "--json"}, 0},
		{"content-list-draft", site, []string{"content", "list", "--edition", "de", "--status", "draft"}, 0},
		{"content-list-terms", site, []string{"content", "list", "--kind", "term", "--type", "category", "--search", "gar"}, 0},
		{"content-list-empty", site, []string{"content", "list", "--search", "nothing like this"}, 0},
		{"error-content-list-filter", site, []string{"content", "list", "--status", "missing"}, 1},
		{"error-content-list-filter-json", site, []string{"content", "list", "--status", "missing", "--json"}, 1},
		{"content-show", site, []string{"content", "show", "13"}, 0},
		{"content-show-json", site, []string{"content", "show", "post", "13", "--json"}, 0},
		{"content-show-term", site, []string{"content", "show", "term", "7"}, 0},
		{"error-content-show-missing-json", site, []string{"content", "show", "999", "--json"}, 5},
		{"translations-link-dry-run", site, []string{"translations", "link", "post", "21", "22:de", "--dry-run"}, 0},
		{"translations-link-dry-run-json", site, []string{"translations", "link", "post", "21", "22:de", "--dry-run", "--json"}, 0},
		{"translations-link", site, []string{"translations", "link", "post", "21", "22:de"}, 0},
		{"translations-link-unchanged", site, []string{"translations", "link", "post", "21", "22"}, 0},
		{"translations-link-join", site, []string{"translations", "link", "post", "12", "23:es"}, 0},
		{"translations-link-term-json", site, []string{"translations", "link", "term", "7", "8:de", "--json"}, 0},
		{"error-translations-link-merge", site, []string{"translations", "link", "post", "12", "21"}, 1},
		{"translations-unlink-dry-run", site, []string{"translations", "unlink", "post", "22", "--dry-run"}, 0},
		{"translations-unlink-dry-run-json", site, []string{"translations", "unlink", "post", "22", "--dry-run", "--json"}, 0},
		{"error-translations-unlink-no-confirm-json", site, []string{"translations", "unlink", "post", "22", "--json"}, 1},
		{"translations-unlink-json", site, []string{"translations", "unlink", "post", "22", "--confirm", "--json"}, 0},
		{"translations-unlink-term", site, []string{"translations", "unlink", "term", "8", "--confirm"}, 0},
		{"translations-unlink-original", site, []string{"translations", "unlink", "post", "12", "--confirm"}, 0},
		{"error-translations-unlink-not-linked", site, []string{"translations", "unlink", "post", "22", "--confirm"}, 1},
		{"error-translations-unlink-not-linked-json", site, []string{"translations", "unlink", "term", "8", "--confirm", "--json"}, 1},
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
		golden(t, step.golden+".txt", out)
	}
}

// TestSiteCommandRequests checks the requests the commands send: the
// edition bodies with their address objects, only the given fields on
// update, a cleared fallback as null, the reorder list, the group members
// and the content filters.
func TestSiteCommandRequests(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	last := func(method, route string) fakesite.Request {
		t.Helper()
		reqs := srv.Site.RequestsFor(method, route)
		if len(reqs) == 0 {
			t.Fatalf("no %s %s was sent", method, route)
		}
		return reqs[len(reqs)-1]
	}
	must := func(args ...string) {
		t.Helper()
		if res := run(t, site, args...); res.Exit != 0 {
			t.Fatalf("%v: exit %d\n%s", args, res.Exit, res.Stderr)
		}
	}
	for _, tc := range []struct {
		args          []string
		method, route string
		body, url     string
	}{
		{
			args:   []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French"},
			method: "POST", route: "/editions",
			body: `{"id":"fr","language":"fr","locale":"fr_FR","name":"French"}`,
		},
		{
			args:   []string{"editions", "create", "pt-br", "--language", "pt-BR", "--locale", "pt_BR", "--name", "Portuguese", "--native-name", "Português", "--direction", "ltr", "--prefix", "br", "--fallback-edition", "en"},
			method: "POST", route: "/editions",
			body: `{"address":{"mode":"prefix","prefix":"br"},"direction":"ltr","fallback_edition":"en","id":"pt-br","language":"pt-BR","locale":"pt_BR","name":"Portuguese","native_name":"Português"}`,
		},
		{
			args:   []string{"editions", "create", "ar", "--language", "ar", "--locale", "ar", "--name", "Arabic", "--direction", "rtl", "--domain", "ar.example.com", "--fallback-edition="},
			method: "POST", route: "/editions",
			body: `{"address":{"domain":"ar.example.com","mode":"domain"},"direction":"rtl","fallback_edition":null,"id":"ar","language":"ar","locale":"ar","name":"Arabic"}`,
		},
		{
			args:   []string{"editions", "update", "fr", "--name", "Français"},
			method: "PATCH", route: "/editions/fr",
			body: `{"name":"Français"}`,
		},
		{
			args:   []string{"editions", "update", "fr", "--domain", "fr.example.com", "--fallback-edition", "en"},
			method: "PATCH", route: "/editions/fr",
			body: `{"address":{"domain":"fr.example.com","mode":"domain"},"fallback_edition":"en"}`,
		},
		{
			args:   []string{"editions", "update", "fr", "--fallback-edition="},
			method: "PATCH", route: "/editions/fr",
			body: `{"fallback_edition":null}`,
		},
		{
			args:   []string{"editions", "update", "en", "--root"},
			method: "PATCH", route: "/editions/en",
			body: `{"address":{"mode":"root"}}`,
		},
		{
			args:   []string{"editions", "launch", "fr"},
			method: "POST", route: "/editions/fr/launch",
			url: "/wp-json/sitechorus/v1/editions/fr/launch?_locale=user",
		},
		{
			args:   []string{"editions", "reorder", "en", "fr", "de", "es", "empty", "pt-br", "ar"},
			method: "POST", route: "/editions/reorder",
			body: `{"editions":["en","fr","de","es","empty","pt-br","ar"]}`,
		},
		{
			args:   []string{"translations", "link", "post", "12", "23:es"},
			method: "POST", route: "/groups",
			body: `{"members":[{"kind":"post","id":12},{"kind":"post","id":23,"edition":"es"}]}`,
		},
		{
			args:   []string{"content", "list", "--edition", "de", "--status", "missing", "--kind", "term", "--type", "category", "--search", "gar", "--limit", "5"},
			method: "GET", route: "/content",
			url: "/wp-json/sitechorus/v1/content?edition=de&status=missing&kind=term&taxonomy=category&search=gar&limit=5&_locale=user",
		},
		{
			args:   []string{"content", "list", "--type", "page", "--modified-after", "2026-10-01T00:00:00Z"},
			method: "GET", route: "/content",
			url: "/wp-json/sitechorus/v1/content?post_type=page&modified_after=2026-10-01T00%3A00%3A00Z&_locale=user",
		},
		{
			args:   []string{"editions", "delete", "es", "--reassign-to", "en", "--confirm"},
			method: "DELETE", route: "/editions/es",
			url: "/wp-json/sitechorus/v1/editions/es?reassign_to=en&_locale=user",
		},
	} {
		must(tc.args...)
		r := last(tc.method, tc.route)
		if tc.body != "" && string(r.Body) != tc.body {
			t.Errorf("%v sent the body\n%s\nwant\n%s", tc.args, r.Body, tc.body)
		}
		if tc.url != "" && r.URL != tc.url {
			t.Errorf("%v sent %s, want %s", tc.args, r.URL, tc.url)
		}
		write := tc.method != "GET"
		if key := r.Header.Get("Idempotency-Key"); write != strings.HasPrefix(key, "sitechorus-") {
			t.Errorf("%v: idempotency key %q", tc.args, key)
		}
		if write && r.Query.Has("dry_run") {
			t.Errorf("%v: the real call asked for a dry run", tc.args)
		}
	}

	// Every write accepts --dry-run and sends the plugin's dry run.
	srv.Site.ResetRequests()
	for _, args := range [][]string{
		{"editions", "create", "nl", "--language", "nl", "--locale", "nl_NL", "--name", "Dutch"},
		{"editions", "update", "fr", "--name", "Frans"},
		{"editions", "launch", "fr"},
		{"editions", "hide", "de"},
		{"editions", "reorder", "en", "de", "fr", "empty", "pt-br", "ar"},
		{"editions", "delete", "fr"},
		{"translations", "link", "post", "21", "22:de"},
		{"translations", "unlink", "post", "13"},
	} {
		before := len(srv.Site.Requests())
		res := run(t, site, append(args, "--dry-run")...)
		if res.Exit != 0 || !strings.Contains(res.Stderr, "Nothing was changed.") {
			t.Fatalf("%v --dry-run: exit %d\n%s", args, res.Exit, res.Stderr)
		}
		for _, r := range srv.Site.Requests()[before:] {
			if r.Method != "GET" && r.Query.Get("dry_run") != "true" {
				t.Fatalf("%v --dry-run sent a real %s %s", args, r.Method, r.URL)
			}
		}
	}
	res := run(t, site, "editions", "show", "nl")
	if res.Exit != 5 {
		t.Fatalf("the dry run created an edition: exit %d", res.Exit)
	}
	res = run(t, site, "content", "show", "22", "--json")
	if v := decode(t, res.Stdout); v["group"] != nil || v["edition"] != "en" {
		t.Fatalf("the dry run linked post 22: %v", v)
	}
}

// TestDestructiveCommandsAsk checks editions delete and translations unlink:
// without a way to ask and without --confirm they send nothing; --confirm
// previews with the plugin's dry run and then makes the real call; in
// machine mode stdout holds only the final report; and a person at a
// terminal sees the preview and the question on stderr.
func TestDestructiveCommandsAsk(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	sentReal := func(method, route string) int {
		n := 0
		for _, r := range srv.Site.RequestsFor(method, route) {
			if !r.Query.Has("dry_run") {
				n++
			}
		}
		return n
	}

	for _, args := range [][]string{
		{"editions", "delete", "empty"},
		{"editions", "delete", "empty", "--no-prompt"},
		{"editions", "delete", "empty", "--json"},
		{"translations", "unlink", "post", "13"},
		{"translations", "unlink", "post", "13", "--no-prompt"},
		{"translations", "unlink", "term", "9", "--json"},
	} {
		srv.Site.ResetRequests()
		res := run(t, site, args...)
		if res.Exit != 1 || !strings.Contains(res.Stderr, "--confirm") || res.Stdout != "" {
			t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, res.Exit, res.Stdout, res.Stderr)
		}
		if n := len(srv.Site.Requests()); n != 0 {
			t.Fatalf("%v: %d requests were sent without confirmation", args, n)
		}
	}
	// --no-prompt also refuses at a terminal.
	srv.Site.ResetRequests()
	if res := runAnswering(t, site, "1\n", "editions", "delete", "empty", "--no-prompt"); res.Exit != 1 || len(srv.Site.Requests()) != 0 {
		t.Fatalf("--no-prompt at a terminal: exit %d, %d requests", res.Exit, len(srv.Site.Requests()))
	}

	t.Run("a confirmed delete previews first and prints one JSON value", func(t *testing.T) {
		srv.Site.ResetRequests()
		res := run(t, site, "editions", "delete", "es", "--confirm", "--json")
		if res.Exit != 0 || res.Stderr != "" {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		report := decode(t, res.Stdout)
		if report["dry_run"] != false || report["action"] != "delete" {
			t.Fatalf("stdout is not the final report: %v", report)
		}
		reqs := srv.Site.RequestsFor("DELETE", "/editions/es")
		if len(reqs) != 2 || reqs[0].Query.Get("dry_run") != "true" || reqs[1].Query.Has("dry_run") {
			t.Fatalf("want a dry run, then the real call; got %d requests", len(reqs))
		}
	})

	t.Run("a confirmed unlink prints one JSON value", func(t *testing.T) {
		srv.Site.ResetRequests()
		res := run(t, site, "translations", "unlink", "term", "9", "--confirm", "--json")
		if res.Exit != 0 || res.Stderr != "" {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if report := decode(t, res.Stdout); report["dry_run"] != false || report["action"] != "unlink" {
			t.Fatalf("stdout is not the final report: %v", report)
		}
		route := "/groups/01JGR0VP000000000000000003/members/term/9"
		if n := len(srv.Site.RequestsFor("DELETE", route)); n != 2 || sentReal("DELETE", route) != 1 {
			t.Fatalf("want a dry run and one real call, got %d requests", n)
		}
	})

	t.Run("--dry-run prints only the dry run", func(t *testing.T) {
		srv.Site.ResetRequests()
		res := run(t, site, "editions", "delete", "de", "--delete-content", "--dry-run", "--json")
		if res.Exit != 0 || res.Stderr != "" {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if report := decode(t, res.Stdout); report["dry_run"] != true {
			t.Fatalf("not the dry run: %v", report)
		}
		if n := len(srv.Site.RequestsFor("DELETE", "/editions/de")); n != 1 || sentReal("DELETE", "/editions/de") != 0 {
			t.Fatalf("%d requests", n)
		}
	})

	t.Run("a refused preview stops before the real call", func(t *testing.T) {
		srv.Site.ResetRequests()
		res := run(t, site, "editions", "delete", "de", "--confirm")
		if res.Exit != 1 || !strings.Contains(res.Stderr, "still has content") {
			t.Fatalf("exit %d\n%s", res.Exit, res.Stderr)
		}
		if sentReal("DELETE", "/editions/de") != 0 {
			t.Fatal("the real delete was sent after a refused dry run")
		}
	})

	t.Run("a person at a terminal sees the preview and the question", func(t *testing.T) {
		srv.Site.ResetRequests()
		res := runAnswering(t, site, "2\n", "translations", "unlink", "post", "13", "--no-ansi")
		assertCancelled(t, res, "Cancelled. Nothing was changed.")
		for _, want := range []string{
			"Take \"Hallo Welt\" out of its translations.\n",
			"About to unlink post 13 from its translations.",
		} {
			if !strings.Contains(res.Stderr, want) {
				t.Fatalf("stderr lacks %q:\n%s", want, res.Stderr)
			}
		}
		if sentReal("DELETE", "/groups/01JGR0VP000000000000000001/members/post/13") != 0 {
			t.Fatal("a declined unlink was sent")
		}

		res = runAnswering(t, site, "1\n", "editions", "delete", "de", "--reassign-to", "en", "--no-ansi")
		if res.Exit != 0 {
			t.Fatalf("confirmed: exit %d\n%s", res.Exit, res.Stderr)
		}
		// The preview is the plugin's summary, which only counts, followed
		// by the items by title; the final report is the real call's own
		// summary, in the past tense, with the items listed again, as done.
		if !strings.HasPrefix(res.Stderr, "Dry run. The site would:\nDelete the language German.\nMove 7 posts and terms to English.\nVisitors of English will see the 5 pages and posts that are published. 1 is not published.\nIts notes for translators and its texts on 1 image are deleted with it.\nWould move to English:\n  post      Hallo Welt\n") || !strings.Contains(res.Stderr, "About to delete the edition German (de).") {
			t.Fatalf("preview and question:\n%s", res.Stderr)
		}
		if !strings.HasPrefix(res.Stdout, "Deleted the language German.\nMoved 7 posts and terms to English.\nVisitors of English now see the 5 pages and posts that are published. 1 is not published.\nIts notes for translators and its texts on 1 image were deleted with it.\nMoved to English:\n  post      Hallo Welt\n") || !strings.Contains(res.Stdout, "  category  Backen\n") || strings.Contains(res.Stdout, "Dry run.") {
			t.Fatalf("final report:\n%s", res.Stdout)
		}
		if run(t, site, "editions", "show", "de").Exit != 5 {
			t.Fatal("the edition still exists")
		}
	})
}

// TestSiteCommandUsageErrors checks that bad flags and arguments exit 1
// before anything is sent.
func TestSiteCommandUsageErrors(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR"}, "name"},
		{[]string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", " "}, "--name"},
		{[]string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR", "--name", "French", "--prefix", "fr", "--domain", "fr.example.com"}, "only one of --prefix and --domain"},
		{[]string{"editions", "update", "fr", "--prefix", "fr", "--root"}, "only one of --prefix, --domain and --root"},
		{[]string{"editions", "update", "fr", "--domain", "fr.example.com", "--root"}, "only one of"},
		{[]string{"editions", "update", "fr"}, "at least one change"},
		{[]string{"editions", "update", "fr", "--direction", "up"}, "ltr or rtl"},
		{[]string{"editions", "show", "../me"}, "not an edition ID"},
		{[]string{"editions", "delete", "fr", "--reassign-to", "en", "--delete-content", "--confirm"}, "not both"},
		{[]string{"editions", "reorder"}, "arg"},
		{[]string{"content", "list", "--kind", "page"}, "post or term"},
		{[]string{"content", "list", "--limit", "500"}, "--limit"},
		{[]string{"content", "show", "page", "12"}, "post or term"},
		{[]string{"content", "show", "post", "abc"}, "not a post ID"},
		{[]string{"translations", "link", "post", "12"}, "at least two members"},
		{[]string{"translations", "link", "post", "12", "x:de"}, "not a member"},
		{[]string{"translations", "link", "post", "12", "34:"}, "not a member"},
		{[]string{"translations", "link", "page", "12", "34"}, "post or term"},
		{[]string{"translations", "unlink", "post", "0", "--confirm"}, "not a post ID"},
	} {
		res := run(t, site, tc.args...)
		if res.Exit != 1 || !strings.Contains(res.Stderr, tc.want) {
			t.Errorf("%v: exit %d, want 1 with %q\n%s", tc.args, res.Exit, tc.want, res.Stderr)
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests were sent", n)
	}
	// Usage errors come before the login check.
	if res := run(t, nil, "editions", "update", "fr"); res.Exit != 1 {
		t.Fatalf("without a login: exit %d", res.Exit)
	}
	if res := run(t, nil, "editions", "list"); res.Exit != 3 || !strings.Contains(res.Stderr, "sitechorus login") {
		t.Fatalf("site command without a login: exit %d\n%s", res.Exit, res.Stderr)
	}
}

// content list shows each item's POST STATUS, and with --status says how
// many of the listed originals are not published, which runs with
// --status leave out. --json passes the site's rows on as they came.
func TestContentListNamesUnpublishedOriginals(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.SetPostStatus(21, "draft")
	srv.Site.SetPostStatus(23, "pending")
	for _, step := range []struct {
		golden string
		args   []string
	}{
		{"content-list-unpublished", []string{"content", "list", "--edition", "de", "--status", "missing"}},
		{"content-list-unpublished-json", []string{"content", "list", "--edition", "de", "--status", "missing", "--limit", "2", "--json"}},
		{"content-list-unpublished-one", []string{"content", "list", "--edition", "de", "--status", "missing", "--search", "Rye"}},
		{"content-list-unpublished-without-status", []string{"content", "list", "--kind", "post", "--search", "e", "--limit", "4"}},
	} {
		res := run(t, site, step.args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d\n%s", step.golden, res.Exit, res.Stderr)
		}
		golden(t, step.golden+".txt", "$ sitechorus "+strings.Join(step.args, " ")+"\n--- stdout\n"+res.Stdout+"--- stderr\n"+res.Stderr)
	}
	for _, args := range [][]string{
		{"content", "list", "--edition", "de", "--status", "missing", "--kind", "term"},
		{"content", "list", "--kind", "post"},
	} {
		if res := run(t, site, args...); res.Exit != 0 || strings.Contains(res.Stdout, "not published") {
			t.Fatalf("%v: no sentence without unpublished originals or without --status:\n%s", args, res.Stdout)
		}
	}
}

// The lists of what moves to another language name the slug a site part
// gets there, on the dry run and the real call.
func TestMovedSitePartsNameTheirNewSlug(t *testing.T) {
	site := func(t *testing.T) *fakesite.Server {
		srv := fakesite.Start(t, fakesite.Options{})
		srv.Site.MakeSitePart(20, "Header", "de-header")
		srv.Site.MakeSitePart(13, "Footer", "")
		srv.Site.MakeSitePart(22, "Header", "")
		return srv
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"editions", "delete", "de", "--reassign-to", "es", "--confirm"}, "  wp_template_part  Header (new slug: de-header)\n"},
		{[]string{"translations", "link", "post", "22", "20:es"}, "New slug of \"Header\" in es: de-header\n"},
	} {
		for _, dryRun := range []bool{true, false} {
			args := tc.args
			if dryRun {
				args = append(append([]string{}, args...), "--dry-run")
			}
			res := run(t, loggedIn(site(t).URL), args...)
			if res.Exit != 0 || !strings.Contains(res.Stdout, tc.want) || strings.Count(res.Stdout, "new slug")+strings.Count(res.Stdout, "New slug") != 1 {
				t.Errorf("%v: exit %d\n%s\n%s", args, res.Exit, res.Stdout, res.Stderr)
			}
		}
	}
}
