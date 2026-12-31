package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// bareList writes the parts of an original as a bare list of {key, hash,
// text}, each text with prefix, as an agent that keeps only those fields
// would send them.
func bareList(t *testing.T, e env, id, edition, prefix, path string) {
	t.Helper()
	res := run(t, e, "segments", "get", id, "--edition", edition, "--json")
	var doc struct {
		Segments []struct {
			Key  string  `json:"key"`
			Hash string  `json:"hash"`
			Text *string `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("segments get: %v\n%s", err, res.Stderr)
	}
	var list []any
	for _, p := range doc.Segments {
		if p.Text != nil {
			list = append(list, map[string]any{"key": p.Key, "hash": p.Hash, "text": prefix + *p.Text})
		}
	}
	writeJSONFile(t, path, list)
}

// TestBareListOfPartsGoldenOutput records segments apply with a bare list
// of {key, hash, text}: sent with the batch of the parts just read, sent a
// second time to publish, refused part by part once the original moved
// on, and a part whose HTML WordPress removed.
func TestBareListOfPartsGoldenOutput(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	dir := t.TempDir()
	list := filepath.Join(dir, "list.json")
	bareList(t, site, "14", "es", "ES: ", list)
	html := filepath.Join(dir, "html.json")
	bareList(t, site, "23", "es", "ES: ", html)
	steps := []struct {
		golden string
		args   []string
		exit   int
		before func()
	}{
		{"segments-apply-bare-list", []string{"segments", "apply", "14", "--edition", "es", "--file", list}, 0, nil},
		{"segments-apply-bare-list-again", []string{"segments", "apply", "14", "--edition", "es", "--file", list, "--status", "publish"}, 0, nil},
		{"segments-apply-bare-list-moved-on", []string{"segments", "apply", "14", "--edition", "es", "--file", list}, 0, func() {
			srv.Site.EditPart(14, "title", "Contact us")
		}},
		{"segments-apply-html-removed", []string{"segments", "apply", "23", "--edition", "es", "--file", html}, 0, func() {
			srv.Site.FilterHTML(23, "es", "title", "script")
		}},
	}
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		res := run(t, site, step.args...)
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
		out = hideFolder(out, dir, "/tmp")
		golden(t, step.golden+".txt", out)
	}
	// Every send carried the batch of the parts read just before it, and
	// none a fingerprint the file did not have.
	for _, body := range sentParts(t, srv.Site, "/content/post/14/translations/es/segments") {
		if body["batch_id"] == nil || body["batch_id"] == "" || body["source_fingerprint"] != nil {
			t.Fatalf("sent %v", body)
		}
	}
}
