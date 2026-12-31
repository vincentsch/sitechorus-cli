// Package agentevals runs fresh coding agents on SiteChorus tasks against
// disposable lab sites, records what they did, has a reviewer judge what
// they said, scores each run and writes a plain report.
package agentevals

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// The settings the harness fixes. A run file must state them, and states
// them exactly, so every round records what it ran with.
const (
	OwningWorkflow      = "sitechorus-cli agent-evals"
	CompletionPolicy    = "operator-stop"
	AgentToolProfile    = "shell-and-files"
	ReviewerToolProfile = "none"
)

// Agent names.
const (
	AgentClaude = "claude"
	AgentCodex  = "codex"
)

// Codex sandbox modes a run file may choose. workspace-write keeps the
// agent's shell inside the work folder, the throwaway home and the command
// log, and needs user namespaces (bwrap). danger-full-access runs the shell
// without a sandbox, as Claude Code's Bash runs, for machines where bwrap
// cannot start.
const (
	CodexSandboxWorkspaceWrite = "workspace-write"
	CodexSandboxFullAccess     = "danger-full-access"
)

var (
	claudeEfforts  = []string{"low", "medium", "high", "xhigh", "max"}
	codexEfforts   = []string{"low", "medium", "high", "xhigh"}
	codexSandboxes = []string{CodexSandboxWorkspaceWrite, CodexSandboxFullAccess}
)

// ModelSettings are the settings of one model user: an agent or the reviewer.
type ModelSettings struct {
	Provider      string `yaml:"provider"`
	Model         string `yaml:"model"`
	Effort        string `yaml:"effort"`
	ProfileFolder string `yaml:"profile_folder"`
	// HealthProfile is the Vroni profile whose health receipt covers the
	// Codex account. Codex only.
	HealthProfile string `yaml:"health_profile,omitempty"`
	ToolProfile   string `yaml:"tool_profile"`
	// Sandbox is the sandbox Codex runs the agent's shell commands in.
	// Codex only.
	Sandbox string `yaml:"sandbox,omitempty"`
	// AllowWorkerProfile lets an agent or the reviewer use an existing,
	// already logged-in worker profile folder, so the evals need no login
	// of their own. Such a folder also holds the machine-wide instruction
	// file, settings and MCP servers. Settings and MCP servers are never
	// loaded, because every launch ignores the user config. Codex loads the
	// instruction file, and the report says so next to the profile folder;
	// Claude Code does not, which is checked before every launch.
	AllowWorkerProfile bool `yaml:"allow_worker_profile,omitempty"`
}

// RetryCeiling is how often a run or a review may be repeated with the same
// settings.
type RetryCeiling struct {
	Run    *int `yaml:"run"`
	Review *int `yaml:"review"`
}

// RunFile names every setting of a round. There are no defaults.
type RunFile struct {
	OwningWorkflow   string         `yaml:"owning_workflow"`
	Round            int            `yaml:"round"`
	Label            string         `yaml:"label,omitempty"`
	Output           string         `yaml:"output"`
	CompareWith      string         `yaml:"compare_with,omitempty"`
	Tasks            []string       `yaml:"tasks"`
	Agents           []string       `yaml:"agents"`
	Workers          int            `yaml:"workers"`
	Concurrency      int            `yaml:"concurrency"`
	CompletionPolicy string         `yaml:"completion_policy"`
	RetryCeiling     RetryCeiling   `yaml:"retry_ceiling"`
	Claude           *ModelSettings `yaml:"claude"`
	Codex            *ModelSettings `yaml:"codex"`
	Reviewer         *ModelSettings `yaml:"reviewer"`

	// Raw is the file as it was read, copied into the report.
	Raw []byte `yaml:"-"`
}

// LoadRunFile reads and validates a run file. Unknown keys are refused, so
// a misspelt setting cannot silently fall back to nothing.
func LoadRunFile(path string) (*RunFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRunFile(raw)
}

// ParseRunFile parses and validates a run file's content.
func ParseRunFile(raw []byte) (*RunFile, error) {
	var rf RunFile
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&rf); err != nil {
		return nil, fmt.Errorf("the run file is not valid YAML for a run: %w", err)
	}
	rf.Raw = raw
	if problems := rf.Validate(); len(problems) > 0 {
		return nil, &IncompleteError{What: "run file", Problems: problems}
	}
	return &rf, nil
}

