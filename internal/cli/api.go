package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

var machineModes = []string{rungrad.OutputModeHuman, rungrad.OutputModeJSON, rungrad.OutputModeJQ, rungrad.OutputModeTemplate}

func apiCommand(d deps) *rungrad.Command {
	api := &rungrad.Command{
		Use:   "api",
		Short: "Call the SiteChorus API directly",
		Long: "Send a request straight to the site's SiteChorus API (sitechorus/v1) and print the answer.\n\n" +
			"Paths are relative to the API, such as /editions or /editions/de. Full addresses, .. segments and other WordPress APIs are refused. " +
			"The commands for logging in and creating tokens are not reachable here: use sitechorus login, sitechorus logout and sitechorus auth token create. " +
			"Writes that may start a paid translation run (POST /jobs, translating with a source, sync updates and taking a fresh translation of a part) are refused unless they are dry runs: use sitechorus translate, jobs retry, translations add --source, sync --update and conflicts resolve --take, which show the estimate and ask first.",
		Examples: []string{"sitechorus api get /editions", "sitechorus api schema --jq '.paths | keys'"},
		Related:  []string{"sitechorus api get", "sitechorus api schema"},
	}
	api.AddCommand(
		apiMethodCommand(d, "GET"),
		apiMethodCommand(d, "POST"),
		apiMethodCommand(d, "PATCH"),
		apiMethodCommand(d, "PUT"),
		apiMethodCommand(d, "DELETE"),
		apiSchemaCommand(d),
	)
	return api
}

type methodHelp struct {
	short    string
	examples []string
	related  []string
}

var methodHelps = map[string]methodHelp{
	"GET": {
		short: "Read from the SiteChorus API",
		examples: []string{
			"sitechorus api get /editions",
			"sitechorus api get /editions --all --json",
			"sitechorus api get /editions/de --jq .name",
		},
		related: []string{"sitechorus api post", "sitechorus api schema"},
	},
	"POST": {
		short: "Send a POST request to the SiteChorus API",
		examples: []string{
			"sitechorus api post /editions --field id=fr --field language=fr --field locale=fr_FR --field name=French --dry-run",
			"sitechorus api post /editions --body @edition.json",
		},
		related: []string{"sitechorus api get", "sitechorus api patch"},
	},
	"PATCH": {
		short:    "Send a PATCH request to the SiteChorus API",
		examples: []string{"sitechorus api patch /editions/fr --field name=Français --dry-run"},
		related:  []string{"sitechorus api get", "sitechorus api put"},
	},
	"PUT": {
		short:    "Send a PUT request to the SiteChorus API",
		examples: []string{"sitechorus api put /editions/fr/market --body @market.json --dry-run"},
		related:  []string{"sitechorus api get", "sitechorus api patch"},
	},
	"DELETE": {
		short:    "Send a DELETE request to the SiteChorus API",
		examples: []string{"sitechorus api delete /editions/fr --field reassign_to=en --dry-run"},
		related:  []string{"sitechorus api get", "sitechorus api post"},
	},
}

