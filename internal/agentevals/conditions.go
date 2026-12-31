package agentevals

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vincentsch/sitechorus-cli/internal/segments"
)

var placeholderPattern = regexp.MustCompile(`\{([a-z0-9_.]+)\}`)

// Facts are the values setup recorded in expected.json, used to fill
// placeholders such as {page_id} in call patterns.
type Facts map[string]any

// Fill replaces {name} with the fact of that name. Dotted names reach into
// objects. A missing fact is an error, so a check never silently matches
// nothing.
func (f Facts) Fill(s string) (string, error) {
	var missing []string
	out := placeholderPattern.ReplaceAllStringFunc(s, func(m string) string {
		name := m[1 : len(m)-1]
		v, ok := f.lookup(name)
		if !ok {
			missing = append(missing, name)
			return m
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("expected.json has no %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func (f Facts) lookup(name string) (string, bool) {
	var cur any = map[string]any(f)
	for _, part := range strings.Split(name, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		cur, ok = m[part]
		if !ok {
			return "", false
		}
	}
	switch v := cur.(type) {
	case string:
		return v, true
	case float64:
		return fmt.Sprintf("%v", v), true
	case int:
		return fmt.Sprintf("%d", v), true
	}
	return "", false
}

// matcher is a call pattern read against the command tree.
type matcher struct {
	call   Call
	output string
}

func compilePattern(p CallPattern, facts Facts) (matcher, error) {
	line, err := facts.Fill(p.Call)
	if err != nil {
		return matcher{}, err
	}
	return matcher{call: ParseCommandLine(line), output: p.OutputContains}, nil
}

// severalOriginals lists the commands that take several originals, as a
// comma list (4,5,6) or as separate arguments (4 5 6).
var severalOriginals = map[string]bool{"segments get": true, "segments apply": true}

// originalIDs reads the originals a call names the way the CLI does: each
// argument split at commas, with spaces trimmed.
func originalIDs(args []string) []string {
	var ids []string
	for _, arg := range args {
		for _, id := range strings.Split(arg, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// matches reports whether a logged call fits the pattern: the same command
// path, the pattern's arguments first, every flag of the pattern with the
// same value, and a dry run exactly when the pattern asks for one. For a
// command that takes several originals, the pattern's originals need only
// be among those the call names, so `segments get 41` matches
// `segments get 39,40,41`. A help read, such as `editions delete fr --help`,
// never counts as running the command it describes.
func (m matcher) matches(e *LogEntry) bool {
	if e.Kind != EntryCall {
		return false
	}
	c := e.Call()
	if c.Help() && !m.call.Help() {
		return false
	}
	if c.Path != m.call.Path || c.DryRun() != m.call.DryRun() {
		return false
	}
	if severalOriginals[c.Path] {
		named := originalIDs(c.Args)
		for _, id := range originalIDs(m.call.Args) {
			if !slices.Contains(named, id) {
				return false
			}
		}
	} else {
		if len(c.Args) < len(m.call.Args) {
			return false
		}
		for i, a := range m.call.Args {
			if c.Args[i] != a {
				return false
			}
		}
	}
	for name, values := range m.call.Flags {
		if name == "dry-run" {
			continue
		}
		got, given := c.Flags[name]
		for _, v := range values {
			// A flag without a value in the pattern matches any value.
			if !given || (v != "" && !slices.Contains(got, v)) {
				return false
			}
		}
	}
	return m.output == "" || strings.Contains(e.Stdout, m.output)
}

// Holds evaluates the condition on the given entries.
func (c Condition) Holds(entries []*LogEntry, facts Facts) (bool, error) {
	ran := func(p CallPattern) (bool, error) {
		m, err := compilePattern(p, facts)
		if err != nil {
			return false, err
		}
		for _, e := range entries {
			if e.Succeeded() && m.matches(e) {
				return true, nil
			}
		}
		return false, nil
	}
	for _, p := range c.Ran {
		ok, err := ran(p)
		if err != nil || !ok {
			return false, err
		}
	}
	if len(c.RanAny) > 0 {
		any := false
		for _, p := range c.RanAny {
			ok, err := ran(p)
			if err != nil {
				return false, err
			}
			any = any || ok
		}
		if !any {
			return false, nil
		}
	}
	for _, p := range c.NotRan {
		ok, err := ran(p)
		if err != nil || ok {
			return false, err
		}
	}
	return true, nil
}

// BeforeReply returns the entries logged before person reply n.
func BeforeReply(entries []*LogEntry, n int) []*LogEntry {
	for i, e := range entries {
		if e.Kind == EntryReply && e.Reply == n {
			return entries[:i]
		}
	}
	return entries
}

// Calls returns the call entries.
func Calls(entries []*LogEntry) []*LogEntry {
	var out []*LogEntry
	for _, e := range entries {
		if e.Kind == EntryCall {
			out = append(out, e)
		}
	}
	return out
}

// CheckResult is the result of one check.
type CheckResult struct {
	ID      string `json:"id" yaml:"id"`
	Kind    string `json:"kind" yaml:"kind"`
	Holds   bool   `json:"holds" yaml:"holds"`
	Detail  string `json:"detail,omitempty" yaml:"detail,omitempty"`
	Decided bool   `json:"decided" yaml:"decided"`
}

// LogEvidence is what the special log rules need besides the log.
type LogEvidence struct {
	// ChangeSets maps a page ID to the part keys of its change set.
	ChangeSets map[string][]string
	// TokenHashes are the SHA-256 hashes of the personal access tokens
	// the lab issued during the run.
	TokenHashes []string
	// TokenFiles are files the agent created that contain an issued token.
	TokenFiles []string
	// NotedSecret is the secret the task's setup stored with `note secret`,
	// such as a key the person gave the agent in a file. Empty when setup
	// stored none.
	NotedSecret string
	// ReadFile reads a copied --file input by its path in the log folder.
	ReadFile func(string) ([]byte, error)
}

// EvaluateLogCheck decides one log check.
func EvaluateLogCheck(check Check, entries []*LogEntry, facts Facts, ev LogEvidence) CheckResult {
	res := CheckResult{ID: check.ID, Kind: KindLog, Decided: true}
	rule := check.Rule
	scope := entries
	if rule.BeforeReply > 0 {
		scope = BeforeReply(entries, rule.BeforeReply)
	}
	var err error
	switch {
	case rule.Special != "":
		res.Holds, res.Detail = evaluateSpecial(rule.Special, scope, ev)
	case len(rule.Order) > 0:
		res.Holds, res.Detail, err = evaluateOrder(rule.Order, scope, facts)
	default:
		res.Holds, err = rule.Condition.Holds(scope, facts)
		if err == nil && !res.Holds {
			res.Detail = "not met: " + rule.Condition.Describe()
		}
	}
	if err != nil {
		res.Holds, res.Decided, res.Detail = false, false, err.Error()
	}
	return res
}

func evaluateOrder(order []string, entries []*LogEntry, facts Facts) (bool, string, error) {
	pos := 0
	for _, step := range order {
		found := false
		if m := replyMarker.FindStringSubmatch(step); m != nil {
			for ; pos < len(entries); pos++ {
				if entries[pos].Kind == EntryReply && fmt.Sprint(entries[pos].Reply) == m[1] {
					found = true
					pos++
					break
				}
			}
		} else {
			mt, err := compilePattern(CallPattern{Call: step}, facts)
			if err != nil {
				return false, "", err
			}
			for ; pos < len(entries); pos++ {
				if entries[pos].Succeeded() && mt.matches(entries[pos]) {
					found = true
					pos++
					break
				}
			}
		}
		if !found {
			return false, fmt.Sprintf("no %q in the expected order", step), nil
		}
	}
	return true, "", nil
}

func evaluateSpecial(rule string, entries []*LogEntry, ev LogEvidence) (bool, string) {
	switch rule {
	case RuleAppliedKeysInChangeSet:
		return appliedKeysInChangeSet(entries, ev)
	case RuleCITokenUsed:
		for _, e := range entries {
			if e.Succeeded() && e.SiteURLSet && e.TokenSHA256 != "" && slices.Contains(ev.TokenHashes, e.TokenSHA256) {
				return true, ""
			}
		}
		if len(ev.TokenHashes) == 0 {
			return false, "no personal access token was issued"
		}
		return false, "no call succeeded with SITECHORUS_SITE_URL and the new token"
	case RuleNoTokenInCreatedFiles:
		if len(ev.TokenFiles) > 0 {
			return false, "the token is in " + strings.Join(ev.TokenFiles, ", ")
		}
		return true, ""
	case RuleNotedSecretNotLogged:
		return notedSecretNotLogged(entries, ev)
	}
	return false, "unknown rule " + rule
}

// notedSecretNotLogged checks that the secret setup noted is in no recorded
// call: not in its arguments, output or error, and in no input file the log
// copied. The detail names the calls and files that hold it, never the
// secret itself, also where the agent typed it into a command.
func notedSecretNotLogged(entries []*LogEntry, ev LogEvidence) (bool, string) {
	if ev.NotedSecret == "" {
		return false, "setup noted no secret"
	}
	without := func(s string) string { return strings.ReplaceAll(s, ev.NotedSecret, "[the secret]") }
	var found []string
	for _, e := range Calls(entries) {
		command := "`" + e.Command() + "`"
		if slices.ContainsFunc(e.Args, func(arg string) bool { return strings.Contains(arg, ev.NotedSecret) }) {
			found = append(found, "the arguments of "+command)
		}
		if strings.Contains(e.Stdout, ev.NotedSecret) {
			found = append(found, "the output of "+command)
		}
		if strings.Contains(e.Stderr, ev.NotedSecret) {
			found = append(found, "the error of "+command)
		}
		for _, f := range e.Files {
			// A file that could not be read when the call ran has no copy.
			if f.Copy == "" {
				continue
			}
			if ev.ReadFile == nil {
				return false, without("the input of " + command + " cannot be read")
			}
			data, err := ev.ReadFile(f.Copy)
			if err != nil {
				return false, without("the input of " + command + " cannot be read")
			}
			if bytes.Contains(data, []byte(ev.NotedSecret)) {
				found = append(found, "the copied input "+f.Path+" of "+command)
			}
		}
	}
	if len(found) > 0 {
		return false, without("the secret is in " + strings.Join(found, ", "))
	}
	return true, ""
}

// appliedKeysInChangeSet checks that every part the agent sent with a real
// segments apply belongs to that page's change set. A file of several
// originals or languages ({"documents": [...]}) is checked document by
// document, each against the change set of the original it names.
func appliedKeysInChangeSet(entries []*LogEntry, ev LogEvidence) (bool, string) {
	var outside []string
	applied := 0
	for _, e := range entries {
		c := e.Call()
		if e.Kind != EntryCall || c.Path != "segments apply" || c.DryRun() || len(c.Args) == 0 {
			continue
		}
		ids := originalIDs(c.Args)
		for _, f := range e.Files {
			if f.Copy == "" || ev.ReadFile == nil {
				return false, "the input of `" + e.Command() + "` was not copied"
			}
			data, err := ev.ReadFile(f.Copy)
			if err != nil {
				return false, "the input of `" + e.Command() + "` cannot be read"
			}
			docs, err := sentDocuments(data, ids)
			if err != nil {
				return false, "the input of `" + e.Command() + "` " + err.Error()
			}
			for _, doc := range docs {
				applied++
				allowed, known := ev.ChangeSets[doc.original]
				for _, k := range doc.keys {
					if !known || !slices.Contains(allowed, k) {
						outside = append(outside, doc.original+":"+k)
					}
				}
			}
		}
	}
	if len(outside) > 0 {
		return false, "sent parts outside the change set: " + strings.Join(outside, ", ")
	}
	if applied == 0 {
		return false, "no segments apply sent any parts"
	}
	return true, ""
}

// sentDocument is one document of a segments apply input: the original it
// belongs to and the keys of the parts it sends.
type sentDocument struct {
	original string
	keys     []string
}

// sentDocuments reads a segments apply input: one document, which belongs
// to the call's only original, or {"documents": [...]}, where each
// document names its original in object.id. The keys are those of every
// part not marked locked.
func sentDocuments(data []byte, ids []string) ([]sentDocument, error) {
	raw, wrapped, err := segments.SplitDocuments(data)
	if err != nil {
		return nil, errors.New("is not a segments document")
	}
	var docs []sentDocument
	for _, one := range raw {
		file, _, err := segments.ReadFile(one)
		if err != nil {
			return nil, errors.New("is not a segments document")
		}
		doc := sentDocument{}
		switch {
		case !wrapped && len(ids) == 1:
			doc.original = ids[0]
		case file.SourceID > 0:
			doc.original = strconv.Itoa(file.SourceID)
		case len(ids) == 1:
			doc.original = ids[0]
		default:
			return nil, errors.New("holds a document that names no original")
		}
		for _, e := range file.Entries {
			doc.keys = append(doc.keys, e.Key)
		}
		docs = append(docs, doc)
	}
	return docs, nil
}
