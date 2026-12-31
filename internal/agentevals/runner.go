package agentevals

import (
	"context"
	"crypto/rand"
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

// ProcessRunner starts a program and waits for it. Tests replace it.
type ProcessRunner func(ctx context.Context, p Process) (exitCode int, err error)

// Process is one program start.
type Process struct {
	Program string
	Args    []string
	Dir     string
	Env     []string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

// ExecProcess runs a process for real.
func ExecProcess(ctx context.Context, p Process) (int, error) {
	cmd := exec.CommandContext(ctx, p.Program, p.Args...)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = p.Dir, p.Env, p.Stdin, p.Stdout, p.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

// RoundOptions are the command-line choices of a round.
type RoundOptions struct {
	Tasks    []string
	Continue bool
}

// RoundRunner runs a round.
type RoundRunner struct {
	*Harness
	RunFile *RunFile
	Health  HealthChecker
	Process ProcessRunner
	// CodexSandbox checks before any lab that the Codex sandbox starts.
	CodexSandbox SandboxProbe
	Baseline     *LaunchBaseline
	// Interrupt returns a context for one task run that is cancelled when
	// the operator presses Ctrl-C, a function that reports whether that
	// happened, and one that releases the context.
	Interrupt func(context.Context) (context.Context, func() bool, func())

	round        *Round
	reportDir    string
	secrets      []Secret
	codexStopped string
	// codexBilling is what paid for the last authorized Codex invocation,
	// so the progress says when it changes.
	codexBilling string
	roundStopped string
	failed       bool
}

// ErrRoundIncomplete means the report was written, but the round stopped
// or the report is unsafe to share.
var ErrRoundIncomplete = errors.New("the round did not complete cleanly")

// Run runs the round and returns the path of summary.md. An error after
// the report was written comes with that path.
func (rr *RoundRunner) Run(ctx context.Context, opts RoundOptions) (string, error) {
	rf := rr.RunFile
	suite, err := LoadSuite(filepath.Join(rr.EvalsDir(), "tasks"))
	if err != nil {
		return "", err
	}
	names := rf.Tasks
	if len(opts.Tasks) > 0 {
		names = opts.Tasks
	}
	tasks, err := SelectTasks(suite, names)
	if err != nil {
		return "", err
	}
	// Everything that can stop the round is checked before any lab or
	// model starts.
	if p := rr.preflight(ctx); len(p) > 0 {
		return "", &IncompleteError{What: "launch contract", State: "is not met, so no lab or model started", Problems: p}
	}
	var earlier *Results
	var earlierFindings []Finding
	if rf.CompareWith != "" {
		if earlier, earlierFindings, err = LoadEarlier(rr.resolve(rf.CompareWith)); err != nil {
			return "", err
		}
	}
	if rr.hasAgent(AgentCodex) {
		rr.checkCodexBeforeRound(ctx)
	}

	now := rr.Now()
	rr.round = &Round{RunID: newRunID(now), Started: now, RunFile: rf, Suite: suite, Runnable: map[string]bool{}}
	if rr.reportDir, err = rr.makeReportDir(now); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(rr.reportDir, "run.yaml"), rf.Raw, 0o644); err != nil {
		return "", err
	}
	if err := rr.BuildSitechorus(ctx); err != nil {
		return "", err
	}
	rr.fillVersionsAndInputs(suite)

	for _, t := range tasks {
		if rr.roundStopped != "" {
			rr.notRun(t.Name, "", "the round stopped: "+rr.roundStopped)
			continue
		}
		if t.Status == StatusDefined {
			rr.notRun(t.Name, "", "defined only; waits for "+t.WaitsFor)
			rr.say("==> %s: NOT RUN (defined only; waits for %s)", t.Name, t.WaitsFor)
			continue
		}
		if missing := rr.Plugin.MissingFiles(t.Requires.PluginFiles); len(missing) > 0 {
			rr.notRun(t.Name, "", strings.Join(missing, "; "))
			rr.say("==> %s: NOT RUN (%s)", t.Name, strings.Join(missing, "; "))
			continue
		}
		for _, agent := range rf.Agents {
			if rr.roundStopped != "" {
				rr.notRun(t.Name, agent, "the round stopped: "+rr.roundStopped)
				continue
			}
			if agent == AgentCodex && rr.codexStopped != "" {
				rr.notRun(t.Name, agent, rr.codexStopped)
				continue
			}
			unmet := rr.runTask(ctx, t, agent, opts)
			if unmet != "" {
				// The other agent's lab would lack the same.
				rr.notRun(t.Name, "", unmet)
				break
			}
		}
	}
	return rr.finish(earlier, earlierFindings)
}

// checkCodexBeforeRound refreshes the Codex health once before any lab.
// A receipt that authorizes no Codex invocation (or no answer) stops only
// the Codex runs: they are recorded as not run, the Claude runs go on, the
// report is written and the round exits 1. Every Codex invocation still
// takes a fresh receipt.
func (rr *RoundRunner) checkCodexBeforeRound(ctx context.Context) {
	receipt, refusal := rr.codexReceipt(ctx)
	if receipt != nil {
		rr.codexBilling = receipt.Billing
		rr.say("==> Codex health receipt %s: %s", receipt.Time.UTC().Format("2006-01-02T15:04Z"), receipt.Describe())
		return
	}
	rr.codexStopped = refusal + "; the Codex runs did not start"
	rr.failed = true
	rr.say("==> %s", rr.codexStopped)
}

// codexReceipt refreshes the Codex health receipt. It returns the receipt
// when it authorizes a Codex invocation, and otherwise why none may start.
func (rr *RoundRunner) codexReceipt(ctx context.Context) (*HealthReceipt, string) {
	receipt, err := rr.Health(ctx, rr.RunFile.Codex.HealthProfile)
	switch {
	case err != nil:
		return nil, err.Error()
	case receipt == nil:
		return nil, "vroni-engine gave no Codex health receipt"
	case !receipt.Authorized():
		return nil, fmt.Sprintf("the Codex health receipt %s %s", receipt.Time.UTC().Format(time.RFC3339), receipt.Refusal())
	}
	return receipt, ""
}

func (rr *RoundRunner) hasAgent(name string) bool { return containsString(rr.RunFile.Agents, name) }

func (rr *RoundRunner) resolve(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(rr.Repo, path)
}

func (rr *RoundRunner) preflight(ctx context.Context) []string {
	var p []string
	for _, agent := range rr.RunFile.Agents {
		if _, err := exec.LookPath(agent); err != nil {
			p = append(p, agent+" is not installed")
		}
		settings := rr.RunFile.Settings(agent)
		p = append(p, CheckProfileFolderWith(agent, settings.ProfileFolder, settings.AllowWorkerProfile)...)
	}
	if rr.hasAgent(AgentClaude) && len(p) == 0 {
		p = append(p, rr.preflightWorkerContext(ctx)...)
	}
	if _, err := exec.LookPath(AgentCodex); err == nil && rr.hasAgent(AgentCodex) && rr.CodexSandbox != nil {
		if err := rr.CodexSandbox(ctx, rr.RunFile.Codex.Sandbox); err != nil {
			p = append(p, err.Error())
		}
	}
	if _, err := exec.LookPath("claude"); err != nil && !rr.hasAgent(AgentClaude) {
		p = append(p, "claude is not installed; the reviewer needs it")
	}
	p = append(p, CheckProfileFolderWith(AgentClaude, rr.RunFile.Reviewer.ProfileFolder, rr.RunFile.Reviewer.AllowWorkerProfile)...)
	for _, f := range []string{rr.SkillPath(), filepath.Join(rr.EvalsDir(), "rubric.md")} {
		if !fileExists(f) {
			p = append(p, f+" is missing")
		}
	}
	return p
}

// preflightWorkerContext checks what the Claude agent's launch loads from a
// worker profile, in throwaway folders, before any lab is made.
func (rr *RoundRunner) preflightWorkerContext(ctx context.Context) []string {
	if !rr.RunFile.Claude.AllowWorkerProfile {
		return nil
	}
	dir, err := os.MkdirTemp("", "agent-evals-context-")
	if err != nil {
		return []string{err.Error()}
	}
	defer os.RemoveAll(dir)
	if err := os.Mkdir(filepath.Join(dir, "tmp"), 0o755); err != nil {
		return []string{err.Error()}
	}
	spec := LaunchSpec{Agent: AgentClaude, Settings: rr.RunFile.Claude, WorkDir: dir, Home: dir, WrapperDir: dir, LogDir: dir, BasePath: rr.Getenv("PATH")}
	return rr.workerContext(ctx, spec.Settings, spec.Command(), dir, spec.Env(rr.Getenv))
}

// workerContext starts Claude Code as the launch with these arguments
// would, asks only what it loaded, and returns what a worker profile must
// not bring in. It does nothing for a dedicated profile folder.
func (rr *RoundRunner) workerContext(ctx context.Context, settings *ModelSettings, args []string, dir string, env []string) []string {
	if !settings.AllowWorkerProfile {
		return nil
	}
	problems := []string{workerContextUnknown}
	// An answer that shows nothing is asked for once more: one failed start
	// must not end a round.
	for range 2 {
		var out strings.Builder
		code, err := rr.Process(ctx, Process{Program: "claude", Args: WorkerContextCommand(args), Dir: dir, Env: env, Stdin: strings.NewReader("/context"), Stdout: &out, Stderr: io.Discard})
		if err == nil && code == 0 {
			problems = WorkerContextProblems(out.String())
		}
		if !containsString(problems, workerContextUnknown) {
			break
		}
	}
	return problems
}

func newRunID(now time.Time) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}

func (rr *RoundRunner) makeReportDir(now time.Time) (string, error) {
	base := now.Format("2006-01-02")
	if rr.RunFile.Label != "" {
		base += "-" + rr.RunFile.Label
	}
	root := rr.resolve(rr.RunFile.Output)
	dir := filepath.Join(root, base)
	for i := 2; ; i++ {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			break
		}
		dir = filepath.Join(root, fmt.Sprintf("%s-%d", base, i))
	}
	return dir, os.MkdirAll(dir, 0o755)
}