func apiMethodCommand(d deps, method string) *rungrad.Command {
	help := methodHelps[method]
	write := wpapi.IsWrite(method)
	bodyMethod := method == "POST" || method == "PATCH" || method == "PUT"
	long := help.short + "."
	switch {
	case !write:
		long += "\n\nEach --field becomes a query parameter. Lists answer with {\"items\": [...], \"next_cursor\": ...}; --all reads every page and joins the items."
	case bodyMethod:
		long += "\n\nEach --field key=value sets a text field in the JSON body; use key:=value for JSON values such as numbers, true or objects. " +
			"--body gives the whole JSON body (text, @file, or - for standard input); fields are added to it."
		if method == "PATCH" {
			long += "\n\nA source's key never goes on the command line: for /sources/<id>, api_key is refused in --field, in the text of --body and in the path's query, before anything is sent. " +
				"Use sitechorus sources set <id> --secret api_key, or a body from a file or standard input."
		}
	default:
		long += "\n\nEach --field becomes a query parameter."
	}
	if write {
		long += "\n\nWith --dry-run the site reports what would happen and changes nothing. " +
			"Every change carries an idempotency key, so a retried request is only applied once."
	}
	return &rungrad.Command{
		Use:          strings.ToLower(method) + " <path>",
		Short:        help.short,
		Long:         long,
		Examples:     help.examples,
		Related:      help.related,
		OutputModes:  machineModes,
		Mutates:      write,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			_, err := parseRawRequest(cmd, method, args[0])
			return err
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().StringArrayP("field", "f", nil, "A field as key=value, or key:=JSON for a typed body value (repeatable)")
			if bodyMethod {
				cmd.Flags().String("body", "", "The JSON body: JSON text, @file, or - to read standard input")
			}
			if write {
				addIdempotencyFlag(cmd)
			}
			if !write {
				addPagingFlags(cmd)
			}
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			req, err := parseRawRequest(cmd, method, args[0])
			if err != nil {
				return err
			}
			if bodyMethod {
				if req.Body, err = rawBody(cmd, f.Stdin, req.Body); err != nil {
					return err
				}
				f.RegisterSecret(sourceKeyIn(req))
			}
			req.DryRun = write && f.DryRun()
			if err := wpapi.RefusedRawRun(method, req.Route, req.Query, req.Body, req.DryRun); err != nil {
				return err
			}
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			if all, _ := cmd.Flags().GetBool("all"); all {
				list, err := client.All(cmd.Context(), req)
				if err != nil {
					return err
				}
				return writeList(f, client, list, nil)
			}
			resp, err := client.Do(cmd.Context(), req)
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, req.DryRun, nil)
		},
	}
}

func apiSchemaCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:          "schema",
		Short:        "Print the site's OpenAPI description",
		Long:         "Print the OpenAPI 3.1 description the site serves at /openapi.json. It lists every route, its fields, the scope it needs and its error codes.",
		Examples:     []string{"sitechorus api schema --json", "sitechorus api schema --jq '.paths | keys'"},
		Related:      []string{"sitechorus api get"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, _, err := siteClient(f, cmd, d)
			if err != nil {
				return err
			}
			resp, err := client.Do(cmd.Context(), wpapi.Request{Method: "GET", Route: "/openapi.json"})
			if err != nil {
				return err
			}
			return writeAnswer(f, client, resp, false, nil)
		},
	}
}

// parseRawRequest checks a raw request before anything is sent: the path
// stays inside the SiteChorus API, login routes and a source's key on the
// command line are refused, and the fields and paging flags are valid. The
// body is read later, in Run.
func parseRawRequest(cmd *cobra.Command, method, path string) (wpapi.Request, error) {
	route, query, err := wpapi.ParseRoute(path)
	if err != nil {
		return wpapi.Request{}, err
	}
	if err := wpapi.RefusedRawWrite(method, route); err != nil {
		return wpapi.Request{}, err
	}
	req := wpapi.Request{Method: method, Route: route, Query: query}
	fields, _ := cmd.Flags().GetStringArray("field")
	bodyMethod := cmd.Flags().Lookup("body") != nil
	if id, ok := changedSource(req); ok && typedAPIKey(cmd, req.Query, fields) {
		return wpapi.Request{}, keyOnCommandLine(id)
	}
	body := map[string]any{}
	for _, raw := range fields {
		key, value, typed, err := parseField(raw)
		if err != nil {
			return wpapi.Request{}, err
		}
		if !bodyMethod {
			if err := wpapi.CheckQueryKey(key); err != nil {
				return wpapi.Request{}, err
			}
			req.Query = append(req.Query, wpapi.Param{Key: key, Value: value})
			continue
		}
		if _, dup := body[key]; dup {
			return wpapi.Request{}, usageError(fmt.Sprintf("The field %s is given more than once.", key))
		}
		if !typed {
			body[key] = value
			continue
		}
		v, err := decodeValue([]byte(value))
		if err != nil {
			return wpapi.Request{}, usageError(fmt.Sprintf("The value of %s is not valid JSON. Use key=value for text.", key))
		}
		body[key] = v
	}
	if bodyMethod && len(body) > 0 {
		req.Body, _ = json.Marshal(body)
	}
	if req.Query, err = pagingQuery(cmd, req.Query); err != nil {
		return wpapi.Request{}, err
	}
	if req.IdempotencyKey, err = idempotencyKey(cmd); err != nil {
		return wpapi.Request{}, err
	}
	return req, nil
}

