package cli

import (
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// TestAttentionLinksAndImagesGoldenOutput records, in human and JSON
// form, what needs attention in status and its dismissals, automatic
// translation of new pages, the links and images of a language's pages,
// and image versions with each refusal and its exit code.
func TestAttentionLinksAndImagesGoldenOutput(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	const failedRun = "01JJ0B00000000000000000001"
	steps := []struct {
		golden string
		args   []string
		exit   int
		before func()
	}{
		{"error-translate-failed-for-attention", []string{"translate", "23", "--edition", "es", "--source", "wordpress-ai", "--yes", "--wait"}, 1, func() {
			srv.Site.FailItem(23, "es", "sitechorus_placeholder_mismatch", "The translation did not keep the link markers in 1 part.")
		}},
		{"settings-set-readers-for-attention", []string{"settings", "set", "translation_notes", "--edition", "de", "--readers", "Austria"}, 0, func() {
			srv.Site.SetAutoTranslateNew("de", "wordpress-ai", runsClock())
		}},
		{"status-attention", []string{"status"}, 0, nil},
		{"status-attention-json", []string{"status", "--json"}, 0, nil},
		{"editions-show-automatic", []string{"editions", "show", "de"}, 0, nil},
		{"jobs-dismiss-dry-run", []string{"jobs", "dismiss", failedRun, "--dry-run"}, 0, nil},
		{"jobs-dismiss", []string{"jobs", "dismiss", failedRun}, 0, nil},
		{"jobs-dismiss-nothing", []string{"jobs", "dismiss", failedRun}, 0, nil},
		{"jobs-dismiss-json", []string{"jobs", "dismiss", failedRun, "--json"}, 0, nil},
		{"error-jobs-dismiss-missing-json", []string{"jobs", "dismiss", "01JJ0B99999999999999999999", "--json"}, 5, nil},
		{"editions-dismiss-offer-dry-run", []string{"editions", "dismiss-offer", "de", "--dry-run"}, 0, nil},
		{"editions-dismiss-offer", []string{"editions", "dismiss-offer", "de"}, 0, nil},
		{"editions-dismiss-offer-nothing-json", []string{"editions", "dismiss-offer", "de", "--json"}, 0, nil},
		{"error-editions-dismiss-offer-missing", []string{"editions", "dismiss-offer", "xx"}, 5, nil},
		{"status-attention-dismissed", []string{"status"}, 0, nil},
		{"seo-links", []string{"seo", "links", "--edition", "de"}, 0, nil},
		{"seo-links-json", []string{"seo", "links", "--edition", "es", "--json"}, 0, nil},
		{"error-seo-links-missing-json", []string{"seo", "links", "--edition", "xx", "--json"}, 5, nil},
		{"error-seo-links-no-edition", []string{"seo", "links"}, 1, nil},
		{"seo-images", []string{"seo", "images", "--edition", "es", "--limit", "2"}, 0, nil},
		{"seo-images-all-json", []string{"seo", "images", "--edition", "es", "--all", "--json"}, 0, nil},
		// While the index is built, the reports never say that a
		// language has no links or images.
		{"seo-links-building", []string{"seo", "links", "--edition", "de"}, 0, func() { srv.Site.BuildIndex(3) }},
		{"seo-links-listing", []string{"seo", "links", "--edition", "es"}, 0, func() { srv.Site.BuildIndex(-1) }},
		{"seo-images-building", []string{"seo", "images", "--edition", "es", "--limit", "2"}, 0, func() { srv.Site.BuildIndex(3) }},
		{"seo-links-built", []string{"seo", "links", "--edition", "de"}, 0, func() { srv.Site.BuildIndex(0) }},
		{"media-versions", []string{"media", "versions", "70"}, 0, nil},
		{"media-versions-json", []string{"media", "versions", "73", "--json"}, 0, nil},
		{"media-set-version-dry-run", []string{"media", "set-version", "71", "--edition", "de", "--image", "72", "--dry-run"}, 0, nil},
		{"media-set-version", []string{"media", "set-version", "71", "--edition", "de", "--image", "72"}, 0, nil},
		{"media-set-version-same", []string{"media", "set-version", "71", "--edition", "de", "--image", "72"}, 0, nil},
		{"media-set-version-json", []string{"media", "set-version", "70", "--edition", "es", "--image", "72", "--json"}, 0, nil},
		{"error-media-set-version-same-image", []string{"media", "set-version", "70", "--edition", "es", "--image", "70"}, 1, nil},
		{"error-media-set-version-unknown-image-json", []string{"media", "set-version", "70", "--edition", "es", "--image", "999", "--json"}, 1, nil},
		{"error-media-set-version-not-image", []string{"media", "set-version", "70", "--edition", "es", "--image", "75"}, 1, nil},
		{"error-media-set-version-chained", []string{"media", "set-version", "73", "--edition", "es", "--image", "74"}, 1, nil},
		{"error-media-set-version-taken-json", []string{"media", "set-version", "74", "--edition", "es", "--image", "72", "--json"}, 1, nil},
		{"error-media-set-version-main", []string{"media", "set-version", "70", "--edition", "en", "--image", "74"}, 1, nil},
		{"error-media-set-version-missing-image-json", []string{"media", "set-version", "999", "--edition", "de", "--image", "74", "--json"}, 5, nil},
		{"error-media-set-version-missing-language", []string{"media", "set-version", "70", "--edition", "xx", "--image", "74"}, 5, nil},
		{"error-media-set-version-full", []string{"media", "set-version", "71", "--edition", "es", "--image", "74"}, 1, func() {
			if res := run(t, site, "media", "set-version", "70", "--edition", "empty", "--image", "74"); res.Exit != 0 {
				t.Fatalf("fourth version: %s", res.Stderr)
			}
		}},
		{"error-media-versions-forbidden-json", []string{"media", "versions", "74", "--json"}, 4, func() {
			srv.Site.QueueFaults("GET", "/media/74/versions", fakesite.Fault{Status: 403, Code: "sitechorus_forbidden_objects", Message: "You may not read the image version of this image.", Details: map[string]any{"objects": []any{map[string]any{"kind": "media", "id": 72}}}})
		}},
		{"error-media-set-version-no-image", []string{"media", "set-version", "70", "--edition", "es"}, 1, nil},
		{"media-remove-version-dry-run", []string{"media", "remove-version", "70", "--edition", "de", "--dry-run"}, 0, nil},
		{"media-remove-version", []string{"media", "remove-version", "70", "--edition", "de"}, 0, nil},
		{"media-remove-version-nothing-json", []string{"media", "remove-version", "70", "--edition", "de", "--json"}, 0, nil},
	}
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		res := runWith(t, site, "", step.args...)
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
