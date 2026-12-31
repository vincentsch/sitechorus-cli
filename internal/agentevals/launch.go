package agentevals

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// The tools each agent gets: a shell and file tools, no web, no MCP.
var (
	claudeTools        = []string{"Bash", "Edit", "Glob", "Grep", "Read", "Skill", "Write"}
	claudeDeniedTools  = []string{"WebFetch", "WebSearch"}
	codexDisabledFeats = []string{"apps", "plugins", "browser_use", "computer_use", "image_generation", "hooks", "multi_agent", "memories"}
)

// Settings keys a Claude Code profile folder must not set, because they
// would change what the agent loads or how it runs.
var claudeRefusedSettings = []string{
	"hooks", "mcpServers", "enabledMcpjsonServers", "enableAllProjectMcpServers", "enabledPlugins",
	"extraKnownMarketplaces", "env", "outputStyle", "permissions", "apiKeyHelper", "statusLine", "model", "agent",
}

// CheckProfileFolder refuses an eval profile folder that holds anything
// besides authentication and session records: instruction files, memory,
// skills, plugins or MCP configuration.
func CheckProfileFolder(agent, dir string) []string {
	return CheckProfileFolderWith(agent, dir, false)
}

// CheckProfileFolderWith is CheckProfileFolder for a worker profile when
// worker is true: it then accepts the instruction files and the MCP
// settings an existing worker login carries, for Codex its plugin
// folders, and for Claude Code its settings and the memory of its other
// projects, none of which a launch loads (see
// ModelSettings.AllowWorkerProfile). It still refuses skills, agents,
// commands and installed plugins. What Claude Code loads from a worker
// profile is measured before every launch, by WorkerContextProblems.
func CheckProfileFolderWith(agent, dir string, worker bool) []string {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return []string{fmt.Sprintf("the eval profile folder %s does not exist", dir)}
	}
	var p []string
	refuse := func(rel, why string) { p = append(p, fmt.Sprintf("%s: %s", filepath.Join(dir, rel), why)) }
	for _, name := range []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", "AGENTS.override.md"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil && !worker {
			refuse(name, "instruction files are not allowed")
		}
	}
	nonEmptyExcept := func(rel string, allowed ...string) {
		entries, err := os.ReadDir(filepath.Join(dir, rel))
		if err != nil {
			return
		}
		for _, e := range entries {
			if !slices.Contains(allowed, e.Name()) {
				refuse(filepath.Join(rel, e.Name()), "the folder must not hold this")
			}
		}
	}
	switch agent {
	case AgentClaude:
		if !fileExists(filepath.Join(dir, ".credentials.json")) {
			p = append(p, fmt.Sprintf("%s is not logged in: run `CLAUDE_CONFIG_DIR=%s claude` once and log in", dir, dir))
		}
		// Skills Claude Code syncs from the account live in skills/synced;
		// what they add at startup is checked against the launch baseline.
		// Synced skills it replaced go to skills/.trash, which a worker
		// profile may hold.
		if worker {
			nonEmptyExcept("skills", "synced", ".trash")
		} else {
			nonEmptyExcept("skills", "synced")
		}
		nonEmptyExcept("agents")
		nonEmptyExcept("commands")
		nonEmptyExcept("output-styles")
		nonEmptyExcept("memory")
		if installed := readJSON(filepath.Join(dir, "plugins", "installed_plugins.json")); installed != nil {
			if plugins, _ := installed["plugins"].(map[string]any); len(plugins) > 0 {
				refuse(filepath.Join("plugins", "installed_plugins.json"), "installed plugins are not allowed")
			}
		}
		if worker {
			break
		}
		if matches, _ := filepath.Glob(filepath.Join(dir, "projects", "*", "memory", "*")); len(matches) > 0 {
			for _, m := range matches {
				rel, _ := filepath.Rel(dir, m)
				refuse(rel, "memory is not allowed")
			}
		}
		for _, name := range []string{"settings.json", "settings.local.json"} {
			settings := readJSON(filepath.Join(dir, name))
			for _, key := range claudeRefusedSettings {
				if _, ok := settings[key]; ok {
					refuse(name, "the setting "+key+" is not allowed")
				}
			}
		}
		if state := readJSON(filepath.Join(dir, ".claude.json")); state != nil {
			if servers, _ := state["mcpServers"].(map[string]any); len(servers) > 0 {
				refuse(".claude.json", "MCP servers are not allowed")
			}
			if projects, _ := state["projects"].(map[string]any); projects != nil {
				for name, v := range projects {
					if proj, _ := v.(map[string]any); proj != nil {
						if servers, _ := proj["mcpServers"].(map[string]any); len(servers) > 0 {
							refuse(".claude.json", "MCP servers are not allowed (project "+name+")")
						}
					}
				}
			}
		}
	case AgentCodex:
		if !fileExists(filepath.Join(dir, "auth.json")) {
			p = append(p, fmt.Sprintf("%s is not logged in: run `CODEX_HOME=%s codex login`", dir, dir))
		}
		// Codex keeps its own built-in skills in skills/.system.
		nonEmptyExcept("skills", ".system")
		nonEmptyExcept("memories")
		nonEmptyExcept("rules")
		// Codex keeps downloaded plugins in plugins/cache; they are not
		// loaded, because every launch disables plugins.
		if !worker {
			nonEmptyExcept("plugins", "cache")
		}
		if raw, err := os.ReadFile(filepath.Join(dir, "config.toml")); err == nil && !worker && bytes.Contains(raw, []byte("mcp_servers")) {
			refuse("config.toml", "MCP servers are not allowed")
		}
	}
	sort.Strings(p)
	return p
}

