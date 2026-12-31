// Command agent-evals gives fresh coding agents real SiteChorus tasks on
// disposable lab sites and reports how they did. It is not part of the
// sitechorus binary or its releases.
//
//	agent-evals run --run <file> [--task <name>]... [--continue]
//	agent-evals verify [--task <name>]... [--record <file>]
//	agent-evals adjudicate --report <folder>
//
// Progress goes to stderr, one line per step; the path of what was written
// goes to stdout. See evals/run.example.yaml for the
// settings of a round.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/agentevals"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `Usage:
  agent-evals run --run <file> [--task <name>]... [--continue]
  agent-evals verify [--task <name>]... [--record <file>]
  agent-evals adjudicate --report <folder>
`

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 1
	}
	switch args[0] {
	case "record-call":
		// The logging wrapper on the agent's PATH: record-call <log dir>
		// <real sitechorus> <arguments>...
		if len(args) < 3 {
			fmt.Fprintln(stderr, "record-call needs the log folder and the sitechorus binary")
			return 1
		}
		return agentevals.RecordCall(args[1], args[2], args[3:], stdin, stdout, stderr, os.Getenv)
	case "run":
		return runRound(args[1:], stdout, stderr)
	case "verify":
		return verify(args[1:], stdout, stderr)
	case "adjudicate":
		return adjudicate(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
	return 1
}

type names []string

func (n *names) String() string     { return strings.Join(*n, ",") }
func (n *names) Set(v string) error { *n = append(*n, v); return nil }

func runRound(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	runFile := fs.String("run", "", "the run file that names every setting of the round")
	var tasks names
	fs.Var(&tasks, "task", "a task to run, by name or number (repeatable); default: the run file's tasks")
	cont := fs.Bool("continue", false, "after the operator stops a run with Ctrl-C, go on with the next one")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *runFile == "" {
		fmt.Fprintln(stderr, "Give the run file with --run. The harness has no default settings.")
		return 1
	}
	rf, err := agentevals.LoadRunFile(*runFile)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	h, cleanup, err := newHarness(stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer cleanup()
	baseline, err := agentevals.LoadLaunchBaseline(filepath.Join(h.EvalsDir(), "launch-baseline.yaml"))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	rr := &agentevals.RoundRunner{Harness: h, RunFile: rf, Health: agentevals.VroniHealth, Process: agentevals.ExecProcess,
		CodexSandbox: agentevals.ProbeCodexSandbox,
		Baseline:     baseline, Interrupt: interrupter(signals)}
	summary, err := rr.Run(context.Background(), agentevals.RoundOptions{Tasks: tasks, Continue: *cont})
	if summary != "" {
		fmt.Fprintf(stdout, "Report: %s\n", relative(h.Repo, summary))
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func verify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var tasks names
	fs.Var(&tasks, "task", "a task to verify, by name or number (repeatable); default: all")
	record := fs.String("record", "", "where to keep the verify record (default evals/reports/verified.json)")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	h, cleanup, err := newHarness(stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer cleanup()
	suite, err := agentevals.LoadSuite(filepath.Join(h.EvalsDir(), "tasks"))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	chosen, err := agentevals.SelectTasks(suite, tasks)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	path := *record
	if path == "" {
		path = agentevals.VerifiedRecordPath(filepath.Join(h.Repo, "evals", "reports"))
	}
	if err := h.BuildSitechorus(context.Background()); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	ctx, interrupted, release := interrupter(signals)(context.Background())
	defer release()
	ok, err := h.Verify(ctx, chosen, path, interrupted)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Verify record: %s\n", relative(h.Repo, path))
	if !ok {
		return 1
	}
	return 0
}

// adjudicate applies a report's adjudication.yaml, recorded at triage.
func adjudicate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("adjudicate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	report := fs.String("report", "", "the round's report folder, which holds adjudication.yaml")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *report == "" {
		fmt.Fprintln(stderr, "Give the round's report folder with --report.")
		return 1
	}
	repo, err := findRepo()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	folder := *report
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(repo, folder)
	}
	n, err := agentevals.AdjudicateReport(folder, repo)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	runs := "runs"
	if n == 1 {
		runs = "run"
	}
	fmt.Fprintf(stdout, "Adjudicated %d %s. Report: %s\n", n, runs, relative(repo, filepath.Join(folder, "summary.md")))
	return 0
}

// interrupter gives each run a context that Ctrl-C cancels.
func interrupter(signals <-chan os.Signal) func(context.Context) (context.Context, func() bool, func()) {
	return func(parent context.Context) (context.Context, func() bool, func()) {
		ctx, cancel := context.WithCancel(parent)
		var hit atomic.Bool
		go func() {
			select {
			case <-signals:
				hit.Store(true)
				cancel()
			case <-ctx.Done():
			}
		}()
		return ctx, hit.Load, cancel
	}
}

func newHarness(stderr io.Writer) (*agentevals.Harness, func(), error) {
	repo, err := findRepo()
	if err != nil {
		return nil, nil, err
	}
	plugin, err := agentevals.FindPlugin(repo)
	if err != nil {
		return nil, nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	tmp, err := os.MkdirTemp("", "sitechorus-agent-evals-")
	if err != nil {
		return nil, nil, err
	}
	h := &agentevals.Harness{Repo: repo, Plugin: plugin, Self: self, Stderr: stderr, Getenv: os.Getenv, Now: time.Now,
		KeepLab: os.Getenv("KEEP_LAB") == "1", TempRoot: tmp}
	cleanup := func() {
		// Per-run folders that hold session records stay; everything else
		// the harness made goes.
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			p := filepath.Join(tmp, e.Name())
			if e.Name() == "build" {
				_ = os.RemoveAll(p)
				continue
			}
			_ = os.Remove(p)
		}
		_ = os.Remove(tmp)
	}
	return h, cleanup, nil
}

// findRepo walks up from the working folder to this repository's go.mod.
func findRepo() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(raw), "module github.com/vincentsch/sitechorus-cli\n") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run agent-evals inside the sitechorus-cli repository")
		}
		dir = parent
	}
}

func relative(base, path string) string {
	if rel, err := filepath.Rel(base, path); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return path
}
