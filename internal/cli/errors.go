package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/redact"
	"github.com/vincentsch/rungrad/transform"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

type errorDetailer interface {
	ErrorDetails() any
}

// renderError writes one error. In machine mode it is a single JSON object
// with error and exit_code, plus code, status, details, hint, next_step and
// request_id when the error carries them, with keys sorted. People get
// "Error: <message>", the error's lines for people, and its next step as
// "Next: <sentence>" and "Run: <command>" (wpapi.NextStep.Lines). Everything
// loses its control characters and passes rungrad's redaction, and a key
// typed on the command line is hidden too, since errors repeat what was
// typed.
func renderError(ctx rungrad.ErrorContext) error {
	ctx.Err = commandUsage(ctx.Command, ctx.Err)
	ctx.Err = misfitFilterError(ctx)
	ctx.Err = argumentUsage(ctx.Command, ctx.ExitCode, ctx.Err)
	typed := typedKeys(ctx.Args)
	shown := func(s string) string { return typed.RedactString(ctx.RedactString(cleanText(s))) }
	fields := map[string]any{}
	var detailer errorDetailer
	if errors.As(ctx.Err, &detailer) {
		if m, ok := detailer.ErrorDetails().(map[string]any); ok {
			fields = m
		}
	}
	if ctx.MachineOutput {
		body := map[string]any{}
		for k, v := range fields {
			body[k] = v
		}
		body["error"] = ctx.Err.Error()
		body["exit_code"] = ctx.ExitCode
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(body); err != nil {
			return err
		}
		_, err := ctx.Stderr.Write(escapeJSON(typed.RedactJSON(ctx.RedactJSON(buf.Bytes()))))
		return err
	}
	if _, err := fmt.Fprintln(ctx.Stderr, shown("Error: "+ctx.Err.Error())); err != nil {
		return err
	}
	var we *wpapi.Error
	if errors.As(ctx.Err, &we) {
		for _, line := range append(takenAddresses(we), we.Lines...) {
			if _, err := fmt.Fprintln(ctx.Stderr, shown(line)); err != nil {
				return err
			}
		}
	}
	if next, ok := fields["next_step"].(*wpapi.NextStep); ok {
		for _, line := range next.Lines() {
			if _, err := fmt.Fprintln(ctx.Stderr, shown(line)); err != nil {
				return err
			}
		}
	}
	return nil
}

// mostTaken is how many taken addresses of one refusal people see.
const mostTaken = 20

// takenAddresses names, for people, the posts and terms of the site's
// refusal sitechorus_slug_taken by their IDs, from details.conflicts: whose
// address is taken, and by which one. The message names one of them at most,
// and by its title, which a command does not take.
func takenAddresses(e *wpapi.Error) []string {
	if e.Code != "sitechorus_slug_taken" {
		return nil
	}
	raw, _ := json.Marshal(e.Details)
	var details struct {
		Conflicts []struct {
			Object objectRef `json:"object"`
			With   objectRef `json:"conflicts_with"`
		} `json:"conflicts"`
	}
	if json.Unmarshal(raw, &details) != nil {
		return nil
	}
	var lines []string
	for i, c := range details.Conflicts {
		if i == mostTaken {
			lines = append(lines, fmt.Sprintf("and %d more", len(details.Conflicts)-i))
			break
		}
		if c.Object.ID > 0 && c.With.ID > 0 {
			lines = append(lines, fmt.Sprintf("The address of %s is taken by %s.", c.Object, c.With))
		}
	}
	return lines
}

// keyForm finds what has the form of a key, anywhere in a word: DeepL's
// key with or without the :fx of a Free key, UnSpar's team key and a
// SiteChorus token.
var keyForm = regexp.MustCompile(`(?i)[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}(?::fx)?|\busk_[\w-]+|sc_pat_[\w-]+`)

// typedKeys are the keys on a command line, such as one given as a command,
// as a flag or as a source's name, for errors to leave out. Only what was
// typed is hidden, so the site's own IDs stay readable. The value of
// --idempotency-key is no key of this kind: it is often a UUID, the form of
// DeepL's keys, and the command an error prints to run next needs it.
func typedKeys(args []string) *redact.Registry {
	keys := redact.NewRegistry()
	for i, word := range args {
		if i > 0 && args[i-1] == "--idempotency-key" || strings.HasPrefix(word, "--idempotency-key=") {
			continue
		}
		for _, key := range keyForm.FindAllString(word, -1) {
			keys.Add(key)
			// An error may name the key without its ending.
			if i := strings.LastIndex(key, ":"); i > 0 {
				keys.Add(key[:i])
			}
		}
	}
	return keys
}

// failedOnOutput reports whether err is a --jq filter or a --template that
// failed on the command's output, rather than one that does not parse.
func failedOnOutput(err error) (*transform.Error, bool) {
	var te *transform.Error
	return te, errors.As(err, &te) && te.Stage == "run"
}

// classifyError chooses the exit code where it differs from rungrad's: a
// --jq filter or --template that does not fit the output is the caller's
// mistake, so it exits 1, where rungrad says 2. Exit 2 stays for site and
// network problems. Every other error keeps rungrad's code.
func classifyError(ctx rungrad.ErrorContext) int {
	if _, misfit := failedOnOutput(ctx.Err); misfit {
		return rungrad.ExitUsage
	}
	return 0
}

// exitCodeFor is the exit code of err under classifyError.
func exitCodeFor(err error) int {
	var te *transform.Error
	if errors.As(err, &te) {
		return rungrad.ExitUsage
	}
	return rungrad.ExitCodeFor(err)
}

// misfitFilterError words a --jq filter or --template that failed on the
// data. rungrad runs it when the result is written, after the request, so
// on a write that was not a dry run the change was made: the message says
// so, and the next step is not to run the change again. On a read or a dry
// run the next step is to look at the output with --json first. Stdout
// stays empty either way.
func misfitFilterError(ctx rungrad.ErrorContext) error {
	te, misfit := failedOnOutput(ctx.Err)
	if !misfit {
		return ctx.Err
	}
	what, flag, fix, code := "--jq filter", "--jq", "filter", wpapi.CodeJQFailed
	if te.Mode == "template" {
		what, flag, fix, code = "--template", "--template", "template", wpapi.CodeTemplateFailed
	}
	cause := strings.TrimSuffix(te.Err.Error(), ".")
	if madeChange(ctx) {
		return &wpapi.Error{
			Message: fmt.Sprintf("The change was made, but the %s does not fit its answer: %s.", what, cause),
			Exit:    rungrad.ExitUsage,
			Code:    code,
			Next:    &wpapi.NextStep{Text: "Do not run the change again. Read the result with a read command."},
			Err:     ctx.Err,
		}
	}
	return &wpapi.Error{
		Message: fmt.Sprintf("The %s does not fit this output: %s.", what, cause),
		Exit:    rungrad.ExitUsage,
		Code:    code,
		Next:    &wpapi.NextStep{Text: fmt.Sprintf("Run the same command with --json instead of %s to see the output, then fix the %s.", flag, fix)},
		Err:     ctx.Err,
	}
}

// madeChange reports whether the failed command changed something before
// its output was written: a write, including api post, put, patch and
// delete, that was not a dry run.
func madeChange(ctx rungrad.ErrorContext) bool {
	return ctx.Command != nil && ctx.Command.Annotations[rungrad.AnnotationMutates] == "true" && !ctx.Flags.DryRun
}
