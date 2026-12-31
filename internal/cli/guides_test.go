package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// guides are the files that teach people and agents the commands.
var guides = []string{
	".agents/skills/sitechorus/SKILL.md",
	"docs/agents.md",
	"AGENTS.md",
}

var (
	fence      = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	invocation = regexp.MustCompile(`(?:^|[\s(])sitechorus((?:[ \t]+[^\s]+)*)`)
)

// commandLines are the pieces of code in a guide that may name commands:
// the lines of fenced blocks (only the "$ " lines when a block has a
// prompt) and inline code.
func commandLines(text string) []string {
	var lines []string
	for _, m := range fence.FindAllStringSubmatch(text, -1) {
		block := strings.Split(m[1], "\n")
		prompted := false
		for _, l := range block {
			if strings.HasPrefix(l, "$ ") {
				prompted = true
			}
		}
		for _, l := range block {
			if !prompted || strings.HasPrefix(l, "$ ") {
				lines = append(lines, strings.TrimPrefix(l, "$ "))
			}
		}
	}
	rest := fence.ReplaceAllString(text, "")
	for _, m := range inlineCode.FindAllStringSubmatch(rest, -1) {
		lines = append(lines, m[1])
	}
	return lines
}

// cliInvocations are the arguments of each sitechorus command in a line.
// A WP-CLI command, such as the server's wp sitechorus seo check --again
// that a next step can name, is not one of them.
func cliInvocations(line string) []string {
	var args []string
	for _, m := range invocation.FindAllStringSubmatchIndex(line, -1) {
		if strings.HasSuffix(strings.TrimRight(line[:m[0]+1], " \t"), "wp") {
			continue
		}
		args = append(args, line[m[2]:m[3]])
	}
	return args
}

// stopWords end a command line.
func stopWord(tok string) bool {
	switch tok {
	case ">", "|", "&&", ";", "#", "--", "\\":
		return true
	}
	return strings.HasPrefix(tok, ">") || strings.HasPrefix(tok, "…")
}

// checkInvocation walks one "sitechorus …" line through the command tree.
// Words name subcommands until a command without subcommands is reached;
// every --flag must exist on the command reached so far. A closing ")"
// ends the command, as in created=$(sitechorus auth token create --json).
func checkInvocation(root *cobra.Command, line string) []string {
	var problems []string
	cmd := root
	words := true
	for _, tok := range commandWords(line) {
		tok = strings.Trim(tok, "[]")
		if tok == "" {
			continue
		}
		if stopWord(tok) {
			break
		}
		if strings.HasPrefix(tok, "-") {
			words = false
			for _, f := range strings.Split(tok, "|") {
				name := strings.TrimLeft(strings.SplitN(f, "=", 2)[0], "-")
				if name == "" {
					continue
				}
				if cmd.Flags().Lookup(name) == nil && cmd.InheritedFlags().Lookup(name) == nil && cmd.PersistentFlags().Lookup(name) == nil {
					problems = append(problems, cmd.CommandPath()+" has no --"+name)
				}
			}
			continue
		}
		if strings.HasPrefix(tok, "<") && words {
			// A placeholder such as <command> stands for any command.
			break
		}
		if !words || !cmd.HasSubCommands() {
			if cmd == root {
				problems = append(problems, "sitechorus has no command "+tok)
			}
			words = false
			continue
		}
		var next *cobra.Command
		for _, name := range strings.Split(tok, "|") {
			sub, _, err := cmd.Find([]string{name})
			if err != nil || sub == cmd || sub.Name() != name {
				problems = append(problems, cmd.CommandPath()+" has no command "+name)
				continue
			}
			next = sub
		}
		if next == nil {
			break
		}
		cmd = next
	}
	return problems
}

// commandWords are the words of one command line. A word that ends in ")"
// closes a command substitution, as --json) in created=$(sitechorus auth
// token create --json) && …, so it is the command's last word, without
// the bracket.
func commandWords(line string) []string {
	fields := strings.Fields(line)
	for i, tok := range fields {
		if word, closed := strings.CutSuffix(tok, ")"); closed {
			return append(fields[:i:i], word)
		}
	}
	return fields
}

