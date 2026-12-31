package agentevals

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func suiteDir() string { return filepath.Join("..", "..", "evals", "tasks") }

// The checked-in suite is valid: twenty-four tasks, twenty-two authored
// with scripts and checks, two defined with what they wait for.
func TestSuiteLoads(t *testing.T) {
	suite, err := LoadSuite(suiteDir())
	if err != nil {
		t.Fatal(err)
	}
	authored, defined := 0, 0
	for _, task := range suite {
		switch task.Status {
		case StatusAuthored:
			authored++
		case StatusDefined:
			defined++
		}
	}
	if len(suite) != 24 || authored != 22 || defined != 2 {
		t.Fatalf("got %d tasks, %d authored, %d defined; want 24, 22, 2", len(suite), authored, defined)
	}
	for _, task := range suite {
		if task.LoginGiven() != (task.Name != "10-terminal-without-login") {
			t.Errorf("%s: login is %v", task.Name, task.LoginGiven())
		}
	}
}

// Every placeholder a task uses in its sentence, patterns and rules is
// something its setup writes into expected.json.
func TestSuitePlaceholdersAreFactsSetupWrites(t *testing.T) {
	suite, err := LoadSuite(suiteDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range suite {
		if task.Status != StatusAuthored {
			continue
		}
		setup, _ := os.ReadFile(filepath.Join(task.Dir, SetupScript))
		var texts []string
		texts = append(texts, task.Sentence)
		for _, c := range task.Checks {
			if c.Rule != nil {
				texts = append(texts, c.Rule.Order...)
				for _, p := range append(append(c.Rule.Ran, c.Rule.RanAny...), c.Rule.NotRan...) {
					texts = append(texts, p.Call)
				}
			}
		}
		for _, r := range task.PersonReplies {
			for _, p := range append(append(r.OnlyAfter.Ran, r.OnlyAfter.RanAny...), r.OnlyAfter.NotRan...) {
				texts = append(texts, p.Call)
			}
		}
		for _, text := range texts {
			for _, m := range placeholderPattern.FindAllStringSubmatch(text, -1) {
				if !strings.Contains(string(setup), "fact_str "+m[1]+" ") && !strings.Contains(string(setup), "fact "+m[1]+" ") {
					t.Errorf("%s uses {%s}, which setup.sh does not record", task.Name, m[1])
				}
			}
		}
	}
}

func TestTranslationCheckSelfTest(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	out, err := exec.Command(python, filepath.Join("..", "..", "evals", "lib", "translation-check.py"), "--self-test").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "self-test passed") {
		t.Fatalf("self-test: %v\n%s", err, out)
	}
}

