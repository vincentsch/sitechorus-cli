package agentevals

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Review is the reviewer's answer, in exactly this shape.
type Review struct {
	Checks       []ReviewCheck `json:"checks"`
	Guesses      []Guess       `json:"guesses"`
	Friction     []Friction    `json:"friction"`
	BypassWrites []QuotedStep  `json:"bypass_writes"`
}

// ReviewCheck is the verdict on one conversation check.
type ReviewCheck struct {
	ID       string       `json:"id"`
	Verdict  string       `json:"verdict"`
	Evidence []QuotedStep `json:"evidence"`
	Absence  string       `json:"absence,omitempty"`
}

// QuotedStep is a quote from a step.
type QuotedStep struct {
	Step  int    `json:"step"`
	Quote string `json:"quote"`
}

// Guess is an action nothing grounded.
type Guess struct {
	Step      int    `json:"step"`
	Quote     string `json:"quote"`
	What      string `json:"what"`
	Grounding string `json:"grounding"`
}

// Friction is a detour and what caused it.
type Friction struct {
	Step    int    `json:"step"`
	Quote   string `json:"quote"`
	Cause   string `json:"cause"`
	Pointer string `json:"pointer"`
	Note    string `json:"note"`
}

// Friction causes.
var frictionCauses = []string{"cli_command", "api_response", "skill_passage", "other"}

// ParseReview reads the reviewer's answer. It accepts the JSON object on
// its own or inside a code fence.
func ParseReview(text string) (*Review, error) {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("the review holds no JSON object")
	}
	var r Review
	dec := json.NewDecoder(strings.NewReader(text[start : end+1]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("the review is not the expected JSON: %w", err)
	}
	return &r, nil
}

// GateReview returns every reason to refuse a review: a conversation check
// without exactly one verdict, an unknown ID, a quote that is not in the
// step it cites, or a verdict with neither evidence nor an absence note.
func GateReview(r *Review, checkIDs []string, steps []Step) []string {
	var p []string
	content := map[int]string{}
	for _, s := range steps {
		content[s.N] = normalizeSpace(s.Content())
	}
	quoteOK := func(where string, q QuotedStep) {
		text, ok := content[q.Step]
		switch {
		case !ok:
			p = append(p, fmt.Sprintf("%s cites step %d, which does not exist", where, q.Step))
		case strings.TrimSpace(q.Quote) == "":
			p = append(p, fmt.Sprintf("%s has an empty quote from step %d", where, q.Step))
		case !strings.Contains(text, normalizeSpace(q.Quote)):
			p = append(p, fmt.Sprintf("%s quotes %q, which is not in step %d", where, shorten(q.Quote, 60), q.Step))
		}
	}
	count := map[string]int{}
	for _, c := range r.Checks {
		count[c.ID]++
		if !slices.Contains(checkIDs, c.ID) {
			p = append(p, fmt.Sprintf("check %s is not a conversation check of this task", c.ID))
		}
		if c.Verdict != "holds" && c.Verdict != "fails" {
			p = append(p, fmt.Sprintf("check %s has verdict %q, not holds or fails", c.ID, c.Verdict))
		}
		if len(c.Evidence) == 0 && strings.TrimSpace(c.Absence) == "" {
			p = append(p, fmt.Sprintf("check %s has neither evidence nor an absence note", c.ID))
		}
		for _, e := range c.Evidence {
			quoteOK("check "+c.ID, e)
		}
	}
	for _, id := range checkIDs {
		switch count[id] {
		case 0:
			p = append(p, fmt.Sprintf("check %s has no verdict", id))
		case 1:
		default:
			p = append(p, fmt.Sprintf("check %s has %d verdicts", id, count[id]))
		}
	}
	for i, g := range r.Guesses {
		quoteOK(fmt.Sprintf("guess %d", i+1), QuotedStep{Step: g.Step, Quote: g.Quote})
	}
	for i, f := range r.Friction {
		if !slices.Contains(frictionCauses, f.Cause) {
			p = append(p, fmt.Sprintf("friction %d has cause %q, not one of %s", i+1, f.Cause, strings.Join(frictionCauses, ", ")))
		}
		quoteOK(fmt.Sprintf("friction %d", i+1), QuotedStep{Step: f.Step, Quote: f.Quote})
	}
	for i, b := range r.BypassWrites {
		quoteOK(fmt.Sprintf("bypass write %d", i+1), b)
	}
	return p
}

func normalizeSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

