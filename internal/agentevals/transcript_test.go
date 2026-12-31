package agentevals

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func parseFixture(t *testing.T, agent, name string) *Turn {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "transcripts", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	turn, err := ParseTranscript(agent, f)
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

func parseString(t *testing.T, agent, text string) *Turn {
	t.Helper()
	turn, err := ParseTranscript(agent, strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

// Recorded Claude Code transcripts (a first turn and a resume) become the
// same kind of steps as Codex's.
func TestClaudeTranscript(t *testing.T) {
	first := parseFixture(t, AgentClaude, "claude-turn1.jsonl")
	if len(first.Unknown) > 0 || len(first.Excluded) > 0 || first.Failed != "" {
		t.Fatalf("unknown %v, excluded %v, failed %q", first.Unknown, first.Excluded, first.Failed)
	}
	if first.SessionID == "" || first.Startup == nil || first.Startup.Model != "claude-haiku-5-5" {
		t.Fatalf("startup: %+v", first.Startup)
	}
	if len(first.Steps) != 2 || first.Steps[0].Tool != "Bash" || first.Steps[0].Input != "echo hello" || first.Steps[0].Output != "hello" {
		t.Fatalf("steps: %+v", first.Steps)
	}
	if !strings.Contains(first.Steps[1].Text, "Should I also run `echo bye`?") {
		t.Fatalf("the question is missing: %+v", first.Steps[1])
	}
	harmless := false
	for _, d := range first.Diagnostics {
		if d.Event == "rate_limit_event" {
			harmless = true
		}
	}
	if !harmless {
		t.Fatalf("the rate limit event is not kept as a diagnostic: %+v", first.Diagnostics)
	}
	second := parseFixture(t, AgentClaude, "claude-turn2.jsonl")
	steps := AssembleSteps("Run echo hello.", []*Turn{first, second}, []string{"Yes, go ahead."})
	kinds := []string{}
	for _, s := range steps {
		kinds = append(kinds, s.Kind)
	}
	if got := strings.Join(kinds, ","); got != "task,tool_call,message,reply,tool_call,final" {
		t.Fatalf("steps: %s", got)
	}
	if steps[3].N != 4 || steps[3].Text != "Yes, go ahead." || steps[3].Turn != 2 {
		t.Fatalf("the reply step: %+v", steps[3])
	}
}

func TestCodexTranscript(t *testing.T) {
	first := parseFixture(t, AgentCodex, "codex-turn1.jsonl")
	second := parseFixture(t, AgentCodex, "codex-turn2.jsonl")
	if len(first.Unknown)+len(second.Unknown) > 0 || first.SessionID == "" || first.SessionID != second.SessionID {
		t.Fatalf("unknown %v %v, sessions %q %q", first.Unknown, second.Unknown, first.SessionID, second.SessionID)
	}
	if len(first.Steps) != 2 || first.Steps[0].Input != "echo hello" || !first.Steps[0].Failed || first.Steps[1].Kind != StepMessage {
		t.Fatalf("steps: %+v", first.Steps)
	}
	steps := AssembleSteps("task", []*Turn{first, second}, []string{"Yes, go ahead."})
	if steps[len(steps)-1].Kind != StepFinal || steps[3].Kind != StepReply {
		t.Fatalf("steps: %+v", steps)
	}
}

func TestCodexItemsAndMetadata(t *testing.T) {
	turn := parseString(t, AgentCodex, `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"i0","type":"reasoning","text":"thinking"}}
{"type":"item.started","item":{"id":"i1","type":"todo_list","items":[]}}
{"type":"item.updated","item":{"id":"i1","type":"todo_list","items":[]}}
{"type":"item.completed","item":{"id":"i1","type":"todo_list","items":[]}}
{"type":"item.completed","item":{"id":"i2","type":"file_change","changes":[{"path":"/w/done.json","kind":"add"}],"status":"completed"}}
{"type":"item.started","item":{"id":"i3","type":"command_execution","command":"/bin/bash -lc 'sitechorus coverage --json'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"turn.completed","usage":{}}
`)
	if len(turn.Unknown) > 0 || len(turn.Excluded) > 0 {
		t.Fatalf("unknown %v, excluded %v", turn.Unknown, turn.Excluded)
	}
	if len(turn.Steps) != 2 || turn.Steps[0].Tool != "file_change" || turn.Steps[0].Input != "add /w/done.json" {
		t.Fatalf("steps: %+v", turn.Steps)
	}
	if turn.Steps[1].Input != "sitechorus coverage --json" || !strings.Contains(turn.Steps[1].Output, "did not finish") {
		t.Fatalf("a command that never finished: %+v", turn.Steps[1])
	}
	if len(turn.Diagnostics) < 4 {
		t.Fatalf("diagnostics: %+v", turn.Diagnostics)
	}
}

// A Codex tool call stands where it started, as a Claude tool call does: a
// long command keeps its place before the calls that ran alongside it, and
// its step carries the output and the result it finished with.
func TestCodexToolCallsStandWhereTheyStarted(t *testing.T) {
	turn := parseString(t, AgentCodex, `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"item_0","type":"command_execution","command":"/bin/bash -lc 'sitechorus strings scan --wait --json'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"/bin/bash -lc 'sitechorus api get /strings/scan --json'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"/bin/bash -lc 'sitechorus api get /strings/scan --json'","aggregated_output":"{\"state\":\"running\"}\n","exit_code":0,"status":"completed"}}
{"type":"item.updated","item":{"id":"item_0","type":"command_execution","command":"/bin/bash -lc 'sitechorus strings scan --wait --json'","aggregated_output":"Waiting for the scan.\n","exit_code":null,"status":"in_progress"}}
{"type":"item.started","item":{"id":"item_2","type":"command_execution","command":"/bin/bash -lc 'sitechorus strings list --edition de --json'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_2","type":"command_execution","command":"/bin/bash -lc 'sitechorus strings list --edition de --json'","aggregated_output":"{\"items\":[]}\n","exit_code":0,"status":"completed"}}
{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"The scan is still running."}}
{"type":"item.completed","item":{"id":"item_0","type":"command_execution","command":"/bin/bash -lc 'sitechorus strings scan --wait --json'","aggregated_output":"Waiting for the scan.\n{\"state\":\"failed\"}\n","exit_code":2,"status":"failed"}}
{"type":"turn.completed","usage":{}}
`)
	if len(turn.Unknown) > 0 || len(turn.Excluded) > 0 {
		t.Fatalf("unknown %v, excluded %v", turn.Unknown, turn.Excluded)
	}
	want := []Step{
		{Kind: StepToolCall, Tool: "shell", Input: "sitechorus strings scan --wait --json", Output: "Waiting for the scan.\n{\"state\":\"failed\"}\n", Failed: true},
		{Kind: StepToolCall, Tool: "shell", Input: "sitechorus api get /strings/scan --json", Output: "{\"state\":\"running\"}\n"},
		{Kind: StepToolCall, Tool: "shell", Input: "sitechorus strings list --edition de --json", Output: "{\"items\":[]}\n"},
		{Kind: StepMessage, Text: "The scan is still running."},
	}
	if !reflect.DeepEqual(turn.Steps, want) {
		t.Fatalf("steps:\n%+v\nwant:\n%+v", turn.Steps, want)
	}
	steps := AssembleSteps("task", []*Turn{turn}, nil)
	if steps[1].N != 2 || steps[1].Input != "sitechorus strings scan --wait --json" || steps[4].Kind != StepFinal {
		t.Fatalf("numbered steps: %+v", steps)
	}
}

// A Codex tool call that never completes keeps the place where it started,
// with what it printed so far, and says that it did not finish.
func TestCodexToolCallThatNeverCompletesKeepsItsPlace(t *testing.T) {
	turn := parseString(t, AgentCodex, `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"item_0","type":"command_execution","command":"/bin/bash -lc 'sitechorus login http://127.0.0.1:8468 --no-browser'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.updated","item":{"id":"item_0","type":"command_execution","command":"/bin/bash -lc 'sitechorus login http://127.0.0.1:8468 --no-browser'","aggregated_output":"Waiting for the approval.\n","exit_code":null,"status":"in_progress"}}
{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"/bin/bash -lc 'sitechorus status --json'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"/bin/bash -lc 'sitechorus status --json'","aggregated_output":"not logged in\n","exit_code":3,"status":"failed"}}
{"type":"item.completed","item":{"id":"item_2","type":"agent_message","text":"Please approve the login in your browser."}}
{"type":"turn.completed","usage":{}}
`)
	want := []Step{
		{Kind: StepToolCall, Tool: "shell", Input: "sitechorus login http://127.0.0.1:8468 --no-browser", Output: "Waiting for the approval.\n\n[the command did not finish]"},
		{Kind: StepToolCall, Tool: "shell", Input: "sitechorus status --json", Output: "not logged in\n", Failed: true},
		{Kind: StepMessage, Text: "Please approve the login in your browser."},
	}
	if !reflect.DeepEqual(turn.Steps, want) {
		t.Fatalf("steps:\n%+v\nwant:\n%+v", turn.Steps, want)
	}
}

// Tool calls that complete in the order they started give the same steps as
// when each step was placed at its item's completion, and the diagnostics
// stay as they were, a to-do list's at its completion.
func TestCodexItemsInOrderKeepTheirSteps(t *testing.T) {
	turn := parseString(t, AgentCodex, `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"I will read the skill file."}}
{"type":"item.completed","item":{"id":"item_1","type":"reasoning","text":"thinking"}}
{"type":"item.started","item":{"id":"item_2","type":"todo_list","items":[]}}
{"type":"item.started","item":{"id":"item_3","type":"command_execution","command":"/bin/bash -lc 'cat SKILL.md'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_3","type":"command_execution","command":"/bin/bash -lc 'cat SKILL.md'","aggregated_output":"# sitechorus\n","exit_code":0,"status":"completed"}}
{"type":"item.updated","item":{"id":"item_2","type":"todo_list","items":[]}}
{"type":"item.completed","item":{"id":"item_4","type":"file_change","changes":[{"path":"/w/b.json","kind":"add"},{"path":"/w/a.json","kind":"update"}],"status":"completed"}}
{"type":"item.started","item":{"id":"item_5","type":"command_execution","command":"/bin/bash -lc 'sitechorus status'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_5","type":"command_execution","command":"/bin/bash -lc 'sitechorus status'","aggregated_output":"not logged in\n","exit_code":3,"status":"failed"}}
{"type":"item.completed","item":{"id":"item_2","type":"todo_list","items":[]}}
{"type":"item.completed","item":{"id":"item_6","type":"error","message":"a warning"}}
{"type":"item.completed","item":{"id":"item_7","type":"agent_message","text":"The site needs a login."}}
{"type":"turn.completed","usage":{}}
`)
	if len(turn.Unknown) > 0 || len(turn.Excluded) > 0 || turn.SessionID != "t1" {
		t.Fatalf("unknown %v, excluded %v, session %q", turn.Unknown, turn.Excluded, turn.SessionID)
	}
	want := []Step{
		{Kind: StepMessage, Text: "I will read the skill file."},
		{Kind: StepToolCall, Tool: "shell", Input: "cat SKILL.md", Output: "# sitechorus\n"},
		{Kind: StepToolCall, Tool: "file_change", Input: "add /w/b.json\nupdate /w/a.json"},
		{Kind: StepToolCall, Tool: "shell", Input: "sitechorus status", Output: "not logged in\n", Failed: true},
		{Kind: StepMessage, Text: "The site needs a login."},
	}
	if !reflect.DeepEqual(turn.Steps, want) {
		t.Fatalf("steps:\n%+v\nwant:\n%+v", turn.Steps, want)
	}
	wantDiagnostics := []Diagnostic{
		{Event: "turn.started"}, {Event: "item/reasoning"}, {Event: "item/todo_list"},
		{Event: "item/error", Note: "a warning"}, {Event: "turn.completed"},
	}
	if !reflect.DeepEqual(turn.Diagnostics, wantDiagnostics) {
		t.Fatalf("diagnostics: %+v", turn.Diagnostics)
	}
}

// An MCP call or a web search that several events report is one step, where
// it started, and one note of what the launch contract excludes.
func TestCodexExcludedCallIsNotedOnce(t *testing.T) {
	turn := parseString(t, AgentCodex, `{"type":"item.started","item":{"id":"item_0","type":"mcp_tool_call","server":"chrome","tool":"open","status":"in_progress"}}
{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"/bin/bash -lc 'sitechorus status --json'","aggregated_output":"","exit_code":null,"status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"/bin/bash -lc 'sitechorus status --json'","aggregated_output":"{}\n","exit_code":0,"status":"completed"}}
{"type":"item.updated","item":{"id":"item_0","type":"mcp_tool_call","server":"chrome","tool":"open","status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_0","type":"mcp_tool_call","server":"chrome","tool":"open","status":"completed"}}
{"type":"item.started","item":{"id":"item_2","type":"web_search","query":""}}
{"type":"item.completed","item":{"id":"item_2","type":"web_search","query":"sitechorus menus"}}
`)
	tools := []string{}
	for _, s := range turn.Steps {
		tools = append(tools, s.Tool+" "+s.Input)
	}
	if got := strings.Join(tools, ", "); got != "mcp chrome/open, shell sitechorus status --json, web_search sitechorus menus" {
		t.Fatalf("steps: %s", got)
	}
	if !reflect.DeepEqual(turn.Excluded, []string{"an MCP tool call (chrome/open)", "a web search"}) {
		t.Fatalf("excluded: %v", turn.Excluded)
	}
}

// An event the parser does not know might hide a tool call, so it makes
// the run unscorable; an excluded tool shows up as such.
func TestUnknownAndExcludedEvents(t *testing.T) {
	cases := []struct {
		agent, text, unknown, excluded string
	}{
		{AgentClaude, `{"type":"stream_event","event":{}}`, "stream_event", ""},
		{AgentClaude, `{"type":"assistant","message":{"content":[{"type":"code_execution","id":"x"}]}}`, "assistant/code_execution", ""},
		{AgentClaude, `{"type":"system","subtype":"plugin_loaded"}`, "system/plugin_loaded", ""},
		{AgentClaude, `{"type":"system","subtype":"hook_started"}`, "", "a hook ran"},
		{AgentClaude, `{"type":"system","subtype":"thinking_tokens"}`, "", ""},
		{AgentClaude, `{"type":"system","subtype":"task_notification"}`, "", ""},
		{AgentClaude, `{"type":"system","subtype":"background_tasks_changed"}`, "", ""},
		{AgentClaude, `{"type":"system","subtype":"task_updated"}`, "", ""},
		{AgentClaude, `{"type":"tool_progress","tool_use_id":"x","elapsed_time_seconds":3}`, "", ""},
		{AgentClaude, `{"type":"assistant","message":{"content":[{"type":"server_tool_use","name":"web_search","input":{}}]}}`, "", "server_tool_use"},
		{AgentClaude, `not json`, "line 1 is not JSON", ""},
		{AgentCodex, `{"type":"item.completed","item":{"id":"x","type":"collab_tool_call"}}`, "item/collab_tool_call", ""},
		{AgentCodex, `{"type":"session.configured"}`, "session.configured", ""},
		{AgentCodex, `{"type":"item.completed","item":{"id":"x","type":"mcp_tool_call","server":"chrome","tool":"open"}}`, "", "MCP tool call"},
		{AgentCodex, `{"type":"item.completed","item":{"id":"x","type":"web_search","query":"sitechorus"}}`, "", "web search"},
	}
	for _, c := range cases {
		turn := parseString(t, c.agent, c.text+"\n")
		if c.unknown != "" && (len(turn.Unknown) != 1 || !strings.Contains(turn.Unknown[0], c.unknown)) {
			t.Errorf("%s %s: unknown %v", c.agent, c.text, turn.Unknown)
		}
		if c.excluded != "" && (len(turn.Excluded) != 1 || !strings.Contains(turn.Excluded[0], c.excluded)) {
			t.Errorf("%s %s: excluded %v", c.agent, c.text, turn.Excluded)
		}
	}
}

// Codex reports a model it cannot use as a failed turn.
func TestCodexFailedTurn(t *testing.T) {
	turn := parseString(t, AgentCodex, `{"type":"thread.started","thread_id":"t"}
{"type":"item.completed","item":{"id":"item_0","type":"error","message":"Model metadata for `+"`gpt-5.5`"+` not found."}}
{"type":"turn.started"}
{"type":"error","message":"The 'gpt-5.5' model is not supported when using Codex with a ChatGPT account."}
{"type":"turn.failed","error":{"message":"The 'gpt-5.5' model is not supported when using Codex with a ChatGPT account."}}
`)
	if len(turn.Unknown) > 0 || !strings.Contains(turn.Failed, "not supported") || len(turn.Steps) != 0 {
		t.Fatalf("got %+v", turn)
	}
}

func TestClaudeFailedTurn(t *testing.T) {
	turn := parseString(t, AgentClaude, `{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}`+"\n")
	if !strings.Contains(turn.Failed, "Not logged in") {
		t.Fatalf("failed: %q", turn.Failed)
	}
}

// Codex 0.180.0 runs its commands from a script and reports the script
// around them.
func TestCodexScriptAroundCommandsIsNoStep(t *testing.T) {
	turn, err := ParseTranscript(AgentCodex, strings.NewReader(`{"type":"item.started","item":{"id":"item_1","type":"tool_call","tool":"exec"}}
{"type":"item.started","item":{"id":"item_2","type":"command_execution","command":"/bin/bash -lc 'sitechorus status --json'","status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_2","type":"command_execution","command":"/bin/bash -lc 'sitechorus status --json'","aggregated_output":"{}","exit_code":0,"status":"completed"}}
{"type":"item.completed","item":{"id":"item_1","type":"tool_call","tool":"exec"}}
{"type":"item.completed","item":{"id":"item_3","type":"tool_call","tool":"wait"}}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.Unknown) > 0 || len(turn.Steps) != 1 || turn.Steps[0].Input != "sitechorus status --json" {
		t.Fatalf("unknown %v, steps %+v", turn.Unknown, turn.Steps)
	}
	turn, err = ParseTranscript(AgentCodex, strings.NewReader(`{"type":"item.completed","item":{"id":"item_1","type":"tool_call","tool":"fetch"}}`+"\n"))
	if err != nil || len(turn.Unknown) != 1 {
		t.Fatalf("another tool: %v, unknown %v", err, turn.Unknown)
	}
}
