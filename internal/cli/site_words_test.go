package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// The real calls of linking, launching and hiding print what the site's
// answer says it did; a plugin that sends no summary gets the CLI's own
// sentences.
func TestRealCallsPrintTheSiteSummary(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"translations", "link", "post", "21", "22:de"}, "Linked \"Plum cake\" (English) and \"Pflaumenkuchen\" (German) as translations of each other.\nMoved \"Pflaumenkuchen\" from English to German first.\nTheir texts and publication states did not change.\n"},
		{[]string{"editions", "launch", "es"}, "Spanish is live at " + strings.TrimPrefix(srv.URL, "http://") + "/es/.\n"},
		{[]string{"editions", "hide", "es"}, "Spanish is hidden. Visitors get a 404 on Spanish pages until you make Spanish live again.\nThe language switcher, the language links and the sitemap leave Spanish out. Search engines drop the Spanish pages over time.\nYour Spanish translations stay.\n"},
		{[]string{"editions", "hide", "es"}, "Nothing changed.\n"},
	} {
		res := run(t, site, tc.args...)
		if res.Exit != 0 || !strings.HasPrefix(res.Stdout, tc.want) {
			t.Fatalf("%v: exit %d\n%s\nwant prefix:\n%s", tc.args, res.Exit, res.Stdout, tc.want)
		}
	}
	// The dry run of the hide prints its facts; the link above added a
	// fifth public German page.
	res := run(t, site, "editions", "hide", "de", "--dry-run")
	if !strings.Contains(res.Stdout, "Visitors get a 404 on German pages until you make German live again. 5 pages and posts are public in German now.\n") {
		t.Fatalf("hide dry run:\n%s", res.Stdout)
	}

	older := loggedIn(srv.MountURL(fakesite.MountOlder))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"translations", "link", "post", "21", "22:de"}, "Linked 2 posts: 21 (en, original), 22 (de).\nMoved post 22 from en to de.\n"},
		{[]string{"editions", "launch", "es"}, "Spanish (es) is now live.\n"},
		{[]string{"editions", "hide", "es"}, "Spanish (es) is now hidden.\n"},
	} {
		res := run(t, older, tc.args...)
		if res.Exit != 0 || res.Stdout != tc.want {
			t.Fatalf("older %v: exit %d\n%q\nwant %q", tc.args, res.Exit, res.Stdout, tc.want)
		}
	}
}

