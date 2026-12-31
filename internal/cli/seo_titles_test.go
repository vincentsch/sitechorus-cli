package cli

import (
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestSEOTitlesGoldenOutput records the titles several of a language's
// pages share, in human and JSON form: one page of the report, every page
// joined, a language whose titles all differ, and each refusal with its
// exit code, also from a plugin without the report.
func TestSEOTitlesGoldenOutput(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	// Two German titles that two pages each use: "Hallo Welt" by two
	// translations of English originals with different titles, "Kontakt"
	// by a translation and a page written in German.
	srv.Site.RetitlePost(41, "Kontakt")
	srv.Site.RetitlePost(45, "Hallo Welt")
	older := fakesite.Start(t, fakesite.Options{Unbuilt: []string{fakesite.WorkIndexNow}})
	steps := []struct {
		golden string
		env    env
		args   []string
		exit   int
	}{
		{"seo-titles", site, []string{"seo", "titles", "--edition", "de"}, 0},
		{"seo-titles-limit", site, []string{"seo", "titles", "--edition", "de", "--limit", "1"}, 0},
		{"seo-titles-all-json", site, []string{"seo", "titles", "--edition", "de", "--limit", "1", "--all", "--json"}, 0},
		{"seo-titles-none", site, []string{"seo", "titles", "--edition", "en"}, 0},
		{"error-seo-titles-missing-json", site, []string{"seo", "titles", "--edition", "xx", "--json"}, 5},
		{"error-seo-titles-no-edition-json", site, []string{"seo", "titles", "--json"}, 1},
		{"error-seo-titles-limit", site, []string{"seo", "titles", "--edition", "de", "--limit", "0"}, 1},
		{"error-seo-titles-cursor-json", site, []string{"seo", "titles", "--edition", "de", "--cursor", "nope", "--json"}, 1},
		{"error-seo-titles-older", loggedIn(older.URL), []string{"seo", "titles", "--edition", "de"}, 5},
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
		golden(t, step.golden+".txt", out)
	}
	// An original the login may not read keeps its ID and has no title.
	srv.Site.HideTitle("post", 44)
	for _, name := range []string{"seo-titles-unreadable-original", "seo-titles-unreadable-original-json"} {
		args := []string{"seo", "titles", "--edition", "de"}
		if strings.HasSuffix(name, "-json") {
			args = append(args, "--json")
		}
		res := run(t, site, args...)
		if res.Exit != 0 {
			t.Fatalf("%s: exit %d %s", name, res.Exit, res.Stderr)
		}
		golden(t, name+".txt", strings.ReplaceAll("$ sitechorus "+strings.Join(args, " ")+"\n--- stdout\n"+res.Stdout+"--- stderr\n"+res.Stderr, srv.URL, fakeHost))
	}
	all := decodeObject(t, run(t, site, "seo", "titles", "--edition", "de", "--limit", "1", "--all", "--json").Stdout)
	if items, _ := all["items"].([]any); len(items) != 2 || all["next_cursor"] != nil || all["titles"] != float64(2) || all["pages"] != float64(4) {
		t.Fatalf("--all does not join the pages: %v", all)
	}
}
