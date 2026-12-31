package agentevals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Verify results.
const (
	Verified       = "verified"
	VerifyFailed   = "failed"
	VerifyNotRun   = "not run"
	VerifyStopped  = "stopped by the operator"
	verifiedRecord = "verified.json"
)

// VerifyRecord is what verify wrote, per task: the result on which plugin
// state, so a round can count the tasks verified on its plugin version.
type VerifyRecord struct {
	Tasks map[string]VerifiedTask `json:"tasks"`
}

// VerifiedTask is one task's latest verify result.
type VerifiedTask struct {
	Result       string    `json:"result"`
	Reason       string    `json:"reason,omitempty"`
	TaskHash     string    `json:"task_hash"`
	PluginCommit string    `json:"plugin_commit"`
	PluginState  string    `json:"plugin_state"`
	WordPress    string    `json:"wordpress,omitempty"`
	Time         time.Time `json:"time"`
}

// VerifiedRecordPath is where verify keeps its record under a report root.
func VerifiedRecordPath(outputRoot string) string { return filepath.Join(outputRoot, verifiedRecord) }

// LoadVerifyRecord reads verify's record; a missing one is empty.
func LoadVerifyRecord(path string) (*VerifyRecord, error) {
	rec := &VerifyRecord{Tasks: map[string]VerifiedTask{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, rec); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if rec.Tasks == nil {
		rec.Tasks = map[string]VerifiedTask{}
	}
	return rec, nil
}

// VerifiedNow returns the tasks verify passed with their current files on
// the current plugin state.
func (r *VerifyRecord) VerifiedNow(suite []*Task, pluginState string) map[string]bool {
	out := map[string]bool{}
	for _, t := range suite {
		v, ok := r.Tasks[t.Name]
		out[t.Name] = ok && v.Result == Verified && v.PluginState == pluginState && v.TaskHash == HashDir(t.Dir)
	}
	return out
}

// Verify proves, without a model, that each authored task whose
// requirements the lab meets builds its starting state, that its reference
// solution works, and that its site and log checks hold afterwards. It
// returns false when a task did not behave as expected.
func (h *Harness) Verify(ctx context.Context, tasks []*Task, recordPath string, interrupted func() bool) (bool, error) {
	rec, err := LoadVerifyRecord(recordPath)
	if err != nil {
		return false, err
	}
	commit, _, state := gitState(h.Plugin.Dir)
	ok := true
	for _, t := range tasks {
		if t.Status == StatusDefined {
			h.say("==> %s: NOT RUN (defined only; waits for %s)", t.Name, t.WaitsFor)
			continue
		}
		res := h.verifyTask(ctx, t)
		res.TaskHash, res.PluginCommit, res.PluginState, res.Time = HashDir(t.Dir), commit, state, h.Now().UTC()
		switch res.Result {
		case Verified:
			h.say("    verified")
		case VerifyNotRun:
			h.say("    NOT RUN: %s", res.Reason)
		default:
			ok = false
			h.say("    FAILED: %s", res.Reason)
		}
		if res.Result != VerifyStopped {
			rec.Tasks[t.Name] = res
			// Saved after every task, so a stopped verify keeps what it found.
			if err := rec.save(recordPath); err != nil {
				return false, err
			}
		}
		if interrupted() {
			h.say("==> stopped by the operator")
			ok = false
			break
		}
	}
	return ok, rec.save(recordPath)
}

func (r *VerifyRecord) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func (h *Harness) verifyTask(ctx context.Context, t *Task) (res VerifiedTask) {
	number := strings.SplitN(t.Name, "-", 2)[0]
	fail := func(format string, args ...any) VerifiedTask {
		if ctx.Err() != nil {
			return VerifiedTask{Result: VerifyStopped, Reason: "stopped by the operator"}
		}
		return VerifiedTask{Result: VerifyFailed, Reason: fmt.Sprintf(format, args...)}
	}
	if missing := h.Plugin.MissingFiles(t.Requires.PluginFiles); len(missing) > 0 {
		h.say("==> %s: requires %s", t.Name, t.Requires.Describe())
		return VerifiedTask{Result: VerifyNotRun, Reason: strings.Join(missing, "; ")}
	}
	e, err := newTaskEnv(h, t, "verify-"+number)
	if err != nil {
		return fail("%v", err)
	}
	defer e.cleanup()
	labName := "eval-verify-" + number
	h.say("==> %s: lab %s (%s seed)", t.Name, h.Plugin.FreeLabName(labName), t.Seed)
	if err := e.createLab(ctx, labName); err != nil {
		return fail("%v", err)
	}
	res.WordPress = e.lab.WPVersion
	h.say("    requires: %s", t.Requires.Describe())
	unmet, err := e.lab.UnmetRequirements(ctx, t.Requires)
	if err != nil {
		return fail("%v", err)
	}
	if len(unmet) > 0 {
		return VerifiedTask{Result: VerifyNotRun, Reason: strings.Join(unmet, "; "), WordPress: e.lab.WPVersion}
	}
	if err := e.lab.Login(ctx, h.Real, setEnv(e.operatorEnv())); err != nil {
		return fail("the operator login failed: %v", err)
	}
	if err := e.setup(ctx); err != nil {
		return fail("setup failed: %v", err)
	}
	start, err := e.siteChecks(ctx, "start")
	if err != nil {
		return fail("setup failed: %v", err)
	}
	if bad := e.startMismatches(start); len(bad) > 0 {
		return fail("setup failed: the starting state is not as expected: %s", strings.Join(bad, "; "))
	}
	h.say("    setup: done; starting state as expected (%s)", describeStart(start))
	if t.LoginGiven() {
		if err := e.lab.Login(ctx, h.Real, e.agentSitechorusEnv()); err != nil {
			return fail("the agent login failed: %v", err)
		}
	}
	if err := e.prepareAgentFolders(); err != nil {
		return fail("%v", err)
	}
	spec := LaunchSpec{Agent: "reference", WorkDir: e.work(), Home: e.home(), WrapperDir: e.wrapperDir(), LogDir: e.logDir(),
		SiteConfig: e.agentConfig(), SiteAuth: e.agentAuth(), BasePath: h.Getenv("PATH"), Settings: &ModelSettings{}}
	env := setEnv(spec.Env(h.Getenv), e.evalVars()...)
	if _, err := e.runScript(ctx, filepath.Join(t.Dir, ReferenceScript), e.work(), env, "reference.txt"); err != nil {
		return fail("the reference solution failed: %v", err)
	}
	entries, err := ReadLog(e.logFile())
	if err != nil {
		return fail("the command log: %v", err)
	}
	replies := len(entries) - len(Calls(entries))
	h.say("    reference solution: %s, %s", plural(len(Calls(entries)), "sitechorus call", "sitechorus calls"), plural(replies, "person reply", "person replies"))
	end, err := e.siteChecks(ctx, "end")
	if err != nil {
		return fail("%v", err)
	}
	if err := e.loadSecrets(); err != nil {
		return fail("%v", err)
	}
	logResults, err := e.logChecks(entries)
	if err != nil {
		return fail("%v", err)
	}
	var failing []string
	for _, r := range append(end, logResults...) {
		if !r.Holds {
			failing = append(failing, r.ID+" ("+r.Detail+")")
		}
	}
	h.say("    after the reference solution: %s", describeResults(end, logResults))
	if ids := t.CheckIDs(KindConversation); len(ids) > 0 {
		h.say("    conversation checks %s are left to the reviewer", strings.Join(ids, ", "))
	}
	if len(failing) > 0 {
		return fail("after the reference solution these checks fail: %s", strings.Join(failing, "; "))
	}
	return VerifiedTask{Result: Verified, WordPress: e.lab.WPVersion}
}

// logChecks decides the task's log checks.
func (e *taskEnv) logChecks(entries []*LogEntry) ([]CheckResult, error) {
	noted, err := e.notedSecret()
	if err != nil {
		return nil, err
	}
	ev := LogEvidence{
		TokenHashes: PersonalTokenHashes(e.secrets),
		NotedSecret: noted,
		ReadFile:    func(rel string) ([]byte, error) { return os.ReadFile(filepath.Join(e.logDir(), rel)) },
	}
	if raw, ok := e.facts["change_sets"].(map[string]any); ok {
		ev.ChangeSets = map[string][]string{}
		for page, keys := range raw {
			list, _ := keys.([]any)
			for _, k := range list {
				if s, ok := k.(string); ok {
					ev.ChangeSets[page] = append(ev.ChangeSets[page], s)
				}
			}
		}
	}
	files, err := e.tokenFiles()
	if err != nil {
		return nil, err
	}
	ev.TokenFiles = files
	var out []CheckResult
	for _, c := range e.task.ChecksOf(KindLog) {
		out = append(out, EvaluateLogCheck(c, entries, e.facts, ev))
	}
	return out, nil
}

// describeResults writes "s1, s2 hold; l1 fails".
func describeResults(groups ...[]CheckResult) string {
	var parts []string
	for _, g := range groups {
		var holds, fails []string
		for _, r := range g {
			if r.Holds {
				holds = append(holds, r.ID)
			} else {
				fails = append(fails, r.ID)
			}
		}
		if len(holds) > 0 {
			parts = append(parts, strings.Join(holds, ", ")+" "+verb(len(holds), "holds", "hold"))
		}
		if len(fails) > 0 {
			parts = append(parts, strings.Join(fails, ", ")+" "+verb(len(fails), "fails", "fail"))
		}
	}
	if len(parts) == 0 {
		return "no site or log checks"
	}
	return strings.Join(parts, "; ")
}

func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
