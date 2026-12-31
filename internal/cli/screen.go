package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/choose"
	"github.com/vincentsch/rungrad/output"
)

// This file is the one way to the screen. Titles, messages and most other
// text come from a site, and a terminal obeys the control characters in
// what it shows: they can move the cursor, rewrite earlier lines, change
// the window title or fill the clipboard. rungrad cleans only what it
// writes to stdout while stdout is no terminal, so every command prints
// through the functions here, which clean the text wherever it goes.
// TestOnlyScreenWritesToTheTerminal keeps it so.

// cleanText is s without anything a terminal would act on: whole escape
// sequences go, and so do the control characters of both the C0 and the C1
// range, DEL included. Newlines and tabs stay, since layouts need them; the
// other characters that move to a new line or column become a space. A
// sequence that never ends on its line loses only its start, so it cannot
// hide the text after it.
func cleanText(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return isControl(r) && r != '\n' && r != '\t' }) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := runeAt(s, i)
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
			i++
		case r == '\r' && strings.HasPrefix(s[i+1:], "\n"):
			i++
		case r == '\r' || r == '\v' || r == '\f' || r == 0x85:
			b.WriteByte(' ')
			i += size
		case isControl(r):
			i = afterSequence(s, i, r, size)
		default:
			b.WriteRune(r)
			i += size
		}
	}
	return b.String()
}

// cleanLine is cleanText on one line, for text that must not start a new
// one, such as the progress line.
func cleanLine(s string) string {
	return strings.NewReplacer("\n", " ", "\t", " ").Replace(cleanText(s))
}

// isControl reports the characters of the C0 and C1 ranges and DEL.
func isControl(r rune) bool { return r < 0x20 || r >= 0x7f && r <= 0x9f }

// runeAt decodes the character at s[i:]. A lone byte of the C1 range,
// which 8-bit terminals obey, counts as that control character; any other
// invalid byte is U+FFFD.
func runeAt(s string, i int) (rune, int) {
	r, size := utf8.DecodeRuneInString(s[i:])
	if r == utf8.RuneError && size == 1 && s[i] >= 0x80 && s[i] <= 0x9f {
		return rune(s[i]), 1
	}
	return r, size
}

