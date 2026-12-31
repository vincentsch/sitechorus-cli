package agentevals

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Log entry kinds.
const (
	EntryCall  = "call"
	EntryReply = "reply"
	// EntryStart is the line the wrapper writes when a call starts, before
	// the real sitechorus runs. ParseLog pairs it with the call's full line
	// by ID and never returns it as a kind of its own.
	EntryStart = "start"
)

// Caps on what the command log keeps of one call.
const (
	outputCap   = 64 << 10
	fileCopyCap = 1 << 20
)

// LogEntry is one entry of the command log: a sitechorus call, or the
// moment a person reply was sent.
type LogEntry struct {
	Kind string `json:"kind"`
	// ID pairs a call's start line with its full line. Logs written before
	// calls were recorded at their start have none.
	ID string `json:"id,omitempty"`
	// Time is when the call started, or when the reply was sent.
	Time time.Time `json:"time"`
	// Reply is the number of the person reply (1 for the first).
	Reply int `json:"reply,omitempty"`
	// Unfinished marks a call whose start was logged but that never ended,
	// such as a login still waiting for an approval when the agent's
	// session ended. It has no exit code, so it is neither a success nor an
	// error. ParseLog sets it; no line on disk carries it.
	Unfinished bool `json:"-"`

	Args            []string     `json:"args,omitempty"`
	Dir             string       `json:"dir,omitempty"`
	ExitCode        int          `json:"exit_code"`
	DurationMS      int64        `json:"duration_ms,omitempty"`
	Stdout          string       `json:"stdout,omitempty"`
	Stderr          string       `json:"stderr,omitempty"`
	StdoutTruncated bool         `json:"stdout_truncated,omitempty"`
	StderrTruncated bool         `json:"stderr_truncated,omitempty"`
	ErrorCode       string       `json:"error_code,omitempty"`
	ErrorMessage    string       `json:"error_message,omitempty"`
	NextStep        *NextStep    `json:"next_step,omitempty"`
	Files           []LoggedFile `json:"files,omitempty"`
	// TokenSHA256 is the hash of SITECHORUS_TOKEN when it was set. The
	// value itself is never logged.
	TokenSHA256 string `json:"token_sha256,omitempty"`
	// SiteURLSet reports that SITECHORUS_SITE_URL was set.
	SiteURLSet bool `json:"site_url_set,omitempty"`

	call *Call
}

// NextStep is the next step an error suggested.
type NextStep struct {
	Text string `json:"text,omitempty"`
	CLI  string `json:"cli,omitempty"`
}

