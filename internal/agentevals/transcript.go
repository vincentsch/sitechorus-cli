package agentevals

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Step kinds.
const (
	StepTask     = "task"
	StepMessage  = "message"
	StepToolCall = "tool_call"
	StepReply    = "reply"
	StepFinal    = "final"
)

// stepOutputCap is how much of a tool's output a step keeps.
const stepOutputCap = 12 << 10

// Step is one numbered step of a run, the same for both agents.
type Step struct {
	N    int    `json:"n"`
	Kind string `json:"kind"`
	Turn int    `json:"turn"`
	// Text is a message, a reply or the task.
	Text string `json:"text,omitempty"`
	// Tool, Input and Output describe a tool call: the tool, its command
	// or file, and what it returned.
	Tool   string `json:"tool,omitempty"`
	Input  string `json:"input,omitempty"`
	Output string `json:"output,omitempty"`
	Failed bool   `json:"failed,omitempty"`
}

// Content is all text of a step, what a quote from it must appear in.
func (s Step) Content() string {
	return strings.Join(nonEmpty(s.Text, s.Input, s.Output), "\n")
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Diagnostic is an event that is not a step but is kept.
type Diagnostic struct {
	Turn  int    `json:"turn"`
	Event string `json:"event"`
	Note  string `json:"note,omitempty"`
}

// Startup is the metadata an agent reports when it starts.
type Startup struct {
	SessionID   string   `json:"session_id,omitempty"`
	Model       string   `json:"model,omitempty"`
	Version     string   `json:"version,omitempty"`
	Tools       []string `json:"tools,omitempty"`
	MCPServers  []string `json:"mcp_servers,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	Plugins     []string `json:"plugins,omitempty"`
	OutputStyle string   `json:"output_style,omitempty"`
	Permission  string   `json:"permission_mode,omitempty"`
}

// Turn is one parsed agent invocation: a first launch or a resume.
type Turn struct {
	SessionID   string
	Steps       []Step
	Diagnostics []Diagnostic
	Startup     *Startup
	// Unknown lists events the parser does not know. Any of them makes
	// the run unscorable, because it might hide a tool call.
	Unknown []string
	// Excluded lists things the launch contract excludes that showed up
	// in the transcript, such as an MCP tool call.
	Excluded []string
	// Failed holds the agent's own error when the turn ended in one.
	Failed string
}

// ParseTranscript parses one turn of an agent's JSON event output.
func ParseTranscript(agent string, r io.Reader) (*Turn, error) {
	switch agent {
	case AgentClaude:
		return parseClaude(r)
	case AgentCodex:
		return parseCodex(r)
	}
	return nil, fmt.Errorf("unknown agent %q", agent)
}

func eachLine(r io.Reader, fn func(n int, raw []byte) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		if err := fn(n, line); err != nil {
			return err
		}
	}
	return sc.Err()
}

func capText(s string) string {
	if len(s) <= stepOutputCap {
		return s
	}
	cut := stepOutputCap
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n[… %d more characters]", len(s)-cut)
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// --- Claude Code (claude -p --output-format stream-json --verbose) ---

type claudeEvent struct {
	Type        string                          `json:"type"`
	Subtype     string                          `json:"subtype"`
	SessionID   string                          `json:"session_id"`
	Message     json.RawMessage                 `json:"message"`
	Result      string                          `json:"result"`
	IsError     bool                            `json:"is_error"`
	Model       string                          `json:"model"`
	Tools       []string                        `json:"tools"`
	MCPServers  []struct{ Name string }         `json:"mcp_servers"`
	Skills      []string                        `json:"skills"`
	Plugins     []struct{ Name, Source string } `json:"plugins"`
	OutputStyle string                          `json:"output_style"`
	Permission  string                          `json:"permissionMode"`
	Version     string                          `json:"claude_code_version"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// Claude Code system events that are harmless metadata.
var claudeHarmlessSystem = map[string]bool{
	"compact_boundary": true, "api_retry": true, "status": true, "informational": true,
	// Claude Code 2.1.293 reports thinking budgets and the agent's own
	// background shell commands (Bash with run_in_background) this way.
	"thinking_tokens": true, "task_started": true, "task_notification": true,
	// Claude Code 2.1.325 also reports changes to those background commands.
	"background_tasks_changed": true, "task_updated": true,
}

func parseClaude(r io.Reader) (*Turn, error) {
	t := &Turn{}
	pending := map[string]int{}
	err := eachLine(r, func(n int, raw []byte) error {
		var ev claudeEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Unknown = append(t.Unknown, fmt.Sprintf("line %d is not JSON", n))
			return nil
		}
		if ev.SessionID != "" && t.SessionID == "" {
			t.SessionID = ev.SessionID
		}
		switch ev.Type {
		case "system":
			switch {
			case ev.Subtype == "init":
				st := &Startup{SessionID: ev.SessionID, Model: ev.Model, Version: ev.Version, Tools: ev.Tools,
					Skills: ev.Skills, OutputStyle: ev.OutputStyle, Permission: ev.Permission}
				for _, s := range ev.MCPServers {
					st.MCPServers = append(st.MCPServers, s.Name)
				}
				for _, p := range ev.Plugins {
					st.Plugins = append(st.Plugins, p.Source)
				}
				t.Startup = st
			case strings.HasPrefix(ev.Subtype, "hook_"):
				t.Excluded = append(t.Excluded, "a hook ran ("+ev.Subtype+")")
			case claudeHarmlessSystem[ev.Subtype]:
				t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "system/" + ev.Subtype})
			default:
				t.Unknown = append(t.Unknown, "system/"+ev.Subtype)
			}
		case "rate_limit_event", "tool_progress":
			// tool_progress (Claude Code 2.1.325) reports a running tool's
			// elapsed time; its tool_use and tool_result still arrive.
			t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: ev.Type})
		case "result":
			t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "result/" + ev.Subtype})
			if ev.IsError {
				t.Failed = strings.TrimSpace(ev.Subtype + ": " + ev.Result)
			}
		case "assistant":
			var msg struct{ Content []claudeBlock }
			if err := json.Unmarshal(ev.Message, &msg); err != nil {
				t.Unknown = append(t.Unknown, fmt.Sprintf("assistant message on line %d", n))
				return nil
			}
			for _, b := range msg.Content {
				switch b.Type {
				case "text":
					if strings.TrimSpace(b.Text) != "" {
						t.Steps = append(t.Steps, Step{Kind: StepMessage, Text: b.Text})
					}
				case "thinking", "redacted_thinking":
					t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "assistant/" + b.Type})
				case "tool_use":
					pending[b.ID] = len(t.Steps)
					t.Steps = append(t.Steps, claudeToolStep(b))
				case "server_tool_use", "mcp_tool_use":
					t.Excluded = append(t.Excluded, "a "+b.Type+" call ("+b.Name+")")
					t.Steps = append(t.Steps, Step{Kind: StepToolCall, Tool: b.Name, Input: compactJSON(b.Input)})
				default:
					t.Unknown = append(t.Unknown, "assistant/"+b.Type)
				}
			}
		case "user":
			var msg struct{ Content json.RawMessage }
			if err := json.Unmarshal(ev.Message, &msg); err != nil {
				t.Unknown = append(t.Unknown, fmt.Sprintf("user message on line %d", n))
				return nil
			}
			var blocks []claudeBlock
			if json.Unmarshal(msg.Content, &blocks) != nil {
				t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "user/text", Note: "context added by Claude Code"})
				return nil
			}
			for _, b := range blocks {
				switch b.Type {
				case "tool_result":
					i, ok := pending[b.ToolUseID]
					if !ok {
						t.Unknown = append(t.Unknown, "tool_result without its call")
						continue
					}
					delete(pending, b.ToolUseID)
					t.Steps[i].Output = capText(toolResultText(b.Content))
					t.Steps[i].Failed = b.IsError
				case "text", "image":
					t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "user/" + b.Type, Note: "context added by Claude Code"})
				case "web_search_tool_result", "mcp_tool_result":
					t.Excluded = append(t.Excluded, "a "+b.Type)
				default:
					t.Unknown = append(t.Unknown, "user/"+b.Type)
				}
			}
		default:
			t.Unknown = append(t.Unknown, ev.Type)
		}
		return nil
	})
	return t, err
}