// The real deletes of a language, a link and a token print what the site's
// answer says it did, without the dry run's heading, and a delete's lists
// of items by title follow its sentences. A plugin that sends no summary
// gets the CLI's own sentences. --json prints the site's answer as it came,
// with its summary or without one.
func TestRealDeletesPrintTheSiteSummary(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	moved := "Moved to English:\n  post      Hallo Welt\n  post      Gartennotizen\n  page      Kontakt\n  post      Tomaten gießen\n  post      Rosen schneiden\n  post      Knoblauch pflanzen\n  category  Backen\n"
	for _, tc := range []struct {
		name                   string
		site                   env
		unlink, delete, revoke string
		// The summaries of the --json calls; nil for answers without one.
		unlinkJSON, deleteJSON, revokeJSON []any
	}{
		{
			name:       "summaries",
			site:       loggedIn(srv.URL),
			unlink:     "Took \"Hallo Welt\" out of its translations.\n",
			delete:     "Deleted the language German.\nMoved 7 posts and terms to English.\nVisitors of English now see the 5 pages and posts that are published. 1 is not published.\nIts notes for translators and its texts on 1 image were deleted with it.\n" + moved,
			revoke:     "Disconnected \"CI\". Its tokens stopped working.\n",
			unlinkJSON: []any{"Took \"Backen\" out of its translations."},
			deleteJSON: []any{"Deleted the language Spanish."},
			revokeJSON: []any{"Disconnected \"CI JSON\". Its tokens stopped working."},
		},
		{
			name:   "older plugin",
			site:   loggedIn(srv.MountURL(fakesite.MountOlder)),
			unlink: "Unlinked post 13 from its translations.\nNo translations were left, so the group was removed.\n",
			delete: "Deleted German (de).\nMoved 6 posts and 1 term to English.\n4 first left a translation group that already had a member in English.\n" + moved,
			revoke: "Revoked the token \"CI\". It stops working at once.\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := func(name string) string {
				t.Helper()
				res := run(t, tc.site, "auth", "token", "create", "--name", name, "--scopes", "read", "--json")
				return decodeObject(t, res.Stdout)["connection"].(map[string]any)["id"].(string)
			}
			first, second := token("CI"), token("CI JSON")
			// --json first: the German delete below moves term 9 out of its
			// translations.
			for _, step := range []struct {
				args []string
				want []any
			}{
				{[]string{"translations", "unlink", "term", "9", "--confirm", "--json"}, tc.unlinkJSON},
				{[]string{"editions", "delete", "es", "--delete-content", "--confirm", "--json"}, tc.deleteJSON},
				{[]string{"auth", "token", "revoke", second, "--json"}, tc.revokeJSON},
			} {
				res := run(t, tc.site, step.args...)
				if res.Exit != 0 {
					t.Fatalf("%v: exit %d\n%s", step.args, res.Exit, res.Stderr)
				}
				answer := decodeObject(t, res.Stdout)
				summary, sent := answer["summary"]
				switch {
				case answer["dry_run"] != false:
					t.Errorf("%v: not the real call's answer:\n%s", step.args, res.Stdout)
				case step.want == nil && sent:
					t.Errorf("%v: the answer came without a summary but printed %v", step.args, summary)
				case step.want != nil && fmt.Sprint(summary) != fmt.Sprint(step.want):
					t.Errorf("%v: summary %v, want %v", step.args, summary, step.want)
				}
			}
			for _, step := range []struct {
				args []string
				want string
			}{
				{[]string{"translations", "unlink", "post", "13", "--confirm"}, tc.unlink},
				{[]string{"editions", "delete", "de", "--reassign-to", "en", "--confirm"}, tc.delete},
				{[]string{"auth", "token", "revoke", first}, tc.revoke},
			} {
				res := run(t, tc.site, step.args...)
				if res.Exit != 0 || res.Stdout != step.want || res.Stderr != "" {
					t.Errorf("%v: exit %d\n%s\nwant:\n%s\nstderr: %s", step.args, res.Exit, res.Stdout, step.want, res.Stderr)
				}
			}
		})
	}
}

// A successful answer's next step ends the human view on stdout: "Next:"
// with its sentence and, when it names a command, "Run:" with it.
func TestSuccessfulNextStepsForPeople(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "translations", "add", "21", "--edition", "de")
	if res.Exit != 0 || !strings.HasSuffix(res.Stdout, "\nNext: The German copy is not published yet and still has the English text. Translate its parts next, and publish it with them.\nRun: sitechorus segments get 21 --edition de --json\n") {
		t.Fatalf("translations add:\n%s", res.Stdout)
	}
	if strings.Contains(res.Stderr, "Next:") {
		t.Fatalf("the next step went to stderr:\n%s", res.Stderr)
	}
	if res := run(t, site, "translations", "add", "23", "--edition", "de", "--publish"); strings.Contains(res.Stdout, "Next:") {
		t.Fatalf("a published copy has no next step:\n%s", res.Stdout)
	}

	file, _ := partsFor(t, site, "14", "de")
	res = run(t, site, "segments", "apply", "14", "--edition", "de", "--file", file, "--dry-run")
	want := "Dry run. The site would:\nCreate a German draft of \"Contact\" and link it as its translation.\nApply 4 parts.\nNext: Visitors do not see drafts. To publish the new German translation, send the parts with the status \"publish\" (on the command line: --status publish).\n"
	if res.Stdout != want {
		t.Fatalf("segments apply dry run:\n%s\nwant:\n%s", res.Stdout, want)
	}
	if res := run(t, site, "segments", "apply", "14", "--edition", "de", "--file", file, "--status", "publish"); strings.Contains(res.Stdout, "Next:") {
		t.Fatalf("parts sent with --status publish have no next step:\n%s", res.Stdout)
	}
}

