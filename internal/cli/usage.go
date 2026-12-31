package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// Run runs one sitechorus command line on a new command tree and returns
// its exit code. It is what the program's main runs; the tests run their
// command lines through commandLine too, so they see what people see.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	app := New()
	return app.RunIO(commandLine(app.Root(), args), stdin, stdout, stderr)
}

// commandLine is the command line as cobra should run it. cobra answers
// --help before it checks a command's arguments, and rungrad reports
// success whenever cobra returns no error, so `sitechorus site-texts list
// --help` would print the group's help and exit 0. When a command line
// ends at a group whose next word is not one of its commands, the help
// flag is left out, and cobra fails with the same usage error as without
// it. `sitechorus help <group> <word>` becomes that command line too, and
// `sitechorus help <word>` for a word that is no command fails as
// `sitechorus <word>` does, where cobra would print the program's help
// and exit 0. Every other command line stays as it is.
func commandLine(root *cobra.Command, args []string) []string {
	line := args
	if len(args) > 0 && args[0] == "help" {
		line = args[1:]
		if _, _, err := root.Find(line); err != nil && len(line) > 0 {
			return line
		}
	}
	cmd, rest, err := root.Find(line)
	if err != nil || !cmd.HasParent() || !cmd.HasSubCommands() || cmd.ValidateArgs(positional(cmd, rest)) == nil {
		return args
	}
	out := make([]string, 0, len(line))
	for i, arg := range line {
		if arg == "--" {
			return append(out, line[i:]...)
		}
		if arg != "--help" && arg != "-h" && !strings.HasPrefix(arg, "--help=") {
			out = append(out, arg)
		}
	}
	return out
}

// positional is the words of args that are not flags or flag values, as
// cobra reads them for cmd, whose flags include its parents' persistent
// ones once Find has walked to it.
func positional(cmd *cobra.Command, args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return append(out, args[i+1:]...)
		case strings.HasPrefix(arg, "--"):
			name, _, hasValue := strings.Cut(arg[2:], "=")
			if f := cmd.Flags().Lookup(name); f != nil && f.NoOptDefVal == "" && !hasValue {
				i++
			}
		case len(arg) == 2 && arg[0] == '-':
			if f := cmd.Flags().ShorthandLookup(arg[1:]); f != nil && f.NoOptDefVal == "" {
				i++
			}
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
		default:
			out = append(out, arg)
		}
	}
	return out
}

// codeUsage marks a command line sitechorus cannot run: an unknown
// command, subcommand or flag.
const codeUsage = "cli_usage"

