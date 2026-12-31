package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// codeImportIncomplete marks a followed import that did not finish: it
// failed, the timeout passed, or Ctrl-C ended the waiting.
const codeImportIncomplete = "cli_import_incomplete"

// importJob is the import object POST /imports/polylang and
// GET /imports/{id} answer, bare like every other single resource.
type importJob struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Progress struct {
		Done  int `json:"done"`
		Total int `json:"total"`
	} `json:"progress"`
	Report       json.RawMessage `json:"report"`
	Verification struct {
		Problems []struct {
			Code     string          `json:"code"`
			Message  string          `json:"message"`
			NextStep *wpapi.NextStep `json:"next_step"`
		} `json:"problems"`
	} `json:"verification"`
	Error *struct {
		Step     string          `json:"step"`
		Code     string          `json:"code"`
		Message  string          `json:"message"`
		NextStep *wpapi.NextStep `json:"next_step"`
	} `json:"error"`
	NextStep *wpapi.NextStep `json:"next_step"`
}

// codeImportRunning is the site's refusal of an import, also of a dry run,
// while another one runs.
const codeImportRunning = "sitechorus_import_running"

// readImport reads the import object of an answer; nil when the answer is
// no import.
func readImport(body []byte) *importJob {
	var imp importJob
	if json.Unmarshal(body, &imp) != nil || imp.ID == "" || imp.Status == "" {
		return nil
	}
	return &imp
}

// finalImport reports whether an import ended: done, done with problems,
// or failed.
func finalImport(status string) bool {
	return status == "done" || status == "done_with_problems" || status == "failed"
}

func importCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:      "import",
		Short:    "Bring in languages and translations from another plugin",
		Long:     "Bring in the languages and translation links another multilingual plugin left on the site. Polylang is the one SiteChorus can import from.",
		Examples: []string{"sitechorus import polylang --dry-run", "sitechorus import polylang --wait"},
		Related:  []string{"sitechorus status"},
	}
	cmd.AddCommand(withIdempotencyKey(importPolylangCommand(d)))
	return cmd
}

func importPolylangCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "polylang [--wait] [--confirm]",
		Short: "Import languages and translation links from Polylang",
		Long: "Import Polylang's languages, the language of each post and term, and its translation links. The import changes many posts, so the command always shows the site's dry run first. " +
			"On a terminal it then asks; with --no-prompt, --json or without a terminal it needs --confirm and otherwise stops after the dry run with exit 1. --dry-run shows only the dry run.\n\n" +
			"The import runs on the site in the background. Without --wait the command prints its ID; with --wait it follows the import to the end and exits 0 when it is done, " +
			"also when the site's check found problems (it prints each problem with its next step), and 1 when it failed or the --timeout passed. Ctrl-C stops only the waiting. " +
			"A site without Polylang data answers that there is nothing to import.",
		Examples: []string{
			"sitechorus import polylang --dry-run",
			"sitechorus import polylang --wait",
			"sitechorus import polylang --confirm --wait --json",
		},
		Related:      []string{"sitechorus status", "sitechorus activity"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := importFlags(cmd)
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().Bool("wait", false, "Follow the import until it ends; exit 1 if it failed")
			addWaitFlags(cmd)
			addConfirmFlag(cmd, "Import without asking; needed when sitechorus cannot ask")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			rf, _ := importFlags(cmd)
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			req := wpapi.Request{Method: http.MethodPost, Route: "/imports/polylang", IdempotencyKey: key}
			preview := req
			preview.DryRun = true
			confirmed, _ := cmd.Flags().GetBool("confirm")
			resp, err := featureDo(ctx, client, featureImport, preview)
			// The import that is running may be the one an earlier call with
			// this key started. Only the real call says so, with its answer.
			var refused *wpapi.Error
			started := !f.DryRun() && confirmed && key != "" && errors.As(err, &refused) && refused.Code == codeImportRunning
			if err != nil && !started {
				return err
			}
			if f.DryRun() {
				return writeAnswer(f, client, resp, true, fieldsOf(resp.Body))
			}
			var shown bytes.Buffer
			if !started {
				summaryOr(resp.Body, fieldsOf(resp.Body))(&shown)
			}
			switch {
			case started:
			case confirmed:
				infof(f, "%s", bytes.TrimRight(shown.Bytes(), "\n"))
			case !f.CanPrompt():
				infof(f, "%s", bytes.TrimRight(shown.Bytes(), "\n"))
				dryRun, _ := wpapi.DecodeJSON(resp.Body)
				again := repeatCommand(cmd, nil, "wait", "timeout", "progress")
				return &wpapi.Error{
					Message: "Importing from Polylang needs --confirm when sitechorus cannot ask. Nothing was imported.",
					Exit:    rungrad.ExitUsage,
					Code:    wpapi.CodeConfirmationRequired,
					Details: map[string]any{"dry_run": dryRun},
					Next:    &wpapi.NextStep{Text: "Show the dry run to the person. If they agree, run the import.", CLI: again + " --confirm", CommandOnly: true},
				}
			default:
				tell(f, shown.String())
				if err := confirmDestructive(f, rungrad.ConfirmOptions{Action: "import", Target: "from Polylang"}); err != nil {
					return cancelled("Cancelled. Nothing was imported.")
				}
			}
			resp, err = client.Do(ctx, req)
			if err != nil {
				return featureError(ctx, client, featureImport, err)
			}
			imp := readImport(resp.Body)
			if imp == nil || checkOpaqueID(imp.ID, "import", "sitechorus activity") != nil {
				return unexpectedAnswer("import")
			}
			id := imp.ID
			if !rf.wait {
				return writeAnswer(f, client, resp, false, func(w io.Writer) {
					fmt.Fprintf(w, "Started import %s from Polylang.\n", id)
					fmt.Fprintf(w, "See how far it is with: sitechorus api get /imports/%s\n", id)
				})
			}
			return followImport(f, cmd, d, client, id, rf)
		},
	}
}