// The delete lists name each moved, trashed and deleted item by its type
// and title, at most 20 per list, under the plugin's summary of the dry run
// and of the real call. An item whose title the login may not read shows
// its ID.
func TestDeleteListsItemsByTitle(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	srv.Site.AddPosts("es", "Receta", 31)
	srv.Site.HideTitle("post", 20)

	res := run(t, site, "editions", "delete", "es", "--reassign-to", "de", "--dry-run")
	lines := strings.Split(strings.TrimSuffix(res.Stdout, "\n"), "\n")
	if res.Exit != 0 || lines[0] != "Dry run. The site would:" || lines[1] != "Delete the language Spanish." || lines[2] != "Move 31 posts and terms to German." || lines[3] != "Visitors of German will see the 31 pages and posts that are published." || lines[4] != "Would move to German:" {
		t.Fatalf("dry run:\n%s", res.Stdout)
	}
	if len(lines) != 5+20+1 || lines[5] != "  post  Receta 1" || lines[24] != "  post  Receta 20" || lines[25] != "  … and 11 more; --json lists them all." {
		t.Fatalf("the list holds %d lines:\n%s", len(lines), res.Stdout)
	}

	res = run(t, site, "editions", "delete", "de", "--delete-content", "--dry-run")
	if !strings.Contains(res.Stdout, "Would move to the trash:\n  post  Hallo Welt\n  post  Gartennotizen\n  page  ID 20\n") || !strings.Contains(res.Stdout, "Would delete:\n  category  Backen\n") {
		t.Fatalf("delete content dry run:\n%s", res.Stdout)
	}

	res = run(t, site, "editions", "delete", "es", "--reassign-to", "de", "--confirm")
	if res.Exit != 0 || !strings.HasPrefix(res.Stdout, "Deleted the language Spanish.\nMoved 31 posts and terms to German.\nVisitors of German now see the 31 pages and posts that are published.\nMoved to German:\n  post  Receta 1\n") || !strings.HasSuffix(res.Stdout, "  … and 11 more; --json lists them all.\n") {
		t.Fatalf("real call:\n%s", res.Stdout)
	}
}

// diff says what baseline: null means: no record to compare with, so no
// change is shown, which does not mean the texts match. A missing
// translation has no such line.
func TestDiffWithoutABaseline(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "diff", "12", "--edition", "de")
	if res.Exit != 0 || res.Stdout != "German version of post 12: not checked yet.\n"+noBaselineLine+"\n" {
		t.Fatalf("diff:\n%s", res.Stdout)
	}
	if res := run(t, site, "diff", "12", "--edition", "es"); strings.Contains(res.Stdout, "no record") {
		t.Fatalf("a missing translation:\n%s", res.Stdout)
	}
	if res := run(t, site, "diff", "40", "--edition", "de"); strings.Contains(res.Stdout, "no record") {
		t.Fatalf("a translation with a baseline:\n%s", res.Stdout)
	}
	res = run(t, site, "diff", "12")
	if !strings.HasSuffix(res.Stdout, "SiteChorus has no record to compare the German translation with, so no change is shown. That does not mean the texts match.\n") {
		t.Fatalf("diff of every language:\n%s", res.Stdout)
	}
}

