package release

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

type workflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Permissions map[string]string `yaml:"permissions"`
		Uses        string            `yaml:"uses"`
		Steps       []struct {
			Uses string `yaml:"uses"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// A release starts only on purpose: by hand, never by a push or a tag, and
// only the job that publishes may write to the repository. Actions are
// named by their commit, which cannot change.
func TestWorkflows(t *testing.T) {
	pinned := regexp.MustCompile(`^(\./.*|[\w.-]+/[\w./-]+@[0-9a-f]{40})$`)
	files, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(files) < 2 {
		t.Fatalf("workflows: %v, %v", files, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var w workflow
		if err := yaml.Unmarshal(data, &w); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
			t.Errorf("%s starts with the permissions %v, want only contents: read", file, w.Permissions)
		}
		var writers []string
		for name, job := range w.Jobs {
			for _, access := range job.Permissions {
				if access != "read" && access != "none" {
					writers = append(writers, name)
				}
			}
			uses := []string{job.Uses}
			for _, step := range job.Steps {
				uses = append(uses, step.Uses)
			}
			for _, u := range uses {
				if u != "" && !pinned.MatchString(u) {
					t.Errorf("%s: %s uses %s, which is not pinned to a commit", file, name, u)
				}
			}
		}
		if filepath.Base(file) != "release.yml" {
			if len(writers) > 0 {
				t.Errorf("%s: %v may write", file, writers)
			}
			continue
		}
		if _, byHand := w.On["workflow_dispatch"]; !byHand || len(w.On) != 1 {
			t.Errorf("the release workflow starts on %v, want only workflow_dispatch", w.On)
		}
		if !slices.Equal(writers, []string{"publish"}) {
			t.Errorf("the jobs %v may write, want only publish", writers)
		}
	}
}
