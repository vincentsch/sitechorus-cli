package mcp_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The SiteChorus plugin offers the same tools inside WordPress, as
// abilities: sitechorus_get_status is sitechorus/get-status there, with the
// same title, description and rules. The tests here compare the server's
// tools with a copy of the plugin's table of abilities, which
// `make sync-openapi` refreshes.

const abilityTable = "testdata/AbilityTable.php"

// entry is a tool of the MCP server or an ability of the plugin, with what
// an agent sees of it.
type entry struct {
	// name is the tool's name, such as sitechorus_get_status, also for an
	// ability.
	name, title, description string
	// kind is read, write or destructive.
	kind string
	// estimate says when a paid source needs confirm_estimate: for a run
	// ("run"), for a take ("take") or never ("").
	estimate string
}

// estimateRules are the tools that start a paid run only with
// confirm_estimate. TestCreateJobRefusesAPaidSourceWithoutAnEstimate and
// TestResolveConflictTakeWithItsEstimate prove that the tools do it.
var estimateRules = map[string]string{
	"sitechorus_create_job":       "run",
	"sitechorus_resolve_conflict": "take",
}

// knownDifference is one thing in which a tool and its ability may differ,
// with the reason.
type knownDifference struct{ tool, what, reason string }

// knownDifferences are the only differences the comparison accepts.
var knownDifferences = []knownDifference{
	{"sitechorus_get_status", "description",
		"by design: the tool answers `sitechorus status` and the ability GET /status, and each describes its own answer"},
	{"sitechorus_get_segments", "description",
		"the ability returns at most 1,000 parts per call with a cursor and says so; the tool runs `sitechorus segments get`, which reads every page of parts and returns them in one answer, so it has no cursor"},
}

// whatToDo ends every failure of the comparison.
const whatToDo = "When the CLI changed: propose the change to the plugin, and add the difference to knownDifferences with its reason until the plugin follows. " +
	"When the plugin changed: follow it in tools.go, or tell the plugin."

// TestToolsMatchTheAbilities fails when the MCP tools and the plugin's
// abilities drift apart.
func TestToolsMatchTheAbilities(t *testing.T) {
	for _, problem := range compare(serverTools(t), pluginAbilities(t), knownDifferences) {
		t.Errorf("%s\n%s", problem, whatToDo)
	}
}

// serverTools are the server's tools, in the order of allTools, which is
// the order tools.go registers them in: the server lists them by name.
func serverTools(t *testing.T) []entry {
	t.Helper()
	list, err := connect(t, nil).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var tools []entry
	for _, tool := range list.Tools {
		kind := "write"
		switch {
		case tool.Annotations.ReadOnlyHint:
			kind = "read"
		case tool.Annotations.DestructiveHint != nil && *tool.Annotations.DestructiveHint:
			kind = "destructive"
		}
		tools = append(tools, entry{name: tool.Name, title: tool.Title, description: tool.Description, kind: kind, estimate: estimateRules[tool.Name]})
	}
	slices.SortStableFunc(tools, func(a, b entry) int {
		return slices.Index(allTools, a.name) - slices.Index(allTools, b.name)
	})
	return tools
}

// pluginAbilities reads the copy of the plugin's table.
func pluginAbilities(t *testing.T) []entry {
	t.Helper()
	data, err := os.ReadFile(abilityTable)
	if err != nil {
		t.Fatal(err)
	}
	abilities, err := parseAbilities(string(data))
	if err != nil {
		t.Fatalf("%s: %v. The form of the plugin's table changed, so this test must learn it: see parseAbilities.", abilityTable, err)
	}
	return abilities
}

