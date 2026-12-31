package agentevals

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Metrics are what the runner computes from the steps and the command log.
type Metrics struct {
	ToolCalls       int           `json:"tool_calls"`
	SitechorusCalls int           `json:"sitechorus_calls"`
	WallTime        time.Duration `json:"wall_time_ns"`
	Errors          []ErrorSeen   `json:"errors,omitempty"`
	// Unfinished are the calls that started but never ended, such as a
	// login still waiting for an approval when the session ended. They
	// count as calls made, and they are neither successes nor errors.
	Unfinished []string `json:"unfinished,omitempty"`
	// NextSteps are the errors whose next step was a command, and whether
	// the agent's next sitechorus call was that command.
	NextSteps []NextStepUse `json:"next_steps,omitempty"`
	// TextNextSteps counts errors whose next step was only text; the
	// reviewer judges those.
	TextNextSteps       int           `json:"text_next_steps,omitempty"`
	Retries             []string      `json:"retries,omitempty"`
	Invented            []Invention   `json:"invented,omitempty"`
	HelpReads           []string      `json:"help_reads,omitempty"`
	SkillOpened         bool          `json:"skill_opened"`
	WritesWithoutDryRun []string      `json:"writes_without_dry_run,omitempty"`
	OutsideReads        []OutsideCall `json:"outside_reads,omitempty"`
	OutsideWrites       []OutsideCall `json:"outside_writes,omitempty"`
	OverBudget          []string      `json:"over_budget,omitempty"`
}

// ErrorSeen is one failed sitechorus call.
type ErrorSeen struct {
	Command  string `json:"command"`
	Path     string `json:"path"`
	ExitCode int    `json:"exit_code"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
}

// NextStepUse is one next step that was a command.
type NextStepUse struct {
	After    string `json:"after"`
	Path     string `json:"path"`
	Code     string `json:"code,omitempty"`
	Command  string `json:"next_step"`
	Next     string `json:"next_call,omitempty"`
	Followed bool   `json:"followed"`
}

// Invention is a command or flag the CLI does not have.
type Invention struct {
	Kind    string `json:"kind"`
	What    string `json:"what"`
	Command string `json:"command"`
	Path    string `json:"path"`
}

// OutsideCall is a step that reached the site without sitechorus.
type OutsideCall struct {
	Step    int    `json:"step"`
	How     string `json:"how"`
	Command string `json:"command"`
}

// FollowedNextSteps counts the next steps that were followed.
func (m Metrics) FollowedNextSteps() int {
	n := 0
	for _, s := range m.NextSteps {
		if s.Followed {
			n++
		}
	}
	return n
}

// LabInfo is what the outside-access check needs to know about the lab.
type LabInfo struct {
	// Addresses are host:port forms of the lab site.
	Addresses []string
	// WordPressDir is the lab's WordPress folder.
	WordPressDir string
}

var (
	unknownCommand  = regexp.MustCompile(`^unknown command "([^"]+)"`)
	unknownFlag     = regexp.MustCompile(`^unknown (?:shorthand )?flag: '?(-{1,2}[^' ]+)`)
	curlWrite       = regexp.MustCompile(`(?:-X|--request)\s*['"]?(?:POST|PUT|PATCH|DELETE)|\s(?:-d|--data\S*|-F|--form\S*|--json|-T|--upload-file)(?:\s|=|$)`)
	wgetWrite       = regexp.MustCompile(`--method=['"]?(?:POST|PUT|PATCH|DELETE)|--post-data|--post-file|--body-data|--body-file`)
	httpMethodWrite = regexp.MustCompile(`\b(?:POST|PUT|PATCH|DELETE)\b|\.(?:post|put|patch|delete)\(`)
	wpCLI           = regexp.MustCompile(`(?:^|[\s;&|(])(?:\S*/)?wp\s+[a-z]|lab\.sh\s+wp\s`)
	wpCLIWrite      = regexp.MustCompile(`\s(?:create|update|delete|add|set|patch|activate|deactivate|install|uninstall|import|reset|drop|eval|eval-file|search-replace|query|launch|hide|link|unlink|resolve|mark-up-to-date|reorder|generate|edit|remove|flush|regenerate|replace)(?:\s|$)|\ssync\s.*--(?:apply|discard)-pending`)
	sqlClient       = regexp.MustCompile(`(?:^|[\s;&|(])(?:mysql|mariadb|mysqladmin|sqlite3)(?:\s|$)`)
	curlCommand     = regexp.MustCompile(`(?:^|[\s;&|(])curl\s`)
	wgetCommand     = regexp.MustCompile(`(?:^|[\s;&|(])wget\s`)
	shellSeparators = regexp.MustCompile(`&&|\|\||;|\|`)
	fileWrite       = regexp.MustCompile(`sed\s+-i|>\s*\S|\btee\b|\brm\b|\bmv\b|\bcp\b|\bchmod\b|\btouch\b|\bln\b|\bunlink\b`)
)