// coverage labels each row with its kind and prints the site's counting
// sentence; status keeps the kinds apart for people, and its --json adds
// posts, terms and coverage_counted next to the added-up totals.
func TestCoverageAndStatusKeepTheKindsApart(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	res := run(t, site, "coverage", "--edition", "de")
	want := "LANGUAGE  KIND                 UP TO DATE  OUTDATED  MISSING  DRAFT  NOT CHECKED YET  NEEDS A DECISION  WORDS TO TRANSLATE\n" +
		"de        pages and posts               1         2        5      1                1                 1               1,899\n" +
		"de        categories and tags           1         -        2      -                -                 -                   -\n" +
		"Counts published posts and pages, and categories and tags, in rows of their own. Site parts such as templates and menus, and unpublished originals, are not counted. The content list shows them.\n" +
		"\n" +
		"Images with texts in the main language (alt text, caption, title or description):\n" +
		"LANGUAGE  IMAGES  NEED TEXTS\n" +
		"de             3           2\n"
	if res.Stdout != want {
		t.Fatalf("coverage:\n%s\nwant:\n%s", res.Stdout, want)
	}
	if res := run(t, site, "coverage", "--by", "type", "--edition", "de"); strings.Contains(res.Stdout, "KIND") || !strings.Contains(res.Stdout, "TYPE") {
		t.Fatalf("coverage by type:\n%s", res.Stdout)
	}

	status := decodeObject(t, run(t, site, "status", "--json").Stdout)
	if status["coverage_counted"].(map[string]any)["sentence"] == nil {
		t.Fatalf("coverage_counted %v", status["coverage_counted"])
	}
	for _, e := range status["editions"].([]any) {
		edition := e.(map[string]any)
		c := edition["coverage"].(map[string]any)
		posts, terms := c["posts"].(map[string]any), c["terms"].(map[string]any)
		for _, key := range []string{"total", "up_to_date", "outdated", "missing", "draft", "unknown_baseline", "words_to_translate"} {
			if posts[key].(float64)+terms[key].(float64) != c[key].(float64) {
				t.Errorf("%s %s: %v + %v != %v", edition["id"], key, posts[key], terms[key], c[key])
			}
		}
		if posts["kind"] != "post" || terms["kind"] != "term" || c["kind"] != nil {
			t.Errorf("%s: kinds %v %v %v", edition["id"], posts["kind"], terms["kind"], c["kind"])
		}
	}
	people := run(t, site, "status").Stdout
	if !strings.Contains(people, "de         live    /de/     pages and posts               1         2        5      1                1               1,899\n"+
		"                            categories and tags           1         -        2      -                -                   -\n") {
		t.Fatalf("status:\n%s", people)
	}

	// A plugin without coverage has no counting rule either.
	older := decodeObject(t, run(t, loggedIn(srv.MountURL(fakesite.MountOlder)), "status", "--json").Stdout)
	if older["coverage_counted"] != nil || older["coverage_available"] != false {
		t.Fatalf("older plugin: %v %v", older["coverage_counted"], older["coverage_available"])
	}
}

// status --json gives every language its content policy, as a value and in
// the site's sentence, next to its update rule, from the GET /editions call
// it already makes; the sentence is null on a plugin that does not send it.
// The table for people stays as it is.
func TestStatusNamesEachLanguagesContentPolicy(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	for _, tc := range []struct {
		name string
		site *fakesite.Site
		env  env
		text func(language string) any
	}{
		{"summaries", srv.Site, loggedIn(srv.URL), func(language string) any {
			return fmt.Sprintf("%[1]s lists show only %[1]s pages. Where a page has no %[1]s version, the switcher links the %[1]s home.", language)
		}},
		{"older plugin", srv.Mount(fakesite.MountOlder), loggedIn(srv.MountURL(fakesite.MountOlder)), func(string) any { return nil }},
	} {
		tc.site.ResetRequests()
		res := run(t, tc.env, "status", "--json")
		editions, _ := decodeObject(t, res.Stdout)["editions"].([]any)
		if res.Exit != 0 || len(editions) == 0 {
			t.Fatalf("%s: exit %d\n%s", tc.name, res.Exit, res.Stdout)
		}
		for _, raw := range editions {
			e := raw.(map[string]any)
			text, sent := e["content_policy_text"]
			if e["content_policy"] != "hide" || !sent || text != tc.text(e["name"].(string)) || e["update_rule"] != "publish" {
				t.Errorf("%s: %v has content_policy %v, content_policy_text %v (sent %v)", tc.name, e["id"], e["content_policy"], text, sent)
			}
		}
		if n := len(tc.site.RequestsFor("GET", "/editions")); n != 1 {
			t.Errorf("%s: status read the languages %d times", tc.name, n)
		}
	}
	if people := run(t, loggedIn(srv.URL), "status").Stdout; strings.Contains(people, "lists show only") || strings.Contains(people, "hide") {
		t.Fatalf("the table for people shows the content policy:\n%s", people)
	}
}