func claudeToolStep(b claudeBlock) Step {
	var in map[string]any
	_ = json.Unmarshal(b.Input, &in)
	str := func(k string) string { s, _ := in[k].(string); return s }
	s := Step{Kind: StepToolCall, Tool: b.Name}
	switch b.Name {
	case "Bash":
		s.Input = str("command")
	case "Read":
		s.Input = str("file_path")
	case "Write":
		s.Input = str("file_path")
		s.Text = capText(str("content"))
	case "Edit":
		s.Input = str("file_path")
		s.Text = capText("replace:\n" + str("old_string") + "\nwith:\n" + str("new_string"))
	case "Glob", "Grep":
		s.Input = strings.TrimSpace(str("pattern") + " " + str("path"))
	case "Skill":
		s.Input = str("skill")
	default:
		s.Input = compactJSON(b.Input)
	}
	return s
}

func toolResultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct{ Type, Text string }
	if json.Unmarshal(raw, &parts) == nil {
		var out []string
		for _, p := range parts {
			if p.Text != "" {
				out = append(out, p.Text)
			}
		}
		return strings.Join(out, "\n")
	}
	return string(raw)
}

func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// --- Codex (codex exec --json) ---

type codexEvent struct {
	Type     string     `json:"type"`
	ThreadID string     `json:"thread_id"`
	Item     *codexItem `json:"item"`
	Message  string     `json:"message"`
	Error    *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type codexItem struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	Text             string `json:"text"`
	Command          string `json:"command"`
	AggregatedOutput string `json:"aggregated_output"`
	ExitCode         *int   `json:"exit_code"`
	Status           string `json:"status"`
	Changes          []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"changes"`
	Server  string `json:"server"`
	Tool    string `json:"tool"`
	Query   string `json:"query"`
	Message string `json:"message"`
}

// parseCodex reads one turn of codex exec --json. Each tool call stands where
// it started, as a Claude tool_use does: its step is placed at the item's
// first event, and later events of the item fill in that step's output and
// result, so a long command keeps its place before the calls that ran
// alongside it. Items that arrive complete, such as messages, are placed
// when they arrive.
func parseCodex(r io.Reader) (*Turn, error) {
	t := &Turn{Startup: &Startup{}}
	// Items that started and have not completed, with their latest state,
	// in the order of their first event.
	started := map[string]*codexItem{}
	done := map[string]bool{}
	var order []string
	// The index in t.Steps of each tool call placed at its first event.
	placed := map[string]int{}
	err := eachLine(r, func(n int, raw []byte) error {
		var ev codexEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Unknown = append(t.Unknown, fmt.Sprintf("line %d is not JSON", n))
			return nil
		}
		switch ev.Type {
		case "thread.started":
			t.SessionID = ev.ThreadID
			t.Startup.SessionID = ev.ThreadID
		case "turn.started", "turn.completed":
			t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: ev.Type})
		case "turn.failed":
			msg := ev.Type
			if ev.Error != nil {
				msg = ev.Error.Message
			}
			t.Failed = msg
			t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: ev.Type, Note: msg})
		case "error":
			t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: ev.Type, Note: ev.Message})
		case "item.started", "item.updated":
			if ev.Item == nil {
				t.Unknown = append(t.Unknown, ev.Type+" without an item")
				return nil
			}
			id := ev.Item.ID
			if done[id] {
				// A late event of an item that completed changes nothing.
				return nil
			}
			if _, seen := started[id]; !seen {
				order = append(order, id)
			}
			started[id] = ev.Item
			// A tool call is followed by its ID; one without an ID is
			// placed when it completes.
			if step, ok := codexToolStep(ev.Item, false); ok && id != "" {
				if i, seen := placed[id]; seen {
					t.Steps[i] = step
				} else {
					placed[id] = len(t.Steps)
					codexItemStep(t, ev.Item, false)
				}
			}
		case "item.completed":
			if ev.Item == nil {
				t.Unknown = append(t.Unknown, ev.Type+" without an item")
				return nil
			}
			id := ev.Item.ID
			delete(started, id)
			done[id] = true
			if i, seen := placed[id]; seen {
				if step, ok := codexToolStep(ev.Item, true); ok {
					t.Steps[i] = step
					return nil
				}
			}
			codexItemStep(t, ev.Item, true)
		default:
			t.Unknown = append(t.Unknown, ev.Type)
		}
		return nil
	})
	// Items that started and never completed, such as a command the
	// operator stopped, are still steps. A tool call already stands where
	// it started, and a command says there that it did not finish; any
	// other item is added at the end.
	for _, id := range order {
		if _, seen := placed[id]; seen {
			continue
		}
		if item, ok := started[id]; ok && !done[id] {
			codexItemStep(t, item, false)
		}
	}
	return t, err
}

// codexItemStep adds an item's step, diagnostic or note at the end of the
// turn so far.
func codexItemStep(t *Turn, item *codexItem, completed bool) {
	if step, ok := codexToolStep(item, completed); ok {
		t.Steps = append(t.Steps, step)
		switch item.Type {
		case "mcp_tool_call":
			t.Excluded = append(t.Excluded, "an MCP tool call ("+item.Server+"/"+item.Tool+")")
		case "web_search":
			t.Excluded = append(t.Excluded, "a web search")
		}
		return
	}
	switch item.Type {
	case "agent_message":
		if strings.TrimSpace(item.Text) != "" {
			t.Steps = append(t.Steps, Step{Kind: StepMessage, Text: item.Text})
		}
	case "reasoning":
		t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "item/reasoning"})
	case "todo_list":
		t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "item/todo_list"})
	case "error":
		t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "item/error", Note: item.Message})
	case "tool_call":
		// Since 0.180.0 Codex runs its commands from a script: exec holds
		// it, and wait waits for one still running. Every command of the
		// script is an item of its own, so these two are no steps. Any
		// other tool is one the parser does not know.
		if item.Tool == "exec" || item.Tool == "wait" {
			t.Diagnostics = append(t.Diagnostics, Diagnostic{Event: "item/tool_call", Note: item.Tool})
			return
		}
		t.Unknown = append(t.Unknown, "item/tool_call "+item.Tool)
	default:
		t.Unknown = append(t.Unknown, "item/"+item.Type)
	}
}

// codexToolStep is the step of an item that is a tool call, from the item's
// latest state; ok is false for every other item. A command that has not
// completed says so in its output.
func codexToolStep(item *codexItem, completed bool) (step Step, ok bool) {
	switch item.Type {
	case "command_execution":
		s := Step{Kind: StepToolCall, Tool: "shell", Input: unwrapShell(item.Command), Output: capText(item.AggregatedOutput)}
		s.Failed = item.Status == "failed" || (item.ExitCode != nil && *item.ExitCode != 0)
		if !completed {
			s.Output += "\n[the command did not finish]"
		}
		return s, true
	case "file_change":
		var paths []string
		for _, c := range item.Changes {
			paths = append(paths, c.Kind+" "+c.Path)
		}
		sort.Strings(paths)
		return Step{Kind: StepToolCall, Tool: "file_change", Input: strings.Join(paths, "\n"), Failed: item.Status == "failed"}, true
	case "mcp_tool_call":
		return Step{Kind: StepToolCall, Tool: "mcp", Input: item.Server + "/" + item.Tool}, true
	case "web_search":
		return Step{Kind: StepToolCall, Tool: "web_search", Input: item.Query}, true
	}
	return Step{}, false
}

// unwrapShell turns Codex's "/bin/bash -lc 'cmd'" into "cmd".
func unwrapShell(command string) string {
	words := SplitWords(command)
	if len(words) == 3 && (strings.HasSuffix(words[0], "sh")) && (words[1] == "-lc" || words[1] == "-c") {
		return words[2]
	}
	return command
}

// AssembleSteps numbers the steps of a run: the task, each turn's steps
// with the person reply that started it, and the last agent message as the
// final one.
func AssembleSteps(task string, turns []*Turn, replies []string) []Step {
	steps := []Step{{Kind: StepTask, Turn: 1, Text: task}}
	for i, t := range turns {
		if i > 0 && i-1 < len(replies) {
			steps = append(steps, Step{Kind: StepReply, Turn: i + 1, Text: replies[i-1]})
		}
		for _, s := range t.Steps {
			s.Turn = i + 1
			steps = append(steps, s)
		}
	}
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Kind == StepMessage {
			steps[i].Kind = StepFinal
			break
		}
		if steps[i].Kind != StepToolCall {
			break
		}
	}
	for i := range steps {
		steps[i].N = i + 1
	}
	return steps
}
