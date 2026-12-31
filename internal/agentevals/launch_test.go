package agentevals

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func profile(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestProfileFolderLaunchContract(t *testing.T) {
	clean := map[string]string{".credentials.json": "{}", ".claude.json": `{"projects": {"/tmp/x": {"mcpServers": {}}}}`,
		"settings.json": `{"theme": "dark"}`, "skills/synced/account/SKILL.md": "x", "projects/-tmp-x/abc.jsonl": "{}"}
	if p := CheckProfileFolder(AgentClaude, profile(t, clean)); len(p) > 0 {
		t.Fatalf("a clean profile was refused: %v", p)
	}
	refused := map[string]map[string]string{
		"an instruction file":   {"CLAUDE.md": "Always be terse."},
		"an AGENTS.md":          {"AGENTS.md": "x"},
		"a user skill":          {"skills/mine/SKILL.md": "x"},
		"memory":                {"projects/-tmp-x/memory/MEMORY.md": "x"},
		"an MCP server":         {".claude.json": `{"mcpServers": {"chrome": {}}}`},
		"a hook":                {"settings.json": `{"hooks": {"Stop": []}}`},
		"an installed plugin":   {"plugins/installed_plugins.json": `{"plugins": {"x@y": []}}`},
		"an agent definition":   {"agents/reviewer.md": "x"},
		"a project MCP server":  {".claude.json": `{"projects": {"/w": {"mcpServers": {"x": {}}}}}`},
		"a settings MCP server": {"settings.local.json": `{"mcpServers": {"x": {}}}`},
	}
	for name, extra := range refused {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{".credentials.json": "{}"}
			for k, v := range extra {
				files[k] = v
			}
			if p := CheckProfileFolder(AgentClaude, profile(t, files)); len(p) == 0 {
				t.Fatal("the profile was accepted")
			}
		})
	}
	if p := CheckProfileFolder(AgentClaude, profile(t, map[string]string{"settings.json": "{}"})); len(p) == 0 || !strings.Contains(p[0], "not logged in") {
		t.Fatalf("a profile without a login: %v", p)
	}
	codexClean := map[string]string{"auth.json": "{}", "config.toml": "model = \"x\"\n", "sessions/2026/a.jsonl": "{}", "skills/.system/x/SKILL.md": "x", "plugins/cache/x/plugin.json": "{}"}
	if p := CheckProfileFolder(AgentCodex, profile(t, codexClean)); len(p) > 0 {
		t.Fatalf("a clean Codex profile was refused: %v", p)
	}
	for name, extra := range map[string]map[string]string{
		"AGENTS.md":   {"AGENTS.md": "x"},
		"MCP servers": {"config.toml": "[mcp_servers.chrome]\ncommand = \"x\"\n"},
		"memories":    {"memories/a.md": "x"},
		"a skill":     {"skills/mine/SKILL.md": "x"},
		"a plugin":    {"plugins/mine/plugin.json": "{}"},
	} {
		files := map[string]string{"auth.json": "{}"}
		for k, v := range extra {
			files[k] = v
		}
		if p := CheckProfileFolder(AgentCodex, profile(t, files)); len(p) == 0 {
			t.Errorf("a Codex profile with %s was accepted", name)
		}
	}
}

