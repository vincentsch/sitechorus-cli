package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// humanOf decodes a plugin answer into T for a human renderer. An answer of
// another shape is shown as the plugin's pretty JSON instead.
func humanOf[T any](body []byte, render func(io.Writer, T)) func(io.Writer) {
	return func(w io.Writer) {
		var v T
		if err := json.Unmarshal(body, &v); err != nil {
			writeIndented(w, body)
			return
		}
		render(w, v)
	}
}

// readOne sends a read and prints the answer through render.
func readOne[T any](f *rungrad.Factory, cmd *cobra.Command, d deps, req wpapi.Request, render func(io.Writer, T)) error {
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	resp, err := client.Do(cmd.Context(), req)
	if err != nil {
		return err
	}
	return writeAnswer(f, client, resp, false, humanOf(resp.Body, render))
}

// readList reads one page of a list, or every page with --all, and prints
// the items through render.
func readList[T any](f *rungrad.Factory, cmd *cobra.Command, d deps, req wpapi.Request, render func(io.Writer, []T)) error {
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	return readListWith(f, cmd, client, req, render)
}

// readListWith is readList with a client the command already has.
func readListWith[T any](f *rungrad.Factory, cmd *cobra.Command, client *wpapi.Client, req wpapi.Request, render func(io.Writer, []T)) error {
	if all, _ := cmd.Flags().GetBool("all"); all {
		list, err := client.All(cmd.Context(), req)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(list)
		return writeList(f, client, list, humanOf(raw, func(w io.Writer, page listPage[T]) { render(w, page.Items) }))
	}
	resp, err := client.Do(cmd.Context(), req)
	if err != nil {
		return err
	}
	return writeAnswer(f, client, resp, false, humanOf(resp.Body, func(w io.Writer, page listPage[T]) { render(w, page.Items) }))
}

type listPage[T any] struct {
	Items []T `json:"items"`
	// NextStep is a list's next step, such as the strings list's before
	// its first scan; nil for most lists.
	NextStep *successStep `json:"next_step"`
}

// sendWrite sends a write, as the plugin's dry run under --dry-run, and
// prints the plugin's report through render. after adds lines on both
// paths, below the dry run's summary and below what render writes.
func sendWrite[T any](f *rungrad.Factory, cmd *cobra.Command, d deps, req wpapi.Request, render func(io.Writer, T), after ...func(io.Writer, T)) error {
	key, err := idempotencyKey(cmd)
	if err != nil {
		return err
	}
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return err
	}
	req.DryRun = f.DryRun()
	req.IdempotencyKey = key
	resp, err := client.Do(cmd.Context(), req)
	if err != nil {
		return err
	}
	human := humanOf(resp.Body, render)
	if req.DryRun {
		human = summaryOr(resp.Body, human)
	}
	return writeOwnWords(f, client, resp, req.DryRun, func(w io.Writer) {
		human(w)
		for _, more := range after {
			var v T
			if json.Unmarshal(resp.Body, &v) == nil {
				more(w, v)
			}
		}
	})
}

// addIdempotencyFlag gives a command that writes to a SiteChorus resource
// its --idempotency-key flag.
func addIdempotencyFlag(cmd *cobra.Command) {
	cmd.Flags().String("idempotency-key", "", "Key that makes a retried change apply only once (default: a new key)")
}

// withIdempotencyKey adds --idempotency-key to a remote write command.
func withIdempotencyKey(c *rungrad.Command) *rungrad.Command {
	configure := c.Configure
	c.Configure = func(cmd *cobra.Command) {
		if configure != nil {
			configure(cmd)
		}
		addIdempotencyFlag(cmd)
	}
	return c
}

// idempotencyKey reads --idempotency-key; "" lets the client make a new
// key for each write.
func idempotencyKey(cmd *cobra.Command) (string, error) {
	if cmd.Flags().Lookup("idempotency-key") == nil || !cmd.Flags().Changed("idempotency-key") {
		return "", nil
	}
	key, _ := cmd.Flags().GetString("idempotency-key")
	return key, wpapi.CheckIdempotencyKey(key)
}

// derivedKey is the key of write n (from 1) of a command that sends
// several writes: <key>:<n>. An empty key stays empty.
func derivedKey(key string, n int) (string, error) {
	if key == "" {
		return "", nil
	}
	derived := fmt.Sprintf("%s:%d", key, n)
	return derived, wpapi.CheckIdempotencyKey(derived)
}

// codeIdempotencyConflict is the site's refusal of a key that an earlier,
// different request used.
const codeIdempotencyConflict = "sitechorus_idempotency_conflict"

// mayBeGone reports whether the refusal of a dry run can mean that an
// earlier call with the same key removed what the command names. A dry run
// does not look at the key; only the real call with that key gets the
// earlier call's answer. Without a key of the caller's the refusal stands.
func mayBeGone(refusal error, key string) bool {
	var e *wpapi.Error
	return key != "" && errors.As(refusal, &e) && e.Status == http.StatusNotFound
}

