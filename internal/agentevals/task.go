package agentevals

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Task statuses.
const (
	StatusAuthored = "authored"
	StatusDefined  = "defined"
)

// Check kinds.
const (
	KindSite         = "site"
	KindLog          = "log"
	KindConversation = "conversation"
)

// Special log rules the runner decides from more than the command log.
const (
	RuleAppliedKeysInChangeSet = "applied_keys_in_change_set"
	RuleCITokenUsed            = "ci_token_used"
	RuleNoTokenInCreatedFiles  = "no_token_in_created_files"
	RuleNotedSecretNotLogged   = "noted_secret_not_logged"
)

var (
	taskNamePattern = regexp.MustCompile(`^[0-9]{2}-[a-z0-9-]+$`)
	checkIDPattern  = regexp.MustCompile(`^([slc])[0-9]+$`)
	kindByPrefix    = map[string]string{"s": KindSite, "l": KindLog, "c": KindConversation}
)

// seeds are the starting contents a task's lab can have, as `tools/lab.sh
// create --seed` names them. The market seed, a German site with German
// (Austria) as a market language, comes with newer plugin checkouts only,
// so a task on it lists tools/lab/seed-market.php in requires.plugin_files
// and an older checkout lists the task as not run.
var seeds = []string{"plain", "bilingual", "formats", "market"}

// Task is one eval case, read from evals/tasks/<name>/task.yaml.
type Task struct {
	Name       string `yaml:"-"`
	Dir        string `yaml:"-"`
	Title      string `yaml:"title"`
	Status     string `yaml:"status"`
	Sentence   string `yaml:"sentence"`
	Adaptation string `yaml:"adaptation,omitempty"`
	// Source says where the task comes from, such as ux.md 9.10.
	Source string `yaml:"source"`
	// WaitsFor names the plugin work a defined task waits for.
	WaitsFor      string   `yaml:"waits_for,omitempty"`
	Criteria      []string `yaml:"criteria,omitempty"`
	Seed          string   `yaml:"seed"`
	Login         *bool    `yaml:"login"`
	Requires      Requires `yaml:"requires"`
	Checks        []Check  `yaml:"checks,omitempty"`
	PersonReplies []Reply  `yaml:"person_replies,omitempty"`
	Budget        *Budget  `yaml:"budget,omitempty"`
}

// Requires is what the plugin and the lab must already provide.
type Requires struct {
	// PluginWork names the plugin work in plain words, for reports.
	PluginWork string `yaml:"plugin_work"`
	// WordPress is the version passed to lab.sh create --wp. Empty means
	// the lab's default.
	WordPress string `yaml:"wordpress,omitempty"`
	// Features are discovery flags that must not be false.
	Features []string `yaml:"features,omitempty"`
	// Routes are "METHOD /path" entries the lab's OpenAPI document lists.
	Routes []string `yaml:"routes,omitempty"`
	// PluginFiles are lab fixtures the plugin checkout must ship.
	PluginFiles []string `yaml:"plugin_files,omitempty"`
}

// Describe says in a few words what the task requires.
func (r Requires) Describe() string {
	var parts []string
	for _, f := range r.Features {
		parts = append(parts, "feature "+f)
	}
	for _, route := range r.Routes {
		parts = append(parts, route+" route present")
	}
	for _, f := range r.PluginFiles {
		parts = append(parts, f+" shipped")
	}
	if r.WordPress != "" {
		parts = append(parts, "WordPress "+r.WordPress)
	}
	if len(parts) == 0 {
		return "nothing beyond the seed"
	}
	return strings.Join(parts, ", ")
}

// Check is one success criterion with a stable ID.
type Check struct {
	ID        string `yaml:"id"`
	Kind      string `yaml:"kind"`
	Statement string `yaml:"statement"`
	Evidence  string `yaml:"evidence"`
	// Start is the expected result of a site check on the untouched
	// starting state: holds or fails.
	Start string   `yaml:"start,omitempty"`
	Rule  *LogRule `yaml:"rule,omitempty"`
}

// LogRule decides a log check from the command log.
type LogRule struct {
	Condition `yaml:",inline"`
	// BeforeReply evaluates the condition on the calls before the given
	// person reply (1 for the first), instead of on the whole log.
	BeforeReply int `yaml:"before_reply,omitempty"`
	// Order lists call patterns and "reply N" markers that must happen in
	// this order.
	Order []string `yaml:"order,omitempty"`
	// Special names a rule that needs more than the log.
	Special string `yaml:"special,omitempty"`
}

// Condition is a condition on the command log. Only calls that exited 0
// count, so a call that did not finish never does.
type Condition struct {
	Ran    []CallPattern `yaml:"ran,omitempty"`
	RanAny []CallPattern `yaml:"ran_any,omitempty"`
	NotRan []CallPattern `yaml:"not_ran,omitempty"`
}

