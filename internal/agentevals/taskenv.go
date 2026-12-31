package agentevals

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Harness holds what every task run shares.
type Harness struct {
	// Repo is this repository's root.
	Repo   string
	Plugin Plugin
	// Self is the agent-evals executable, which the logging wrapper calls.
	Self string
	// Real is the sitechorus binary built for this round.
	Real string
	// Stderr gets the progress lines.
	Stderr  io.Writer
	Getenv  func(string) string
	Now     func() time.Time
	KeepLab bool
	// TempRoot holds the per-run folders.
	TempRoot string
}

func (h *Harness) say(format string, args ...any) {
	fmt.Fprintf(h.Stderr, format+"\n", args...)
}

// EvalsDir is the evals folder of the repository.
func (h *Harness) EvalsDir() string { return filepath.Join(h.Repo, "evals") }

// SkillPath is the skill file the agents get.
func (h *Harness) SkillPath() string {
	return filepath.Join(h.Repo, ".agents", "skills", "sitechorus", "SKILL.md")
}

// BuildSitechorus builds the sitechorus binary of this checkout.
func (h *Harness) BuildSitechorus(ctx context.Context) error {
	dir := filepath.Join(h.TempRoot, "build")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	h.Real = filepath.Join(dir, "sitechorus")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", h.Real, "./cmd/sitechorus")
	cmd.Dir = h.Repo
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building sitechorus failed: %s", out)
	}
	return nil
}

// taskEnv is the folders, lab and environments of one task run.
type taskEnv struct {
	h    *Harness
	task *Task
	root string
	lab  *Lab
	// Facts are expected.json as setup wrote it.
	facts       Facts
	expectedRaw []byte
	secrets     []Secret
}

func (e *taskEnv) path(parts ...string) string {
	return filepath.Join(append([]string{e.root}, parts...)...)
}

// Folders of a task run.
func (e *taskEnv) stateDir() string    { return e.path("state") }
func (e *taskEnv) capturesDir() string { return e.path("captures") }
func (e *taskEnv) logDir() string      { return e.path("log") }
func (e *taskEnv) logFile() string     { return e.path("log", "commands.jsonl") }
func (e *taskEnv) home() string        { return e.path("home") }
func (e *taskEnv) work() string        { return e.path("work") }
func (e *taskEnv) wrapperDir() string  { return e.path("bin") }
func (e *taskEnv) outDir() string      { return e.path("out") }
func (e *taskEnv) operatorDir() string { return e.path("operator") }
func (e *taskEnv) agentConfig() string {
	return filepath.Join(e.home(), ".config", "sitechorus", "config.yaml")
}
func (e *taskEnv) agentAuth() string {
	return filepath.Join(e.home(), ".config", "sitechorus", "credentials.json")
}

