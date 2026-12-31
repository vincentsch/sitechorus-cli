package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// extraWords are more arguments than any command takes.
var extraWords = []string{"one", "two", "three", "four", "five", "six", "seven", "eight"}

// TestEveryArgumentErrorIsAUsageError walks the command tree: every
// runnable command, logged in to the fake site, runs with a missing
// argument when it needs one, and with more arguments than it takes
// otherwise. Either way it exits 1 with cli_usage and a next step with a
// command. cobra's own help command takes any words by design and is left
// out, as are the hidden endpoints of the frameworks for other programs,
// such as rungrad's __rungrad_manifest, which ignore their words.
func TestEveryArgumentErrorIsAUsageError(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	root := testApp().Root()
	var commands []*cobra.Command
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if c == root && sub.Name() == "help" || sub.Hidden && strings.HasPrefix(sub.Name(), "__") {
				continue
			}
			if sub.Runnable() {
				commands = append(commands, sub)
			}
			walk(sub)
		}
	}
	walk(root)
	if len(commands) < 50 {
		t.Fatalf("only %d commands found", len(commands))
	}
	for _, cmd := range commands {
		path := strings.Fields(commandName(cmd))
		t.Run(strings.Join(path, " "), func(t *testing.T) {
			args, line := path, "a missing argument"
			if cmd.ValidateArgs(nil) == nil {
				args, line = append(append([]string{}, path...), extraWords...), "more arguments than it takes"
			}
			res := run(t, site, append(args, "--json")...)
			if res.Exit != 1 {
				t.Fatalf("%s: exit %d, want 1\nstdout: %s\nstderr: %s", line, res.Exit, res.Stdout, res.Stderr)
			}
			e := decodeObject(t, res.Stderr)
			next, _ := e["next_step"].(map[string]any)
			if cli, _ := next["cli"].(string); e["code"] != codeUsage || cli == "" {
				t.Fatalf("%s: %v", line, e)
			}
		})
	}
}

// TestUsageErrorsFromChecksAndFlags checks the argument errors that come
// from the client's checks and from flag values, which also get cli_usage
// and the command's --help, and the exit-1 errors that are no argument
// errors and keep their own form.
func TestUsageErrorsFromChecksAndFlags(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})
	site := loggedIn(srv.URL)
	for _, tc := range []struct {
		name string
		args []string
		help string
	}{
		{"--limit 0", []string{"content", "list", "--limit", "0"}, "sitechorus content list --help"},
		{"a bad idempotency key", []string{"editions", "launch", "es", "--idempotency-key", "has space"}, "sitechorus editions launch --help"},
		{"settings set without a value", []string{"settings", "set", "glossary"}, "sitechorus settings set --help"},
		{"strings set with --text and --plural", []string{"strings", "set", "102", "--edition", "de", "--text", "Suche", "--plural", "Suche"}, "sitechorus strings set --help"},
		{"auth token create without --name", []string{"auth", "token", "create"}, "sitechorus auth token create --help"},
		{"a missing required flag", []string{"editions", "create", "fr", "--language", "fr", "--locale", "fr_FR"}, "sitechorus editions create --help"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := run(t, site, append(tc.args, "--json")...)
			e := decodeObject(t, res.Stderr)
			next, _ := e["next_step"].(map[string]any)
			if res.Exit != 1 || e["code"] != codeUsage || next["cli"] != tc.help || e["status"] != nil {
				t.Fatalf("exit %d %v", res.Exit, e)
			}
			human := run(t, site, tc.args...)
			if human.Exit != 1 || !strings.HasSuffix(human.Stderr, "\nNext: "+tc.help+"\n") {
				t.Fatalf("for people: exit %d\n%s", human.Exit, human.Stderr)
			}
		})
	}
	if n := len(srv.Site.Requests()); n != 0 {
		t.Fatalf("argument errors sent %d requests", n)
	}

	// A site's answer that is not WordPress JSON, such as a host's page for
	// a body that is too large, keeps its status and gets no code.
	t.Run("an HTML answer of the site", func(t *testing.T) {
		srv.Site.QueueFaults("PUT", "/strings/102/translations/de", fakesite.Fault{Status: 413, Raw: "<html><body><h1>413 Request Entity Too Large</h1></body></html>"})
		res := run(t, site, "strings", "set", "102", "--edition", "de", "--text", "Suche", "--json")
		e := decodeObject(t, res.Stderr)
		if res.Exit != 1 || e["status"] != float64(413) || e["code"] != nil || e["next_step"] != nil {
			t.Fatalf("exit %d %v", res.Exit, e)
		}
	})

	// A command that needs the person's yes says so with its own code and
	// next step when sitechorus cannot ask.
	for _, tc := range []struct {
		args []string
		next string
	}{
		{[]string{"editions", "delete", "empty"}, "map[cli:sitechorus editions delete empty --dry-run text:Show the person the dry run. If they agree, run it again with --confirm.]"},
		{[]string{"translations", "unlink", "post", "13"}, "map[cli:sitechorus translations unlink post 13 --dry-run text:Show the person the dry run. If they agree, run it again with --confirm.]"},
	} {
		t.Run(strings.Join(tc.args[:2], " ")+" without --confirm", func(t *testing.T) {
			res := run(t, site, append(tc.args, "--json")...)
			e := decodeObject(t, res.Stderr)
			if res.Exit != 1 || e["code"] != wpapi.CodeConfirmationRequired || fmt.Sprint(e["next_step"]) != tc.next || !strings.Contains(e["error"].(string), "needs --confirm when sitechorus cannot ask.") {
				t.Fatalf("exit %d %v", res.Exit, e)
			}
		})
	}
}

// A person's no at a question is no argument error: it keeps no code and
// no next step. Errors that exit with another code are left alone too.
func TestCancelledKeepsNoCode(t *testing.T) {
	cmd := &cobra.Command{Use: "unlink"}
	err := argumentUsage(cmd, 1, cancelled("Cancelled. Nothing was changed."))
	e, ok := err.(*wpapi.Error)
	if !ok || e.Code != "" || e.NextStep() != nil || e.Error() != "Cancelled. Nothing was changed." {
		t.Fatalf("%#v", err)
	}
	if err := argumentUsage(cmd, 2, fmt.Errorf("the site is down")); err.Error() != "the site is down" {
		t.Fatalf("%#v", err)
	}
	if _, isCLI := argumentUsage(cmd, 2, fmt.Errorf("the site is down")).(*wpapi.Error); isCLI {
		t.Fatal("an error that exits 2 was wrapped")
	}
}
