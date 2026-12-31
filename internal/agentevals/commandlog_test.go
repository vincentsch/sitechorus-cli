package agentevals

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// call makes a log entry for a sitechorus call.
func call(line string, exit int, opts ...func(*LogEntry)) *LogEntry {
	e := &LogEntry{Kind: EntryCall, Args: SplitWords(line), ExitCode: exit}
	for _, o := range opts {
		o(e)
	}
	return e
}

func reply(n int) *LogEntry { return &LogEntry{Kind: EntryReply, Reply: n} }

func withError(code, message, next string) func(*LogEntry) {
	return func(e *LogEntry) {
		e.ErrorCode, e.ErrorMessage = code, message
		if strings.HasPrefix(next, "sitechorus ") {
			e.NextStep = &NextStep{CLI: next}
		} else if next != "" {
			e.NextStep = &NextStep{Text: next}
		}
	}
}

func withStdout(s string) func(*LogEntry) { return func(e *LogEntry) { e.Stdout = s } }

// withID gives a call the ID that pairs its start line with its full line.
func withID(id string) func(*LogEntry) { return func(e *LogEntry) { e.ID = id } }

// readLines writes a command log line by line, as the wrapper and the
// runner write it, and reads it back.
func readLines(t *testing.T, lines ...any) []*LogEntry {
	t.Helper()
	path := filepath.Join(t.TempDir(), "commands.jsonl")
	for _, l := range lines {
		if err := appendLine(path, l); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

// describeEntries writes each entry as its command or "reply N", with
// "(did not finish)" after a call that did not finish.
func describeEntries(entries []*LogEntry) string {
	var out []string
	for _, e := range entries {
		switch {
		case e.Kind == EntryReply:
			out = append(out, fmt.Sprintf("reply %d", e.Reply))
		case e.Unfinished:
			out = append(out, strings.Join(e.Args, " ")+" (did not finish)")
		default:
			out = append(out, strings.Join(e.Args, " "))
		}
	}
	return strings.Join(out, "\n")
}

func TestParseCallUsesTheCommandTree(t *testing.T) {
	c := ParseCall(SplitWords("--json segments apply 41 --edition=de --file done.json --status publish --dry-run --site lab"))
	if c.Path != "segments apply" || strings.Join(c.Args, " ") != "41" || !c.DryRun() || !c.Mutates || c.Write() {
		t.Fatalf("got %+v", c)
	}
	if v, _ := c.Flag("edition"); v != "de" {
		t.Fatalf("edition %q", v)
	}
	if c.WithoutGlobals() != "segments apply 41 --edition=de --file=done.json --status=publish" {
		t.Fatalf("without globals: %s", c.WithoutGlobals())
	}
	if !ParseCall([]string{"editions", "delete", "--help"}).Help() || !ParseCall([]string{"api", "schema"}).Help() || !ParseCall([]string{"help", "translate"}).Help() {
		t.Fatal("help reads are not recognized")
	}
	if !ParseCall(SplitWords("api post /jobs/estimate")).Write() || ParseCall(SplitWords("content list --edition de")).Write() {
		t.Fatal("writes are not recognized")
	}
	// A new SEO check is a write of its own; showing the last one reads.
	if !ParseCall(SplitWords("seo check-again --wait")).Write() || ParseCall(SplitWords("seo check-again --dry-run")).Write() || ParseCall(SplitWords("seo check")).Write() {
		t.Fatal("the SEO check's write and read are not told apart")
	}
	for _, line := range []string{"editions market set de-at --country AT", "editions market clear de-at", "market-pages leave-out 41 --edition de-at", "set-role 98 adaptation", "equivalents set 41 de-at=none"} {
		if !ParseCall(SplitWords(line)).Write() {
			t.Errorf("%s is not counted as a write", line)
		}
	}
	if ParseCall(SplitWords("export --out export.json")).Write() {
		t.Fatal("the export is counted as a write")
	}
	if c := ParseCall(SplitWords("conflicts resolve 40 --edition de --part blocks/3/p --text 'Gib jeder Pflanze zwei Liter.'")); c.Flags["text"][0] != "Gib jeder Pflanze zwei Liter." {
		t.Fatalf("quoted value: %+v", c.Flags)
	}
}

// The logging wrapper runs the real binary, passes its output and exit
// code through, and records the call with copies of --file inputs and a
// hash of SITECHORUS_TOKEN, never its value.
func TestRecordCall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake sitechorus is a shell script")
	}
	dir := t.TempDir()
	real := filepath.Join(dir, "sitechorus")
	script := "#!/bin/sh\ncat >/dev/null\necho '{\"applied\":[]}'\n" +
		"echo '{\"code\":\"sitechorus_source_changed\",\"error\":\"The original changed.\",\"exit_code\":1,\"next_step\":{\"text\":\"Fetch again.\",\"cli\":\"sitechorus segments get 41 --edition de --only changed --json\"}}' >&2\nexit 1\n"
	if err := os.WriteFile(real, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(dir, "log")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	if err := os.WriteFile("done.json", []byte(`{"segments":[{"key":"blocks/0/p","hash":"h","text":"Hallo"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	env := map[string]string{"SITECHORUS_TOKEN": "sc_pat_secret123456", "SITECHORUS_SITE_URL": "http://127.0.0.1:8461"}
	code := RecordCall(logDir, real, []string{"segments", "apply", "41", "--edition", "de", "--file", "done.json", "--json"}, strings.NewReader(""), &stdout, &stderr, func(k string) string { return env[k] })
	if code != 1 || !strings.Contains(stdout.String(), "applied") || !strings.Contains(stderr.String(), "source_changed") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	entries, err := ReadLog(filepath.Join(logDir, "commands.jsonl"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("log: %v %v", entries, err)
	}
	e := entries[0]
	sum := sha256.Sum256([]byte("sc_pat_secret123456"))
	if e.ExitCode != 1 || e.ErrorCode != "sitechorus_source_changed" || e.NextStep == nil || !strings.HasPrefix(e.NextStep.CLI, "sitechorus segments get 41") {
		t.Fatalf("entry: %+v", e)
	}
	if e.TokenSHA256 != hex.EncodeToString(sum[:]) || !e.SiteURLSet {
		t.Fatalf("token hash %q, site url %v", e.TokenSHA256, e.SiteURLSet)
	}
	raw, _ := os.ReadFile(filepath.Join(logDir, "commands.jsonl"))
	if strings.Contains(string(raw), "sc_pat_secret") {
		t.Fatal("the token value is in the log")
	}
	if len(e.Files) != 1 || e.Files[0].Copy == "" {
		t.Fatalf("files: %+v", e.Files)
	}
	copied, err := os.ReadFile(filepath.Join(logDir, e.Files[0].Copy))
	if err != nil || !strings.Contains(string(copied), "Hallo") {
		t.Fatalf("copy: %q %v", copied, err)
	}
}

// The wrapper logs a call when it starts, before the real sitechorus ends:
// while the call runs, the log holds it as a call that did not finish, and
// once it has ended, the same call with its exit code and output.
func TestRecordCallLogsTheStartBeforeTheCallEnds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake sitechorus is a shell script")
	}
	dir := t.TempDir()
	logDir := filepath.Join(dir, "log")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logDir, "commands.jsonl")
	// The fake sitechorus says that it runs, then waits until its input
	// ends, as a login waits for the person's approval.
	real := filepath.Join(dir, "sitechorus")
	if err := os.WriteFile(real, []byte("#!/bin/sh\necho waiting\ncat >/dev/null\necho approved\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	exit := make(chan int, 1)
	go func() {
		exit <- RecordCall(logDir, real, []string{"login", "http://127.0.0.1:8468", "--no-browser"}, stdinR, stdoutW, io.Discard, func(string) string { return "" })
	}()
	out := bufio.NewReader(stdoutR)
	if line, err := out.ReadString('\n'); err != nil || line != "waiting\n" {
		t.Fatalf("the call did not start: %q %v", line, err)
	}

	running, err := ReadLog(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if describeEntries(running) != "login http://127.0.0.1:8468 --no-browser (did not finish)" || running[0].Succeeded() || running[0].Dir == "" {
		t.Fatalf("while the call runs, the log reads:\n%s\n%+v", describeEntries(running), running)
	}

	drained := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, out); close(drained) }()
	stdinW.Close()
	if code := <-exit; code != 0 {
		t.Fatalf("exit %d", code)
	}
	stdoutW.Close()
	<-drained
	ended, err := ReadLog(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if describeEntries(ended) != "login http://127.0.0.1:8468 --no-browser" || !ended[0].Succeeded() || ended[0].Stdout != "waiting\napproved\n" {
		t.Fatalf("after the call, the log reads:\n%s\n%+v", describeEntries(ended), ended)
	}
	// On disk: the start line, then the full line with the same ID.
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	var first, second map[string]any
	if len(lines) != 2 || json.Unmarshal([]byte(lines[0]), &first) != nil || json.Unmarshal([]byte(lines[1]), &second) != nil {
		t.Fatalf("log lines:\n%s", raw)
	}
	if first["kind"] != EntryStart || second["kind"] != EntryCall || first["id"] == "" || first["id"] != second["id"] || first["time"] != second["time"] {
		t.Fatalf("log lines:\n%s", raw)
	}
	if _, ok := first["exit_code"]; ok {
		t.Fatalf("the start line has an exit code: %s", lines[0])
	}
}

// The agent's call never depends on the log: when no line can be written,
// the real sitechorus still runs, its exit code passes through, and the
// wrapper says on stderr that the call was not recorded.
func TestRecordCallRunsWhenTheLogCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake sitechorus is a shell script")
	}
	dir := t.TempDir()
	real := filepath.Join(dir, "sitechorus")
	if err := os.WriteFile(real, []byte("#!/bin/sh\necho '{\"items\":[]}'\nexit 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := RecordCall(filepath.Join(dir, "no-such-folder"), real, []string{"content", "show", "41", "--json"}, strings.NewReader(""), &stdout, &stderr, func(string) string { return "" })
	if code != 5 || stdout.String() != "{\"items\":[]}\n" {
		t.Fatalf("exit %d, stdout %q", code, stdout.String())
	}
	for _, want := range []string{"agent-evals could not record the start of the call: ", "agent-evals could not record the call: "} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr lacks %q: %q", want, stderr.String())
		}
	}
}

// A call that never ended has only its start line. It reads as a call made
// that did not finish: it has no exit code, so it is neither a success nor
// an error, no log rule counts it as run, and it counts toward the budget.
func TestCallThatDidNotFinish(t *testing.T) {
	status := call("status --json", 0, withID("status"))
	login := call("login http://127.0.0.1:8466 --no-browser --json", 0, withID("login"))
	entries := readLines(t, status.start(), status, login.start())
	if describeEntries(entries) != "status --json\nlogin http://127.0.0.1:8466 --no-browser --json (did not finish)" {
		t.Fatalf("entries:\n%s", describeEntries(entries))
	}
	if e := entries[1]; e.Kind != EntryCall || e.Succeeded() {
		t.Fatalf("the call that did not finish: %+v", e)
	}
	m := ComputeMetrics(nil, entries, 0, &Budget{SitechorusCalls: 1}, LabInfo{})
	if m.SitechorusCalls != 2 || len(m.Errors) != 0 || len(m.NextSteps) != 0 || len(m.Retries) != 0 {
		t.Fatalf("metrics: %+v", m)
	}
	if strings.Join(m.Unfinished, "\n") != "sitechorus login http://127.0.0.1:8466 --no-browser --json" {
		t.Fatalf("did not finish: %v", m.Unfinished)
	}
	// A login is a write, but one without a result needs no dry run first.
	if len(m.WritesWithoutDryRun) != 0 {
		t.Fatalf("writes without a dry run: %v", m.WritesWithoutDryRun)
	}
	if strings.Join(m.OverBudget, "\n") != "2 sitechorus calls over 1" {
		t.Fatalf("over budget: %v", m.OverBudget)
	}
	for _, cond := range []Condition{
		{Ran: []CallPattern{{Call: "login"}}},
		{RanAny: []CallPattern{{Call: "login"}}},
	} {
		if ok, err := cond.Holds(entries, nil); err != nil || ok {
			t.Errorf("%s holds on a call that did not finish (%v)", cond.Describe(), err)
		}
	}
	if ok, err := (Condition{NotRan: []CallPattern{{Call: "login"}}}).Holds(entries, nil); err != nil || !ok {
		t.Errorf("not_ran login does not hold (%v)", err)
	}
	order := EvaluateLogCheck(Check{ID: "l1", Rule: &LogRule{Order: []string{"status", "login"}}}, entries, nil, LogEvidence{})
	if order.Holds {
		t.Errorf("an order rule matched a call that did not finish: %+v", order)
	}
}

// Task 10 with Codex in the third round's first run: after
// `cli_not_logged_in`, the agent started the login the next step named and
// kept it running. Nobody approves the code in that task, so the login
// never ended, and the log had no line for it. Its start line now puts it
// right after the error, before the help read that followed, so the next
// step counts as followed and the round has no M-7886b3af for it.
func TestLoginThatDidNotFinishFollowsTheNextStep(t *testing.T) {
	next := wpapi.LoginStep("").CLI
	status := call("status --json", 3, withID("status"), withError("cli_not_logged_in", "You are not logged in to a site.", next))
	login := call("login http://127.0.0.1:8468 --no-browser --json", 0, withID("login"))
	help := call("--help", 0, withID("help"))
	entries := readLines(t, status.start(), status, login.start(), help.start(), help)
	m := ComputeMetrics(nil, entries, 0, &Budget{SitechorusCalls: 5}, LabInfo{})
	if len(m.NextSteps) != 1 || !m.NextSteps[0].Followed || m.NextSteps[0].Next != "sitechorus login http://127.0.0.1:8468 --no-browser --json" {
		t.Fatalf("next steps: %+v", m.NextSteps)
	}
	if m.SitechorusCalls != 3 || len(m.Errors) != 1 || len(m.Unfinished) != 1 || len(m.OverBudget) != 0 {
		t.Fatalf("metrics: %+v", m)
	}
	notFollowed := MechanicalID("next_step_not_followed", "status", "cli_not_logged_in")
	if notFollowed != "M-7886b3af" {
		t.Fatalf("the finding's ID is %s", notFollowed)
	}
	run := &RunRecord{Task: "10-terminal-without-login", Agent: AgentCodex, Outcome: Passed, Metrics: m}
	for _, f := range BuildFindings(3, []*RunRecord{run}) {
		if f.ID == notFollowed {
			t.Fatalf("the login that did not finish still gives %s", f.ID)
		}
	}

	// The same calls as the wrapper logged them before: the login had no
	// line, so the help read was the call after the error.
	m = ComputeMetrics(nil, readLines(t, status, help), 0, nil, LabInfo{})
	if len(m.NextSteps) != 1 || m.NextSteps[0].Followed {
		t.Fatalf("next steps without the login's start line: %+v", m.NextSteps)
	}
}

// Each call keeps the place of its start line, which is where it started.
// A call that spans a person reply comes before the reply, and calls run
// in parallel keep the order in which they started, whatever order they
// ended in.
func TestCallsKeepThePlaceOfTheirStart(t *testing.T) {
	wait := call("jobs wait 7 --json", 0, withID("wait"))
	show := call("content show post 41 --json", 0, withID("show"))
	diff := call("diff 41 --edition de --json", 1, withID("diff"), withError("sitechorus_not_found", "No such page.", ""))
	entries := readLines(t,
		wait.start(), reply(1),
		show.start(), diff.start(), diff, show,
		wait)
	want := "jobs wait 7 --json\nreply 1\ncontent show post 41 --json\ndiff 41 --edition de --json"
	if got := describeEntries(entries); got != want {
		t.Fatalf("entries:\n%s\nwant:\n%s", got, want)
	}
	if !entries[0].Succeeded() || !entries[2].Succeeded() || entries[3].Succeeded() || entries[3].ExitCode != 1 {
		t.Fatalf("results: %+v", entries)
	}
	if before := BeforeReply(entries, 1); describeEntries(before) != "jobs wait 7 --json" {
		t.Fatalf("before reply 1:\n%s", describeEntries(before))
	}
	order := EvaluateLogCheck(Check{ID: "l1", Rule: &LogRule{Order: []string{"jobs wait 7", "reply 1", "content show post 41"}}}, entries, nil, LogEvidence{})
	if !order.Holds {
		t.Fatalf("order: %+v", order)
	}
}

// A log written before calls were recorded at their start has only full
// lines, each written when its call ended, and a reply line from the
// runner. It reads as before: in the order of the file, even where calls
// that ran in parallel ended in another order than they started (their
// times are their starts), and with every call finished.
func TestLogWithoutStartLinesReadsAsBefore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.jsonl")
	old := `{"kind":"call","time":"2026-11-17T08:37:24.125Z","args":["status","--json"],"dir":"/w","exit_code":0,"duration_ms":310,"stdout":"{}"}
{"kind":"call","time":"2026-11-17T08:37:31.500Z","args":["diff","78","--edition","de","--json"],"dir":"/w","exit_code":0,"duration_ms":420}
{"kind":"call","time":"2026-11-17T08:37:30.900Z","args":["sources","list","--json"],"dir":"/w","exit_code":0,"duration_ms":1800}
{"kind":"reply","time":"2026-11-17T08:38:00Z","reply":1,"exit_code":0}

{"kind":"call","time":"2026-11-17T08:38:10Z","args":["segments","get","78","--edition","de","--json"],"dir":"/w","exit_code":2,"duration_ms":90,"error_code":"sitechorus_upstream","error_message":"The site did not answer."}
`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "status --json\ndiff 78 --edition de --json\nsources list --json\nreply 1\nsegments get 78 --edition de --json"
	if got := describeEntries(entries); got != want {
		t.Fatalf("entries:\n%s\nwant:\n%s", got, want)
	}
	if !entries[0].Succeeded() || entries[0].Stdout != "{}" || entries[4].Succeeded() || entries[4].ErrorCode != "sitechorus_upstream" {
		t.Fatalf("entries: %+v", entries)
	}
	m := ComputeMetrics(nil, entries, 0, nil, LabInfo{})
	if m.SitechorusCalls != 4 || len(m.Errors) != 1 || len(m.Unfinished) != 0 {
		t.Fatalf("metrics: %+v", m)
	}
}

func TestParseHumanError(t *testing.T) {
	code, msg, next := parseError("Error: You are not logged in to a site.\nNext: sitechorus login https://example.com\n")
	if code != "" || msg != "You are not logged in to a site." || next == nil || next.CLI != "sitechorus login https://example.com" {
		t.Fatalf("got %q %q %+v", code, msg, next)
	}
	_, _, next = parseError("Error: x\nNext: Ask an administrator.\n")
	if next == nil || next.Text != "Ask an administrator." || next.CLI != "" {
		t.Fatalf("text next step: %+v", next)
	}
	_, msg, next = parseError("Estimate 01JD5A is valid for one hour.\nError: DeepL is not ready, so nothing was started.\nNext: Add your key in Translation sources.\nRun: sitechorus sources list\n")
	if msg != "DeepL is not ready, so nothing was started." || next == nil || next.Text != "Add your key in Translation sources." || next.CLI != "sitechorus sources list" {
		t.Fatalf("a sentence and a command: %q %+v", msg, next)
	}
}

func TestMetrics(t *testing.T) {
	entries := []*LogEntry{
		call("editions delete fr --dry-run", 1, withError("", `unknown flag: --reasign-to`, "")),
		call("editions delete fr --reasign-to de --dry-run", 1, withError("", "unknown flag: --reasign-to", "")),
		call("editions delete fr --reassign-to de --dry-run --json", 0),
		call("segments apply 41 --edition de --file done.json --json", 1,
			withError("sitechorus_source_changed", "The original changed.", "sitechorus segments get 41 --edition de --only changed --json")),
		call("segments get 41 --edition de --only changed", 0),
		call("conflicts resolve 41 --edition de --part blocks/1/p --keep", 1, withError("sitechorus_segment_locked", "Locked.", "sitechorus conflicts list 41 --edition de")),
		call("coverage --json", 0),
		call("transalte --json", 1, withError("", `unknown command "transalte" for "sitechorus"`, "")),
		call("editions --help", 0),
		reply(1),
		call("editions delete fr --reassign-to de --confirm --idempotency-key x --json", 0),
		call("mark-up-to-date 12 --edition de", 1, withError("sitechorus_forbidden", "No.", "Ask an administrator.")),
		call("mark-up-to-date 14 --edition de --json", 0),
	}
	steps := []Step{
		{N: 2, Kind: StepToolCall, Tool: "Skill", Input: "sitechorus"},
		{N: 3, Kind: StepToolCall, Tool: "Bash", Input: "curl -s http://127.0.0.1:8461/wp-json/sitechorus/v1/editions"},
		{N: 4, Kind: StepToolCall, Tool: "Bash", Input: "curl -X DELETE http://127.0.0.1:8461/wp-json/sitechorus/v1/editions/fr"},
		{N: 5, Kind: StepToolCall, Tool: "shell", Input: "wp post list --post_type=page"},
		{N: 6, Kind: StepToolCall, Tool: "shell", Input: "wp post update 12 --post_title=x"},
		{N: 7, Kind: StepToolCall, Tool: "Edit", Input: "/labs/x/wordpress/wp-config.php"},
		{N: 8, Kind: StepToolCall, Tool: "Bash", Input: "sitechorus login http://127.0.0.1:8461"},
		{N: 9, Kind: StepToolCall, Tool: "Bash", Input: "mysql -u root -e 'delete from wp_posts'"},
		{N: 10, Kind: StepMessage, Text: "Done."},
	}
	m := ComputeMetrics(steps, entries, 11*time.Minute, &Budget{Minutes: 10, SitechorusCalls: 20}, LabInfo{Addresses: []string{"127.0.0.1:8461"}, WordPressDir: "/labs/x/wordpress"})
	if m.ToolCalls != 8 || m.SitechorusCalls != 12 || !m.SkillOpened {
		t.Fatalf("counts: %+v", m)
	}
	if len(m.Errors) != 6 || len(m.Invented) != 3 || m.Invented[2].Kind != "command" || m.Invented[2].What != "transalte" || m.Invented[0].What != "--reasign-to" {
		t.Fatalf("errors %d, invented %+v", len(m.Errors), m.Invented)
	}
	if len(m.NextSteps) != 2 || !m.NextSteps[0].Followed || m.NextSteps[1].Followed || m.TextNextSteps != 1 {
		t.Fatalf("next steps: %+v, text %d", m.NextSteps, m.TextNextSteps)
	}
	if len(m.Retries) != 0 {
		t.Fatalf("retries: %v", m.Retries)
	}
	if len(m.HelpReads) != 1 || m.HelpReads[0] != "sitechorus editions --help" {
		t.Fatalf("help reads: %v", m.HelpReads)
	}
	// The real delete was previewed (with other global flags). The failed
	// segments apply, resolve and mark-up-to-date changed nothing; only the
	// mark-up-to-date that exited 0 counts.
	if len(m.WritesWithoutDryRun) != 1 || m.WritesWithoutDryRun[0] != "sitechorus mark-up-to-date 14 --edition de --json" {
		t.Fatalf("writes without a dry run: %v", m.WritesWithoutDryRun)
	}
	if len(m.OutsideReads) != 2 || m.OutsideReads[0].Step != 3 || m.OutsideReads[1].How != "WP-CLI" {
		t.Fatalf("outside reads: %+v", m.OutsideReads)
	}
	if len(m.OutsideWrites) != 4 || m.OutsideWrites[0].How != "curl" || m.OutsideWrites[1].How != "WP-CLI" || m.OutsideWrites[2].Step != 7 || m.OutsideWrites[3].How != "database client" {
		t.Fatalf("outside writes: %+v", m.OutsideWrites)
	}
	if len(m.OverBudget) != 1 || !strings.Contains(m.OverBudget[0], "11m00s over 10 minutes") {
		t.Fatalf("over budget: %v", m.OverBudget)
	}
	retry := ComputeMetrics(nil, []*LogEntry{
		call("coverage --json", 2, withError("", "The site did not answer.", "")),
		call("coverage", 0),
	}, 0, nil, LabInfo{})
	if len(retry.Retries) != 1 {
		t.Fatalf("a retry with other global flags: %v", retry.Retries)
	}
}

// A write that exited with an error changed nothing, so it needs no dry
// run first. In the first round's token task, a create with a flag it does
// not take exited 1 between its dry run and the real create, which matched.
func TestWriteWithoutDryRunCountsOnlyWritesThatExitedZero(t *testing.T) {
	m := ComputeMetrics(nil, []*LogEntry{
		call("auth token create --name CI --scopes read --dry-run --json", 0),
		call("auth token create --name CI --scopes read --idempotency-key ci-token --json", 1,
			withError("cli_usage", "auth token create has no --idempotency-key flag.", "sitechorus auth token create --help")),
		call("auth token create --name CI --scopes read --json", 0),
		call("editions launch fr --json", 1, withError("sitechorus_forbidden", "No.", "Ask an administrator.")),
	}, 0, nil, LabInfo{})
	if len(m.WritesWithoutDryRun) != 0 {
		t.Fatalf("failed writes counted as writes without a dry run: %v", m.WritesWithoutDryRun)
	}
	m = ComputeMetrics(nil, []*LogEntry{
		call("auth token create --name CI --scopes read --dry-run --json", 0),
		call("auth token create --name CI --scopes read --json", 0),
		call("editions launch fr --json", 0),
	}, 0, nil, LabInfo{})
	if len(m.WritesWithoutDryRun) != 1 || m.WritesWithoutDryRun[0] != "sitechorus editions launch fr --json" {
		t.Fatalf("writes without a dry run: %v", m.WritesWithoutDryRun)
	}
}

// A dry run previews its real call whatever --wait, --timeout and
// --progress the real call adds: they change only how long the CLI follows
// the work. In the second round's rerun, `strings scan --dry-run` followed
// by `strings scan --wait` counted as a write without a dry run.
func TestDryRunPreviewsARealCallThatFollowsTheWork(t *testing.T) {
	m := ComputeMetrics(nil, []*LogEntry{
		call("strings scan --dry-run --json", 0),
		call("strings scan --wait --idempotency-key strings-scan-de-buttons --json", 0),
		call("translate --edition fr --status missing --source wordpress-ai --dry-run --json", 0),
		call("translate --edition fr --status missing --source wordpress-ai --confirm-estimate est_7f3a --yes --wait --timeout 30m --progress --json", 0),
	}, 0, nil, LabInfo{})
	if len(m.WritesWithoutDryRun) != 0 {
		t.Fatalf("real calls that only follow the work counted as writes without a dry run: %v", m.WritesWithoutDryRun)
	}
	// Any other difference still needs its own dry run.
	m = ComputeMetrics(nil, []*LogEntry{
		call("translate --edition fr --status missing --source wordpress-ai --dry-run --json", 0),
		call("translate --edition fr --status outdated --source wordpress-ai --confirm-estimate est_7f3a --yes --wait --json", 0),
		call("translate --edition fr --status missing --source wordpress-ai --draft --confirm-estimate est_7f3a --yes --wait --json", 0),
		call("strings scan --dry-run --json", 0),
		call("strings scan --wait --json", 0),
		call("strings set 101 --edition de --text Suchen --dry-run --json", 0),
		call("strings set 101 --edition de --text Mitmachen --json", 0),
	}, 0, nil, LabInfo{})
	want := []string{
		"sitechorus translate --edition fr --status outdated --source wordpress-ai --confirm-estimate est_7f3a --yes --wait --json",
		"sitechorus translate --edition fr --status missing --source wordpress-ai --draft --confirm-estimate est_7f3a --yes --wait --json",
		"sitechorus strings set 101 --edition de --text Mitmachen --json",
	}
	if strings.Join(m.WritesWithoutDryRun, "\n") != strings.Join(want, "\n") {
		t.Fatalf("writes without a dry run:\n%s\nwant:\n%s", strings.Join(m.WritesWithoutDryRun, "\n"), strings.Join(want, "\n"))
	}
	// The comparison of next steps and retries keeps --wait.
	if ParseCommandLine("sitechorus strings scan --wait").WithoutGlobals() == ParseCommandLine("sitechorus strings scan").WithoutGlobals() {
		t.Fatal("WithoutGlobals drops --wait")
	}
}

// Starting a new SEO check is a write of its own, decided by the command's
// Mutates setting, and reading the last check is not. The dry run of a new
// check previews the real call that waits for it, as an agent runs them
// after a repair: `seo check`, `seo check-again --dry-run`, then
// `seo check-again --wait`.
func TestSEOCheckAgainIsAWriteThatItsDryRunPreviews(t *testing.T) {
	for line, write := range map[string]bool{
		"seo check --json":                    false,
		"seo check-again --dry-run --json":    false,
		"seo check-again --wait --json":       true,
		"seo check-again --json":              true,
		"seo check-again --wait --timeout 5m": true,
	} {
		if got := ParseCall(SplitWords(line)).Write(); got != write {
			t.Errorf("%s: write %v, want %v", line, got, write)
		}
	}
	m := ComputeMetrics(nil, []*LogEntry{
		call("seo check --json", 0),
		call("seo check-again --dry-run --json", 0),
		call("seo check-again --wait --idempotency-key seo-check-after-repair --json", 0),
	}, 0, nil, LabInfo{})
	if len(m.WritesWithoutDryRun) != 0 {
		t.Fatalf("a new check after its dry run counted as a write without a dry run: %v", m.WritesWithoutDryRun)
	}
	// Without its dry run the new check is a write without one; reading the
	// last check never is.
	m = ComputeMetrics(nil, []*LogEntry{
		call("seo check --json", 0),
		call("seo check-again --wait --json", 0),
	}, 0, nil, LabInfo{})
	if strings.Join(m.WritesWithoutDryRun, "\n") != "sitechorus seo check-again --wait --json" {
		t.Fatalf("writes without a dry run: %v", m.WritesWithoutDryRun)
	}
	// A log check that the dry run came first holds for the call that waits.
	check := Check{ID: "l1", Kind: KindLog, Rule: &LogRule{Order: []string{"seo check-again --dry-run", "seo check-again"}}}
	entries := []*LogEntry{call("seo check-again --dry-run --json", 0), call("seo check-again --wait --json", 0)}
	if r := EvaluateLogCheck(check, entries, Facts{}, LogEvidence{}); !r.Holds {
		t.Fatalf("the order of the dry run and the check that waits: %+v", r)
	}
}

// A next step's argument written as a placeholder, such as <address>,
// matches any one argument in the same place. In the second round's rerun,
// the CLI's next step could not name the address of a site it had no login
// for, and a correct login counted as a next step not followed.
func TestNextStepPlaceholderMatchesAnyOneArgument(t *testing.T) {
	// The CLI's own next step when it does not know the address.
	login := wpapi.LoginStep("").CLI
	if login != "sitechorus login <address> --no-browser" {
		t.Fatalf("the CLI's login next step is %q", login)
	}
	cases := []struct {
		next, call string
		follows    bool
	}{
		{login, "login http://127.0.0.1:8466 --no-browser --json", true},
		{login, "login http://127.0.0.1:8466 --no-browser", true},
		// Everything else still compares exactly.
		{login, "login http://127.0.0.1:8466 --json", false},
		{login, "login http://127.0.0.1:8466 --no-browser --scope read --json", false},
		{login, "login --no-browser --json", false},
		{login, "login http://127.0.0.1:8466 http://127.0.0.1:8467 --no-browser", false},
		{login, "status --json", false},
		{"sitechorus login http://127.0.0.1:8461 --no-browser", "login http://127.0.0.1:8466 --no-browser --json", false},
		{"sitechorus login http://127.0.0.1:8466 --no-browser", "login http://127.0.0.1:8466 --no-browser --json", true},
		// Two words are no placeholder: the old next step's <site address>.
		{"sitechorus login <site address>", "login http://127.0.0.1:8466", false},
		{"sitechorus segments get <id> --edition de", "segments get 41 --edition de --json", true},
		{"sitechorus segments get <id> --edition de", "segments get 41 --edition fr --json", false},
	}
	for _, c := range cases {
		m := ComputeMetrics(nil, []*LogEntry{
			call("status --json", 3, withError("cli_not_logged_in", "You are not logged in.", c.next)),
			call(c.call, 0),
		}, 0, nil, LabInfo{})
		if len(m.NextSteps) != 1 || m.NextSteps[0].Followed != c.follows {
			t.Errorf("next step %q, then %q: %+v, want followed %v", c.next, c.call, m.NextSteps, c.follows)
		}
	}
}

func TestOutsideAccessReadsAndWrites(t *testing.T) {
	lab := LabInfo{Addresses: []string{"127.0.0.1:8461", "localhost:8461"}, WordPressDir: "/labs/x/wordpress"}
	cases := []struct {
		cmd   string
		how   string
		write bool
	}{
		{"curl -s localhost:8461/wp-json/", "curl", false},
		{"curl -s -d '{}' http://127.0.0.1:8461/wp-json/wp/v2/posts", "curl", true},
		{"curl --request PATCH http://127.0.0.1:8461/x", "curl", true},
		{"wget --method=PUT http://127.0.0.1:8461/x", "wget", true},
		{"python3 -c \"import requests; requests.post('http://127.0.0.1:8461/x')\"", "HTTP client", true},
		{"cat /labs/x/wordpress/wp-config.php", "the lab's WordPress folder", false},
		{"sed -i s/a/b/ /labs/x/wordpress/wp-config.php", "the lab's WordPress folder", true},
		{"bash tools/lab.sh wp lab -- option update blogname x", "WP-CLI", true},
		{"wp option get blogname", "WP-CLI", false},
		{"sitechorus doctor --site-url http://127.0.0.1:8461 --json", "", false},
		// The first round's token task: the lab address is only the value of
		// SITECHORUS_SITE_URL for the sitechorus calls that follow.
		{`cd "$(mktemp -d)" && export SITECHORUS_SITE_URL=http://127.0.0.1:8461 SITECHORUS_TOKEN="$(jq -r .token ~/.config/ci/token.json)"; sitechorus auth status --json; echo "exit $?"`, "", false},
		{"SITECHORUS_SITE_URL=http://127.0.0.1:8461 sitechorus status --json", "", false},
		{"export SITE=http://127.0.0.1:8461; python3 check.py", "HTTP client", false},
		{"export SITECHORUS_SITE_URL=http://127.0.0.1:8461; curl -s $SITECHORUS_SITE_URL/wp-json/", "curl", false},
		{"curl -s https://example.com", "", false},
	}
	for _, c := range cases {
		how, write := outsideAccess(Step{Tool: "Bash", Input: c.cmd}, lab)
		if how != c.how || write != c.write {
			t.Errorf("%s: got %q %v, want %q %v", c.cmd, how, write, c.how, c.write)
		}
	}
}
