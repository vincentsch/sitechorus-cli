package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"time"

	rungrad "github.com/vincentsch/rungrad"
	"golang.org/x/term"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// pollInterval is the wait between two reads of a status route, unless the
// site asks for a longer one with Retry-After.
const pollInterval = 2 * time.Second

// pollState is what one read of a status route says.
type pollState struct {
	State string
	Done  int
	Total int
	Final bool
	// Line is the progress line for people, such as "Translating 48 pages
	// into French… 12 of 48 done".
	Line string
	// Paused is the site's sentence about a pause, such as a run whose
	// source cannot translate right now, and NextTry when it tries again
	// (RFC 3339); both are empty while nothing is paused.
	Paused, NextTry string
}

// pausedPoll is the longest wait between two reads while something is
// paused: it is read less often then, but at least once a minute.
const pausedPoll = time.Minute

// follower follows something that runs on the site, such as a translation
// run or an import, by reading its status route until the state is final.
type follower struct {
	route string
	// kind and id name it in the progress events: {"event": "progress",
	// "<kind>": "<id>", ...}.
	kind, id string
	read     func(body []byte) (pollState, error)
	timeout  time.Duration
	// events writes NDJSON progress events instead of the progress line.
	events bool
}

// followEnd is how following ended.
type followEnd int

const (
	followFinished followEnd = iota
	followTimedOut
	followInterrupted
)

