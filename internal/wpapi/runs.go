package wpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// CodeRunIncomplete marks a followed run that did not finish cleanly:
// failed items, a cancel, a timeout or an interrupted wait.
const CodeRunIncomplete = "cli_run_incomplete"

// CodeConfirmationRequired marks a run that needs a confirmed estimate the
// CLI could not ask for.
const CodeConfirmationRequired = "cli_confirmation_required"

// RetryAfter reads a usable Retry-After header of an answer.
func RetryAfter(h http.Header, now time.Time) (time.Duration, bool) { return retryAfter(h, now) }

var (
	translationsRoute = regexp.MustCompile(`^/content/[^/]+/[^/]+/translations$`)
	syncRoute         = regexp.MustCompile(`^/content/[^/]+/[^/]+/sync$`)
	conflictsRoute    = regexp.MustCompile(`^/content/[^/]+/[^/]+/conflicts$`)
)

// RefusedRawRun explains why the raw api commands do not send a write that
// may start a translation run, or returns nil. Such a run may cost money,
// and only the named commands show its estimate and ask first. Dry runs,
// POST /jobs/estimate and the forms of these routes that start no run stay
// available. body is the JSON body; query and dryRun say whether the
// request is a dry run.
func RefusedRawRun(method, route string, query []Param, body []byte, dryRun bool) error {
	if !strings.EqualFold(method, http.MethodPost) {
		return nil
	}
	fields := map[string]any{}
	if len(bytes.TrimSpace(body)) > 0 {
		_ = json.Unmarshal(body, &fields)
	}
	if dryRun || effectiveDryRun(query, fields) {
		return nil
	}
	instead := ""
	switch r := normalRoute(route); {
	case r == "/jobs":
		instead = "`sitechorus translate` or `sitechorus jobs retry`"
	case translationsRoute.MatchString(r):
		if m, ok := fields["method"]; !ok || m == "copy" {
			return nil
		}
		instead = "`sitechorus translations add <id> --edition <edition> --source <source>`"
	case syncRoute.MatchString(r):
		if _, ok := fields["pending"]; ok {
			return nil
		}
		instead = "`sitechorus sync <id> --edition <edition> --update`"
	case conflictsRoute.MatchString(r):
		if fields["resolution"] != "take" {
			return nil
		}
		instead = "`sitechorus conflicts resolve <id> --edition <edition> --part <key> --take`"
	default:
		return nil
	}
	return &Error{
		Message: "This request may start a translation run, which can cost money, so sitechorus api does not send it. Use " + instead + " instead: it shows the estimate and asks first. A dry run (--dry-run) is allowed here.",
		Exit:    exitUsage,
		Code:    CodeRefusedRoute,
		Next:    &NextStep{Text: "Use " + strings.ReplaceAll(instead, "`", "") + " instead."},
	}
}

// effectiveDryRun reports whether the plugin treats a request as a dry run.
// WordPress reads JSON body parameters before the query string, so a
// dry_run in the body decides, and only a boolean true counts; otherwise
// the last dry_run in the query decides.
func effectiveDryRun(query []Param, body map[string]any) bool {
	if v, ok := body["dry_run"]; ok {
		return v == true
	}
	dry := false
	for _, p := range query {
		if p.Key == "dry_run" {
			dry = p.Value == "true" || p.Value == "1"
		}
	}
	return dry
}