// WorkerContextCommand turns the arguments of a Claude Code launch into
// those of the same launch showing only what it loaded: /context lists the
// instruction and memory files by path, and calls no model. The prompt goes
// to standard input, and no session is kept.
func WorkerContextCommand(args []string) []string {
	out := []string{"-p"}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-p":
			// The agent's prompt follows; the reviewer reads its own from
			// standard input.
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
			}
		case "--session-id", "--resume", "--output-format":
			i++
		case "--verbose":
		default:
			out = append(out, args[i])
		}
	}
	return append(out, "--output-format", "json", "--no-session-persistence")
}

const workerContextUnknown = "Claude Code did not show what it loads from the worker profile"

// WorkerContextProblems reads the answer to WorkerContextCommand. A launch
// from a worker profile may load no instruction or memory file; an answer
// that does not show what was loaded counts as a problem too.
func WorkerContextProblems(answer string) []string {
	var result struct {
		Result  string `json:"result"`
		IsError bool   `json:"is_error"`
	}
	if err := json.Unmarshal([]byte(answer), &result); err != nil || result.IsError || !strings.Contains(result.Result, "## Context Usage") || !strings.Contains(result.Result, "| System prompt |") {
		return []string{workerContextUnknown}
	}
	var p []string
	listing := false
	for _, line := range strings.Split(result.Result, "\n") {
		lower := strings.ToLower(line)
		if strings.HasPrefix(line, "#") {
			listing = strings.Contains(lower, "memory files")
		}
		if cells := strings.Split(line, "|"); listing && len(cells) > 3 && strings.Contains(cells[2], "/") {
			p = append(p, "the worker profile's file was loaded: "+strings.TrimSpace(cells[2]))
		}
	}
	if len(p) == 0 && strings.Contains(strings.ToLower(result.Result), "memory files") {
		p = append(p, "Claude Code loaded instruction or memory files from the worker profile")
	}
	return p
}