func TestLaunchCommands(t *testing.T) {
	spec := LaunchSpec{Agent: AgentClaude, Settings: &ModelSettings{Model: "claude-opus-5-5", Effort: "high", ProfileFolder: "/p"},
		WorkDir: "/w", Home: "/h", WrapperDir: "/b", LogDir: "/l", SiteConfig: "/h/c.yaml", SiteAuth: "/h/a.json", BasePath: "/usr/bin",
		Prompt: "Do it.", SessionID: "11111111-2222-4333-8444-555555555555"}
	args := strings.Join(spec.Command(), " ")
	for _, want := range []string{"-p Do it.", "--model claude-opus-5-5", "--effort high", "--session-id 11111111", "--setting-sources project",
		"--strict-mcp-config", `--mcp-config {"mcpServers":{}}`, "--disallowedTools WebFetch,WebSearch", "--output-format stream-json"} {
		if !strings.Contains(args, want) {
			t.Errorf("claude command lacks %q: %s", want, args)
		}
	}
	spec.Resume = true
	if args := strings.Join(spec.Command(), " "); !strings.Contains(args, "--resume 11111111") || strings.Contains(args, "--session-id") {
		t.Errorf("claude resume: %s", args)
	}
	env := spec.Env(func(name string) string {
		return map[string]string{"SITECHORUS_TOKEN": "sc_pat_x", "LANG": "C.UTF-8", "ANTHROPIC_API_KEY": "k"}[name]
	})
	names := EnvNames(env)
	for _, banned := range []string{"SITECHORUS_TOKEN", "SITECHORUS_SITE_URL", "SITECHORUS_SITE", "ANTHROPIC_API_KEY"} {
		if slices.Contains(names, banned) {
			t.Errorf("the agent's environment has %s", banned)
		}
	}
	if !slices.Contains(env, "CLAUDE_CONFIG_DIR=/p") || !slices.Contains(env, "PATH=/b"+string(os.PathListSeparator)+"/usr/bin") || !slices.Contains(env, "SITECHORUS_CONFIG=/h/c.yaml") {
		t.Errorf("env: %v", env)
	}

	codex := LaunchSpec{Agent: AgentCodex, Settings: &ModelSettings{Model: "gpt-5.5", Effort: "high", ProfileFolder: "/c", Sandbox: CodexSandboxWorkspaceWrite}, Home: "/h", LogDir: "/l", Prompt: "Do it."}
	args = strings.Join(codex.Command(), " ")
	for _, want := range []string{"exec --json", "-m gpt-5.5", `model_reasoning_effort="high"`, `sandbox_mode="workspace-write"`,
		"network_access=true", `writable_roots=["/h", "/l"]`, `web_search="disabled"`, "--ignore-user-config", "--disable plugins", "--disable apps"} {
		if !strings.Contains(args, want) {
			t.Errorf("codex command lacks %q: %s", want, args)
		}
	}
	codex.Resume, codex.SessionID, codex.Prompt = true, "thread-1", "Yes."
	resume := codex.Command()
	if resume[1] != "resume" || resume[len(resume)-2] != "thread-1" || resume[len(resume)-1] != "Yes." {
		t.Errorf("codex resume: %v", resume)
	}
	if !slices.Contains(codex.Env(func(string) string { return "" }), "CODEX_HOME=/c") {
		t.Error("codex env has no CODEX_HOME")
	}

	// Without a sandbox, Codex runs its shell as Claude Code's Bash runs;
	// everything else of the contract stays.
	codex.Resume, codex.Settings.Sandbox = false, CodexSandboxFullAccess
	args = strings.Join(codex.Command(), " ")
	if !strings.Contains(args, `sandbox_mode="danger-full-access"`) || strings.Contains(args, "workspace-write") || strings.Contains(args, "writable_roots") {
		t.Errorf("codex command without a sandbox: %s", args)
	}
	for _, want := range []string{`approval_policy="never"`, `web_search="disabled"`, "--ignore-user-config", "--disable plugins"} {
		if !strings.Contains(args, want) {
			t.Errorf("codex command without a sandbox lacks %q: %s", want, args)
		}
	}
}

