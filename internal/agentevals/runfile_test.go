package agentevals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exampleRunFile(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "evals", "run.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRunFileExampleIsComplete(t *testing.T) {
	rf, err := ParseRunFile(exampleRunFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if !rf.AllTasks() || len(rf.Agents) != 2 || rf.Claude.Model != "claude-opus-5-5" || rf.Codex.Effort != "high" || rf.Reviewer.ToolProfile != "none" {
		t.Fatalf("unexpected run file: %+v", rf)
	}
}

// Every setting the scripted-AI policy requires stops the round when it is
// missing.
func TestRunFileRefusesEveryMissingSetting(t *testing.T) {
	cases := map[string]string{
		"owning_workflow:":   "owning_workflow",
		"round:":             "round",
		"output:":            "output",
		"tasks:":             "tasks",
		"agents:":            "agents",
		"workers:":           "workers",
		"concurrency:":       "concurrency",
		"completion_policy:": "completion_policy",
		"  run: 1":           "retry_ceiling.run",
		"  review: 1":        "retry_ceiling.review",
		"  model: gpt-5.5":   "codex.model",
		"  effort: high":     "effort",
		"  health_profile:":  "codex.health_profile",
		"  profile_folder: /home/you/agent-evals/reviewer": "reviewer.profile_folder",
		"  tool_profile: none":                             "reviewer.tool_profile",
		"  provider: openai":                               "codex.provider",
		"  sandbox:":                                       "codex.sandbox",
	}
	for line, want := range cases {
		t.Run(want, func(t *testing.T) {
			var kept []string
			removed := false
			for _, l := range strings.Split(string(exampleRunFile(t)), "\n") {
				if !removed && strings.HasPrefix(l, line) {
					removed = true
					continue
				}
				kept = append(kept, l)
			}
			if !removed {
				t.Fatalf("the example has no line %q", line)
			}
			_, err := ParseRunFile([]byte(strings.Join(kept, "\n")))
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("without %q: got %v, want a problem naming %s", line, err, want)
			}
		})
	}
}

func TestRunFileRefusesWrongValues(t *testing.T) {
	cases := map[string]string{
		"workers: 1":                                  "workers: 2",
		"tool_profile: shell-and-files":               "tool_profile: everything",
		"completion_policy: operator-stop":            "completion_policy: timeout",
		"agents: [claude, codex]":                     "agents: [claude, gemini]",
		"owning_workflow: sitechorus-cli agent-evals": "owning_workflow: something else",
		"sandbox: workspace-write":                    "sandbox: read-only",
		"  tool_profile: none":                        "  tool_profile: none\n  sandbox: workspace-write",
	}
	for from, to := range cases {
		raw := strings.Replace(string(exampleRunFile(t)), from, to, 1)
		if _, err := ParseRunFile([]byte(raw)); err == nil {
			t.Errorf("%q was accepted", to)
		}
	}
}

func TestRunFileRefusesUnknownKeys(t *testing.T) {
	raw := strings.Replace(string(exampleRunFile(t)), "round: 1", "round: 1\nmodel_default: claude-opus-5-5", 1)
	if _, err := ParseRunFile([]byte(raw)); err == nil || !strings.Contains(err.Error(), "model_default") {
		t.Fatalf("an unknown key was accepted: %v", err)
	}
}
