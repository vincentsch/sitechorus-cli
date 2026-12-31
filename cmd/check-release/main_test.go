package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCheckRelease(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "Test")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "test@example.com")
	}
	do := func(args ...string) {
		t.Helper()
		if _, err := git(args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(version string) (string, error) {
		var out strings.Builder
		err := run([]string{"-version", version, "-notes", "notes.md"}, &out)
		return out.String(), err
	}
	if err := os.WriteFile("CHANGELOG.md", []byte("# Changelog\n\n## 0.2.0 - 2026-12-29\n\n- Second.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	do("init", "-q")
	do("add", ".")
	do("commit", "-q", "-m", "First")

	for _, version := range []string{"0.2.0", "v0.2.0"} {
		out, err := check(version)
		notes, _ := os.ReadFile("notes.md")
		if err != nil || out != "0.2.0\n" || string(notes) != "- Second.\n" {
			t.Fatalf("%s: %q, %v, notes %q", version, out, err, notes)
		}
	}
	for version, want := range map[string]string{"": "is not a release version", "latest": "is not a release version", "0.1.0": "not 0.1.0"} {
		if out, err := check(version); err == nil || out != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q, %v", version, out, err)
		}
	}

	do("tag", "-a", "-m", "0.2.0", "v0.2.0")
	if _, err := check("0.2.0"); err != nil {
		t.Errorf("a tag on this commit was refused: %v", err)
	}
	do("commit", "-q", "--allow-empty", "-m", "Second")
	if out, err := check("0.2.0"); err == nil || out != "" || !strings.Contains(err.Error(), "names another commit") {
		t.Errorf("a tag on another commit: %q, %v", out, err)
	}
}