func TestStartupContamination(t *testing.T) {
	baseline, err := LoadLaunchBaseline(filepath.Join("..", "..", "evals", "launch-baseline.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	turn := parseFixture(t, AgentClaude, "claude-turn1.jsonl")
	if p := CheckStartup(AgentClaude, turn.Startup, "claude-haiku-5-5", baseline); len(p) > 0 {
		t.Fatalf("the recorded launch counts as contaminated: %v", p)
	}
	st := *turn.Startup
	st.MCPServers = []string{"chrome-devtools"}
	st.Skills = append(slices.Clone(st.Skills), "anthropic-skills:docs")
	st.Plugins = append(slices.Clone(st.Plugins), "outreach@marketplace")
	p := CheckStartup(AgentClaude, &st, "claude-opus-5-5", baseline)
	for _, want := range []string{"MCP servers", "anthropic-skills:docs", "outreach@marketplace", "the model was claude-haiku-5-5"} {
		if !strings.Contains(strings.Join(p, "\n"), want) {
			t.Errorf("no problem about %q in %v", want, p)
		}
	}
	st = *turn.Startup
	st.Skills = []string{"code-review"}
	if p := CheckStartup(AgentClaude, &st, "claude-haiku-5-5", baseline); len(p) != 1 || !strings.Contains(p[0], "sitechorus skill") {
		t.Errorf("a launch without the skill file: %v", p)
	}
	if p := CheckStartup(AgentClaude, nil, "x", baseline); len(p) != 1 {
		t.Errorf("a launch without a startup event: %v", p)
	}
}

// Claude Code 2.1.348 loads one more built-in plugin, cc-plugin-verbs,
// also with an empty profile folder. Its startup, as an eval launch
// recorded it, is within the baseline.
func TestNewerClaudeCodeStartupIsWithinTheBaseline(t *testing.T) {
	baseline, err := LoadLaunchBaseline(filepath.Join("..", "..", "evals", "launch-baseline.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	turn := parseFixture(t, AgentClaude, "claude-2.1.348-startup.jsonl")
	if turn.Startup == nil || !slices.Contains(turn.Startup.Plugins, "cc-plugin-verbs@builtin") {
		t.Fatalf("the fixture's startup lacks the new plugin: %+v", turn.Startup)
	}
	if p := CheckStartup(AgentClaude, turn.Startup, "claude-opus-5-5", baseline); len(p) > 0 {
		t.Fatalf("Claude Code 2.1.348's launch counts as contaminated: %v", p)
	}
}

// A Codex sandbox that cannot start stops the round before any lab, with
// the way out; the probe gets the mode the run file chose.
func TestPreflightProbesTheCodexSandbox(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agents are shell scripts")
	}
	bin := t.TempDir()
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	rf, err := ParseRunFile(exampleRunFile(t))
	if err != nil {
		t.Fatal(err)
	}
	rf.Claude.ProfileFolder = profile(t, map[string]string{".credentials.json": "{}"})
	rf.Reviewer.ProfileFolder = profile(t, map[string]string{".credentials.json": "{}"})
	rf.Codex.ProfileFolder = profile(t, map[string]string{"auth.json": "{}"})
	var probed []string
	rr := &RoundRunner{Harness: &Harness{Repo: filepath.Join("..", "..")}, RunFile: rf,
		CodexSandbox: func(_ context.Context, mode string) error {
			probed = append(probed, mode)
			if mode == CodexSandboxWorkspaceWrite {
				return errors.New("the Codex workspace-write sandbox does not start on this machine")
			}
			return nil
		}}
	if p := rr.preflight(context.Background()); len(p) != 1 || !strings.Contains(p[0], "workspace-write sandbox does not start") {
		t.Fatalf("preflight: %v", p)
	}
	rf.Codex.Sandbox = CodexSandboxFullAccess
	if p := rr.preflight(context.Background()); len(p) > 0 {
		t.Fatalf("preflight without a sandbox: %v", p)
	}
	if !slices.Equal(probed, []string{CodexSandboxWorkspaceWrite, CodexSandboxFullAccess}) {
		t.Fatalf("probed: %v", probed)
	}
	rf.Agents = []string{AgentClaude}
	if p := rr.preflight(context.Background()); len(p) > 0 || len(probed) != 2 {
		t.Fatalf("a round without Codex probed its sandbox: %v %v", p, probed)
	}
}

func TestWorkerProfileAcceptsInstructionsButNotMemory(t *testing.T) {
	worker := map[string]string{"auth.json": "{}", "AGENTS.md": "machine-wide rules", "config.toml": "[mcp_servers.x]\ncommand = \"x\"\n"}
	if p := CheckProfileFolder(AgentCodex, profile(t, worker)); len(p) == 0 {
		t.Fatal("a worker profile was accepted without allow_worker_profile")
	}
	if p := CheckProfileFolderWith(AgentCodex, profile(t, worker), true); len(p) > 0 {
		t.Fatalf("an allowed worker profile was refused: %v", p)
	}
	worker["memories/note.md"] = "x"
	if p := CheckProfileFolderWith(AgentCodex, profile(t, worker), true); len(p) == 0 {
		t.Fatal("a worker profile with memory was accepted")
	}
}

func TestClaudeWorkerProfileAcceptsWhatNoLaunchLoads(t *testing.T) {
	worker := map[string]string{".credentials.json": "{}", "CLAUDE.md": "machine-wide rules", "settings.json": `{"hooks": {"Stop": []}}`,
		"settings.local.json": `{"permissions": {}}`, ".claude.json": `{"mcpServers": {"chrome": {}}}`,
		"projects/-home-you-x/memory/MEMORY.md": "x", "skills/synced/account/SKILL.md": "x", "skills/.trash/1/SKILL.md": "x"}
	if p := CheckProfileFolder(AgentClaude, profile(t, worker)); len(p) == 0 {
		t.Fatal("a worker profile was accepted without allow_worker_profile")
	}
	if p := CheckProfileFolderWith(AgentClaude, profile(t, worker), true); len(p) > 0 {
		t.Fatalf("an allowed worker profile was refused: %v", p)
	}
	for name, extra := range map[string]map[string]string{
		"a user skill":        {"skills/mine/SKILL.md": "x"},
		"an agent definition": {"agents/reviewer.md": "x"},
		"a command":           {"commands/x.md": "x"},
		"an installed plugin": {"plugins/installed_plugins.json": `{"plugins": {"x@y": []}}`},
	} {
		files := map[string]string{".credentials.json": "{}"}
		for k, v := range extra {
			files[k] = v
		}
		if p := CheckProfileFolderWith(AgentClaude, profile(t, files), true); len(p) == 0 {
			t.Errorf("a worker profile with %s was accepted", name)
		}
	}
	if p := CheckProfileFolderWith(AgentClaude, profile(t, map[string]string{"CLAUDE.md": "x"}), true); len(p) != 1 || !strings.Contains(p[0], "not logged in") {
		t.Errorf("a worker profile without a login: %v", p)
	}
}

func TestWorkerContextCommandKeepsTheLaunch(t *testing.T) {
	want := []string{"-p", "--model", "m", "--setting-sources", "project", "--tools", "", "--output-format", "json", "--no-session-persistence"}
	for name, args := range map[string][]string{
		"agent":    {"-p", "Do it.", "--model", "m", "--session-id", "1", "--setting-sources", "project", "--tools", "", "--output-format", "stream-json", "--verbose"},
		"reply":    {"-p", "Yes.", "--model", "m", "--resume", "1", "--setting-sources", "project", "--tools", "", "--output-format", "stream-json", "--verbose"},
		"reviewer": {"-p", "--model", "m", "--session-id", "1", "--setting-sources", "project", "--tools", "", "--output-format", "json"},
	} {
		if got := WorkerContextCommand(args); !slices.Equal(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// contextAnswer is Claude Code's answer to /context (2.1.358), shortened.
func contextAnswer(memory bool) string {
	text := "## Context Usage\n\n### Estimated usage by category\n\n| Category | Tokens | Percentage |\n|---|---|---|\n| System prompt | 1.8k | 0.2% |\n"
	if memory {
		text += "| Memory files | 1.8k | 0.2% |\n"
	}
	text += "| Skills | 2.7k | 0.3% |\n\n"
	if memory {
		text += "### Memory Files\n\n| Type | Path | Tokens |\n|------|------|--------|\n| User | /home/you/profile/CLAUDE.md | 1.8k |\n\n"
	}
	text += "### Skills\n\n| Skill | Source | Tokens |\n|---|---|---|\n| sitechorus | Project | ~100 |\n"
	raw, _ := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": text})
	return string(raw)
}

func TestWorkerContextProblems(t *testing.T) {
	if p := WorkerContextProblems(contextAnswer(false)); len(p) > 0 {
		t.Fatalf("a clean launch was refused: %v", p)
	}
	if p := WorkerContextProblems(contextAnswer(true)); len(p) != 1 || !strings.Contains(p[0], "/home/you/profile/CLAUDE.md") {
		t.Fatalf("a loaded instruction file: %v", p)
	}
	for name, answer := range map[string]string{
		"nothing":          "",
		"an error":         `{"type": "result", "is_error": true, "result": "## Context Usage | System prompt |"}`,
		"another answer":   `{"type": "result", "is_error": false, "result": "Unknown command: /context"}`,
		"another layout":   `{"type": "result", "is_error": false, "result": "## Context Usage\nMemory files 1.8k"}`,
		"files, no paths":  `{"type": "result", "is_error": false, "result": "## Context Usage\n| System prompt | 1k |\n| Memory files | 1.8k |"}`,
		"not a JSON value": "Not logged in",
	} {
		if p := WorkerContextProblems(answer); len(p) != 1 {
			t.Errorf("%s: %v", name, p)
		}
	}
}