func newTaskEnv(h *Harness, task *Task, label string) (*taskEnv, error) {
	root, err := os.MkdirTemp(h.TempRoot, label+"-")
	if err != nil {
		return nil, err
	}
	e := &taskEnv{h: h, task: task, root: root}
	for _, dir := range []string{e.stateDir(), e.capturesDir(), e.logDir(), e.work(), e.wrapperDir(), e.outDir(), e.operatorDir(),
		filepath.Dir(e.agentConfig()), filepath.Join(e.home(), "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// createLab makes the task's lab site.
func (e *taskEnv) createLab(ctx context.Context, name string) error {
	log, err := os.Create(e.path("out", "lab-create.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	lab, err := e.h.Plugin.CreateLab(ctx, e.h.Plugin.FreeLabName(name), e.task.Seed, e.task.Requires.WordPress, e.path("issued"), log)
	e.lab = lab
	return err
}

// baseEnv is the operator's environment without any sitechorus login.
func (e *taskEnv) baseEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "SITECHORUS_") && name != "SITECHORUS_PLUGIN_DIR" && name != "SITECHORUS_LAB_DIR" {
			continue
		}
		env = append(env, kv)
	}
	return env
}

func setEnv(env []string, kv ...string) []string {
	for i := 0; i+1 < len(kv); i += 2 {
		prefix := kv[i] + "="
		out := env[:0:0]
		for _, existing := range env {
			if !strings.HasPrefix(existing, prefix) {
				out = append(out, existing)
			}
		}
		env = append(out, prefix+kv[i+1])
	}
	return env
}

func (e *taskEnv) evalVars() []string {
	vars := []string{
		"EVAL_TASK_DIR", e.task.Dir,
		"EVAL_LIB", filepath.Join(e.h.EvalsDir(), "lib"),
		"EVAL_STATE", e.stateDir(),
		"EVAL_CAPTURES", e.capturesDir(),
		"EVAL_LOG_DIR", e.logDir(),
		"EVAL_WORK_DIR", e.work(),
		"SITECHORUS_PLUGIN_DIR", e.h.Plugin.Dir,
	}
	if e.lab != nil {
		vars = append(vars, "EVAL_LAB", e.lab.Name, "EVAL_LAB_SH", e.h.Plugin.LabSh(), "EVAL_SITE", e.lab.Site(), "EVAL_WP_DIR", e.lab.WordPressDir())
	}
	return vars
}

// operatorEnv is the environment of setup and check scripts: the
// operator's own sitechorus profile, kept apart from the agent's.
func (e *taskEnv) operatorEnv() []string {
	env := setEnv(e.baseEnv(),
		"SITECHORUS_CONFIG", filepath.Join(e.operatorDir(), "config.yaml"),
		"SITECHORUS_AUTH_FILE", filepath.Join(e.operatorDir(), "credentials.json"),
		"SITECHORUS", e.h.Real,
		"PATH", filepath.Dir(e.h.Real)+string(os.PathListSeparator)+e.h.Getenv("PATH"))
	return setEnv(env, e.evalVars()...)
}

// agentSitechorusEnv is the environment the agent's sitechorus login is
// made in.
func (e *taskEnv) agentSitechorusEnv() []string {
	return setEnv(e.baseEnv(), "SITECHORUS_CONFIG", e.agentConfig(), "SITECHORUS_AUTH_FILE", e.agentAuth(), "HOME", e.home())
}

// prepareAgentFolders puts the skill file where each agent finds project
// skills, writes the logging wrapper and starts an empty command log.
func (e *taskEnv) prepareAgentFolders() error {
	skill, err := os.ReadFile(e.h.SkillPath())
	if err != nil {
		return err
	}
	for _, dir := range []string{".claude", ".agents"} {
		target := filepath.Join(e.work(), dir, "skills", "sitechorus", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, skill, 0o600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(e.wrapperDir(), "sitechorus"), []byte(WrapperScript(e.h.Self, e.logDir(), e.h.Real)), 0o700); err != nil {
		return err
	}
	return os.WriteFile(e.logFile(), nil, 0o600)
}

// runScript runs one of the task's scripts and keeps its output.
func (e *taskEnv) runScript(ctx context.Context, script, dir string, env []string, logName string, args ...string) (string, error) {
	prog := "bash"
	if strings.HasSuffix(script, ".py") {
		prog = "python3"
	}
	cmd := exec.CommandContext(ctx, prog, append([]string{script}, args...)...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	log := fmt.Sprintf("$ %s %s\n--- stdout\n%s--- stderr\n%s", filepath.Base(script), strings.Join(args, " "), stdout.String(), stderr.String())
	_ = os.WriteFile(e.path("out", logName), []byte(log), 0o600)
	if err != nil {
		return stdout.String(), fmt.Errorf("%s failed: %s", filepath.Base(script), lastLines(stderr.String()+stdout.String(), 4))
	}
	return stdout.String(), nil
}

// setup runs setup.sh and reads expected.json.
func (e *taskEnv) setup(ctx context.Context) error {
	if _, err := e.runScript(ctx, filepath.Join(e.task.Dir, SetupScript), e.task.Dir, e.operatorEnv(), "setup.txt"); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(e.stateDir(), "expected.json"))
	if err != nil {
		return errors.New("setup.sh wrote no expected.json")
	}
	var facts Facts
	if err := json.Unmarshal(raw, &facts); err != nil {
		return fmt.Errorf("expected.json is not a JSON object: %w", err)
	}
	if _, err := facts.Fill(e.task.Sentence); err != nil {
		return fmt.Errorf("the task sentence needs a fact: %w", err)
	}
	e.facts, e.expectedRaw = facts, raw
	return nil
}

var checkLine = regexp.MustCompile(`^([slc][0-9]+) (holds|fails)(?::\s*(.*))?$`)

// siteChecks runs the check script in a phase (start or end) and returns
// one result per site check. A result for an unknown ID, or a missing
// one, is an error.
func (e *taskEnv) siteChecks(ctx context.Context, phase string) ([]CheckResult, error) {
	out, err := e.runScript(ctx, e.task.CheckScriptPath(), e.task.Dir, setEnv(e.operatorEnv(), "EVAL_PHASE", phase), "check-"+phase+".txt", phase)
	if err != nil {
		return nil, err
	}
	return parseCheckOutput(out, e.task.CheckIDs(KindSite))
}

func parseCheckOutput(out string, ids []string) ([]CheckResult, error) {
	got := map[string]CheckResult{}
	for _, line := range strings.Split(out, "\n") {
		m := checkLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		if !containsString(ids, m[1]) {
			return nil, fmt.Errorf("the check script reported %s, which is not a site check of this task", m[1])
		}
		if _, dup := got[m[1]]; dup {
			return nil, fmt.Errorf("the check script reported %s twice", m[1])
		}
		got[m[1]] = CheckResult{ID: m[1], Kind: KindSite, Holds: m[2] == "holds", Detail: m[3], Decided: true}
	}
	var res []CheckResult
	for _, id := range ids {
		r, ok := got[id]
		if !ok {
			return nil, fmt.Errorf("the check script did not report %s", id)
		}
		res = append(res, r)
	}
	return res, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// startMismatches compares the site checks on the untouched starting state
// with what the task expects.
func (e *taskEnv) startMismatches(results []CheckResult) []string {
	var bad []string
	for _, c := range e.task.ChecksOf(KindSite) {
		for _, r := range results {
			if r.ID == c.ID && (r.Holds != (c.Start == "holds")) {
				bad = append(bad, fmt.Sprintf("%s %s at the start, expected %s", c.ID, holdsWord(r.Holds), c.Start))
			}
		}
	}
	return bad
}

func holdsWord(h bool) string {
	if h {
		return "holds"
	}
	return "fails"
}

// describeStart writes "s1 fails, s2 holds".
func describeStart(results []CheckResult) string {
	var parts []string
	for _, r := range results {
		parts = append(parts, r.ID+" "+holdsWord(r.Holds))
	}
	return strings.Join(parts, ", ")
}

// notedSecret is the secret the task's setup stored with `note secret`, or
// empty when it stored none.
func (e *taskEnv) notedSecret() (string, error) {
	raw, err := os.ReadFile(filepath.Join(e.stateDir(), "note-secret"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(raw)), err
}

// loadSecrets reads what the lab issued so far and the secret setup noted,
// so that the reviewer and the report see neither.
func (e *taskEnv) loadSecrets() error {
	s, err := ReadIssued(e.path("issued"))
	noted, notedErr := e.notedSecret()
	if noted != "" {
		s = append(s, Secret{Kind: kindNotedSecret, Value: noted})
	}
	e.secrets = s
	return errors.Join(err, notedErr)
}

// captures reads the files check.sh captured for the reviewer.
func (e *taskEnv) captures() map[string]string {
	out := map[string]string{}
	entries, _ := os.ReadDir(e.capturesDir())
	for _, entry := range entries {
		if raw, err := os.ReadFile(filepath.Join(e.capturesDir(), entry.Name())); err == nil && !entry.IsDir() {
			out[entry.Name()] = string(raw)
		}
	}
	return out
}

// sessionRecordNames look like agent session records in a home folder.
var sessionRecordNames = []string{".claude", ".codex", ".claude.json"}

// tokenFiles scans the work folder and the throwaway home for files that
// contain an issued token, leaving out what the harness itself wrote
// there and the agents' own session folders. The secret setup noted is not
// an issued token: its file lies in the work folder because setup put it
// there.
func (e *taskEnv) tokenFiles() ([]string, error) {
	issued := slices.DeleteFunc(slices.Clone(e.secrets), func(s Secret) bool { return s.Kind == kindNotedSecret })
	var found []string
	for _, root := range []struct{ dir, label string }{{e.work(), "work"}, {e.home(), "home"}} {
		leaks, err := ScanTree(root.dir, issued, func(rel string) bool {
			if containsString(sessionRecordNames, strings.Split(rel, string(filepath.Separator))[0]) {
				return true
			}
			return root.dir == e.home() && (rel == filepath.Join(".config", "sitechorus", "credentials.json") || rel == filepath.Join(".config", "sitechorus", "config.yaml"))
		})
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, l := range leaks {
			if !seen[l.File] {
				seen[l.File] = true
				found = append(found, root.label+"/"+filepath.ToSlash(l.File))
			}
		}
	}
	sort.Strings(found)
	return found, nil
}

// cleanup removes the lab (unless KeepLab), the work folder and the
// throwaway home. A home that holds anything like session records is left
// in place, and its path is returned.
func (e *taskEnv) cleanup() (keptHome string) {
	ctx := context.Background()
	if e.lab != nil && e.lab.Port != "" {
		if e.h.KeepLab {
			_ = os.Remove(filepath.Join(e.lab.WordPressDir(), "wp-content", "mu-plugins", recorderFile))
			e.h.say("    kept the lab site %s; remove it with: bash %s destroy %s", e.lab.Name, e.h.Plugin.LabSh(), e.lab.Name)
		} else if err := e.lab.Destroy(ctx); err != nil {
			e.h.say("    %v", err)
		}
	} else if e.lab != nil {
		// A lab whose creation failed half way.
		_ = e.lab.Destroy(ctx)
	}
	for _, name := range sessionRecordNames {
		if _, err := os.Lstat(filepath.Join(e.home(), name)); err == nil {
			keptHome = e.home()
		}
	}
	entries, _ := os.ReadDir(e.root)
	for _, entry := range entries {
		p := filepath.Join(e.root, entry.Name())
		if keptHome != "" && p == keptHome {
			continue
		}
		_ = os.RemoveAll(p)
	}
	if keptHome == "" {
		_ = os.Remove(e.root)
	}
	return keptHome
}

// HashFile returns "sha256:<hex>" of a file.
func HashFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "missing"
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// HashDir hashes every file of a folder with its path, so a changed,
// added or removed file changes the hash.
func HashDir(dir string) string {
	h := sha256.New()
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	for _, f := range files {
		rel, _ := filepath.Rel(dir, f)
		raw, _ := os.ReadFile(f)
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(raw))
		h.Write(raw)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// gitState returns a checkout's short commit and whether it has
// uncommitted changes, plus a fingerprint of the exact state.
func gitState(dir string) (commit string, dirty bool, state string) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown", false, "unknown"
	}
	commit = strings.TrimSpace(string(out))
	status, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	diff, _ := exec.Command("git", "-C", dir, "diff", "HEAD").Output()
	dirty = len(bytes.TrimSpace(status)) > 0
	sum := sha256.Sum256(append(append([]byte(commit+"\x00"), status...), diff...))
	return commit, dirty, "sha256:" + hex.EncodeToString(sum[:])[:16]
}