// pause waits between two polls, or returns early when ctx ends.
func (d deps) pause(ctx context.Context, wait time.Duration) error {
	if d.sleep != nil {
		return d.sleep(ctx, wait)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// interruptible ends the context on Ctrl-C, so waiting stops without
// stopping the process before it can say so.
func (d deps) interruptible(ctx context.Context) (context.Context, context.CancelFunc) {
	if d.interrupt != nil {
		return d.interrupt(ctx)
	}
	return signal.NotifyContext(ctx, os.Interrupt)
}

func (d deps) stderrTerminal(w io.Writer) bool {
	if d.terminal != nil {
		return d.terminal(w)
	}
	file, ok := w.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

// follow reads fl's status route every two seconds, or longer when the
// site sends Retry-After, until the state is final, the timeout passes or
// Ctrl-C stops the waiting. It never sends anything that would change
// what it follows. It returns the last answer and state it read.
func follow(f *rungrad.Factory, ctx context.Context, d deps, client *wpapi.Client, fl follower) (*wpapi.Response, pollState, followEnd, error) {
	ctx, stop := d.interruptible(ctx)
	defer stop()
	progress := newProgressOut(f, d, fl)
	defer progress.end()
	deadline := d.clock().Add(fl.timeout)
	var last *wpapi.Response
	var state pollState
	for {
		resp, err := client.Do(ctx, wpapi.Request{Method: http.MethodGet, Route: fl.route})
		if err != nil {
			if ctx.Err() != nil {
				return last, state, followInterrupted, nil
			}
			return last, state, followFinished, err
		}
		next, err := fl.read(resp.Body)
		if err != nil {
			return last, state, followFinished, err
		}
		last, state = resp, next
		progress.show(state)
		if state.Final {
			return last, state, followFinished, nil
		}
		now := d.clock()
		if !now.Before(deadline) {
			return last, state, followTimedOut, nil
		}
		wait := pollInterval
		if state.Paused != "" {
			wait = pausedWait(state.NextTry, now)
		}
		if after, ok := wpapi.RetryAfter(resp.Header, now); ok && after > wait {
			wait = after
		}
		wait = min(wait, deadline.Sub(now))
		if err := d.pause(ctx, wait); err != nil || ctx.Err() != nil {
			return last, state, followInterrupted, nil
		}
	}
}

// pausedWait is how long to wait before the next read of something
// paused: until its next try, but at least the usual two seconds and at
// most a minute.
func pausedWait(nextTry string, now time.Time) time.Duration {
	at, err := time.Parse(time.RFC3339, nextTry)
	if err != nil {
		return pausedPoll
	}
	return min(max(at.Sub(now), pollInterval), pausedPoll)
}

// progressOut shows progress on stderr: NDJSON events for programs with
// --progress, otherwise one line for people that rewrites itself on a
// terminal and is printed once per change elsewhere. A pause is told once
// for each next try, on a line of its own. Machine output and --quiet
// show only the events.
type progressOut struct {
	f        *rungrad.Factory
	fl       follower
	people   bool
	terminal bool
	ansi     bool
	last     *pollState
	width    int
	// nextTry is the next try of the pause told last.
	nextTry string
}

func newProgressOut(f *rungrad.Factory, d deps, fl follower) *progressOut {
	flags := f.Flags
	quiet := flags != nil && flags.Quiet
	return &progressOut{
		f: f, fl: fl,
		people:   !fl.events && !machineOutput(f) && !quiet,
		terminal: d.stderrTerminal(f.Stderr),
		ansi:     flags == nil || !flags.NoANSI,
	}
}

func (p *progressOut) show(s pollState) {
	p.pause(s)
	if p.last != nil && p.last.State == s.State && p.last.Done == s.Done && p.last.Total == s.Total && p.last.Line == s.Line {
		return
	}
	moved := p.last == nil || p.last.State != s.State || p.last.Done != s.Done || p.last.Total != s.Total
	p.last = &s
	switch {
	case p.fl.events:
		if moved {
			p.event(map[string]any{"event": "progress", "status": s.State, "done": s.Done, "total": s.Total})
		}
	case !p.people:
	case s.Line == "":
		// The result says it itself, such as the SEO check's last
		// sentence, so the progress line stays as it was.
	case p.terminal:
		p.width = rewriteLine(p.f, s.Line, p.width, p.ansi)
	default:
		tell(p.f, cleanLine(s.Line)+"\n")
	}
}

// pause tells a pause once for each next try: an event for programs, the
// site's sentence on a line of its own for people.
func (p *progressOut) pause(s pollState) {
	if s.Paused == "" || s.NextTry == p.nextTry {
		return
	}
	p.nextTry = s.NextTry
	switch {
	case p.fl.events:
		p.event(map[string]any{"event": "paused", "next_try_at": s.NextTry, "sentence": s.Paused})
	case !p.people:
	case p.terminal && p.width > 0:
		rewriteLine(p.f, s.Paused, p.width, p.ansi)
		tell(p.f, "\n")
		// The progress line is printed again on the next line.
		p.last, p.width = nil, 0
	default:
		tell(p.f, cleanLine(s.Paused)+"\n")
	}
}

// event writes one NDJSON event that names what is followed: the run's
// ID ("job": "<id>"), or the kind alone for what has no ID ("of":
// "seo_check").
func (p *progressOut) event(fields map[string]any) {
	if p.fl.id != "" {
		fields[p.fl.kind] = p.fl.id
	} else {
		fields["of"] = p.fl.kind
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(fields)
	tellEvent(p.f, buf.Bytes())
}

// end finishes the rewritten line, so what follows starts on its own line.
func (p *progressOut) end() {
	if p.people && p.terminal && p.last != nil {
		tell(p.f, "\n")
	}
}

// finalRun reports whether a run is in a final state.
func finalRun(status string) bool {
	return status == "done" || status == "cancelled" || status == "failed"
}

// followRun follows a translation run to its end and prints the final run:
// the job unchanged in machine mode, a summary for people. It exits 1 with
// cli_run_incomplete when items failed, the run was stopped or failed, the
// timeout passed, or Ctrl-C ended the waiting; the run itself goes on.
func followRun(f *rungrad.Factory, ctx context.Context, d deps, client *wpapi.Client, view runView, id string, rf runFlags) error {
	fl := follower{
		route: jobRoute(id), kind: "job", id: id, timeout: rf.timeout, events: rf.events,
		read: func(body []byte) (pollState, error) {
			var job runJob
			if err := json.Unmarshal(body, &job); err != nil || job.Status == "" {
				return pollState{}, unexpectedAnswer("run")
			}
			line := fmt.Sprintf("%s… %d of %d done", capitalize(view.progressing(&job)), job.Progress.Done, job.Progress.Total)
			if job.Title != "" {
				line = fmt.Sprintf("%s… %d of %d done", job.Title, job.Progress.Done, job.Progress.Total)
			}
			final := finalRun(job.Status) || job.Status == "estimated"
			state := pollState{State: job.Status, Done: job.Progress.Done, Total: job.Progress.Total, Final: final, Line: line}
			if job.Paused != nil && !final {
				state.Paused, state.NextTry = job.Paused.Sentence, job.Paused.NextTryAt
			}
			return state, nil
		},
	}
	resp, _, end, err := follow(f, ctx, d, client, fl)
	if err != nil {
		return featureError(ctx, client, featureJobs, err)
	}
	var job runJob
	if resp != nil {
		_ = json.Unmarshal(resp.Body, &job)
		if err := writeAnswer(f, client, resp, false, func(w io.Writer) { renderRunResult(w, view, &job) }); err != nil {
			return err
		}
	}
	return runOutcome(id, end, rf.timeout, &job)
}

// runOutcome turns how a followed run ended into the command's result.
func runOutcome(id string, end followEnd, timeout time.Duration, job *runJob) error {
	incomplete := func(message, reason string, next *wpapi.NextStep) error {
		details := map[string]any{"job": id, "reason": reason, "status": job.Status, "done": job.Progress.Done, "total": job.Progress.Total}
		return &wpapi.Error{Message: message, Exit: rungrad.ExitUsage, Code: wpapi.CodeRunIncomplete, Details: details, Next: next}
	}
	wait := &wpapi.NextStep{Text: "Follow the run again.", CLI: "sitechorus jobs wait " + id}
	// A run that finished with failed items is done; its progress, counts
	// and summary say that items failed.
	failed := job.failedItems()
	retry := &wpapi.NextStep{Text: "Start a new run for exactly the failed items.", CLI: "sitechorus jobs retry " + id}
	switch {
	case job.Status == "estimated":
		return incomplete(fmt.Sprintf("%s is an estimate that was never started, so there is nothing to wait for.", id), "not_started",
			&wpapi.NextStep{Text: "Start it with the command that made the estimate, adding --confirm-estimate " + id + " --yes."})
	case end == followInterrupted:
		return incomplete(fmt.Sprintf("Stopped waiting. Run %s goes on; nothing was cancelled.", id), "interrupted", wait)
	case end == followTimedOut:
		message := fmt.Sprintf("Run %s has not finished after %s. It goes on; nothing was cancelled.", id, readableDuration(timeout))
		if job.Paused != nil && job.Paused.Sentence != "" {
			message += " " + job.Paused.Sentence
		}
		return incomplete(message, "timeout", wait)
	case job.Status == "cancelled":
		return incomplete(fmt.Sprintf("Run %s was stopped before it finished. Pages already done stay.", id), "cancelled",
			&wpapi.NextStep{Text: "See which items were stopped.", CLI: "sitechorus jobs show " + id})
	case failed > 0 && job.Summary != "":
		return incomplete(fmt.Sprintf("Run %s ended with failed items: %s", id, job.Summary), "failed_items", job.retryStep(retry))
	case failed > 0:
		return incomplete(fmt.Sprintf("Run %s ended with %s.", id, counted(failed, "failed item")), "failed_items", job.retryStep(retry))
	case job.Status == "failed":
		return incomplete(fmt.Sprintf("Run %s failed.", id), "failed", &wpapi.NextStep{Text: "See what went wrong.", CLI: "sitechorus jobs show " + id})
	}
	return nil
}

// retryStep is the next step of a run with failed items: retry, unless
// they failed because the provider's plan is used up, when a retry waits
// until the plan has characters again.
func (j *runJob) retryStep(retry *wpapi.NextStep) *wpapi.NextStep {
	if step := j.planUsedUpStep(); step != nil {
		return step
	}
	return retry
}

// readableDuration is "30 minutes" or "1h30m0s".
func readableDuration(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return counted(int(d/time.Hour), "hour")
	case d%time.Minute == 0:
		return counted(int(d/time.Minute), "minute")
	case d%time.Second == 0:
		return counted(int(d/time.Second), "second")
	}
	return d.String()
}