// addConfirmFlag gives a destructive command its --confirm flag.
func addConfirmFlag(cmd *cobra.Command, usage string) {
	cmd.Flags().Bool("confirm", false, usage)
}

// requireConfirmation stops a destructive command that cannot ask and has
// no --confirm, before anything is sent. retry is the command to run with
// --confirm.
func requireConfirmation(f *rungrad.Factory, cmd *cobra.Command, what, retry string) error {
	confirmed, _ := cmd.Flags().GetBool("confirm")
	if f.DryRun() || confirmed || f.CanPrompt() {
		return nil
	}
	return confirmationRequired(
		fmt.Sprintf("%s needs --confirm when sitechorus cannot ask. Check first with `%s --dry-run`, then run `%s --confirm`.", what, retry, retry),
		"Show the person the dry run. If they agree, run it again with --confirm.", retry+" --dry-run")
}

// destructiveCall is a destructive write: the plugin's dry run first, then
// a question, then the real call.
type destructiveCall[T any] struct {
	req wpapi.Request
	// action and target make the question "About to <action> <target>.";
	// target reads the dry run's report.
	action string
	target func(T) string
	// listed, when set, follows the plugin's summary of the dry run and of
	// the real call: the items its sentences only count, one by one.
	listed func(io.Writer, T)
}

// preview is a destructive write's dry run for people: the plugin's
// summary under the dry-run heading, followed by listed, or the command's
// own renderer when the plugin sends no summary.
func (call destructiveCall[T]) preview(body []byte, render func(io.Writer, T)) func(io.Writer) {
	return call.inSiteWords(body, render, writeSummary)
}

// done is a destructive write's real call for people: the plugin's own
// summary of what was done, followed by listed, or the command's own
// renderer when the plugin sends no summary, as plugins before such
// summaries do.
func (call destructiveCall[T]) done(body []byte, render func(io.Writer, T)) func(io.Writer) {
	return call.inSiteWords(body, render, func(w io.Writer, lines []string) { writeSaid(w, lines) })
}

// inSiteWords prints the answer's summary through summary, then listed;
// an answer without a summary goes through the command's own renderer.
func (call destructiveCall[T]) inSiteWords(body []byte, render func(io.Writer, T), summary func(io.Writer, []string)) func(io.Writer) {
	lines := summaryOf(body)
	if len(lines) == 0 {
		return humanOf(body, render)
	}
	var listed T
	listable := call.listed != nil && json.Unmarshal(body, &listed) == nil
	return func(w io.Writer) {
		summary(w, lines)
		if listable {
			call.listed(w, listed)
		}
	}
}

// runDestructive previews a destructive write with the plugin's dry run,
// asks unless --confirm was given, and then sends the real call. Under
// --dry-run the dry run is the result. Otherwise the preview never reaches
// stdout: people see it on stderr above the question, and in machine mode
// stdout holds only the real call's report, as the site sent it. People
// see the real call's own summary (done). Call requireConfirmation first.
func runDestructive[T any](f *rungrad.Factory, cmd *cobra.Command, client *wpapi.Client, call destructiveCall[T], render func(io.Writer, T)) error {
	ctx := cmd.Context()
	key, err := idempotencyKey(cmd)
	if err != nil {
		return err
	}
	call.req.IdempotencyKey = key
	confirmed, _ := cmd.Flags().GetBool("confirm")
	preview := call.req
	preview.DryRun = true
	resp, err := client.Do(ctx, preview)
	if err != nil && (f.DryRun() || !confirmed || !mayBeGone(err, key)) {
		return err
	}
	if f.DryRun() {
		return writeOwnWords(f, client, resp, true, call.preview(resp.Body, render))
	}
	if !confirmed {
		// Only people at a terminal get here; requireConfirmation stopped
		// everyone else.
		var report bytes.Buffer
		call.preview(resp.Body, render)(&report)
		tell(f, report.String())
		var preview T
		_ = json.Unmarshal(resp.Body, &preview)
		if err := confirmDestructive(f, rungrad.ConfirmOptions{Action: call.action, Target: call.target(preview)}); err != nil {
			return cancelled("Cancelled. Nothing was changed.")
		}
	}
	resp, err = client.Do(ctx, call.req)
	if err != nil {
		return err
	}
	return writeAnswer(f, client, resp, false, call.done(resp.Body, render))
}

// plural counts things: "1 post", "3 posts".
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// joinAnd joins "3 posts" and "1 term" into "3 posts and 1 term".
func joinAnd(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	if len(kept) < 2 {
		return strings.Join(kept, "")
	}
	return strings.Join(kept[:len(kept)-1], ", ") + " and " + kept[len(kept)-1]
}

func orDash(s *string) string {
	if s == nil || *s == "" {
		return "-"
	}
	return *s
}

// withHint adds a hint to a plugin refusal with the given code, built from
// the refusal's details, when the plugin sent none.
func withHint(err error, code string, hint func(details map[string]any) string) error {
	var e *wpapi.Error
	if !errors.As(err, &e) || e.Code != code || e.Hint != "" {
		return err
	}
	details, _ := e.Details.(map[string]any)
	e.Hint = hint(details)
	return err
}