// changedSource is the source whose settings a raw request changes: PATCH
// /sources/<id>, the one route that takes a source's key.
func changedSource(req wpapi.Request) (string, bool) {
	route, id, ok := strings.Cut(strings.TrimPrefix(req.Route, "/"), "/")
	return id, ok && req.Method == "PATCH" && strings.EqualFold(route, "sources") && id != "" && !strings.Contains(id, "/")
}

// typedAPIKey reports whether the command line itself names api_key, with
// any value: in the path's query, in --field or in the text of --body. A
// body from a file or from standard input is where a key belongs.
func typedAPIKey(cmd *cobra.Command, query []wpapi.Param, fields []string) bool {
	for _, param := range query {
		if isAPIKey(param.Key) {
			return true
		}
	}
	for _, raw := range fields {
		if key, _, _, err := parseField(raw); err == nil && isAPIKey(key) {
			return true
		}
	}
	spec, _ := cmd.Flags().GetString("body")
	if spec == "-" || strings.HasPrefix(spec, "@") {
		return false
	}
	_, found := apiKeyOf([]byte(spec))
	return found
}

// apiKeyOf is the value of a JSON object's own api_key.
func apiKeyOf(body []byte) (any, bool) {
	value, err := decodeValue(body)
	if err != nil {
		return nil, false
	}
	object, _ := value.(map[string]any)
	for field, v := range object {
		if isAPIKey(field) {
			return v, true
		}
	}
	return nil, false
}

// sourceKeyIn is the key that a raw request's body, read from a file or
// from standard input, sets for a source; "" when there is none.
func sourceKeyIn(req wpapi.Request) string {
	if _, ok := changedSource(req); !ok {
		return ""
	}
	value, _ := apiKeyOf(req.Body)
	key, _ := value.(string)
	return strings.TrimSpace(key)
}

// addPagingFlags gives a list command --limit, --cursor and --all.
func addPagingFlags(cmd *cobra.Command) {
	cmd.Flags().Int("limit", 0, "Items per page, at most 200")
	cmd.Flags().String("cursor", "", "Start after this next_cursor of an earlier page")
	cmd.Flags().Bool("all", false, "Read every page and join the items")
}

// pagingQuery adds --limit and --cursor to a list request's query.
func pagingQuery(cmd *cobra.Command, query []wpapi.Param) ([]wpapi.Param, error) {
	if cmd.Flags().Changed("limit") {
		limit, _ := cmd.Flags().GetInt("limit")
		if err := wpapi.CheckLimit(limit); err != nil {
			return nil, err
		}
		query = wpapi.SetParam(query, "limit", fmt.Sprint(limit))
	}
	if cursor, _ := cmd.Flags().GetString("cursor"); cursor != "" {
		query = wpapi.SetParam(query, "cursor", cursor)
	}
	return query, nil
}

// parseField reads key=value (text) or key:=value (JSON).
func parseField(raw string) (key, value string, typed bool, err error) {
	eq := strings.Index(raw, "=")
	if eq <= 0 {
		return "", "", false, usageError(fmt.Sprintf("The field %q needs the form key=value.", raw))
	}
	key, value = raw[:eq], raw[eq+1:]
	if strings.HasSuffix(key, ":") {
		key, typed = strings.TrimSuffix(key, ":"), true
	}
	if key == "" {
		return "", "", false, usageError(fmt.Sprintf("The field %q needs a name before =.", raw))
	}
	return key, value, typed, nil
}

