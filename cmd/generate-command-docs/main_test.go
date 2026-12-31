package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/version"
)

func TestReferenceDriftAndPruning(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("docs", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("docs/guide.md", []byte("handwritten"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(false); err != nil {
		t.Fatal(err)
	}
	if err := generate(true); err != nil {
		t.Fatal(err)
	}
	first := reference()
	for _, want := range []string{"--idempotency-key string", "key:=value", "sitechorus api post <path>", "## Related commands"} {
		if !strings.Contains(first["sitechorus_api_post.md"], want) {
			t.Fatalf("api post page misses %q", want)
		}
	}
	if strings.Contains(first["sitechorus_api_post.md"], "\nRelated commands:\n") {
		t.Fatal("help-only related list leaked into the page")
	}
	page := filepath.Join("docs", "reference", "sitechorus_api_get.md")
	if err := os.WriteFile(page, []byte("drift"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(true); err == nil {
		t.Fatal("check accepted stale content")
	}
	if b, err := os.ReadFile(page); err != nil || string(b) != "drift" {
		t.Fatal("check modified content")
	}
	orphan := "docs/reference/obsolete.md"
	if err := os.WriteFile(orphan, []byte("obsolete"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("orphan was not pruned")
	}
	// The reference must not depend on build metadata.
	originalVersion, originalCommit := version.Version, version.Commit
	t.Cleanup(func() { version.Version, version.Commit = originalVersion, originalCommit })
	version.Version, version.Commit = "9.8.7", "another"
	if err := generate(true); err != nil {
		t.Fatal("reference depends on build metadata:", err)
	}
	if b, err := os.ReadFile("docs/guide.md"); err != nil || string(b) != "handwritten" {
		t.Fatal("handwritten file changed")
	}
}