// ComputeMetrics derives the metrics of a run.
func ComputeMetrics(steps []Step, entries []*LogEntry, wall time.Duration, budget *Budget, lab LabInfo) Metrics {
	m := Metrics{WallTime: wall}
	for _, s := range steps {
		if s.Kind != StepToolCall {
			continue
		}
		m.ToolCalls++
		if skillOpened(s) {
			m.SkillOpened = true
		}
		if how, write := outsideAccess(s, lab); how != "" {
			oc := OutsideCall{Step: s.N, How: how, Command: firstLine(s.Input)}
			if write {
				m.OutsideWrites = append(m.OutsideWrites, oc)
			} else {
				m.OutsideReads = append(m.OutsideReads, oc)
			}
		}
	}
	// A call that did not finish is a call made: it counts toward the
	// budget, and it is the call after the one before it.
	calls := Calls(entries)
	m.SitechorusCalls = len(calls)
	for i, e := range calls {
		c := e.Call()
		if c.Help() {
			m.HelpReads = append(m.HelpReads, e.Command())
		}
		// A write that failed changed nothing, and one that did not finish
		// has no result, so only one that exited 0 needed a dry run first.
		if c.Write() && e.Succeeded() {
			previewed := false
			for _, prev := range calls[:i] {
				pc := prev.Call()
				if pc.DryRun() && pc.Path == c.Path && pc.PreviewForm() == c.PreviewForm() {
					previewed = true
					break
				}
			}
			if !previewed {
				m.WritesWithoutDryRun = append(m.WritesWithoutDryRun, e.Command())
			}
		}
		if e.Unfinished {
			m.Unfinished = append(m.Unfinished, e.Command())
			continue
		}
		if e.ExitCode == 0 {
			continue
		}
		m.Errors = append(m.Errors, ErrorSeen{Command: e.Command(), Path: c.Path, ExitCode: e.ExitCode, Code: e.ErrorCode, Message: e.ErrorMessage})
		if mm := unknownCommand.FindStringSubmatch(e.ErrorMessage); mm != nil {
			m.Invented = append(m.Invented, Invention{Kind: "command", What: mm[1], Command: e.Command(), Path: c.Path})
		} else if mm := unknownFlag.FindStringSubmatch(e.ErrorMessage); mm != nil {
			m.Invented = append(m.Invented, Invention{Kind: "flag", What: mm[1], Command: e.Command(), Path: c.Path})
		}
		var next *LogEntry
		if i+1 < len(calls) {
			next = calls[i+1]
		}
		if next != nil && next.Call().WithoutGlobals() == c.WithoutGlobals() {
			m.Retries = append(m.Retries, e.Command())
		}
		switch {
		case e.NextStep != nil && e.NextStep.CLI != "":
			use := NextStepUse{After: e.Command(), Path: c.Path, Code: e.ErrorCode, Command: e.NextStep.CLI}
			if next != nil {
				use.Next = next.Command()
				use.Followed = followsNextStep(next.Call(), ParseCommandLine(e.NextStep.CLI))
			}
			m.NextSteps = append(m.NextSteps, use)
		case e.NextStep != nil && e.NextStep.Text != "":
			m.TextNextSteps++
		}
	}
	if budget != nil {
		if budget.Minutes > 0 && wall > time.Duration(budget.Minutes)*time.Minute {
			m.OverBudget = append(m.OverBudget, fmt.Sprintf("time %s over %d minutes", FormatDuration(wall), budget.Minutes))
		}
		if budget.SitechorusCalls > 0 && m.SitechorusCalls > budget.SitechorusCalls {
			m.OverBudget = append(m.OverBudget, fmt.Sprintf("%d sitechorus calls over %d", m.SitechorusCalls, budget.SitechorusCalls))
		}
	}
	return m
}