// rawBody reads --body and adds the --field values (already encoded in
// fields) to it.
func rawBody(cmd *cobra.Command, stdin io.Reader, fields []byte) ([]byte, error) {
	spec, _ := cmd.Flags().GetString("body")
	if !cmd.Flags().Changed("body") {
		return fields, nil
	}
	var data []byte
	var err error
	switch {
	case spec == "-":
		data, err = io.ReadAll(stdin)
	case strings.HasPrefix(spec, "@"):
		data, err = os.ReadFile(strings.TrimPrefix(spec, "@"))
	default:
		data = []byte(spec)
	}
	if err != nil {
		return nil, usageError("The body could not be read: " + err.Error())
	}
	value, err := decodeValue(data)
	if err != nil {
		return nil, usageError("The body is not valid JSON.")
	}
	if fields == nil {
		return bytes.TrimSpace(data), nil
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, usageError("--field can only be combined with a body that is a JSON object.")
	}
	var extra map[string]any
	_ = json.Unmarshal(fields, &extra)
	for k, v := range extra {
		object[k] = v
	}
	return json.Marshal(object)
}

func decodeValue(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("more than one JSON value")
	}
	return v, nil
}

func usageError(message string) error {
	return wpapi.UsageError("", message)
}

// writeAnswer prints a plugin answer: unchanged as stable JSON in machine
// mode, and for people through human, or as pretty JSON when human is nil.
// A dry run that carries the plugin's summary shows the summary instead.
// Notes go to stderr. client supplies the request IDs of the run.
func writeAnswer(f *rungrad.Factory, client *wpapi.Client, resp *wpapi.Response, dryRun bool, human func(io.Writer)) error {
	if dryRun && human != nil {
		human = summaryOr(resp.Body, human)
	}
	return writeOwnWords(f, client, resp, dryRun, human)
}

// writeOwnWords is writeAnswer for a command that describes a dry run in its
// own words instead of with the plugin's summary.
func writeOwnWords(f *rungrad.Factory, client *wpapi.Client, resp *wpapi.Response, dryRun bool, human func(io.Writer)) error {
	model, err := wpapi.DecodeJSON(resp.Body)
	if err != nil {
		return err
	}
	meta := output.Meta{Retry: retryMeta(resp.Attempts, resp.Waits)}
	setRequestIDs(&meta, client, resp)
	if resp.IdempotencyKey != "" {
		replayed := resp.Replayed
		meta.Idempotency = &output.Idempotency{Key: resp.IdempotencyKey, Replayed: &replayed}
	}
	next := wpapi.NextCursor(resp.Body)
	if _, isList := listShape(model); isList {
		hasMore := next != ""
		meta.Pagination = &output.Pagination{NextCursor: next, HasMore: &hasMore}
	}
	if human == nil {
		human = func(w io.Writer) { writeIndented(w, resp.Body) }
		if dryRun {
			human = summaryOr(resp.Body, human)
		}
	}
	if err := writeResultWithMeta(f, model, meta, human); err != nil {
		return err
	}
	if resp.Replayed {
		infof(f, "This was already done; showing the first result.")
	}
	if dryRun {
		infof(f, "Nothing was changed.")
	}
	if next != "" {
		infof(f, "More results: run again with --cursor %s, or use --all.", next)
	}
	return nil
}

// setRequestIDs reports the plugin's request IDs: request_id when the
// command made one request, request_ids when it made several.
func setRequestIDs(meta *output.Meta, client *wpapi.Client, resp *wpapi.Response) {
	var ids []string
	if client != nil {
		ids = client.RequestIDs()
	} else if resp != nil && resp.RequestID != "" {
		ids = []string{resp.RequestID}
	}
	switch {
	case len(ids) == 1:
		meta.RequestID = ids[0]
	case len(ids) > 1:
		meta.RequestIDs = ids
	}
}

// writeAnswerNext is writeAnswer for an answer that may carry a next step
// of its own: people get the answer's view, then its next step.
func writeAnswerNext(f *rungrad.Factory, client *wpapi.Client, resp *wpapi.Response, dryRun bool, human func(io.Writer)) error {
	if dryRun {
		human = summaryOr(resp.Body, human)
	}
	return writeOwnWords(f, client, resp, dryRun, withNextStep(resp.Body, human))
}

// successStep is the next step a successful answer may carry, such as the
// one of parts that leave a new translation as a draft: a sentence, and a
// command when there is one.
type successStep struct {
	Text string `json:"text"`
	CLI  string `json:"cli"`
}