// compare returns what differs between the tools and the abilities and is
// not in known, and what is in known and no longer differs.
func compare(tools, abilities []entry, known []knownDifference) []string {
	var problems []string
	listed := map[[2]string]bool{}
	for _, k := range known {
		listed[[2]string{k.tool, k.what}] = false
	}
	// report adds a difference unless it is a known one.
	report := func(tool, what, problem string) {
		if _, ok := listed[[2]string{tool, what}]; ok {
			listed[[2]string{tool, what}] = true
			return
		}
		problems = append(problems, problem)
	}
	find := func(entries []entry, name string) (entry, bool) {
		i := slices.IndexFunc(entries, func(e entry) bool { return e.name == name })
		if i < 0 {
			return entry{}, false
		}
		return entries[i], true
	}

	var toolOrder, abilityOrder []string
	for _, tool := range tools {
		ability, ok := find(abilities, tool.name)
		if !ok {
			report(tool.name, "name", fmt.Sprintf("The tool %s has no ability %s.", tool.name, abilityName(tool.name)))
			continue
		}
		toolOrder = append(toolOrder, tool.name)
		for _, field := range []struct{ what, tool, ability string }{
			{"title", tool.title, ability.title},
			{"kind", tool.kind, ability.kind},
			{"paid-source rule", tool.estimate, ability.estimate},
			{"description", inAbilityNames(tool.description), ability.description},
		} {
			if field.tool != field.ability {
				report(tool.name, field.what, fmt.Sprintf("The tool %s and the ability %s differ in their %s:\n  tool:    %q\n  ability: %q", tool.name, abilityName(tool.name), field.what, field.tool, field.ability))
			}
		}
	}
	for _, ability := range abilities {
		if _, ok := find(tools, ability.name); !ok {
			report(ability.name, "name", fmt.Sprintf("The ability %s has no tool %s.", abilityName(ability.name), ability.name))
			continue
		}
		abilityOrder = append(abilityOrder, ability.name)
	}
	if !slices.Equal(toolOrder, abilityOrder) {
		problems = append(problems, fmt.Sprintf("The abilities come in another order than the tools:\n  tools:     %s\n  abilities: %s", strings.Join(toolOrder, " "), strings.Join(abilityOrder, " ")))
	}
	for _, k := range known {
		if !listed[[2]string{k.tool, k.what}] {
			problems = append(problems, fmt.Sprintf("The tool %s and the ability %s no longer differ in their %s: remove it from the list knownDifferences.", k.tool, abilityName(k.tool), k.what))
		}
	}
	return problems
}

// abilityName is a tool's name in WordPress's form: sitechorus_get_status
// is sitechorus/get-status.
func abilityName(tool string) string {
	return "sitechorus/" + strings.ReplaceAll(strings.TrimPrefix(tool, "sitechorus_"), "_", "-")
}

// toolName is the reverse of abilityName.
func toolName(ability string) string {
	return "sitechorus_" + strings.ReplaceAll(strings.TrimPrefix(ability, "sitechorus/"), "-", "_")
}

var toolNames = regexp.MustCompile(`sitechorus_[a-z]+(?:_[a-z]+)*`)

// inAbilityNames is a description with every tool name written as the
// ability's.
func inAbilityNames(description string) string {
	return toolNames.ReplaceAllStringFunc(description, abilityName)
}

const definitionStart = "new AbilityDefinition("

// parseAbilities reads every AbilityDefinition of the plugin's table. It
// knows the one form the table has: single-quoted strings, __( '…',
// 'sitechorus' ) for the label and the description, a variable for the
// kind, then optionally whether the ability reads every page and its
// paid-source rule. Anything else is an error.
func parseAbilities(table string) ([]entry, error) {
	parts := strings.Split(table, definitionStart)[1:]
	if len(parts) == 0 {
		return nil, fmt.Errorf("it has no %q", definitionStart+"…)")
	}
	var abilities []entry
	for i, part := range parts {
		ability, err := parseAbility(&phpArgs{rest: part})
		if err != nil {
			return nil, fmt.Errorf("definition %d of %d cannot be read: %w", i+1, len(parts), err)
		}
		abilities = append(abilities, ability)
	}
	return abilities, nil
}

// parseAbility reads the arguments of one definition up to its closing
// bracket.
func parseAbility(args *phpArgs) (entry, error) {
	name := args.text()
	label := args.translated()
	description := args.translated()
	args.text() // the method
	args.text() // the path
	kind := args.word("$read", "$write", "$destructive")
	ability := entry{name: toolName(name), title: label, description: description, kind: strings.TrimPrefix(kind, "$")}
	if args.more() {
		args.word("true", "false") // whether it reads every page
	}
	if args.more() {
		rule := args.word("AbilityDefinition::ESTIMATE_FOR_RUN", "AbilityDefinition::ESTIMATE_FOR_TAKE")
		ability.estimate = strings.ToLower(strings.TrimPrefix(rule, "AbilityDefinition::ESTIMATE_FOR_"))
	}
	if args.err == nil && args.more() {
		args.fail("the end")
	}
	return ability, args.err
}

// phpArgs reads the arguments of a PHP call one after the other. The first
// thing it does not know ends the reading with err.
type phpArgs struct {
	rest string
	err  error
}