func TestGuidesNameRealCommands(t *testing.T) {
	root := testApp().Root()
	for _, guide := range guides {
		data, err := os.ReadFile(filepath.Join("..", "..", guide))
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, line := range commandLines(string(data)) {
			for _, args := range cliInvocations(line) {
				checked++
				for _, p := range checkInvocation(root, args) {
					t.Errorf("%s: `sitechorus%s`: %s", guide, args, p)
				}
			}
		}
		if checked < 10 {
			t.Errorf("%s: only %d commands found; the check may not be reading the guide", guide, checked)
		}
	}
}

func TestGuideCheckFindsDrift(t *testing.T) {
	root := testApp().Root()
	for line, want := range map[string]string{
		" segments fetch 41":                "sitechorus segments has no command fetch",
		" segments get 41 --only-changed":   "sitechorus segments get has no --only-changed",
		" frobnicate":                       "sitechorus has no command frobnicate",
		" conflicts list|settle 41":         "sitechorus conflicts has no command settle",
		" conflicts resolve --keep|--maybe": "sitechorus conflicts resolve has no --maybe",
		// A closing bracket ends the command, but its last flag still counts.
		" auth token create --name CI --scopes read --jsn) && printf '%s\\n' \"$created\"": "sitechorus auth token create has no --jsn",
	} {
		got := checkInvocation(root, line)
		if len(got) != 1 || got[0] != want {
			t.Errorf("%q: got %v, want %q", line, got, want)
		}
	}
	for _, line := range []string{
		" segments get 41 --edition fr --json > todo.json",
		" login <url>",
		" mcp serve --site shop",
		" translate --edition fr --status missing --source wordpress-ai --confirm-estimate <id> --yes",
		" conflicts list|resolve",
		// The skill file's token check reads the new token inside the same
		// shell command; the words after the closing bracket are the shell's.
		" auth token create --name CI --scopes read --json) && printf '%s\\n' \"$created\" &&",
	} {
		if got := checkInvocation(root, line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}

// Markers of the guide bullets that name the writes with and without
// --idempotency-key.
const (
	idempotentWrites = "- Writes that take `--idempotency-key <key>`:"
	plainWrites      = "- Writes that take no `--idempotency-key`:"
)

// namedCommands reads the command paths a guide bullet lists after its
// marker, up to the end of its first line: `editions create|update` names
// editions create and editions update.
func namedCommands(text, marker string) ([]string, bool) {
	i := strings.Index(text, marker)
	if i < 0 {
		return nil, false
	}
	line := text[i+len(marker):]
	if end := strings.IndexByte(line, '\n'); end >= 0 {
		line = line[:end]
	}
	var out []string
	for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
		words := strings.Fields(m[1])
		if len(words) == 0 {
			continue
		}
		head := strings.Join(words[:len(words)-1], " ")
		for _, last := range strings.Split(words[len(words)-1], "|") {
			out = append(out, strings.TrimSpace(head+" "+last))
		}
	}
	return out, true
}

// writeCommands lists the command paths, without the program name, that
// take --idempotency-key and the mutating ones that do not.
func writeCommands(root *cobra.Command) (keyed, plain []string) {
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		path := strings.TrimPrefix(c.CommandPath(), root.Name()+" ")
		switch {
		case c.Flags().Lookup("idempotency-key") != nil:
			keyed = append(keyed, path)
		case c.Annotations[rungrad.AnnotationMutates] == "true":
			plain = append(plain, path)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	sort.Strings(keyed)
	sort.Strings(plain)
	return keyed, plain
}

// The skill file and the agent guide name exactly the writes that take
// --idempotency-key, and those that do not, so neither list can drift from
// the commands.
func TestGuidesNameTheIdempotentWrites(t *testing.T) {
	keyed, plain := writeCommands(testApp().Root())
	for _, guide := range []string{".agents/skills/sitechorus/SKILL.md", "docs/agents.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", guide))
		if err != nil {
			t.Fatal(err)
		}
		for _, list := range []struct {
			marker string
			want   []string
		}{{idempotentWrites, keyed}, {plainWrites, plain}} {
			got, ok := namedCommands(string(data), list.marker)
			if !ok {
				t.Errorf("%s: no bullet starting %q", guide, list.marker)
				continue
			}
			sort.Strings(got)
			if strings.Join(got, ", ") != strings.Join(list.want, ", ") {
				t.Errorf("%s: %q names\n  %s\nbut the commands are\n  %s", guide, list.marker, strings.Join(got, ", "), strings.Join(list.want, ", "))
			}
		}
	}
}