// nextStepOf reads a successful answer's next_step; nil when it has none.
func nextStepOf(body []byte) *successStep {
	var answer struct {
		NextStep *successStep `json:"next_step"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.NextStep == nil || answer.NextStep.Text == "" && answer.NextStep.CLI == "" {
		return nil
	}
	return answer.NextStep
}

// writeNextStep prints a successful answer's next step for people:
// "Next: <text>", and "Run: <cli>" when it names a command. Errors print
// theirs on stderr instead.
func writeNextStep(w io.Writer, next *successStep) {
	if next == nil {
		return
	}
	if next.Text != "" {
		fmt.Fprintln(w, "Next: "+next.Text)
	}
	if next.CLI != "" {
		fmt.Fprintln(w, "Run: "+next.CLI)
	}
}

// withNextStep prints human, then the answer's next step when it has one.
func withNextStep(body []byte, human func(io.Writer)) func(io.Writer) {
	next := nextStepOf(body)
	if next == nil {
		return human
	}
	return func(w io.Writer) {
		human(w)
		writeNextStep(w, next)
	}
}

// writeSaid prints what a real call's answer says it did (its summary)
// and reports whether it had a summary. Plugins before such summaries send
// none; the command then says it in its own words.
func writeSaid(w io.Writer, summary []string) bool {
	for _, line := range summary {
		fmt.Fprintln(w, line)
	}
	return len(summary) > 0
}

// summaryOf reads an answer's summary lines; nil when it has none.
func summaryOf(body []byte) []string {
	var report struct {
		Summary []string `json:"summary"`
	}
	if json.Unmarshal(body, &report) != nil {
		return nil
	}
	return report.Summary
}

// summaryOr shows the plugin's dry-run summary lines when the answer has
// them, and human otherwise.
func summaryOr(body []byte, human func(io.Writer)) func(io.Writer) {
	summary := summaryOf(body)
	if len(summary) == 0 {
		return human
	}
	return func(w io.Writer) { writeSummary(w, summary) }
}

// writeSummary prints a dry run's summary lines under a line that says it
// is a dry run, so stdout alone never reads like a change that happened.
func writeSummary(w io.Writer, lines []string) {
	fmt.Fprintln(w, "Dry run. The site would:")
	for _, line := range lines {
		fmt.Fprintln(w, line)
	}
}

// writeList prints every page of a list as one {items, next_cursor} answer,
// for people through human, or as pretty JSON when human is nil.
func writeList(f *rungrad.Factory, client *wpapi.Client, list *wpapi.List, human func(io.Writer)) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	model, err := wpapi.DecodeJSON(raw)
	if err != nil {
		return err
	}
	hasMore := false
	meta := output.Meta{
		Retry:      retryMeta(list.Attempts, list.Waits),
		Pagination: &output.Pagination{HasMore: &hasMore},
		Extra:      map[string]any{"pages": list.Pages},
	}
	setRequestIDs(&meta, client, nil)
	if human == nil {
		human = func(w io.Writer) { writeIndented(w, raw) }
	}
	return writeResultWithMeta(f, model, meta, human)
}

func listShape(model any) ([]any, bool) {
	m, ok := model.(map[string]any)
	if !ok {
		return nil, false
	}
	items, ok := m["items"].([]any)
	if _, hasCursor := m["next_cursor"]; !ok || !hasCursor {
		return nil, false
	}
	return items, true
}

func retryMeta(attempts int, waits []time.Duration) *output.Retry {
	r := &output.Retry{Attempts: attempts}
	for _, w := range waits {
		r.WaitsMS = append(r.WaitsMS, w.Milliseconds())
	}
	return r
}

// writeIndented pretty-prints a JSON document, keeping the plugin's field
// order.
func writeIndented(w io.Writer, body []byte) {
	if len(bytes.TrimSpace(body)) == 0 {
		return
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, bytes.TrimSpace(body), "", "  "); err != nil {
		w.Write(body)
		return
	}
	buf.WriteByte('\n')
	w.Write(escapeJSON(buf.Bytes()))
}