func (a *phpArgs) fail(want string) {
	if a.err == nil {
		a.err = fmt.Errorf("want %s at %.60q", want, a.rest)
	}
}

// take reads text when it comes next, after any white space.
func (a *phpArgs) take(text string) bool {
	rest := strings.TrimLeft(a.rest, " \t\r\n")
	if a.err != nil || !strings.HasPrefix(rest, text) {
		return false
	}
	a.rest = rest[len(text):]
	return true
}

// more reports whether another argument follows.
func (a *phpArgs) more() bool {
	return a.err == nil && !strings.HasPrefix(strings.TrimLeft(a.rest, " \t\r\n"), ")")
}

// end reads what follows an argument: a comma, or nothing before the
// closing bracket.
func (a *phpArgs) end() {
	if !a.take(",") && a.more() {
		a.fail("a comma or a closing bracket")
	}
}

// quoted reads a single-quoted string, in which only \' and \\ are escapes.
func (a *phpArgs) quoted() string {
	if !a.take("'") {
		a.fail("a single-quoted string")
		return ""
	}
	var text strings.Builder
	for i := 0; i < len(a.rest); i++ {
		switch c := a.rest[i]; {
		case c == '\\' && i+1 < len(a.rest) && (a.rest[i+1] == '\'' || a.rest[i+1] == '\\'):
			i++
			text.WriteByte(a.rest[i])
		case c == '\'':
			a.rest = a.rest[i+1:]
			return text.String()
		default:
			text.WriteByte(c)
		}
	}
	a.fail("the end of a string")
	return ""
}

// text reads a plain string argument.
func (a *phpArgs) text() string {
	text := a.quoted()
	a.end()
	return text
}

// translated reads __( '…', 'sitechorus' ).
func (a *phpArgs) translated() string {
	if !a.take("__(") {
		a.fail("__( '…', 'sitechorus' )")
		return ""
	}
	text := a.text()
	if a.quoted() != "sitechorus" || !a.take(")") {
		a.fail("__( '…', 'sitechorus' )")
	}
	a.end()
	return text
}

// word reads one of the given words.
func (a *phpArgs) word(words ...string) string {
	for _, word := range words {
		if a.take(word) {
			a.end()
			return word
		}
	}
	a.fail("one of " + strings.Join(words, ", "))
	return ""
}

// TestComparisonFindsEveryDrift changes a copy of the plugin's table in
// each way that matters: every change must be reported, and nothing else.
func TestComparisonFindsEveryDrift(t *testing.T) {
	tools, table := serverTools(t), pluginAbilities(t)
	if len(table) != len(allTools) {
		t.Fatalf("%d abilities read, want %d", len(table), len(allTools))
	}
	index := func(tool string) int {
		return slices.IndexFunc(table, func(e entry) bool { return e.name == tool })
	}
	for _, tc := range []struct {
		name   string
		change func(abilities []entry) []entry
		// want has one text per problem, in order.
		want []string
	}{
		{"unchanged", func(a []entry) []entry { return a }, nil},
		{"a renamed ability", func(a []entry) []entry {
			a[index("sitechorus_list_editions")].name = "sitechorus_list_languages"
			return a
		}, []string{"The tool sitechorus_list_editions has no ability sitechorus/list-editions.", "The ability sitechorus/list-languages has no tool sitechorus_list_languages."}},
		{"a new title", func(a []entry) []entry {
			a[index("sitechorus_get_job")].title = "One run"
			return a
		}, []string{"The tool sitechorus_get_job and the ability sitechorus/get-job differ in their title:\n  tool:    \"One translation run\"\n  ability: \"One run\""}},
		{"a reworded description", func(a []entry) []entry {
			a[index("sitechorus_get_job")].description += " It costs nothing."
			return a
		}, []string{"The tool sitechorus_get_job and the ability sitechorus/get-job differ in their description:"}},
		{"another tool named in a description", func(a []entry) []entry {
			e := &a[index("sitechorus_estimate_job")]
			e.description = strings.Replace(e.description, "sitechorus/create-job", "sitechorus/get-sync", 1)
			return a
		}, []string{"The tool sitechorus_estimate_job and the ability sitechorus/estimate-job differ in their description:"}},
		{"a changed kind", func(a []entry) []entry {
			a[index("sitechorus_launch_edition")].kind = "write"
			return a
		}, []string{"The tool sitechorus_launch_edition and the ability sitechorus/launch-edition differ in their kind:\n  tool:    \"destructive\"\n  ability: \"write\""}},
		{"a paid-source rule that is gone", func(a []entry) []entry {
			a[index("sitechorus_create_job")].estimate = ""
			return a
		}, []string{"The tool sitechorus_create_job and the ability sitechorus/create-job differ in their paid-source rule:\n  tool:    \"run\"\n  ability: \"\""}},
		{"a new paid-source rule", func(a []entry) []entry {
			a[index("sitechorus_set_string")].estimate = "run"
			return a
		}, []string{"The tool sitechorus_set_string and the ability sitechorus/set-string differ in their paid-source rule:"}},
		{"a missing ability", func(a []entry) []entry {
			return slices.Delete(a, index("sitechorus_cancel_job"), index("sitechorus_cancel_job")+1)
		}, []string{"The tool sitechorus_cancel_job has no ability sitechorus/cancel-job."}},
		{"an extra ability", func(a []entry) []entry {
			return append(a, entry{name: "sitechorus_list_menus", title: "Menus", description: "The site's menus.", kind: "read"})
		}, []string{"The ability sitechorus/list-menus has no tool sitechorus_list_menus."}},
		{"another order", func(a []entry) []entry {
			a[0], a[1] = a[1], a[0]
			return a
		}, []string{"The abilities come in another order than the tools:"}},
		{"a known difference that is settled", func(a []entry) []entry {
			tool := tools[slices.IndexFunc(tools, func(e entry) bool { return e.name == "sitechorus_get_segments" })]
			a[index("sitechorus_get_segments")].description = inAbilityNames(tool.description)
			return a
		}, []string{"The tool sitechorus_get_segments and the ability sitechorus/get-segments no longer differ in their description: remove it from the list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			problems := compare(tools, tc.change(slices.Clone(table)), knownDifferences)
			if len(problems) != len(tc.want) {
				t.Fatalf("%d problems, want %d:\n%s", len(problems), len(tc.want), strings.Join(problems, "\n"))
			}
			for i, want := range tc.want {
				if !strings.HasPrefix(problems[i], want) {
					t.Errorf("problem %d:\n%s\nwant:\n%s", i+1, problems[i], want)
				}
			}
		})
	}
}