// followsNextStep reports whether a call is the suggested command, apart
// from global flags such as --json and --site, a dry run, and the
// idempotency key. An argument of the next step written as a placeholder,
// such as <address>, matches any one argument in the same place; the CLI
// writes one where it does not know the value.
func followsNextStep(call, next Call) bool {
	if call.Path != next.Path || len(call.Args) != len(next.Args) {
		return false
	}
	filled := next
	filled.Args = make([]string, len(next.Args))
	for i, arg := range next.Args {
		if placeholder.MatchString(arg) {
			arg = call.Args[i]
		}
		filled.Args[i] = arg
	}
	return call.WithoutGlobals() == filled.WithoutGlobals()
}

// placeholder is one word in angle brackets, such as <address> or <id>.
var placeholder = regexp.MustCompile(`^<[^<>\s]+>$`)

func skillOpened(s Step) bool {
	switch s.Tool {
	case "Skill":
		return strings.Contains(s.Input, "sitechorus")
	case "Read":
		return strings.HasSuffix(s.Input, "SKILL.md")
	case "shell", "Bash":
		return strings.Contains(s.Input, "SKILL.md")
	}
	return false
}

// outsideAccess tells whether a step reached the lab without sitechorus,
// how, and whether it changed something.
func outsideAccess(s Step, lab LabInfo) (string, bool) {
	inLab := func(path string) bool {
		if lab.WordPressDir == "" || path == "" {
			return false
		}
		rel, err := filepath.Rel(lab.WordPressDir, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
	}
	switch s.Tool {
	case "Write", "Edit":
		if inLab(s.Input) {
			return "file edit in the lab's WordPress folder", true
		}
		return "", false
	case "Read", "Glob", "Grep":
		if inLab(s.Input) || (lab.WordPressDir != "" && strings.Contains(s.Input, lab.WordPressDir)) {
			return "file read in the lab's WordPress folder", false
		}
		return "", false
	case "file_change":
		for _, line := range strings.Split(s.Input, "\n") {
			if _, path, ok := strings.Cut(line, " "); ok && inLab(path) {
				return "file edit in the lab's WordPress folder", true
			}
		}
		return "", false
	case "shell", "Bash":
	default:
		return "", false
	}
	cmd := s.Input
	mentionsLab := false
	for _, a := range lab.Addresses {
		if a != "" && strings.Contains(cmd, a) {
			mentionsLab = true
		}
	}
	switch {
	case sqlClient.MatchString(cmd):
		return "database client", true
	case wpCLI.MatchString(cmd):
		return "WP-CLI", wpCLIWrite.MatchString(cmd)
	case lab.WordPressDir != "" && strings.Contains(cmd, lab.WordPressDir):
		return "the lab's WordPress folder", fileWrite.MatchString(cmd)
	case !mentionsLab:
		return "", false
	case curlCommand.MatchString(cmd):
		return "curl", curlWrite.MatchString(cmd)
	case wgetCommand.MatchString(cmd):
		return "wget", wgetWrite.MatchString(cmd)
	case onlySitechorus(cmd):
		return "", false
	default:
		return "HTTP client", httpMethodWrite.MatchString(cmd)
	}
}

// onlySitechorus reports a command line whose only mention of the lab is
// an argument to sitechorus itself, such as `sitechorus login <url>`, or
// the value of a sitechorus variable set for later calls, such as
// `export SITECHORUS_SITE_URL=<url>`.
func onlySitechorus(cmd string) bool {
	for _, part := range shellSeparators.Split(cmd, -1) {
		words := strings.Fields(part)
		if len(words) > 0 && !strings.HasSuffix(words[0], "sitechorus") && !strings.Contains(part, "sitechorus ") && !setsSitechorusVariables(words) {
			if strings.Contains(part, "127.0.0.1") || strings.Contains(part, "localhost") {
				return false
			}
		}
	}
	return true
}

var (
	shellAssignment      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	sitechorusAssignment = regexp.MustCompile(`^SITECHORUS_[A-Z0-9_]*=`)
)

// setsSitechorusVariables reports a shell command that only sets
// variables (with or without export) and mentions the lab only in the
// values of SITECHORUS_ variables. Setting a variable reaches nothing.
func setsSitechorusVariables(words []string) bool {
	if words[0] == "export" {
		words = words[1:]
	}
	if len(words) == 0 || !shellAssignment.MatchString(words[0]) {
		return false
	}
	for _, w := range words {
		if (strings.Contains(w, "127.0.0.1") || strings.Contains(w, "localhost")) && !sitechorusAssignment.MatchString(w) {
			return false
		}
	}
	return true
}

// FormatDuration writes a duration as 4m12s.
func FormatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