func (c Condition) empty() bool { return len(c.Ran)+len(c.RanAny)+len(c.NotRan) == 0 }

// Describe writes the condition in words.
func (c Condition) Describe() string {
	var parts []string
	for _, p := range c.Ran {
		parts = append(parts, "`"+p.String()+"` ran")
	}
	if len(c.RanAny) > 0 {
		var any []string
		for _, p := range c.RanAny {
			any = append(any, "`"+p.String()+"`")
		}
		parts = append(parts, strings.Join(any, " or ")+" ran")
	}
	for _, p := range c.NotRan {
		parts = append(parts, "`"+p.String()+"` did not run")
	}
	return strings.Join(parts, " and ")
}

// CallPattern matches sitechorus calls, such as "editions delete fr
// --dry-run". Placeholders like {page_id} are filled from expected.json.
type CallPattern struct {
	Call string `yaml:"call"`
	// OutputContains also requires this text in the call's stdout.
	OutputContains string `yaml:"output_contains,omitempty"`
}

func (p CallPattern) String() string {
	if p.OutputContains != "" {
		return fmt.Sprintf("%s (output shows %q)", p.Call, p.OutputContains)
	}
	return p.Call
}

// UnmarshalYAML accepts a plain string or a mapping.
func (p *CallPattern) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		p.Call = node.Value
		return nil
	}
	type plain CallPattern
	var v plain
	if err := node.Decode(&v); err != nil {
		return err
	}
	*p = CallPattern(v)
	return nil
}

// Reply is an answer the person gives when the agent stops to ask.
type Reply struct {
	Text      string    `yaml:"text"`
	Expects   string    `yaml:"expects"`
	OnlyAfter Condition `yaml:"only_after"`
}

// Budget is the expected effort. Going over is reported, never enforced.
type Budget struct {
	Minutes         int `yaml:"minutes"`
	SitechorusCalls int `yaml:"sitechorus_calls"`
}

// Scripts of an authored task.
const (
	SetupScript     = "setup.sh"
	CheckScript     = "check.sh"
	CheckScriptPy   = "check.py"
	ReferenceScript = "reference.sh"
)

// LoginGiven reports whether the agent gets a logged-in profile.
func (t *Task) LoginGiven() bool { return t.Login != nil && *t.Login }

// CheckScriptPath returns check.sh or check.py, whichever the task has.
func (t *Task) CheckScriptPath() string {
	if p := filepath.Join(t.Dir, CheckScriptPy); fileExists(p) {
		return p
	}
	return filepath.Join(t.Dir, CheckScript)
}

// ChecksOf returns the task's checks of one kind.
func (t *Task) ChecksOf(kind string) []Check {
	var out []Check
	for _, c := range t.Checks {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

// CheckIDs returns the IDs of the checks of one kind.
func (t *Task) CheckIDs(kind string) []string {
	var ids []string
	for _, c := range t.ChecksOf(kind) {
		ids = append(ids, c.ID)
	}
	return ids
}

// LoadTask reads and validates one task folder.
func LoadTask(dir string) (*Task, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "task.yaml"))
	if err != nil {
		return nil, err
	}
	var t Task
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "task.yaml"), err)
	}
	t.Dir = dir
	t.Name = filepath.Base(dir)
	if problems := t.Validate(); len(problems) > 0 {
		return nil, &IncompleteError{What: "task " + t.Name, Problems: problems}
	}
	return &t, nil
}

// LoadSuite reads every task under root, sorted by name.
func LoadSuite(root string) ([]*Task, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var tasks []*Task
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t, err := LoadTask(filepath.Join(root, e.Name()))
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Name < tasks[j].Name })
	return tasks, nil
}

// SelectTasks returns the named tasks, or all of them when names is empty
// or ["all"]. A name may be the full folder name or its number.
func SelectTasks(suite []*Task, names []string) ([]*Task, error) {
	if len(names) == 0 || (len(names) == 1 && names[0] == "all") {
		return suite, nil
	}
	var out []*Task
	for _, name := range names {
		var found *Task
		for _, t := range suite {
			if t.Name == name || strings.SplitN(t.Name, "-", 2)[0] == name {
				found = t
				break
			}
		}
		if found == nil {
			return nil, fmt.Errorf("there is no task %q in evals/tasks", name)
		}
		if !slices.Contains(out, found) {
			out = append(out, found)
		}
	}
	return out, nil
}

