// Package mcp serves sitechorus to coding agents as a stdio MCP server.
//
// Every tool runs its sitechorus command in process, through the same
// command tree the binary uses, with --json and --no-prompt. A tool
// therefore checks, sends and reports exactly as its command does; the
// server only adds what MCP needs on top: typed arguments, read-only
// annotations, the confirm argument of the tools that ask the person
// first, and the rule that no tool spends money without an estimate.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	rungrad "github.com/vincentsch/rungrad"
)

// Result is what one command printed and its exit code.
type Result struct {
	Stdout []byte
	Stderr []byte
	Exit   int
}

// Runner runs one sitechorus command in process. args do not include the
// program's name; stdin feeds a command that reads "-".
type Runner func(ctx context.Context, args []string, stdin io.Reader) Result

// AppRunner runs every command in a fresh instance of the command tree that
// newApp builds. setup, when set, prepares each instance's factory, such as
// its environment in tests. Nothing ever prompts: the commands run as they
// do without a terminal.
func AppRunner(newApp func() *rungrad.App, setup func(*rungrad.Factory)) Runner {
	return func(ctx context.Context, args []string, stdin io.Reader) Result {
		app := newApp()
		f := app.Factory()
		if setup != nil {
			setup(f)
		}
		f.PromptTerminalSet, f.PromptTerminal = true, false
		f.OutputTerminalSet, f.OutputTerminal = true, false
		if stdin == nil {
			stdin = strings.NewReader("")
		}
		app.Root().SetContext(ctx)
		var out, errb bytes.Buffer
		exit := app.RunIO(args, stdin, &out, &errb)
		return Result{Stdout: out.Bytes(), Stderr: errb.Bytes(), Exit: exit}
	}
}

// Options configure the server.
type Options struct {
	// Run runs one command.
	Run Runner
	// Version is the version the server reports.
	Version string
	// Site is the saved site tools use when a call names none.
	Site string
	// Flags are global flags added to every command, such as --config=….
	Flags []string
}

// NewServer builds the server with every tool. Starting it and listing the
// tools need no login.
func NewServer(opts Options) *sdk.Server {
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	s := sdk.NewServer(&sdk.Implementation{Name: "sitechorus", Title: "SiteChorus", Version: version}, &sdk.ServerOptions{
		Instructions: instructions,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	(&server{opts: opts}).register(s)
	return s
}

// Serve runs the server on in and out until the client closes in or ctx
// ends.
func Serve(ctx context.Context, opts Options, in io.Reader, out io.Writer) error {
	transport := &sdk.IOTransport{Reader: nopReadCloser{in}, Writer: nopWriteCloser{out}}
	err := NewServer(opts).Run(ctx, transport)
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "EOF") {
		return nil
	}
	return err
}

type nopReadCloser struct{ io.Reader }

func (nopReadCloser) Close() error { return nil }

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

const instructions = `sitechorus controls a WordPress site that has the SiteChorus multilingual plugin. Every tool runs the sitechorus command of the same name and answers with its JSON.

Start with sitechorus_get_status. Before every change, call the tool with dry_run: true and show the person the summary. sitechorus_launch_edition, sitechorus_mark_up_to_date and sitechorus_resolve_conflict change the site only with confirm: true, which you pass after the person agreed.

No tool spends money without an estimate the person saw: get one with sitechorus_estimate_job (or sitechorus_resolve_conflict with dry_run: true), show it, and after the person agrees pass its id as confirm_estimate.

On an error, read next_step and follow it once; then ask the person. When the error says to run sitechorus login, ask the person to run it in their own terminal. Never ask for passwords or tokens.`

// server holds the options; calls run one at a time.
type server struct {
	opts Options
	mu   sync.Mutex
}

// call is one command: its path and flags, then positional arguments,
// which follow "--" so that no value is ever read as a flag.
type call struct {
	args   []string
	params []string
	stdin  []byte
	dryRun bool
}

func (s *server) run(ctx context.Context, site string, c call) Result {
	argv := append([]string{}, c.args...)
	argv = append(argv, "--json", "--no-prompt")
	if site == "" {
		site = s.opts.Site
	}
	if site != "" {
		argv = append(argv, "--site="+site)
	}
	argv = append(argv, s.opts.Flags...)
	if c.dryRun {
		argv = append(argv, "--dry-run")
	}
	if len(c.params) > 0 {
		argv = append(append(argv, "--"), c.params...)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opts.Run(ctx, argv, bytes.NewReader(c.stdin))
}

// toolResult turns a command's result into the tool's answer: its JSON on
// success, its error object as a tool error otherwise.
func toolResult(r Result) *sdk.CallToolResult {
	if r.Exit != 0 {
		return errorResult(errorObject(r))
	}
	out := bytes.TrimSpace(r.Stdout)
	res := &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(out)}}}
	if len(out) > 0 && out[0] == '{' && json.Valid(out) {
		res.StructuredContent = json.RawMessage(out)
	}
	if notes := strings.TrimSpace(string(r.Stderr)); notes != "" {
		res.Content = append(res.Content, &sdk.TextContent{Text: "Notes:\n" + notes})
	}
	return res
}

// errorObject is the command's JSON error object from stderr. A command
// that wrote something else gets an object with that text.
func errorObject(r Result) map[string]any {
	text := bytes.TrimSpace(r.Stderr)
	var obj map[string]any
	if json.Unmarshal(text, &obj) == nil && obj != nil {
		return obj
	}
	if i := bytes.LastIndex(text, []byte("\n{")); i >= 0 && json.Unmarshal(text[i+1:], &obj) == nil && obj != nil {
		return obj
	}
	message := string(text)
	if message == "" {
		message = "sitechorus failed without a message."
	}
	return map[string]any{"error": message, "exit_code": r.Exit}
}

func errorResult(obj map[string]any) *sdk.CallToolResult {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(obj)
	return &sdk.CallToolResult{
		IsError:           true,
		Content:           []sdk.Content{&sdk.TextContent{Text: strings.TrimSpace(buf.String())}},
		StructuredContent: obj,
	}
}

// refusal is an error the server raises itself, before anything is sent.
func refusal(code, message, next string) *sdk.CallToolResult {
	return errorResult(map[string]any{
		"code":      code,
		"error":     message,
		"exit_code": rungrad.ExitUsage,
		"next_step": map[string]any{"text": next},
	})
}

const codeConfirmationRequired = "cli_confirmation_required"

// withNextStep replaces the next step of a confirmation refusal, which names
// a command line, with what an MCP client does instead.
func withNextStep(res *sdk.CallToolResult, code, next string) *sdk.CallToolResult {
	if !res.IsError {
		return res
	}
	obj, ok := res.StructuredContent.(map[string]any)
	if !ok || obj["code"] != code {
		return res
	}
	obj["next_step"] = map[string]any{"text": next}
	return errorResult(obj)
}