// strictUsage makes every usage mistake exit 1 with cli_usage and the
// --help of the command concerned as the next step. Groups such as
// `sitechorus editions` print their help when run alone, as before, but an
// unknown subcommand is an error instead of the group's help. Flag errors
// keep rungrad's own classification underneath, so --json given after the
// bad flag still selects JSON errors.
func strictUsage(root *cobra.Command) {
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		parse := c.FlagErrorFunc()
		c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
			return flagUsage(cmd, parse(cmd, err), err)
		})
		if c.HasParent() && c.HasSubCommands() && !c.Runnable() {
			c.Args = cobra.NoArgs
			c.RunE = func(cmd *cobra.Command, args []string) error { return cmd.Help() }
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

// argumentUsage gives every argument error the cli_usage code: an error
// that exits 1 with no code of its own and no HTTP status, such as a missing
// argument, a flag value the command cannot use, cobra's own checks of
// arguments and required flags, or the client's checks of --limit and
// --idempotency-key. It gets the --help of cmd as its next step when it has
// none. An error that is not the CLI's own is first wrapped in one, as
// flagUsage does, and kept underneath; its message stays as it is.
//
// Errors with a code keep it, the site's answers keep their HTTP status and
// no code, and a person's no at a question (cancelled) stays without a code
// and a next step.
func argumentUsage(cmd *cobra.Command, exit int, err error) error {
	if exit != rungrad.ExitUsage || errors.Is(err, errCancelled) {
		return err
	}
	var e *wpapi.Error
	if !errors.As(err, &e) {
		e = &wpapi.Error{Message: err.Error(), Exit: rungrad.ExitUsage, Err: err}
		err = e
	}
	if e.Code != "" || e.Status != 0 {
		return err
	}
	e.Code = codeUsage
	if e.NextStep() == nil {
		e.Next = helpStep(cmd, "See the command's flags and examples.")
	}
	return err
}

// errCancelled marks the answer to a person who said no at a question.
var errCancelled = errors.New("cancelled at the question")

// cancelled is the error after a person answered no at a question, such
// as "Cancelled. Nothing was changed.": it exits 1, and since the command
// line was right, it has no code and no next step.
func cancelled(message string) error {
	return &wpapi.Error{Message: message, Exit: rungrad.ExitUsage, Err: errCancelled}
}

// confirmationRequired is the error of a command that needs the person's
// yes, given with --confirm, when sitechorus cannot ask: nothing changed.
func confirmationRequired(message, text, cli string) error {
	return &wpapi.Error{
		Message: message,
		Exit:    rungrad.ExitUsage,
		Code:    wpapi.CodeConfirmationRequired,
		Next:    &wpapi.NextStep{Text: text, CLI: cli, CommandOnly: true},
	}
}

// helpStep points at the --help of a command.
func helpStep(cmd *cobra.Command, text string) *wpapi.NextStep {
	return &wpapi.NextStep{Text: text, CLI: cmd.CommandPath() + " --help", CommandOnly: true}
}

// commandName is a command's path without the program name, such as
// "auth token create"; the program itself is "sitechorus".
func commandName(cmd *cobra.Command) string {
	if !cmd.HasParent() {
		return cmd.CommandPath()
	}
	return strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
}

var unknownFlag = regexp.MustCompile(`^unknown (?:shorthand )?flag: '?(-{0,2}[^' ]+)'?`)

// flagUsage turns a flag error into the CLI's usage error. wrapped is the
// error as rungrad classified it, kept underneath; raw is cobra's error.
func flagUsage(cmd *cobra.Command, wrapped, raw error) error {
	message := raw.Error()
	if m := unknownFlag.FindStringSubmatch(message); m != nil {
		flag := m[1]
		if !strings.HasPrefix(flag, "-") {
			flag = "-" + flag
		}
		message = fmt.Sprintf("%s has no %s flag.", commandName(cmd), flag)
	} else {
		message = capitalize(message) + "."
	}
	return &wpapi.Error{
		Message: message,
		Exit:    rungrad.ExitUsage,
		Code:    codeUsage,
		Next:    helpStep(cmd, "See the command's flags and examples."),
		Err:     wrapped,
	}
}

var unknownCommand = regexp.MustCompile(`^unknown command "([^"]*)" for "([^"]*)"`)

// commandUsage turns cobra's unknown-command error, from the program
// itself, a group or a command that takes no arguments, into the CLI's
// usage error. A group's error names its commands, or its only one, with
// cobra's suggestion first where it has one. Other errors come back
// unchanged.
func commandUsage(cmd *cobra.Command, err error) error {
	var detailer errorDetailer
	if cmd == nil || errors.As(err, &detailer) {
		return err
	}
	m := unknownCommand.FindStringSubmatch(err.Error())
	if m == nil {
		return err
	}
	word := m[1]
	if !cmd.HasSubCommands() {
		return &wpapi.Error{
			Message: fmt.Sprintf("%s takes no argument %q.", commandName(cmd), word),
			Exit:    rungrad.ExitUsage,
			Code:    codeUsage,
			Next:    helpStep(cmd, "See how to run the command."),
			Err:     err,
		}
	}
	message := fmt.Sprintf("%s has no command %q.", commandName(cmd), word)
	if suggestions := cmd.SuggestionsFor(word); len(suggestions) > 0 {
		message += fmt.Sprintf(" Did you mean %s?", strings.Join(suggestions, " or "))
	}
	if cmd.HasParent() {
		var names []string
		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() {
				names = append(names, sub.Name())
			}
		}
		switch len(names) {
		case 0:
		case 1:
			message += fmt.Sprintf(" Its only command is %s.", names[0])
		default:
			message += fmt.Sprintf(" Its commands are %s.", joinAnd(names...))
		}
	}
	return &wpapi.Error{
		Message: message,
		Exit:    rungrad.ExitUsage,
		Code:    codeUsage,
		Next:    helpStep(cmd, "See the commands it has."),
		Err:     err,
	}
}