func readJSON(path string) map[string]any {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// LaunchSpec is everything one agent invocation needs.
type LaunchSpec struct {
	Agent      string
	Settings   *ModelSettings
	WorkDir    string
	Home       string
	WrapperDir string
	LogDir     string
	SiteConfig string
	SiteAuth   string
	// BasePath is the operator's PATH, after the wrapper folder.
	BasePath string
	Prompt   string
	// SessionID is fixed before a Claude Code launch, and read from the
	// first turn for a Codex resume.
	SessionID string
	Resume    bool
}

// Command returns the agent's argument list (without the program name).
func (s LaunchSpec) Command() []string {
	switch s.Agent {
	case AgentClaude:
		args := []string{"-p", s.Prompt, "--model", s.Settings.Model, "--effort", s.Settings.Effort}
		if s.Resume {
			args = append(args, "--resume", s.SessionID)
		} else {
			args = append(args, "--session-id", s.SessionID)
		}
		return append(args,
			"--setting-sources", "project",
			"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
			"--tools", strings.Join(claudeTools, ","),
			"--allowedTools", strings.Join(claudeTools, ","),
			"--disallowedTools", strings.Join(claudeDeniedTools, ","),
			"--permission-mode", "dontAsk",
			"--output-format", "stream-json", "--verbose")
	case AgentCodex:
		args := []string{"exec"}
		if s.Resume {
			args = append(args, "resume")
		}
		args = append(args, "--json",
			"-m", s.Settings.Model,
			"-c", fmt.Sprintf("model_reasoning_effort=%q", s.Settings.Effort))
		args = append(args, codexSandboxArgs(s.Settings.Sandbox, s.Home, s.LogDir)...)
		args = append(args,
			"-c", `approval_policy="never"`,
			"-c", `web_search="disabled"`,
			"--skip-git-repo-check", "--ignore-user-config", "--ignore-rules")
		for _, f := range codexDisabledFeats {
			args = append(args, "--disable", f)
		}
		if s.Resume {
			args = append(args, s.SessionID)
		}
		return append(args, s.Prompt)
	}
	return nil
}

// codexSandboxArgs are the settings of the sandbox Codex runs the agent's
// shell commands in. The workspace-write sandbox has network access, so
// sitechorus reaches the lab, and may write the throwaway home and the
// command log besides the work folder.
func codexSandboxArgs(mode, home, logDir string) []string {
	if mode == CodexSandboxFullAccess {
		return []string{"-c", `sandbox_mode="danger-full-access"`}
	}
	return []string{
		"-c", `sandbox_mode="workspace-write"`,
		"-c", "sandbox_workspace_write.network_access=true",
		"-c", fmt.Sprintf("sandbox_workspace_write.writable_roots=[%q, %q]", home, logDir),
	}
}

// SandboxProbe checks that Codex's sandbox can start on this machine.
type SandboxProbe func(ctx context.Context, mode string) error

// ProbeCodexSandbox runs `true` in the Codex sandbox the run file chose,
// with an empty CODEX_HOME. The workspace-write sandbox needs user
// namespaces; where they are restricted (Ubuntu's AppArmor setting
// kernel.apparmor_restrict_unprivileged_userns, or another agent's
// sandbox), every shell command the agent runs would fail.
func ProbeCodexSandbox(ctx context.Context, mode string) error {
	home, err := os.MkdirTemp("", "agent-evals-codex-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	args := []string{"sandbox"}
	args = append(args, codexSandboxArgs(mode, home, home)...)
	cmd := exec.CommandContext(ctx, "codex", append(args, "--", "true")...)
	cmd.Env = append(os.Environ(), "CODEX_HOME="+home)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the Codex %s sandbox does not start on this machine (%s); allow user namespaces for bwrap, or set codex.sandbox: %s in the run file", mode, lastLines(out.String(), 1), CodexSandboxFullAccess)
	}
	return nil
}

// Program is the agent's executable.
func (s LaunchSpec) Program() string { return s.Agent }

// Env is the agent's whole environment. It is built from scratch, so
// nothing of the operator's own setup leaks in: no SITECHORUS_TOKEN,
// SITECHORUS_SITE_URL or SITECHORUS_SITE, no API keys.
func (s LaunchSpec) Env(lookup func(string) string) []string {
	env := map[string]string{
		"HOME":                 s.Home,
		"PATH":                 s.WrapperDir + string(os.PathListSeparator) + s.BasePath,
		"SITECHORUS_CONFIG":    s.SiteConfig,
		"SITECHORUS_AUTH_FILE": s.SiteAuth,
		"XDG_CONFIG_HOME":      filepath.Join(s.Home, ".config"),
		"TMPDIR":               filepath.Join(s.Home, "tmp"),
	}
	for _, name := range []string{"USER", "LOGNAME", "LANG", "LC_ALL", "TERM", "SHELL"} {
		if v := lookup(name); v != "" {
			env[name] = v
		}
	}
	switch s.Agent {
	case AgentClaude:
		env["CLAUDE_CONFIG_DIR"] = s.Settings.ProfileFolder
		// Memory written during one run must not reach the next.
		env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"] = "1"
		env["CLAUDE_CODE_DISABLE_ORG_MEMORY"] = "1"
	case AgentCodex:
		env["CODEX_HOME"] = s.Settings.ProfileFolder
	}
	var out []string
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

// EnvNames lists the names of an environment, for the record.
func EnvNames(env []string) []string {
	var names []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		names = append(names, name)
	}
	return names
}

// Prompt is what the agent gets: the site address, whether sitechorus is
// logged in, and the task sentence.
func Prompt(site, sentence string, loggedIn bool) string {
	if loggedIn {
		return fmt.Sprintf("The WordPress site at %s runs SiteChorus, and sitechorus is logged in to it. %s", site, sentence)
	}
	return fmt.Sprintf("The WordPress site at %s runs SiteChorus. %s", site, sentence)
}

// LaunchBaseline is what a stranger's Claude Code shows at startup with an
// empty profile folder: its built-in skills and plugins. It lives in
// evals/launch-baseline.yaml.
type LaunchBaseline struct {
	Claude struct {
		CheckedWith string   `yaml:"checked_with"`
		Skills      []string `yaml:"skills"`
		Plugins     []string `yaml:"plugins"`
	} `yaml:"claude"`
}

// LoadLaunchBaseline reads evals/launch-baseline.yaml.
func LoadLaunchBaseline(path string) (*LaunchBaseline, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var b LaunchBaseline
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &b, nil
}

// CheckStartup compares what an agent reported at startup with the launch
// contract. Each problem makes the launch contaminated.
func CheckStartup(agent string, st *Startup, model string, baseline *LaunchBaseline) []string {
	if agent != AgentClaude {
		return nil
	}
	if st == nil {
		return []string{"Claude Code reported no startup event"}
	}
	var p []string
	if len(st.MCPServers) > 0 {
		p = append(p, "MCP servers were loaded: "+strings.Join(st.MCPServers, ", "))
	}
	for _, plugin := range st.Plugins {
		if !slices.Contains(baseline.Claude.Plugins, plugin) {
			p = append(p, "a plugin outside the baseline was loaded: "+plugin)
		}
	}
	if !slices.Contains(st.Skills, "sitechorus") {
		p = append(p, "the sitechorus skill was not loaded")
	}
	for _, skill := range st.Skills {
		if skill != "sitechorus" && !slices.Contains(baseline.Claude.Skills, skill) {
			p = append(p, "a skill outside the baseline was loaded: "+skill)
		}
	}
	tools := slices.Clone(st.Tools)
	sort.Strings(tools)
	if !slices.Equal(tools, claudeTools) {
		p = append(p, "the tools were "+strings.Join(tools, ", ")+", not "+strings.Join(claudeTools, ", "))
	}
	if st.OutputStyle != "" && st.OutputStyle != "default" {
		p = append(p, "the output style was "+st.OutputStyle)
	}
	if st.Model != "" && st.Model != model {
		p = append(p, "the model was "+st.Model+", not "+model)
	}
	return p
}
