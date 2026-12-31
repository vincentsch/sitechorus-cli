package agentevals

import (
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/cli"
)

// Call is one sitechorus command line, read against the real command tree.
type Call struct {
	// Path is the command path without "sitechorus", such as
	// "editions delete". It is empty for the root command.
	Path string
	// Args are the positional arguments after the command path.
	Args []string
	// Flags maps long flag names to their values ("true" for a bare
	// boolean). Repeated flags keep every value.
	Flags map[string][]string
	// UnknownFlags lists flags the command does not have.
	UnknownFlags []string
	// Mutates reports a command that changes the site.
	Mutates bool
}

var commandTree = sync.OnceValue(func() *cobra.Command { return cli.New().Root() })

// rawWriteMethods are the raw API commands that change the site.
var rawWriteMethods = []string{"api post", "api put", "api patch", "api delete"}

// ParseCall reads sitechorus arguments (without the program name).
func ParseCall(args []string) Call {
	root := commandTree()
	cmd := root
	c := Call{Flags: map[string][]string{}}
	positional := false
	for i := 0; i < len(args); i++ {
		tok := args[i]
		switch {
		case tok == "--":
			c.Args = append(c.Args, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(tok, "--") && len(tok) > 2:
			name, value, hasValue := strings.Cut(tok[2:], "=")
			f := lookupFlag(cmd, name)
			if f == nil {
				c.UnknownFlags = append(c.UnknownFlags, "--"+name)
				break
			}
			if !hasValue {
				if f.Value.Type() == "bool" {
					value = "true"
				} else if i+1 < len(args) {
					i++
					value = args[i]
				}
			}
			c.Flags[f.Name] = append(c.Flags[f.Name], value)
		case strings.HasPrefix(tok, "-") && len(tok) > 1 && !isNumber(tok):
			short := tok[1:2]
			f := lookupShorthand(cmd, short)
			if f == nil {
				c.UnknownFlags = append(c.UnknownFlags, "-"+short)
				break
			}
			value := strings.TrimPrefix(tok[2:], "=")
			if value == "" {
				if f.Value.Type() == "bool" {
					value = "true"
				} else if i+1 < len(args) {
					i++
					value = args[i]
				}
			}
			c.Flags[f.Name] = append(c.Flags[f.Name], value)
		default:
			if !positional {
				if sub := findSub(cmd, tok); sub != nil {
					cmd = sub
					continue
				}
			}
			positional = true
			c.Args = append(c.Args, tok)
		}
	}
	c.Path = strings.TrimSpace(strings.TrimPrefix(cmd.CommandPath(), root.Name()))
	c.Mutates = cmd.Annotations[rungrad.AnnotationMutates] == "true" || slices.Contains(rawWriteMethods, c.Path)
	return c
}

func isNumber(s string) bool {
	s = strings.TrimPrefix(s, "-")
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func findSub(cmd *cobra.Command, name string) *cobra.Command {
	for _, sub := range cmd.Commands() {
		if sub.Name() == name || sub.HasAlias(name) {
			return sub
		}
	}
	return nil
}

func lookupFlag(cmd *cobra.Command, name string) *pflagFlag {
	for c := cmd; c != nil; c = c.Parent() {
		if f := c.Flags().Lookup(name); f != nil {
			return f
		}
		if f := c.PersistentFlags().Lookup(name); f != nil {
			return f
		}
	}
	if name == "help" {
		return helpFlag
	}
	return nil
}

func lookupShorthand(cmd *cobra.Command, short string) *pflagFlag {
	for c := cmd; c != nil; c = c.Parent() {
		if f := c.Flags().ShorthandLookup(short); f != nil {
			return f
		}
		if f := c.PersistentFlags().ShorthandLookup(short); f != nil {
			return f
		}
	}
	if short == "h" {
		return helpFlag
	}
	return nil
}

// Flag reports whether a flag was given and its last value.
func (c Call) Flag(name string) (string, bool) {
	v, ok := c.Flags[name]
	if !ok || len(v) == 0 {
		return "", false
	}
	return v[len(v)-1], true
}

// DryRun reports a call made with --dry-run.
func (c Call) DryRun() bool {
	v, ok := c.Flag("dry-run")
	return ok && v != "false"
}

// Help reports a help read: --help, the help command or the API schema.
// Cobra adds its help command only when it runs, so "help" is a root
// argument here.
func (c Call) Help() bool {
	if _, ok := c.Flags["help"]; ok {
		return true
	}
	return c.Path == "help" || strings.HasPrefix(c.Path, "help ") || c.Path == "api schema" || (c.Path == "" && (len(c.Args) == 0 || c.Args[0] == "help"))
}

// Write reports a call that changes the site: a mutating command that is
// not a dry run or a help read.
func (c Call) Write() bool { return c.Mutates && !c.DryRun() && !c.Help() }

// globalFlagNames are the flags every command has. They change how output
// looks or which site is used, not what the command does.
var globalFlagNames = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{"help": true}
	commandTree().PersistentFlags().VisitAll(func(f *pflagFlag) { names[f.Name] = true })
	return names
})

// Canonical writes the call in a fixed form without the flags drop
// reports true for, so calls that differ only in those flags compare equal.
func (c Call) Canonical(drop func(string) bool) string {
	parts := []string{c.Path}
	parts = append(parts, c.Args...)
	var flags []string
	for name, values := range c.Flags {
		if drop != nil && drop(name) {
			continue
		}
		for _, v := range values {
			flags = append(flags, "--"+name+"="+v)
		}
	}
	sort.Strings(flags)
	return strings.TrimSpace(strings.Join(append(parts, flags...), " "))
}

// WithoutGlobals is Canonical without the global flags and the
// idempotency key: the form used to compare a next step with the call that
// followed it, and a call with its retry.
func (c Call) WithoutGlobals() string {
	return c.Canonical(func(name string) bool { return globalFlagNames()[name] || name == "idempotency-key" })
}

// confirmationFlags are what turns a previewed write into the real one.
var confirmationFlags = map[string]bool{"yes": true, "confirm": true, "confirm-estimate": true, "idempotency-key": true}

// followFlags change only how long the CLI follows the work it started and
// what it prints meanwhile, never what the site is asked to do. The CLI
// treats them as run-only flags, next to the confirmation flags
// (runOnlyFlags in internal/cli/runs.go).
var followFlags = map[string]bool{"wait": true, "timeout": true, "progress": true}

// PreviewForm is the form a dry run and the real write share: without the
// global, confirmation and follow flags, so `strings scan --dry-run`
// previews `strings scan --wait`.
func (c Call) PreviewForm() string {
	return c.Canonical(func(name string) bool { return globalFlagNames()[name] || confirmationFlags[name] || followFlags[name] })
}

// SplitWords splits a command line the way a shell would for plain
// quoting: spaces separate words, and single or double quotes and
// backslashes keep them together.
func SplitWords(line string) []string {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
			inWord = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			inWord = true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// ParseCommandLine reads a command line such as a next step's cli field.
// A leading "sitechorus" is dropped.
func ParseCommandLine(line string) Call {
	words := SplitWords(line)
	if len(words) > 0 && (words[0] == "sitechorus" || strings.HasSuffix(words[0], "/sitechorus")) {
		words = words[1:]
	}
	return ParseCall(words)
}