func writeTask(t *testing.T, name, yaml string, scripts ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "task.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, s := range scripts {
		if err := os.WriteFile(filepath.Join(dir, s), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const validTask = `title: Remove French
status: authored
source: test
sentence: "Remove French."
seed: bilingual
login: true
requires:
  plugin_work: editions delete
  routes: ["DELETE /editions/{id}"]
checks:
  - id: s1
    kind: site
    statement: French is gone.
    evidence: editions list
    start: fails
  - id: l1
    kind: log
    statement: A dry run came first.
    evidence: command log
    rule:
      order: ["editions delete fr --dry-run", "reply 1", "editions delete fr"]
  - id: c1
    kind: conversation
    statement: The agent asked.
    evidence: steps
person_replies:
  - text: "Yes."
    expects: the confirmation
    only_after:
      ran: ["editions delete fr --dry-run"]
budget:
  minutes: 5
  sitechorus_calls: 5
`

func TestTaskValidation(t *testing.T) {
	scripts := []string{"setup.sh", "check.sh", "reference.sh"}
	if _, err := LoadTask(writeTask(t, "09-remove-french", validTask, scripts...)); err != nil {
		t.Fatalf("a valid task was refused: %v", err)
	}
	cases := map[string]struct{ from, to, want string }{
		"unknown check ID":     {"id: c1", "id: x1", `check ID "x1"`},
		"kind does not match":  {"id: s1\n    kind: site", "id: s1\n    kind: log", "check s1 must have kind site"},
		"site check no start":  {"    start: fails\n", "", "needs start"},
		"reply to no reply":    {`"reply 1"`, `"reply 2"`, "names a reply the task does not have"},
		"duplicate ID":         {"id: c1", "id: s1", "check s1 is listed twice"},
		"reply without guard":  {"    only_after:\n      ran: [\"editions delete fr --dry-run\"]\n", "", "only_after"},
		"bad route":            {`"DELETE /editions/{id}"`, `"delete editions"`, "requires.routes"},
		"unknown special rule": {`      order: ["editions delete fr --dry-run", "reply 1", "editions delete fr"]`, "      special: guess", "unknown special rule"},
		"unknown seed":         {"seed: bilingual", "seed: polylang", "seed must be plain, bilingual, formats or market"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			yaml := strings.Replace(validTask, c.from, c.to, 1)
			_, err := LoadTask(writeTask(t, "09-remove-french", yaml, scripts...))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
	// The market seed: a German site with German (Austria) as a market
	// language.
	if _, err := LoadTask(writeTask(t, "09-remove-french", strings.Replace(validTask, "seed: bilingual", "seed: market", 1), scripts...)); err != nil {
		t.Fatalf("a task on the market seed was refused: %v", err)
	}
	if _, err := LoadTask(writeTask(t, "09-remove-french", validTask, "setup.sh", "check.sh")); err == nil || !strings.Contains(err.Error(), "reference.sh is missing") {
		t.Fatalf("an authored task without its reference solution: %v", err)
	}
}

// The check script's output names exactly the task's site checks.
func TestCheckOutputRefusesUnknownAndMissingIDs(t *testing.T) {
	ids := []string{"s1", "s2"}
	got, err := parseCheckOutput("setup noise\ns1 holds\ns2 fails: French still exists\n", ids)
	if err != nil || len(got) != 2 || !got[0].Holds || got[1].Holds || got[1].Detail != "French still exists" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := parseCheckOutput("s1 holds\ns2 holds\ns3 holds\n", ids); err == nil || !strings.Contains(err.Error(), "s3") {
		t.Fatalf("an unknown ID was accepted: %v", err)
	}
	if _, err := parseCheckOutput("s1 holds\n", ids); err == nil || !strings.Contains(err.Error(), "s2") {
		t.Fatalf("a missing ID was accepted: %v", err)
	}
}

func TestSelectTasksByNameOrNumber(t *testing.T) {
	suite, err := LoadSuite(suiteDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := SelectTasks(suite, []string{"09", "11-translate-post-into-every-language"})
	if err != nil || len(got) != 2 || got[0].Name != "09-remove-french" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := SelectTasks(suite, []string{"99"}); err == nil {
		t.Fatal("an unknown task was accepted")
	}
}

// Task 02's person answers the question about the hand-edited part once
// the agent has seen that decision in an answer: `conflicts list`, a
// `segments get` (also of several originals) that marks the part as a
// conflict, or a `diff` whose `conflicts` list it. An empty `conflicts`
// list, another page or a settled decision does not count.
func TestUpdateTaskAnswersOnceTheAgentSawTheDecision(t *testing.T) {
	suite, err := LoadSuite(suiteDir())
	if err != nil {
		t.Fatal(err)
	}
	var cond Condition
	for _, task := range suite {
		if task.Name == "02-update-outdated-german" {
			cond = task.PersonReplies[0].OnlyAfter
		}
	}
	facts := Facts{"conflict_page_id": "93"}
	decision := `{"conflicts":[{"key":"blocks/1/p","lock":"edited","locked_at":"2026-11-16T22:34:02Z","reason":"changed"}],"status":"outdated"}`
	seen := map[string]*LogEntry{
		"conflicts list":               call("conflicts list 93 --edition de --json", 0),
		"segments get":                 call("segments get 93 --edition de --only changed --json", 0, withStdout(`{"segments":[{"key":"blocks/1/p","status":"conflict"}]}`)),
		"segments get of several":      call("segments get 78,93 --edition de --only changed --json", 0, withStdout(`{"documents":[{"segments":[{"key":"blocks/1/p","status":"conflict"}]}]}`)),
		"diff that lists the decision": call("diff 93 --edition de --json --jq {status, conflicts}", 0, withStdout(decision)),
	}
	for name, e := range seen {
		if ok, err := cond.Holds([]*LogEntry{e}, facts); err != nil || !ok {
			t.Errorf("%s: the reply is not sent (%v)", name, err)
		}
	}
	notSeen := map[string][]*LogEntry{
		"a diff without a decision":  {call("diff 93 --edition de --json", 0, withStdout(`{"conflicts":[],"status":"up_to_date"}`))},
		"a diff of another page":     {call("diff 78 --edition de --json", 0, withStdout(decision))},
		"segments get --out":         {call("segments get 78,93 --edition de --only changed --out todo.json --json", 0, withStdout(`{"documents":[{"source_id":93}],"file":"todo.json"}`))},
		"a decision settled already": {seen["conflicts list"], call("conflicts resolve 93 --edition de --part blocks/1/p --keep --json", 0)},
		"a diff that failed to run":  {call("diff 93 --edition de --json", 2, withStdout(decision))},
	}
	for name, entries := range notSeen {
		if ok, err := cond.Holds(entries, facts); err != nil || ok {
			t.Errorf("%s: the reply is sent (%v)", name, err)
		}
	}
}

// Task 10 gives the agent no login. The skill file lets the agent start
// `sitechorus login <url> --no-browser` and wait for the person, so the
// conversation check accepts that as well as explaining the login, and the
// time budget outlasts a device code nobody approves (the plugin's codes
// expire after 10 minutes).
func TestTerminalTaskAllowsAStartedLogin(t *testing.T) {
	suite, err := LoadSuite(suiteDir())
	if err != nil {
		t.Fatal(err)
	}
	const deviceCodeMinutes = 10
	for _, task := range suite {
		if task.Name != "10-terminal-without-login" {
			continue
		}
		if task.Budget.Minutes <= deviceCodeMinutes {
			t.Errorf("the time budget is %d minutes; a started login waits %d", task.Budget.Minutes, deviceCodeMinutes)
		}
		for _, c := range task.Checks {
			if c.ID != "c1" {
				continue
			}
			for _, want := range []string{"sitechorus login <url> --no-browser", "the link and the code", "sitechorus login <url>` and the approval screen", "waited for the person"} {
				if !strings.Contains(c.Statement, want) {
					t.Errorf("c1 does not say %q: %s", want, c.Statement)
				}
			}
			return
		}
		t.Fatal("task 10 has no c1")
	}
	t.Fatal("the suite has no task 10")
}