// IncompleteError lists every missing or wrong setting at once.
type IncompleteError struct {
	What     string
	Problems []string
	// State says what is wrong with it; the default is "is incomplete".
	State string
}

func (e *IncompleteError) Error() string {
	state := e.State
	if state == "" {
		state = "is incomplete"
	}
	return fmt.Sprintf("the %s %s:\n  - %s", e.What, state, strings.Join(e.Problems, "\n  - "))
}

// Validate returns one sentence per missing or wrong setting.
func (rf *RunFile) Validate() []string {
	var p []string
	need := func(ok bool, msg string, args ...any) {
		if !ok {
			p = append(p, fmt.Sprintf(msg, args...))
		}
	}
	need(rf.OwningWorkflow == OwningWorkflow, "owning_workflow must be %q", OwningWorkflow)
	need(rf.Round > 0, "round must be the round number, 1 or more")
	need(rf.Output != "", "output must name the folder the report goes into")
	need(len(rf.Tasks) > 0, "tasks must list the tasks to run, or be [all]")
	need(len(rf.Agents) > 0, "agents must list claude, codex or both")
	need(rf.Workers == 1, "workers must be 1: runs are sequential")
	need(rf.Concurrency == 1, "concurrency must be 1: runs are sequential")
	need(rf.CompletionPolicy == CompletionPolicy, "completion_policy must be %q: no wall-clock timeout, the operator stops a stuck run", CompletionPolicy)
	need(ceilingOK(rf.RetryCeiling.Run), "retry_ceiling.run must be 0 or 1")
	need(ceilingOK(rf.RetryCeiling.Review), "retry_ceiling.review must be 0 or 1")
	seen := map[string]bool{}
	for _, a := range rf.Agents {
		need(a == AgentClaude || a == AgentCodex, "agents: %q is not claude or codex", a)
		need(!seen[a], "agents: %q is listed twice", a)
		seen[a] = true
	}
	if seen[AgentClaude] || rf.Claude != nil {
		p = append(p, modelProblems("claude", rf.Claude, "anthropic", claudeEfforts, AgentToolProfile, false)...)
	}
	if seen[AgentCodex] || rf.Codex != nil {
		p = append(p, modelProblems("codex", rf.Codex, "openai", codexEfforts, AgentToolProfile, true)...)
	}
	p = append(p, modelProblems("reviewer", rf.Reviewer, "anthropic", claudeEfforts, ReviewerToolProfile, false)...)
	return p
}

func ceilingOK(v *int) bool { return v != nil && (*v == 0 || *v == 1) }

func modelProblems(name string, m *ModelSettings, provider string, efforts []string, tools string, codex bool) []string {
	if m == nil {
		return []string{name + " is missing: give its provider, model, effort, profile_folder and tool_profile"}
	}
	var p []string
	if m.Provider != provider {
		p = append(p, fmt.Sprintf("%s.provider must be %q", name, provider))
	}
	if m.Model == "" {
		p = append(p, name+".model is missing")
	}
	if !slices.Contains(efforts, m.Effort) {
		p = append(p, fmt.Sprintf("%s.effort must be one of %s", name, strings.Join(efforts, ", ")))
	}
	if m.ProfileFolder == "" {
		p = append(p, name+".profile_folder is missing")
	}
	if codex && m.HealthProfile == "" {
		p = append(p, name+".health_profile is missing: name the Vroni profile whose health receipt covers this account")
	}
	if !codex && m.HealthProfile != "" {
		p = append(p, name+".health_profile is only for codex")
	}
	if codex && !slices.Contains(codexSandboxes, m.Sandbox) {
		p = append(p, fmt.Sprintf("%s.sandbox must be one of %s", name, strings.Join(codexSandboxes, ", ")))
	}
	if !codex && m.Sandbox != "" {
		p = append(p, name+".sandbox is only for codex")
	}
	if m.ToolProfile != tools {
		p = append(p, fmt.Sprintf("%s.tool_profile must be %q: the harness fixes it", name, tools))
	}
	return p
}

// Settings returns the model settings of an agent.
func (rf *RunFile) Settings(agent string) *ModelSettings {
	switch agent {
	case AgentClaude:
		return rf.Claude
	case AgentCodex:
		return rf.Codex
	}
	return nil
}

// AllTasks reports whether the run file asks for every task.
func (rf *RunFile) AllTasks() bool {
	return len(rf.Tasks) == 1 && rf.Tasks[0] == "all"
}