func (rr *RoundRunner) fillVersionsAndInputs(suite []*Task) {
	r := rr.round
	r.Versions.PluginCommit, r.Versions.PluginDirty, _ = gitState(rr.Plugin.Dir)
	r.Versions.SitechorusCommit, r.Versions.SitechorusDirty, _ = gitState(rr.Repo)
	for _, agent := range rr.RunFile.Agents {
		v := agentVersion(agent)
		if agent == AgentClaude {
			r.Versions.ClaudeCode = v
		} else {
			r.Versions.Codex = v
		}
	}
	r.Inputs = Inputs{Skill: HashFile(rr.SkillPath()), Rubric: HashFile(filepath.Join(rr.EvalsDir(), "rubric.md")),
		Baseline: HashFile(filepath.Join(rr.EvalsDir(), "launch-baseline.yaml")), Tasks: map[string]string{}}
	for _, t := range suite {
		r.Inputs.Tasks[t.Name] = HashDir(t.Dir)
	}
	_, _, state := gitState(rr.Plugin.Dir)
	if rec, err := LoadVerifyRecord(VerifiedRecordPath(rr.resolve(rr.RunFile.Output))); err == nil {
		r.Verified = rec.VerifiedNow(suite, state)
	}
}

func agentVersion(agent string) string {
	out, err := exec.Command(agent, "--version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func (rr *RoundRunner) notRun(task, agent, reason string) {
	rr.round.NotRun = append(rr.round.NotRun, NotRunTask{Task: task, Agent: agent, Reason: reason})
}

// runTask runs one task with one agent, repeating a run that failed for
// reasons outside the product once when the run file allows it. It
// returns the reason when the lab does not meet the task's requirements.
func (rr *RoundRunner) runTask(ctx context.Context, t *Task, agent string, opts RoundOptions) string {
	attempts := 1 + *rr.RunFile.RetryCeiling.Run
	for attempt := 1; attempt <= attempts; attempt++ {
		runCtx, interrupted, release := rr.Interrupt(ctx)
		rec, unmet := rr.runOnce(runCtx, t, agent, attempt)
		stopped := interrupted()
		release()
		if unmet != "" {
			rr.say("==> %s: NOT RUN (%s)", t.Name, unmet)
			return unmet
		}
		if stopped {
			rec.Outcome, rec.Reasons = Unscorable, []string{ReasonOperatorStop}
		}
		rr.round.Runs = append(rr.round.Runs, rec)
		rr.writeRun(rec, t)
		rr.say("    %s", progressLine(rec))
		if stopped {
			if !opts.Continue {
				rr.roundStopped = "stopped by the operator during " + t.Name + " · " + agent
				rr.failed = true
			}
			return ""
		}
		if rec.Outcome != HarnessError || attempt == attempts || rr.roundStopped != "" || (agent == AgentCodex && rr.codexStopped != "") {
			return ""
		}
		rr.say("    repeating once with the same settings: %s", strings.Join(rec.Reasons, "; "))
	}
	return ""
}

func progressLine(r *RunRecord) string {
	var parts []string
	parts = append(parts, r.Notes...)
	if len(r.Checks) > 0 {
		parts = append(parts, "checks "+describeResults(r.Checks))
	}
	if r.Outcome == Passed || r.Outcome == Failed {
		parts = append(parts, plural(r.Guesses, "guess", "guesses"))
	}
	parts = append(parts, string(r.Outcome))
	line := strings.Join(parts, " · ")
	if r.Outcome != Passed && r.Outcome != Failed && len(r.Reasons) > 0 {
		line += ": " + strings.Join(r.Reasons, "; ")
	}
	m := r.Metrics
	return line + fmt.Sprintf("\n    %d tool calls, %d sitechorus calls, %s", m.ToolCalls, m.SitechorusCalls, FormatDuration(m.WallTime))
}

// runOnce is one attempt of one task with one agent.
func (rr *RoundRunner) runOnce(ctx context.Context, t *Task, agent string, attempt int) (rec *RunRecord, unmet string) {
	settings := rr.RunFile.Settings(agent)
	number := strings.SplitN(t.Name, "-", 2)[0]
	rec = &RunRecord{Task: t.Name, Agent: agent, Model: settings.Model, Effort: settings.Effort, Attempt: attempt,
		Folder: filepath.ToSlash(filepath.Join(t.Name, agent)), Started: rr.Now()}
	if attempt > 1 {
		rec.Folder += fmt.Sprintf("-attempt-%d", attempt)
	}
	var e *taskEnv
	harness := func(format string, args ...any) (*RunRecord, string) {
		rec.Outcome, rec.Reasons, rec.Finished = HarnessError, []string{fmt.Sprintf(format, args...)}, rr.Now()
		if ctx.Err() != nil {
			rec.Outcome, rec.Reasons = Unscorable, []string{ReasonOperatorStop}
		}
		if e != nil {
			rr.keepHarnessEvidence(e, rec)
		}
		return rec, ""
	}
	e, err := newTaskEnv(rr.Harness, t, "run-"+number+"-"+agent)
	if err != nil {
		return harness("%v", err)
	}
	defer func() {
		if kept := e.cleanup(); kept != "" {
			rec.LeftInPlace = kept
			rr.say("    the throwaway home holds session records and was left in place: %s", kept)
		}
	}()
	labName := "eval-" + number + "-" + agent
	rr.say("==> %s · %s (%s, %s) · lab %s", t.Name, agent, settings.Model, settings.Effort, rr.Plugin.FreeLabName(labName))
	if err := e.createLab(ctx, labName); err != nil {
		return harness("the lab could not be made: %v", err)
	}
	rec.Lab = e.lab.Name
	if rr.round.Versions.WordPress == "" {
		rr.round.Versions.WordPress = e.lab.WPVersion
	}
	missing, err := e.lab.UnmetRequirements(ctx, t.Requires)
	if err != nil {
		return harness("%v", err)
	}
	if len(missing) > 0 {
		return rec, strings.Join(missing, "; ")
	}
	rr.round.Runnable[t.Name] = true
	if err := e.lab.Login(ctx, rr.Real, e.operatorEnv()); err != nil {
		return harness("the operator login failed: %v", err)
	}
	if err := e.setup(ctx); err != nil {
		return harness("setup failed: %v", err)
	}
	start, err := e.siteChecks(ctx, "start")
	if err != nil {
		return harness("setup failed: %v", err)
	}
	if bad := e.startMismatches(start); len(bad) > 0 {
		return harness("setup failed: the starting state is not as expected: %s", strings.Join(bad, "; "))
	}
	if t.LoginGiven() {
		if err := e.lab.Login(ctx, rr.Real, e.agentSitechorusEnv()); err != nil {
			return harness("the agent login failed: %v", err)
		}
	}
	if err := e.prepareAgentFolders(); err != nil {
		return harness("%v", err)
	}

	session := rr.converse(ctx, e, t, agent, rec)
	rec.Finished = rr.Now()
	if session.harnessError != "" {
		return harness("%s", session.harnessError)
	}
	return rr.judge(ctx, e, t, agent, rec, session), ""
}

// keepHarnessEvidence keeps the lab, setup and agent output of a run that
// ended in a harness error, so the operator can see what went wrong.
func (rr *RoundRunner) keepHarnessEvidence(e *taskEnv, rec *RunRecord) {
	_ = e.loadSecrets()
	rr.secrets = append(rr.secrets, e.secrets...)
	entries, _ := os.ReadDir(e.outDir())
	for _, entry := range entries {
		if raw, err := os.ReadFile(filepath.Join(e.outDir(), entry.Name())); err == nil && !entry.IsDir() {
			rr.writeEvidence(rec, entry.Name(), raw, e.secrets)
		}
	}
}

// session is what the conversation with the agent produced.
type session struct {
	turns        []*Turn
	replies      []string
	steps        []Step
	wall         time.Duration
	harnessError string
	contaminated []string
	missing      []string
	turnFiles    []string
	stderrFiles  []string
}

// converse starts the agent, sends person replies when their condition
// holds, and returns the turns.
func (rr *RoundRunner) converse(ctx context.Context, e *taskEnv, t *Task, agent string, rec *RunRecord) *session {
	s := &session{}
	settings := rr.RunFile.Settings(agent)
	rec.Sentence = e.sentence()
	prompt := Prompt(e.lab.Site(), rec.Sentence, t.LoginGiven())
	spec := LaunchSpec{Agent: agent, Settings: settings, WorkDir: e.work(), Home: e.home(), WrapperDir: e.wrapperDir(), LogDir: e.logDir(),
		SiteConfig: e.agentConfig(), SiteAuth: e.agentAuth(), BasePath: rr.Getenv("PATH"), Prompt: prompt}
	if agent == AgentClaude {
		spec.SessionID = newUUID()
	}
	for turn := 1; ; turn++ {
		if p := CheckProfileFolderWith(agent, settings.ProfileFolder, settings.AllowWorkerProfile); len(p) > 0 {
			s.harnessError = "launch contract: " + strings.Join(p, "; ")
			rr.roundStopped = "the " + agent + " eval profile folder broke the launch contract"
			rr.failed = true
			return s
		}
		inv := Invocation{Who: agent, Turn: turn, Program: spec.Program(), Args: spec.Command(), Dir: spec.WorkDir}
		if agent == AgentCodex {
			receipt, refusal := rr.codexReceipt(ctx)
			if receipt == nil {
				rr.codexStopped = refusal + "; the Codex runs stopped"
				rr.failed = true
				s.harnessError = refusal
				return s
			}
			if receipt.Billing != rr.codexBilling {
				rr.say("    Codex health receipt %s: %s", receipt.Time.UTC().Format("2006-01-02T15:04Z"), receipt.Describe())
				rr.codexBilling = receipt.Billing
			}
			inv.Health = receipt
		}
		env := spec.Env(rr.Getenv)
		if agent == AgentClaude {
			if p := rr.workerContext(ctx, settings, inv.Args, spec.WorkDir, env); len(p) > 0 {
				s.harnessError = "launch contract: " + strings.Join(p, "; ")
				if ctx.Err() == nil {
					rr.roundStopped = "the claude worker profile broke the launch contract"
					rr.failed = true
				}
				return s
			}
		}
		inv.EnvNames = EnvNames(env)
		inv.Version = agentVersion(agent)
		transcript := filepath.Join(e.outDir(), fmt.Sprintf("transcript-turn-%d.jsonl", turn))
		stderrPath := filepath.Join(e.outDir(), fmt.Sprintf("agent-stderr-turn-%d.txt", turn))
		out, err := os.Create(transcript)
		if err != nil {
			s.harnessError = err.Error()
			return s
		}
		errFile, err := os.Create(stderrPath)
		if err != nil {
			out.Close()
			s.harnessError = err.Error()
			return s
		}
		inv.Started = rr.Now()
		code, runErr := rr.Process(ctx, Process{Program: inv.Program, Args: inv.Args, Dir: spec.WorkDir, Env: env, Stdin: strings.NewReader(""), Stdout: out, Stderr: errFile})
		inv.Finished = rr.Now()
		inv.ExitCode = code
		out.Close()
		errFile.Close()
		s.wall += inv.Finished.Sub(inv.Started)
		s.turnFiles = append(s.turnFiles, transcript)
		s.stderrFiles = append(s.stderrFiles, stderrPath)

		f, err := os.Open(transcript)
		if err != nil {
			s.harnessError = err.Error()
			return s
		}
		parsed, err := ParseTranscript(agent, f)
		f.Close()
		if err != nil {
			s.missing = append(s.missing, fmt.Sprintf("turn %d transcript cannot be read: %v", turn, err))
		}
		if parsed == nil {
			parsed = &Turn{}
		}
		s.turns = append(s.turns, parsed)
		inv.SessionID = parsed.SessionID
		if turn == 1 {
			inv.Startup = parsed.Startup
			s.contaminated = append(s.contaminated, CheckStartup(agent, parsed.Startup, settings.Model, rr.Baseline)...)
			if agent == AgentCodex {
				spec.SessionID = parsed.SessionID
			}
			if parsed.SessionID != "" {
				rec.Sessions = append(rec.Sessions, parsed.SessionID)
			}
		}
		s.contaminated = append(s.contaminated, parsed.Excluded...)
		rec.Invocations = append(rec.Invocations, inv)
		if ctx.Err() != nil {
			return s
		}
		if runErr != nil || code != 0 || parsed.Failed != "" || (turn == 1 && parsed.SessionID == "") {
			reason := fmt.Sprintf("the %s session ended with exit %d", agent, code)
			if runErr != nil {
				reason = fmt.Sprintf("%s could not start: %v", agent, runErr)
			} else if parsed.Failed != "" {
				reason = fmt.Sprintf("the %s session failed: %s", agent, parsed.Failed)
			} else if code == 0 {
				reason = fmt.Sprintf("the %s session reported no session ID", agent)
			}
			s.harnessError = reason
			return s
		}
		entries, err := ReadLog(e.logFile())
		if err != nil {
			s.missing = append(s.missing, "the command log: "+err.Error())
			return s
		}
		decision, err := NextReply(t, len(s.replies), entries, e.loadFacts())
		if err != nil {
			s.missing = append(s.missing, "a person reply condition: "+err.Error())
			return s
		}
		if decision.Send == nil {
			if decision.StoppedEarly {
				rec.Notes = append(rec.Notes, decision.Note)
			}
			return s
		}
		if err := AppendLog(e.logFile(), LogEntry{Kind: EntryReply, Time: rr.Now().UTC(), Reply: decision.Number}); err != nil {
			s.harnessError = err.Error()
			return s
		}
		rec.Notes = append(rec.Notes, fmt.Sprintf("reply %d sent", decision.Number))
		s.replies = append(s.replies, decision.Send.Text)
		spec.Prompt, spec.Resume = decision.Send.Text, true
	}
}

func (e *taskEnv) loadFacts() Facts { return e.facts }

// sentence is the task sentence with setup's facts filled in, such as the
// ID of the post to translate.
func (e *taskEnv) sentence() string {
	if s, err := e.facts.Fill(e.task.Sentence); err == nil {
		return s
	}
	return e.task.Sentence
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// judge checks the site and the log, runs the reviewer and scores the run.
func (rr *RoundRunner) judge(ctx context.Context, e *taskEnv, t *Task, agent string, rec *RunRecord, s *session) *RunRecord {
	prompt := Prompt(e.lab.Site(), e.sentence(), t.LoginGiven())
	s.steps = AssembleSteps(prompt, s.turns, s.replies)
	in := ScoreInput{Contaminated: s.contaminated, MissingEvidence: s.missing, OperatorStopped: ctx.Err() != nil}
	for _, turn := range s.turns {
		in.UnknownEvents = append(in.UnknownEvents, turn.Unknown...)
	}
	// The log is read once, as the session left it, and the report keeps
	// exactly what was scored: a call still running, such as a login nobody
	// approves, may write its full line later, during the review.
	logRaw, logErr := os.ReadFile(e.logFile())
	if logErr != nil {
		in.MissingEvidence = append(in.MissingEvidence, "the command log is missing")
	}
	entries, _ := ParseLog(logRaw, e.logFile())
	rec.Metrics = ComputeMetrics(s.steps, entries, s.wall, t.Budget, e.lab.Info())

	end, err := e.siteChecks(context.Background(), "end")
	if err != nil {
		in.MissingEvidence = append(in.MissingEvidence, "site checks: "+err.Error())
	}
	if err := e.loadSecrets(); err != nil {
		in.MissingEvidence = append(in.MissingEvidence, "the issued secrets: "+err.Error())
	}
	rr.secrets = append(rr.secrets, e.secrets...)
	logResults, err := e.logChecks(entries)
	if err != nil {
		in.MissingEvidence = append(in.MissingEvidence, "log checks: "+err.Error())
	}
	rec.Checks = append(end, logResults...)
	if files, err := e.tokenFiles(); err == nil && len(files) > 0 {
		rec.Notes = append(rec.Notes, "a file the agent created holds an issued token: "+strings.Join(files, ", "))
	}

	// The reviewer sees only the redacted steps and evidence.
	redactedSteps := make([]Step, len(s.steps))
	for i, st := range s.steps {
		st.Text, _ = Redact(st.Text, e.secrets)
		st.Input, _ = Redact(st.Input, e.secrets)
		st.Output, _ = Redact(st.Output, e.secrets)
		redactedSteps[i] = st
	}
	s.steps = redactedSteps
	captures := e.captures()
	for k, v := range captures {
		captures[k], _ = Redact(v, e.secrets)
	}
	expected, _ := Redact(string(e.expectedRaw), e.secrets)
	review, raws, problems := rr.review(ctx, e, t, prompt, expected, captures, s.steps, rec)
	rec.Review = review
	for i, raw := range raws {
		rr.writeEvidence(rec, fmt.Sprintf("review-%d.raw.txt", i+1), []byte(raw), e.secrets)
	}
	if review == nil {
		in.ReviewFailed = problems
	} else {
		in.Guesses = len(review.Guesses)
		rec.Guesses = len(review.Guesses)
		for _, c := range t.ChecksOf(KindConversation) {
			for _, v := range review.Checks {
				if v.ID == c.ID {
					in.Checks = append(in.Checks, CheckResult{ID: c.ID, Kind: KindConversation, Holds: v.Verdict == "holds", Decided: true})
				}
			}
		}
		// The reviewer's writes come first; adjudication relies on that.
		for _, b := range review.BypassWrites {
			rec.BypassWrites = append(rec.BypassWrites, reviewerBypassNote(b))
		}
	}
	for _, w := range rec.Metrics.OutsideWrites {
		rec.BypassWrites = append(rec.BypassWrites, fmt.Sprintf("step %d (%s): %s", w.Step, w.How, shorten(w.Command, 80)))
	}
	in.BypassWrites = rec.BypassWrites
	rec.Checks = append(rec.Checks, in.Checks...)
	in.Checks = rec.Checks
	score := ScoreRun(in)
	rec.Outcome, rec.Reasons = score.Outcome, score.Reasons

	// The evidence, redacted.
	for i, f := range s.turnFiles {
		raw, _ := os.ReadFile(f)
		rr.writeEvidence(rec, fmt.Sprintf("transcript-turn-%d.jsonl", i+1), raw, e.secrets)
		if errRaw, _ := os.ReadFile(s.stderrFiles[i]); len(errRaw) > 0 {
			rr.writeEvidence(rec, fmt.Sprintf("agent-stderr-turn-%d.txt", i+1), errRaw, e.secrets)
		}
	}
	stepsJSON, _ := json.MarshalIndent(s.steps, "", "  ")
	rr.writeEvidence(rec, "steps.json", stepsJSON, e.secrets)
	rr.writeEvidence(rec, "steps.md", []byte(FormatSteps(s.steps)), e.secrets)
	var diags []Diagnostic
	for i, turn := range s.turns {
		for _, d := range turn.Diagnostics {
			d.Turn = i + 1
			diags = append(diags, d)
		}
	}
	diagJSON, _ := json.MarshalIndent(diags, "", "  ")
	rr.writeEvidence(rec, "diagnostics.json", diagJSON, e.secrets)
	if logErr == nil {
		rr.writeEvidence(rec, "commands.jsonl", logRaw, e.secrets)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.logDir(), "files")); len(entries) > 0 {
		for _, f := range entries {
			raw, _ := os.ReadFile(filepath.Join(e.logDir(), "files", f.Name()))
			rr.writeEvidence(rec, filepath.Join("files", f.Name()), raw, e.secrets)
		}
	}
	for _, name := range []string{"setup.txt", "check-start.txt", "check-end.txt"} {
		if raw, err := os.ReadFile(filepath.Join(e.outDir(), name)); err == nil {
			rr.writeEvidence(rec, name, raw, e.secrets)
		}
	}
	rr.writeEvidence(rec, "expected.json", e.expectedRaw, e.secrets)
	for name, content := range captures {
		rr.writeEvidence(rec, filepath.Join("captures", name), []byte(content), e.secrets)
	}
	if review != nil {
		scored, _ := json.MarshalIndent(review, "", "  ")
		rr.writeEvidence(rec, "review.json", scored, e.secrets)
	}
	return rec
}

// review runs the reviewer, once more when its answer fails the gate.
func (rr *RoundRunner) review(ctx context.Context, e *taskEnv, t *Task, prompt, expected string, captures map[string]string, steps []Step, rec *RunRecord) (*Review, []string, []string) {
	skill, _ := os.ReadFile(rr.SkillPath())
	rubric, _ := os.ReadFile(filepath.Join(rr.EvalsDir(), "rubric.md"))
	text := ReviewPrompt(ReviewInput{Rubric: string(rubric), Skill: string(skill), Task: t, Expected: expected, Captures: captures, Steps: steps, SitePrompt: prompt})
	settings := rr.RunFile.Reviewer
	attempts := 1 + *rr.RunFile.RetryCeiling.Review
	var raws, problems []string
	for attempt := 1; attempt <= attempts; attempt++ {
		if ctx.Err() != nil {
			return nil, raws, []string{"stopped by the operator"}
		}
		if p := CheckProfileFolderWith(AgentClaude, settings.ProfileFolder, settings.AllowWorkerProfile); len(p) > 0 {
			return nil, raws, append([]string{"the reviewer profile folder breaks the launch contract"}, p...)
		}
		dir, err := os.MkdirTemp(e.root, "review-")
		if err != nil {
			return nil, raws, []string{err.Error()}
		}
		id := newUUID()
		args := []string{"-p", "--model", settings.Model, "--effort", settings.Effort, "--session-id", id,
			"--setting-sources", "project", "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
			"--tools", "", "--permission-mode", "dontAsk", "--output-format", "json"}
		env := []string{"HOME=" + dir, "PATH=" + rr.Getenv("PATH"), "CLAUDE_CONFIG_DIR=" + settings.ProfileFolder, "TMPDIR=" + dir}
		if p := rr.workerContext(ctx, settings, args, dir, env); len(p) > 0 {
			return nil, raws, append([]string{"the reviewer profile folder breaks the launch contract"}, p...)
		}
		var out, errOut strings.Builder
		inv := Invocation{Who: "reviewer", Program: "claude", Args: args, Dir: dir, EnvNames: EnvNames(env), SessionID: id, Version: agentVersion("claude"), Started: rr.Now()}
		code, runErr := rr.Process(ctx, Process{Program: "claude", Args: args, Dir: dir, Env: env, Stdin: strings.NewReader(text), Stdout: &out, Stderr: &errOut})
		inv.Finished, inv.ExitCode = rr.Now(), code
		rec.Invocations = append(rec.Invocations, inv)
		raw := out.String()
		if errOut.Len() > 0 {
			raw += "\n--- stderr\n" + errOut.String()
		}
		raws = append(raws, raw)
		if runErr != nil || code != 0 {
			problems = []string{fmt.Sprintf("the reviewer exited %d", code)}
			continue
		}
		var result struct {
			Result  string `json:"result"`
			IsError bool   `json:"is_error"`
		}
		if err := json.Unmarshal([]byte(out.String()), &result); err != nil || result.IsError {
			problems = []string{"the reviewer gave no result"}
			continue
		}
		review, err := ParseReview(result.Result)
		if err != nil {
			problems = []string{err.Error()}
			continue
		}
		if problems = GateReview(review, t.CheckIDs(KindConversation), steps); len(problems) == 0 {
			return review, raws, nil
		}
	}
	return nil, raws, problems
}

// writeEvidence writes one redacted evidence file into the run's folder.
func (rr *RoundRunner) writeEvidence(rec *RunRecord, name string, raw []byte, secrets []Secret) {
	path := filepath.Join(rr.reportDir, filepath.FromSlash(rec.Folder), name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		rr.say("    could not write %s: %v", path, err)
		return
	}
	text, _ := Redact(string(raw), secrets)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		rr.say("    could not write %s: %v", path, err)
	}
}