func TestCLIInvocationsLeaveOutWPCLI(t *testing.T) {
	for line, want := range map[string]string{
		"wp sitechorus seo check --again":   "",
		"sitechorus seo check-again --wait": " seo check-again --wait",
		"x=$(sitechorus seo check)":         " seo check)",
	} {
		if got := strings.Join(cliInvocations(line), "|"); got != want {
			t.Errorf("%q: read %q, want %q", line, got, want)
		}
	}
}

func TestIdempotentWritesCheckFindsDrift(t *testing.T) {
	text := idempotentWrites + " `editions create|delete`, `sync`.\n"
	got, _ := namedCommands(text, idempotentWrites)
	if strings.Join(got, ",") != "editions create,editions delete,sync" {
		t.Fatalf("read %v", got)
	}
	keyed, plain := writeCommands(testApp().Root())
	if !slices.Contains(keyed, "auth token revoke") || slices.Contains(keyed, "auth token create") || !slices.Contains(plain, "auth token create") {
		t.Fatalf("keyed %v\nplain %v", keyed, plain)
	}
}

// pluginGuideCommands are the sitechorus commands the plugin's site guide
// (src/Api/Guide.php at plugin commit 5b553c9, as a lab of that commit
// serves it in both variants) tells agents to run, in its order, with its
// placeholders and the lab's address as example.com. Each must exist, or
// the guide sends agents to commands that fail. The guide's WP-CLI
// commands (wp sitechorus …) are left out.
var pluginGuideCommands = []string{
	" editions list --json",
	" sources list --json",
	" sources show <id> --json",
	" login https://example.com --no-browser",
	" login https://example.com",
	" login https://example.com --no-browser --scope read,write,translate,manage",
	" auth token create",
	" auth token list",
	" auth token revoke <id>",
	" translate --all",
	" equivalents set",
	" media",
	" seo check",
	" content list --search \"<words>\" --json",
	" status --json",
	" export --out <file>",
	" menus list --json",
	" menus translate <id> --edition de --dry-run --json",
	" menus texts set <id> --edition de --set 812.title=<text>",
	" strings list --json",
	" strings scan",
	" strings set <id> --edition de --text \"<text>\"",
	" segments get <id> --edition de --json",
	" segments apply <id> --edition de --file done.json --dry-run --json",
	" diff <id> --edition de --json",
	" translate --edition de --status missing --source wordpress-ai --dry-run --json",
	" jobs wait <id> --json",
	" content list --edition de --status outdated --json",
	" sync <id> --edition de --apply-pending",
	" conflicts resolve <id> --edition de --part <key> --keep",
	" mark-up-to-date <id> --edition de",
}

func TestPluginGuideNamesRealCommands(t *testing.T) {
	root := testApp().Root()
	for _, line := range pluginGuideCommands {
		for _, p := range checkInvocation(root, line) {
			t.Errorf("`sitechorus%s`: %s", line, p)
		}
	}
	// The fake site's guide follows the plugin's: it names every command
	// the plugin's guide names, and every command it names exists too.
	srv := fakesite.Start(t, fakesite.Options{})
	res := run(t, loggedIn(srv.URL), "guide")
	text := strings.ReplaceAll(res.Stdout, srv.URL, "https://example.com")
	for _, line := range pluginGuideCommands {
		if !strings.Contains(text, "sitechorus"+line) {
			t.Errorf("the fake guide does not name `sitechorus%s`", line)
		}
	}
	checked := 0
	for _, line := range commandLines(res.Stdout) {
		for _, args := range cliInvocations(line) {
			checked++
			for _, p := range checkInvocation(root, args) {
				t.Errorf("fake guide: `sitechorus%s`: %s", args, p)
			}
		}
	}
	if checked < 5 {
		t.Fatalf("only %d commands in the fake guide:\n%s", checked, res.Stdout)
	}
}