// TestParseAbilities covers the forms a definition may have, and that any
// other form is an error rather than a wrong or missing ability.
func TestParseAbilities(t *testing.T) {
	const paid = `new AbilityDefinition(
		'sitechorus/create-job',
		__( 'Start a run', 'sitechorus' ),
		__( 'The site\'s run, in C:\\runs or a\b.', 'sitechorus' ),
		'POST', '/jobs', $write, false, AbilityDefinition::ESTIMATE_FOR_RUN
	),`
	const plain = `new AbilityDefinition( 'sitechorus/get-job', __( 'One run', 'sitechorus' ), __( 'A run.', 'sitechorus' ), 'GET', '/jobs/{id}', $read, ),`
	got, err := parseAbilities("<?php return array( " + paid + plain + " );")
	want := []entry{
		{name: "sitechorus_create_job", title: "Start a run", description: `The site's run, in C:\runs or a\b.`, kind: "write", estimate: "run"},
		{name: "sitechorus_get_job", title: "One run", description: "A run.", kind: "read"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v\nwant %+v", got, err, want)
	}
	for name, table := range map[string]string{
		"no definitions":      "<?php return array();",
		"joined strings":      strings.Replace(plain, "'A run.'", "'A ' . 'run.'", 1),
		"sprintf":             strings.Replace(plain, "__( 'A run.', 'sitechorus' )", "sprintf( __( 'A run.', 'sitechorus' ) )", 1),
		"double quotes":       strings.Replace(plain, "'A run.'", `"A run."`, 1),
		"another text domain": strings.Replace(plain, "'A run.', 'sitechorus'", "'A run.', 'other'", 1),
		"named arguments":     strings.Replace(plain, "'sitechorus/get-job'", "name: 'sitechorus/get-job'", 1),
		"an unknown kind":     strings.Replace(plain, "$read", "$dangerous", 1),
		"an unknown rule":     strings.Replace(paid, "ESTIMATE_FOR_RUN", "ESTIMATE_FOR_ALL", 1),
		"one more argument":   strings.Replace(paid, "ESTIMATE_FOR_RUN", "ESTIMATE_FOR_RUN, 'more'", 1),
		"an open string":      strings.TrimSuffix(strings.Split(plain, "'A run.'")[0]+"'A run.", "\n"),
	} {
		if got, err := parseAbilities(table); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}