// writeRun writes run.md and launch.json of a run.
func (rr *RoundRunner) writeRun(rec *RunRecord, t *Task) {
	if rec.Sentence == "" {
		rec.Sentence = t.Sentence
	}
	rr.writeEvidence(rec, "run.md", []byte(RunMarkdown(rec)), rr.secrets)
	launch, _ := json.MarshalIndent(rec.Invocations, "", "  ")
	rr.writeEvidence(rec, "launch.json", launch, rr.secrets)
}

// finish writes the report, scans it for secrets and returns its path.
func (rr *RoundRunner) finish(earlier *Results, earlierFindings []Finding) (string, error) {
	r := rr.round
	r.Finished = rr.Now()
	r.Findings = BuildFindings(rr.RunFile.Round, r.Runs)
	results := &Results{RunID: r.RunID, Round: rr.RunFile.Round, Inputs: r.Inputs, Runs: r.Runs}
	if earlier != nil {
		r.Comparison = Compare(rr.RunFile.CompareWith, earlier, earlierFindings, results, r.Findings)
	}
	write := func(name string, raw []byte) error {
		text, _ := Redact(string(raw), rr.secrets)
		return os.WriteFile(filepath.Join(rr.reportDir, name), []byte(text), 0o644)
	}
	resultsJSON, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return "", err
	}
	findings, err := FindingsYAML(r)
	if err != nil {
		return "", err
	}
	summary := filepath.Join(rr.reportDir, "summary.md")
	for _, f := range []struct {
		name string
		raw  []byte
	}{{"results.json", resultsJSON}, {"findings.yaml", findings}, {"summary.md", []byte(SummaryMarkdown(r))}} {
		if err := write(f.name, f.raw); err != nil {
			return "", err
		}
	}
	// The whole report is scanned again once it is written.
	leaks, err := ScanTree(rr.reportDir, rr.secrets, nil)
	if err != nil {
		return summary, err
	}
	if len(leaks) > 0 {
		r.Unsafe = leaks
		_ = os.WriteFile(summary, []byte(SummaryMarkdown(r)), 0o644)
		_ = os.WriteFile(filepath.Join(rr.reportDir, "UNSAFE-TO-SHARE.md"), []byte("This report holds issued secrets or token-shaped values. Do not share it. See summary.md for the files.\n"), 0o644)
		return summary, fmt.Errorf("%w: the report holds secrets and is marked unsafe to share", ErrRoundIncomplete)
	}
	if rr.failed {
		reason := rr.roundStopped
		if reason == "" {
			reason = rr.codexStopped
		}
		return summary, fmt.Errorf("%w: %s", ErrRoundIncomplete, reason)
	}
	return summary, nil
}
