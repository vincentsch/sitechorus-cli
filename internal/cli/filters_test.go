package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/transform"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// A --jq filter or --template that does not fit the output is the caller's
// mistake: exit 1, never 2, with stdout empty. On a read or a dry run the
// next step is to look at the output with --json; after a real write the
// message says that the change was made, and the next step is not to run
// it again.
func TestFilterThatDoesNotFitExitsOne(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	const readNext = "Run the same command with --json instead of --jq to see the output, then fix the filter."
	const writeNext = "Do not run the change again. Read the result with a read command."
	for _, tc := range []struct {
		name  string
		args  []string
		code  string
		start string
		next  string
	}{
		{"a read", []string{"editions", "list", "--jq", "[.[] | {id, state}]"}, "cli_jq_failed", "The --jq filter does not fit this output: expected an object but got: array ([{", readNext},
		{"a read with --json", []string{"editions", "list", "--json", "--jq", "[.[] | {id, state}]"}, "cli_jq_failed", "The --jq filter does not fit this output: ", readNext},
		{"a dry run", []string{"editions", "hide", "de", "--dry-run", "--jq", ".[0]"}, "cli_jq_failed", "The --jq filter does not fit this output: expected an array but got: object", readNext},
		{"a real write", []string{"strings", "set", "102", "--edition", "de", "--text", "Suche", "--jq", ".[0]"}, "cli_jq_failed", "The change was made, but the --jq filter does not fit its answer: expected an array but got: object", writeNext},
		{"a raw write", []string{"api", "patch", "/editions/de", "--field", "name=Deutsch", "--jq", ".[0]"}, "cli_jq_failed", "The change was made, but the --jq filter does not fit its answer: ", writeNext},
		{"a template on a read", []string{"editions", "list", "--template", "{{.nope}}"}, "cli_template_failed", "The --template does not fit this output: template: ", "Run the same command with --json instead of --template to see the output, then fix the template."},
		{"a template on a real write", []string{"editions", "launch", "es", "--template", "{{.nope}}"}, "cli_template_failed", "The change was made, but the --template does not fit its answer: template: ", writeNext},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := run(t, site, tc.args...)
			if res.Exit != 1 || res.Stdout != "" {
				t.Fatalf("exit %d, stdout %q\n%s", res.Exit, res.Stdout, res.Stderr)
			}
			e := decodeObject(t, res.Stderr)
			next, _ := e["next_step"].(map[string]any)
			if e["code"] != tc.code || e["exit_code"] != float64(1) || !strings.HasPrefix(e["error"].(string), tc.start) || !strings.HasSuffix(e["error"].(string), ".") || next["text"] != tc.next {
				t.Fatalf("error %v", e)
			}
		})
	}
	// The change was made exactly once.
	if n := len(srv.Site.RequestsFor("PUT", "/strings/102/translations/de")); n != 1 {
		t.Fatalf("strings set sent %d times", n)
	}
	// A filter that does not parse keeps rungrad's exit 1 and message, is
	// a usage error like every bad flag value, with the command's --help as
	// the next step, and nothing is sent.
	srv.Site.ResetRequests()
	for _, tc := range []struct {
		args []string
		help string
	}{
		{[]string{"strings", "set", "102", "--edition", "de", "--text", "Suche", "--jq", ".["}, "sitechorus strings set --help"},
		{[]string{"editions", "list", "--template", "{{.nope"}, "sitechorus editions list --help"},
	} {
		res := run(t, site, tc.args...)
		e := decodeObject(t, res.Stderr)
		next, _ := e["next_step"].(map[string]any)
		if res.Exit != 1 || e["code"] != codeUsage || next["cli"] != tc.help || !strings.HasPrefix(e["error"].(string), "invalid --") {
			t.Fatalf("%v: exit %d %v", tc.args, res.Exit, e)
		}
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("%d requests sent for filters that do not parse", n)
	}
}

// For people the same error reads as an Error: line and a Next: line.
func TestFilterThatDoesNotFitForPeople(t *testing.T) {
	var stderr bytes.Buffer
	misfit := &transform.Error{Mode: "jq", Stage: "run", Err: errors.New("expected an object but got: array ([1])")}
	read := &cobra.Command{Use: "list"}
	write := &cobra.Command{Use: "set", Annotations: map[string]string{rungrad.AnnotationMutates: "true"}}
	same := func(s string) string { return s }
	for _, tc := range []struct {
		cmd    *cobra.Command
		dryRun bool
		want   string
	}{
		{read, false, "Error: The --jq filter does not fit this output: expected an object but got: array ([1]).\nNext: Run the same command with --json instead of --jq to see the output, then fix the filter.\n"},
		{write, true, "Error: The --jq filter does not fit this output: expected an object but got: array ([1]).\nNext: Run the same command with --json instead of --jq to see the output, then fix the filter.\n"},
		{write, false, "Error: The change was made, but the --jq filter does not fit its answer: expected an object but got: array ([1]).\nNext: Do not run the change again. Read the result with a read command.\n"},
	} {
		stderr.Reset()
		ctx := rungrad.ErrorContext{Err: misfit, Command: tc.cmd, Stderr: &stderr, Flags: rungrad.GlobalFlags{DryRun: tc.dryRun}, RedactString: same, RedactJSON: func(b []byte) []byte { return b }}
		if code := classifyError(ctx); code != 1 {
			t.Fatalf("exit %d", code)
		}
		if err := renderError(ctx); err != nil || stderr.String() != tc.want {
			t.Fatalf("got %q, want %q", stderr.String(), tc.want)
		}
	}
	// Every other error keeps rungrad's exit code.
	if code := classifyError(rungrad.ErrorContext{Err: &transform.Error{Mode: "jq", Stage: "parse", Err: errors.New("x")}}); code != 0 {
		t.Fatalf("a filter that does not parse: %d", code)
	}
	if code := classifyError(rungrad.ErrorContext{Err: errors.New("site down")}); code != 0 {
		t.Fatalf("another error: %d", code)
	}
}

// auth token create keeps its own message when a filter fails on its
// answer, because the filter's error may quote the new token, and exits 1
// as every other filter that does not fit.
func TestTokenCreateWithAFilterThatDoesNotFit(t *testing.T) {
	s := newSession(t)
	srv := s.startFake(fakesite.Options{})
	s.login(srv.URL, "--scope", "read,write,translate,manage")
	res := s.run("auth", "token", "create", "--name", "ci", "--jq", ".[0]")
	if res.Exit != 1 || res.Stdout != "" {
		t.Fatalf("exit %d\n%s", res.Exit, res.Stdout)
	}
	e := decodeObject(t, res.Stderr)
	if e["code"] != "cli_token_not_shown" || !strings.HasPrefix(e["error"].(string), "The token was created, but sitechorus could not print it, so it is lost.") || strings.Contains(res.Stderr, "sc_pat_") {
		t.Fatalf("error %v", e)
	}
}