// A guide that shows a command needing the manage scope also shows the
// login that asks for it, because the default login leaves manage out.
func TestGuidesAskForManageWhereTheyNeedIt(t *testing.T) {
	// Every command of the plugin's manage scope: languages and their
	// market details, settings, translation sources, the strings scan, the
	// switcher's placement, imports, the export and personal access tokens.
	needsManage := []string{
		"editions create", "editions update", "editions launch", "editions hide", "editions reorder", "editions delete",
		"editions market set", "editions market clear",
		"settings set", "sources set", "sources test", "strings scan", "switcher place", "import polylang", "export", "auth token create",
	}
	for _, guide := range append(append([]string{}, guides...), "README.md", "docs/quickstart.md", "docs/auth.md") {
		data, err := os.ReadFile(filepath.Join("..", "..", guide))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, cmd := range needsManage {
			if strings.Contains(text, "sitechorus "+cmd) && !strings.Contains(text, "--scope read,write,translate,manage") {
				t.Errorf("%s shows sitechorus %s, which needs manage, but no login with --scope read,write,translate,manage", guide, cmd)
				break
			}
		}
	}
}

// Agents pick their login's scopes from the lists of what manage covers,
// so every such list, in the guides and in the help of every command,
// names the market details and the export: a login without manage ends a
// market change or an export with exit 4, and the person has to approve a
// second login.
func TestManageListsNameMarketsAndTheExport(t *testing.T) {
	files := append(append([]string{}, guides...), "README.md", "docs/quickstart.md", "docs/auth.md", "docs/release-notes-draft.md")
	helps, err := filepath.Glob(filepath.Join("..", "..", "testdata", "help", "*.txt"))
	if err != nil || len(helps) == 0 {
		t.Fatalf("no help goldens: %v", err)
	}
	lists := 0
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		lists += checkManageLists(t, file, string(data))
	}
	for _, help := range helps {
		data, err := os.ReadFile(help)
		if err != nil {
			t.Fatal(err)
		}
		lists += checkManageLists(t, "help "+filepath.Base(help), string(data))
	}
	// The guides, the docs, and the help of login and auth token create
	// hold at least ten such lists.
	t.Logf("%d lists of what manage covers", lists)
	if lists < 10 {
		t.Errorf("found only %d lists of what manage covers", lists)
	}
}

// manageScope are the words that name manage as a scope, not as the verb
// of a command's description such as "manage tokens".
var manageScope = []string{"`manage`", "manage covers", "manage permission", "manage scope", "needs manage", "need manage", "add manage", "--scope"}

// manageAreas are the things a list of what manage covers names, each in
// the words the guides use for it.
var manageAreas = [][]string{
	{"languages", "a language"},
	{"settings"},
	{"translation source", "sources"},
	{"imports", "importing"},
	{"tokens"},
}

// checkManageLists finds the paragraphs of text that say what manage
// covers, as paragraphs that name the manage scope and at least three of
// its areas, reports each that leaves out the market details or the
// export, and counts them.
func checkManageLists(t *testing.T, where, text string) int {
	t.Helper()
	lists := 0
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		p := strings.ToLower(strings.Join(strings.Fields(paragraph), " "))
		if !slices.ContainsFunc(manageScope, func(w string) bool { return strings.Contains(p, w) }) {
			continue
		}
		areas := 0
		for _, words := range manageAreas {
			if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(p, w) }) {
				areas++
			}
		}
		if areas < 3 {
			continue
		}
		lists++
		for _, name := range []string{"market details", "export"} {
			if !strings.Contains(p, name) {
				first, _, _ := strings.Cut(strings.TrimSpace(paragraph), "\n")
				t.Errorf("%s: a list of what manage covers leaves out the %s: %q", where, name, first)
			}
		}
	}
	return lists
}