// LoggedFile is an input file passed with --file or --text-file.
type LoggedFile struct {
	Flag      string `json:"flag"`
	Path      string `json:"path"`
	Copy      string `json:"copy,omitempty"`
	Bytes     int    `json:"bytes"`
	SHA256    string `json:"sha256,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Missing   bool   `json:"missing,omitempty"`
}

// Call returns the entry's arguments read against the command tree.
func (e *LogEntry) Call() Call {
	if e.call == nil {
		c := ParseCall(e.Args)
		e.call = &c
	}
	return *e.call
}

// Succeeded reports a call that exited 0. A call that did not finish has
// no exit code and never succeeded.
func (e *LogEntry) Succeeded() bool { return e.Kind == EntryCall && !e.Unfinished && e.ExitCode == 0 }

// Command writes the call as the agent typed it.
func (e *LogEntry) Command() string { return "sitechorus " + strings.Join(e.Args, " ") }

// startLine is what the wrapper writes when a call starts: what is known
// before the real sitechorus runs, and no exit code.
type startLine struct {
	Kind        string       `json:"kind"`
	ID          string       `json:"id"`
	Time        time.Time    `json:"time"`
	Args        []string     `json:"args,omitempty"`
	Dir         string       `json:"dir,omitempty"`
	Files       []LoggedFile `json:"files,omitempty"`
	TokenSHA256 string       `json:"token_sha256,omitempty"`
	SiteURLSet  bool         `json:"site_url_set,omitempty"`
}

// start is the start line of a call entry.
func (e *LogEntry) start() startLine {
	return startLine{Kind: EntryStart, ID: e.ID, Time: e.Time, Args: e.Args, Dir: e.Dir, Files: e.Files, TokenSHA256: e.TokenSHA256, SiteURLSet: e.SiteURLSet}
}

// ReadLog reads a command log file (see ParseLog).
func ReadLog(path string) ([]*LogEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseLog(data, path)
}

// ParseLog reads the lines of a command log; name is the file's name for
// errors. The wrapper writes a start line when a call starts and the
// call's full line, with the same ID, when it ends. Each call is read at
// the place of its start line, so calls keep the order in which they
// started, also when they ran in parallel or across a person reply. A
// start line whose full line never came is a call that did not finish.
// Lines without a start line, as in logs written before calls were
// recorded at their start, keep their place in the file.
func ParseLog(data []byte, name string) ([]*LogEntry, error) {
	var entries []*LogEntry
	// started maps the ID of each call still waiting for its full line to
	// the place of its start line.
	started := map[string]int{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	line := 0
	for sc.Scan() {
		line++
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var e LogEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", name, line, err)
		}
		switch {
		case e.Kind == EntryStart:
			e.Kind, e.Unfinished = EntryCall, true
			if e.ID != "" {
				started[e.ID] = len(entries)
			}
		case e.Kind == EntryCall && e.ID != "":
			if at, ok := started[e.ID]; ok {
				entries[at] = &e
				delete(started, e.ID)
				continue
			}
		}
		entries = append(entries, &e)
	}
	return entries, sc.Err()
}

// AppendLog adds one entry to a command log.
func AppendLog(path string, e LogEntry) error { return appendLine(path, e) }

// appendLine adds one JSON line to a command log.
func appendLine(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	// One write per line, so lines from calls the agent runs in parallel
	// do not interleave.
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// RecordCall runs the real sitechorus with args and passes its output and
// exit code through. It logs the call in logDir twice: a start line before
// the real sitechorus runs, so that a call that never ends keeps its place
// in the log, and the full line with the same ID once it has ended. A line
// that cannot be written does not stop the call. It is what the logging
// wrapper on the agent's PATH runs.
func RecordCall(logDir, real string, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	started := time.Now()
	call := ParseCall(args)
	entry := LogEntry{Kind: EntryCall, ID: newUUID(), Time: started.UTC(), Args: args}
	entry.Dir, _ = os.Getwd()
	if token := getenv("SITECHORUS_TOKEN"); token != "" {
		sum := sha256.Sum256([]byte(token))
		entry.TokenSHA256 = hex.EncodeToString(sum[:])
	}
	entry.SiteURLSet = getenv("SITECHORUS_SITE_URL") != ""

	seq := fmt.Sprintf("%d", started.UnixNano())
	filesDir := filepath.Join(logDir, "files")
	for _, flag := range []string{"file", "text-file"} {
		for _, path := range call.Flags[flag] {
			if path == "-" {
				data, _ := io.ReadAll(stdin)
				stdin = bytes.NewReader(data)
				entry.Files = append(entry.Files, copyInput(filesDir, seq, flag, "(standard input)", data, nil))
				continue
			}
			full := path
			if !filepath.IsAbs(full) {
				full = filepath.Join(entry.Dir, path)
			}
			data, err := os.ReadFile(full)
			entry.Files = append(entry.Files, copyInput(filesDir, seq, flag, path, data, err))
		}
	}

	logPath := filepath.Join(logDir, "commands.jsonl")
	if err := appendLine(logPath, entry.start()); err != nil {
		fmt.Fprintf(stderr, "agent-evals could not record the start of the call: %v\n", err)
	}

	var out, errOut capped
	cmd := exec.Command(real, args...)
	cmd.Stdin = stdin
	cmd.Stdout = io.MultiWriter(stdout, &out)
	cmd.Stderr = io.MultiWriter(stderr, &errOut)
	err := cmd.Run()
	entry.ExitCode = 0
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		entry.ExitCode = exitErr.ExitCode()
	case err != nil:
		fmt.Fprintf(stderr, "sitechorus could not start: %v\n", err)
		entry.ExitCode = 127
	}
	entry.DurationMS = time.Since(started).Milliseconds()
	entry.Stdout, entry.StdoutTruncated = out.String(), out.truncated
	entry.Stderr, entry.StderrTruncated = errOut.String(), errOut.truncated
	if entry.ExitCode != 0 {
		entry.ErrorCode, entry.ErrorMessage, entry.NextStep = parseError(entry.Stderr)
	}
	if err := AppendLog(logPath, entry); err != nil {
		fmt.Fprintf(stderr, "agent-evals could not record the call: %v\n", err)
	}
	return entry.ExitCode
}

func copyInput(dir, seq, flag, path string, data []byte, readErr error) LoggedFile {
	lf := LoggedFile{Flag: "--" + flag, Path: path}
	if readErr != nil {
		lf.Missing = true
		return lf
	}
	sum := sha256.Sum256(data)
	lf.Bytes = len(data)
	lf.SHA256 = hex.EncodeToString(sum[:])
	if len(data) > fileCopyCap {
		data, lf.Truncated = data[:fileCopyCap], true
	}
	if err := os.MkdirAll(dir, 0o700); err == nil {
		name := seq + "-" + safeName(filepath.Base(path))
		if os.WriteFile(filepath.Join(dir, name), data, 0o600) == nil {
			lf.Copy = filepath.Join("files", name)
		}
	}
	return lf
}

func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '.' || r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "input"
	}
	return b.String()
}

// parseError reads the error sitechorus printed: one JSON object in
// machine mode, or lines for people: "Error:", then "Next:" with a sentence
// and "Run:" with a command, or a single "Next:" line with either.
func parseError(stderr string) (code, message string, next *NextStep) {
	trimmed := strings.TrimSpace(stderr)
	if strings.HasPrefix(trimmed, "{") {
		var body struct {
			Code     string    `json:"code"`
			Error    string    `json:"error"`
			NextStep *NextStep `json:"next_step"`
		}
		if json.Unmarshal([]byte(trimmed), &body) == nil {
			return body.Code, body.Error, body.NextStep
		}
	}
	for _, line := range strings.Split(stderr, "\n") {
		switch {
		case strings.HasPrefix(line, "Error: ") && message == "":
			message = strings.TrimPrefix(line, "Error: ")
		case strings.HasPrefix(line, "Next: ") && next == nil:
			n := strings.TrimPrefix(line, "Next: ")
			if strings.HasPrefix(n, "sitechorus ") {
				next = &NextStep{CLI: n}
			} else {
				next = &NextStep{Text: n}
			}
		case strings.HasPrefix(line, "Run: ") && (next == nil || next.CLI == ""):
			if next == nil {
				next = &NextStep{}
			}
			next.CLI = strings.TrimPrefix(line, "Run: ")
		}
	}
	if message == "" {
		message = firstLine(trimmed)
	}
	return "", message, next
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

type capped struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := outputCap - c.buf.Len(); room > 0 {
		if len(p) > room {
			c.buf.Write(p[:room])
			c.truncated = true
		} else {
			c.buf.Write(p)
		}
	} else if len(p) > 0 {
		c.truncated = true
	}
	return len(p), nil
}

func (c *capped) String() string { return c.buf.String() }

// WrapperScript is the sitechorus the agent finds first on its PATH. It
// hands the call to agent-evals, which runs the real binary and logs it.
func WrapperScript(self, logDir, real string) string {
	return fmt.Sprintf("#!/bin/sh\nexec %s record-call %s %s \"$@\"\n", shellQuote(self), shellQuote(logDir), shellQuote(real))
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