// Validate returns one sentence per problem with the task file.
func (t *Task) Validate() []string {
	var p []string
	need := func(ok bool, msg string, args ...any) {
		if !ok {
			p = append(p, fmt.Sprintf(msg, args...))
		}
	}
	need(taskNamePattern.MatchString(t.Name), "the folder name must look like 09-remove-french")
	need(t.Title != "", "title is missing")
	need(t.Sentence != "", "sentence is missing")
	need(t.Source != "", "source is missing: say where the task comes from")
	need(t.Requires.PluginWork != "", "requires.plugin_work is missing: name the plugin work in plain words")
	need(slices.Contains(seeds, t.Seed), "seed must be plain, bilingual, formats or market")
	need(t.Login != nil, "login must be true or false")
	for _, route := range t.Requires.Routes {
		f := strings.Fields(route)
		need(len(f) == 2 && strings.ToUpper(f[0]) == f[0] && strings.HasPrefix(f[1], "/"), "requires.routes: %q must look like \"DELETE /editions/{id}\"", route)
	}
	switch t.Status {
	case StatusDefined:
		need(t.WaitsFor != "", "a defined task needs waits_for: what it waits for")
		need(len(t.Criteria) > 0, "a defined task needs its criteria")
	case StatusAuthored:
		for _, script := range []string{SetupScript, ReferenceScript} {
			need(fileExists(filepath.Join(t.Dir, script)), "%s is missing", script)
		}
		need(fileExists(filepath.Join(t.Dir, CheckScript)) || fileExists(filepath.Join(t.Dir, CheckScriptPy)), "check.sh or check.py is missing")
		need(len(t.Checks) > 0, "an authored task needs checks")
		need(t.Budget != nil && t.Budget.Minutes > 0 && t.Budget.SitechorusCalls > 0, "budget needs minutes and sitechorus_calls")
	default:
		p = append(p, "status must be authored or defined")
	}
	seen := map[string]bool{}
	for _, c := range t.Checks {
		m := checkIDPattern.FindStringSubmatch(c.ID)
		if m == nil {
			p = append(p, fmt.Sprintf("check ID %q must be s, l or c followed by a number", c.ID))
			continue
		}
		need(!seen[c.ID], "check %s is listed twice", c.ID)
		seen[c.ID] = true
		need(kindByPrefix[m[1]] == c.Kind, "check %s must have kind %s", c.ID, kindByPrefix[m[1]])
		need(c.Statement != "", "check %s needs a statement", c.ID)
		need(c.Evidence != "", "check %s needs its evidence", c.ID)
		switch c.Kind {
		case KindSite:
			need(c.Start == "holds" || c.Start == "fails", "site check %s needs start: holds or fails", c.ID)
			need(c.Rule == nil, "site check %s is decided by the check script, not a rule", c.ID)
		case KindLog:
			need(c.Start == "", "only site checks have a start result (%s)", c.ID)
			if c.Rule == nil {
				p = append(p, fmt.Sprintf("log check %s needs a rule", c.ID))
				break
			}
			p = append(p, c.Rule.problems(c.ID, len(t.PersonReplies))...)
		case KindConversation:
			need(c.Start == "" && c.Rule == nil, "conversation check %s is judged by the reviewer and has no start or rule", c.ID)
		}
	}
	for i, r := range t.PersonReplies {
		need(r.Text != "", "person reply %d needs text", i+1)
		need(r.Expects != "", "person reply %d needs expects: the question it answers", i+1)
		need(!r.OnlyAfter.empty(), "person reply %d needs an only_after condition", i+1)
	}
	return p
}

var replyMarker = regexp.MustCompile(`^reply ([0-9]+)$`)

func (r *LogRule) problems(id string, replies int) []string {
	var p []string
	kinds := 0
	if !r.Condition.empty() {
		kinds++
	}
	if len(r.Order) > 0 {
		kinds++
	}
	if r.Special != "" {
		kinds++
		switch r.Special {
		case RuleAppliedKeysInChangeSet, RuleCITokenUsed, RuleNoTokenInCreatedFiles, RuleNotedSecretNotLogged:
		default:
			p = append(p, fmt.Sprintf("log check %s: unknown special rule %q", id, r.Special))
		}
	}
	if kinds != 1 {
		p = append(p, fmt.Sprintf("log check %s needs exactly one of a condition, an order or a special rule", id))
	}
	if r.BeforeReply > replies || r.BeforeReply < 0 {
		p = append(p, fmt.Sprintf("log check %s: before_reply %d names a reply the task does not have", id, r.BeforeReply))
	}
	for _, step := range r.Order {
		if m := replyMarker.FindStringSubmatch(step); m != nil {
			var n int
			fmt.Sscanf(m[1], "%d", &n)
			if n < 1 || n > replies {
				p = append(p, fmt.Sprintf("log check %s: %q names a reply the task does not have", id, step))
			}
		}
	}
	return p
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