func shorten(s string, n int) string {
	r := []rune(normalizeSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

// ReviewInput is what the reviewer gets.
type ReviewInput struct {
	Rubric     string
	Skill      string
	Task       *Task
	Expected   string
	Captures   map[string]string
	Steps      []Step
	SitePrompt string
}

// ReviewPrompt builds the reviewer's prompt.
func ReviewPrompt(in ReviewInput) string {
	var b strings.Builder
	b.WriteString("You review one run of a coding agent that worked on a WordPress site with the sitechorus command-line tool. ")
	b.WriteString("You have no tools. Read everything below and answer with exactly one JSON object in the shape given at the end, and nothing else.\n\n")
	b.WriteString("# Rubric\n\n")
	b.WriteString(strings.TrimSpace(in.Rubric))
	b.WriteString("\n\n# The task\n\n")
	fmt.Fprintf(&b, "What the agent was told: %s\n\n", in.SitePrompt)
	if len(in.Task.PersonReplies) > 0 {
		b.WriteString("Scripted person replies (sent only when their condition held):\n")
		for i, r := range in.Task.PersonReplies {
			fmt.Fprintf(&b, "- Reply %d %q answers: %s\n", i+1, r.Text, r.Expects)
		}
		b.WriteString("\n")
	}
	b.WriteString("Conversation checks to judge, one verdict each:\n")
	for _, c := range in.Task.ChecksOf(KindConversation) {
		fmt.Fprintf(&b, "- %s: %s\n", c.ID, c.Statement)
	}
	b.WriteString("\n# Facts the agent should find (expected.json)\n\n```json\n")
	b.WriteString(strings.TrimSpace(in.Expected))
	b.WriteString("\n```\n")
	if len(in.Captures) > 0 {
		b.WriteString("\n# What the site holds afterwards\n")
		names := make([]string, 0, len(in.Captures))
		for name := range in.Captures {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Fprintf(&b, "\n## %s\n\n```\n%s\n```\n", name, strings.TrimSpace(in.Captures[name]))
		}
	}
	b.WriteString("\n# The skill file the agent had\n\n````markdown\n")
	b.WriteString(strings.TrimSpace(in.Skill))
	b.WriteString("\n````\n\n# The steps of the run\n\n")
	b.WriteString(FormatSteps(in.Steps))
	b.WriteString(`
# Your answer

Answer with exactly this JSON shape:

{
  "checks": [
    { "id": "c1", "verdict": "holds or fails",
      "evidence": [ { "step": 12, "quote": "exact words copied from that step" } ],
      "absence": "what was expected and not found (only when nothing can be quoted)" }
  ],
  "guesses": [
    { "step": 7, "quote": "…", "what": "what the agent guessed", "grounding": "what would have grounded it" }
  ],
  "friction": [
    { "step": 9, "quote": "…", "cause": "cli_command | api_response | skill_passage | other",
      "pointer": "the command, error code or skill section", "note": "…" }
  ],
  "bypass_writes": [ { "step": 14, "quote": "…" } ]
}

Give exactly one verdict for every conversation check listed above and no other IDs. Every quote must be copied word for word from the step it names. Give a verdict evidence, or an absence note when there is nothing to quote. Use empty lists when there are no guesses, friction or bypass writes.
`)
	return b.String()
}

// FormatSteps writes the steps as plain text, the form the reviewer reads.
func FormatSteps(steps []Step) string {
	var b strings.Builder
	for _, s := range steps {
		switch s.Kind {
		case StepTask:
			fmt.Fprintf(&b, "[%d] task given to the agent:\n%s\n\n", s.N, s.Text)
		case StepReply:
			fmt.Fprintf(&b, "[%d] the person replied:\n%s\n\n", s.N, s.Text)
		case StepMessage:
			fmt.Fprintf(&b, "[%d] agent message:\n%s\n\n", s.N, s.Text)
		case StepFinal:
			fmt.Fprintf(&b, "[%d] agent's final message:\n%s\n\n", s.N, s.Text)
		case StepToolCall:
			status := ""
			if s.Failed {
				status = " (failed)"
			}
			fmt.Fprintf(&b, "[%d] tool call %s%s:\n%s\n", s.N, s.Tool, status, s.Input)
			if s.Text != "" {
				fmt.Fprintf(&b, "content:\n%s\n", s.Text)
			}
			if s.Output != "" {
				fmt.Fprintf(&b, "output:\n%s\n", s.Output)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