// importFlags reads --wait with its --timeout and --progress.
func importFlags(cmd *cobra.Command) (runFlags, error) {
	wait, _ := cmd.Flags().GetBool("wait")
	return readRunFlags(cmd, wait)
}

// followImport follows an import to its end with the shared wait loop and
// prints the last answer.
func followImport(f *rungrad.Factory, cmd *cobra.Command, d deps, client *wpapi.Client, id string, rf runFlags) error {
	ctx := cmd.Context()
	fl := follower{
		route: "/imports/" + id, kind: "import", id: id, timeout: rf.timeout, events: rf.events,
		read: func(body []byte) (pollState, error) {
			imp := readImport(body)
			if imp == nil {
				return pollState{}, unexpectedAnswer("import")
			}
			line := fmt.Sprintf("Importing from Polylang… %d of %d done", imp.Progress.Done, imp.Progress.Total)
			return pollState{State: imp.Status, Done: imp.Progress.Done, Total: imp.Progress.Total, Final: finalImport(imp.Status), Line: line}, nil
		},
	}
	resp, _, end, err := follow(f, ctx, d, client, fl)
	if err != nil {
		return featureError(ctx, client, featureImport, err)
	}
	var imp *importJob
	if resp != nil {
		imp = readImport(resp.Body)
		if err := writeAnswer(f, client, resp, false, func(w io.Writer) { renderImport(w, imp) }); err != nil {
			return err
		}
	}
	return importOutcome(id, end, rf.timeout, imp)
}

func renderImport(w io.Writer, imp *importJob) {
	if imp == nil {
		return
	}
	switch imp.Status {
	case "done":
		fmt.Fprintf(w, "Import %s from Polylang is done.\n", imp.ID)
	case "done_with_problems":
		problems := imp.Verification.Problems
		fmt.Fprintf(w, "Import %s from Polylang is done, and its check found %s:\n", imp.ID, counted(len(problems), "problem"))
		for _, p := range problems {
			fmt.Fprintf(w, "  - %s\n", p.Message)
			if p.NextStep != nil && p.NextStep.Text != "" {
				fmt.Fprintf(w, "    Next: %s\n", p.NextStep.Text)
			}
			if p.NextStep != nil && p.NextStep.CLI != "" {
				fmt.Fprintf(w, "    Run: %s\n", p.NextStep.CLI)
			}
		}
	case "failed":
		fmt.Fprintf(w, "Import %s from Polylang failed after %d of %d.\n", imp.ID, imp.Progress.Done, imp.Progress.Total)
	default:
		fmt.Fprintf(w, "Import %s from Polylang is %s: %d of %d done.\n", imp.ID, imp.Status, imp.Progress.Done, imp.Progress.Total)
	}
	if imp.Status != "failed" && imp.NextStep != nil && imp.NextStep.Text != "" {
		fmt.Fprintln(w, imp.NextStep.Text)
	}
}

// importOutcome turns how a followed import ended into the command's
// result: nothing when it is done, exit 1 otherwise.
func importOutcome(id string, end followEnd, timeout time.Duration, imp *importJob) error {
	status := ""
	if imp != nil {
		status = imp.Status
	}
	details := map[string]any{"import": id, "status": status}
	check := &wpapi.NextStep{Text: "See how far the import is.", CLI: "sitechorus api get /imports/" + id}
	switch {
	case end == followInterrupted:
		details["reason"] = "interrupted"
		return &wpapi.Error{Message: fmt.Sprintf("Stopped waiting. Import %s goes on.", id), Exit: rungrad.ExitUsage, Code: codeImportIncomplete, Details: details, Next: check}
	case end == followTimedOut:
		details["reason"] = "timeout"
		return &wpapi.Error{Message: fmt.Sprintf("Import %s has not finished after %s. It goes on.", id, readableDuration(timeout)), Exit: rungrad.ExitUsage, Code: codeImportIncomplete, Details: details, Next: check}
	case status == "failed":
		details["reason"] = "failed"
		e := &wpapi.Error{Message: fmt.Sprintf("Import %s failed.", id), Exit: rungrad.ExitUsage, Code: codeImportIncomplete, Details: details}
		if imp.Error != nil {
			if imp.Error.Message != "" {
				e.Message = imp.Error.Message
			}
			if imp.Error.Code != "" {
				e.Code = imp.Error.Code
			}
			if imp.Error.Step != "" {
				details["step"] = imp.Error.Step
			}
			e.Next = imp.Error.NextStep
		}
		if e.Next == nil && imp.NextStep != nil && imp.NextStep.Text != "" {
			e.Next = imp.NextStep
		}
		return e
	}
	return nil
}