// afterSequence is where the text goes on after the control character r at
// s[i:], which takes size bytes: after the escape sequence it starts, or
// right after it when it starts none.
func afterSequence(s string, i int, r rune, size int) int {
	next := i + size
	if r == 0x1b {
		if next == len(s) {
			return next
		}
		c := s[next]
		switch {
		case c >= '@' && c <= '_':
			// ESC and a letter is another way to write a C1 character.
			r = rune(c) + 0x40
			next++
		case c >= ' ' && c <= '/':
			for next < len(s) && s[next] >= ' ' && s[next] <= '/' {
				next++
			}
			if next < len(s) && s[next] >= '0' && s[next] <= '~' {
				next++
			}
			return next
		case c >= '`' && c <= '~' || c >= '0' && c <= '?':
			return next + 1
		default:
			return next
		}
	}
	switch r {
	case 0x9b: // CSI, such as colours and cursor moves: up to its final letter.
		for next < len(s) && s[next] >= ' ' && s[next] <= '?' {
			next++
		}
		if next < len(s) && s[next] >= '@' && s[next] <= '~' {
			next++
		}
	case 0x90, 0x98, 0x9d, 0x9e, 0x9f: // Strings, such as a window title: up to their terminator.
		for j := next; j < len(s) && s[j] != '\n'; {
			c, width := runeAt(s, j)
			switch {
			case c == 0x07 || c == 0x9c:
				return j + width
			case c == 0x1b && strings.HasPrefix(s[j+1:], `\`):
				return j + 2
			}
			j += width
		}
	}
	return next
}

// escapeJSON writes the control characters that JSON may carry as they are,
// DEL and the C1 range, as \u escapes. The document says the same and does
// nothing to a terminal it is printed on.
func escapeJSON(doc []byte) []byte {
	s := string(doc)
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x7f && r <= 0x9f }) {
		return doc
	}
	var b bytes.Buffer
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b.WriteString(`\ufffd`)
		case r >= 0x7f && r <= 0x9f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.Bytes()
}

// cleaner writes what it is given to w through clean.
type cleaner struct {
	w     io.Writer
	clean func([]byte) []byte
}

func (c cleaner) Write(p []byte) (int, error) {
	if _, err := c.w.Write(c.clean(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

func cleanBytes(p []byte) []byte { return []byte(cleanText(string(p))) }

// painted prints one line of a view in the CLI's own colour, an SGR code
// such as "32" for green, or plainly for an empty one. It is the only way
// for colour into a view: colours in the text itself are taken out.
func painted(w io.Writer, sgr, line string) {
	view, ok := w.(cleaner)
	if !ok || sgr == "" {
		fmt.Fprintln(w, line)
		return
	}
	fmt.Fprintf(view.w, "\x1b[%sm%s\x1b[0m\n", sgr, cleanText(line))
}

// machineOutput reports whether the answer goes to a program: --json, --jq
// or --template.
func machineOutput(f *rungrad.Factory) bool {
	return f.Flags != nil && (f.Flags.JSON || f.Flags.JQ != "" || f.Flags.Template != "")
}

// writeResult prints a command's result: model for programs, human for
// people.
func writeResult(f *rungrad.Factory, model any, human func(io.Writer)) error {
	return writeResultWithMeta(f, model, output.Meta{}, human)
}

// writeResultWithMeta is writeResult with what --include-meta adds.
func writeResultWithMeta(f *rungrad.Factory, model any, meta output.Meta, human func(io.Writer)) error {
	if machineOutput(f) {
		clean := escapeJSON
		if f.Flags.Template != "" {
			clean = cleanBytes
		}
		stdout := f.Stdout
		f.Stdout = cleaner{stdout, clean}
		defer func() { f.Stdout = stdout }()
	}
	return f.WriteResultWithMeta(model, meta, func(w io.Writer) { human(cleaner{w, cleanBytes}) })
}

// infof prints a note on stderr, unless --quiet or a machine mode is set.
func infof(f *rungrad.Factory, format string, args ...any) {
	f.Infof("%s", cleanText(fmt.Sprintf(format, args...)))
}

// tell prints text on stderr in every mode, such as what a question is
// about and the address of a login.
func tell(f *rungrad.Factory, text string) {
	fmt.Fprint(f.Stderr, chooser(f).Transform(text))
}

// chooser asks a person a question on stderr.
func chooser(f *rungrad.Factory) choose.Chooser {
	c := f.Chooser()
	redact := c.Transform
	c.Transform = func(s string) string { return redact(cleanText(s)) }
	return c
}

// confirmDestructive asks a person before something is deleted or replaced.
func confirmDestructive(f *rungrad.Factory, opts rungrad.ConfirmOptions) error {
	opts.Action, opts.Target = cleanLine(opts.Action), cleanLine(opts.Target)
	return f.ConfirmDestructive(opts)
}

// tellEvent writes one line of JSON for programs on stderr.
func tellEvent(f *rungrad.Factory, event []byte) {
	_, _ = f.Stderr.Write(escapeJSON(event))
}

// rewriteLine prints line over the line the cursor is on, which showed
// width characters, and returns how many it shows now. With ansi the rest
// of the old line is erased, otherwise it is covered with spaces.
func rewriteLine(f *rungrad.Factory, line string, width int, ansi bool) int {
	line = chooser(f).Transform(cleanLine(line))
	shown := utf8.RuneCountInString(line)
	rest := "\x1b[K"
	if !ansi {
		rest = strings.Repeat(" ", max(width-shown, 0))
	}
	fmt.Fprint(f.Stderr, "\r"+line+rest)
	return shown
}
