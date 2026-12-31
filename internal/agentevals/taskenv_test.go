package agentevals

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// keyFile is what the person hands the agent in the tests below.
const keyFile = "a-key-of-the-person"

// workFolderTask is a task whose setup puts a file into the agent's work
// folder and notes its content as a secret, and whose check and reference
// scripts read the file there.
func workFolderTask(t *testing.T) *taskEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the task scripts are shell scripts")
	}
	dir := t.TempDir()
	for name, script := range map[string]string{
		SetupScript: `set -euo pipefail
printf '%s\n' '` + keyFile + `' >"$EVAL_WORK_DIR/key.txt"
printf '%s' '` + keyFile + `' >"$EVAL_STATE/note-secret"
printf '{}\n' >"$EVAL_STATE/expected.json"
`,
		CheckScript: `set -euo pipefail
if grep -qx '` + keyFile + `' "$EVAL_WORK_DIR/key.txt"; then echo "s1 holds"; else echo "s1 fails: no key"; fi
`,
		ReferenceScript: `set -euo pipefail
cmp key.txt "$EVAL_WORK_DIR/key.txt"
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := &Harness{Repo: filepath.Join("..", ".."), Real: "/nowhere/sitechorus", Self: "/nowhere/agent-evals", Stderr: io.Discard, Getenv: os.Getenv, TempRoot: t.TempDir()}
	e, err := newTaskEnv(h, &Task{Name: "99-key-from-a-file", Dir: dir, Sentence: "Add the key.", Checks: []Check{
		{ID: "s1", Kind: KindSite, Start: "holds"},
		{ID: "l1", Kind: KindLog, Rule: &LogRule{Special: RuleNotedSecretNotLogged}},
	}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Setup, check and reference scripts find the agent's work folder in
// EVAL_WORK_DIR. It is there before setup runs, and what setup puts there
// stays next to the skill file the agent gets.
func TestScriptsGetTheWorkFolder(t *testing.T) {
	ctx := context.Background()
	e := workFolderTask(t)
	if err := e.setup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.prepareAgentFolders(); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"start", "end"} {
		got, err := e.siteChecks(ctx, phase)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !got[0].Holds {
			t.Errorf("the check script at the %s: %+v", phase, got)
		}
	}
	env := setEnv([]string{"PATH=" + os.Getenv("PATH")}, e.evalVars()...)
	if _, err := e.runScript(ctx, filepath.Join(e.task.Dir, ReferenceScript), e.work(), env, "reference.txt"); err != nil {
		t.Error(err)
	}
	if !fileExists(filepath.Join(e.work(), ".claude", "skills", "sitechorus", "SKILL.md")) {
		t.Error("the work folder has no skill file")
	}
}

// The secret setup noted reaches the log rule, is taken out of the
// evidence, and does not count as a token the agent wrote into a file.
func TestNotedSecretOfATask(t *testing.T) {
	e := workFolderTask(t)
	if err := e.loadSecrets(); err != nil || len(e.secrets) != 0 {
		t.Fatalf("before setup: %+v, %v", e.secrets, err)
	}
	if err := e.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.path("issued"), []byte("personal_token\tsc_pat_AAAAbbbbCCCC1111\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.loadSecrets(); err != nil {
		t.Fatal(err)
	}
	if text, n := Redact("$ cat key.txt\n"+keyFile+"\n", e.secrets); n != 1 || text != "$ cat key.txt\n[redacted noted_secret]\n" {
		t.Errorf("redacted %d: %q", n, text)
	}
	if files, err := e.tokenFiles(); err != nil || len(files) != 0 {
		t.Errorf("the key file setup wrote counts as a token file: %v, %v", files, err)
	}
	if err := os.WriteFile(filepath.Join(e.work(), ".env"), []byte("TOKEN=sc_pat_AAAAbbbbCCCC1111\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if files, err := e.tokenFiles(); err != nil || strings.Join(files, ",") != "work/.env" {
		t.Errorf("files with an issued token: %v, %v", files, err)
	}
	for _, c := range []struct {
		entry *LogEntry
		holds bool
	}{
		{call("sources set deepl --secret api_key", 0), true},
		{call("sources set deepl --secret "+keyFile, 1), false},
	} {
		got, err := e.logChecks([]*LogEntry{c.entry})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Holds != c.holds || strings.Contains(got[0].Detail, keyFile) {
			t.Errorf("%v: %+v", c.holds, got)
		}
	}
}
