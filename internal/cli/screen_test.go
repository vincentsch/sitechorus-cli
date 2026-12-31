package cli

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"io"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vincentsch/rungrad/testutil"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

func TestCleanText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain text", "Über uns – 3 Seiten\n\tund mehr\n", "Über uns – 3 Seiten\n\tund mehr\n"},
		{"colour", "a\x1b[31mb\x1b[0mc", "abc"},
		{"erase and move", "a\x1b[2J\x1b[1;1Hb\x1b[?25lc\x1b[2 qd", "abcd"},
		{"window title", "a\x1b]0;owned\x07b\x1b]2;owned\x1b\\c", "abc"},
		{"clipboard", "a\x1b]52;c;b3duZWQ=\x07b", "ab"},
		{"link", "\x1b]8;;https://evil.test\x1b\\text\x1b]8;;\x1b\\", "text"},
		{"device control and other strings", "a\x1bPq#0\x1b\\b\x1b_x\x1b\\c\x1b^y\x1b\\d\x1bXz\x1b\\e", "abcde"},
		{"reset, charset and keypad", "a\x1bcb\x1b(0c\x1b=d\x1b7e", "abcde"},
		{"C1 characters", "a\u009b31mb\u009d0;owned\u009cc\u0090q\u009cd\u0084e", "abcde"},
		{"C1 bytes", "a\x9b31mb\x9d0;owned\x9cc", "abc"},
		{"other controls", "a\x00b\x07c\x08d\x7fe\x0ef", "abcdef"},
		{"line movers", "a\rb\vc\fd\u0085e\r\nf", "a b c d e\nf"},
		{"a title that never ends", "a\x1b]0;b\nc", "a0;b\nc"},
		{"a sequence cut off at the end", "a\x1b[", "a"},
		{"an escape at the end", "a\x1b", "a"},
		{"an escape before a letter that is no sequence", "a\x1bé", "aé"},
		{"invalid bytes", "a\xffb\xc3", "a\ufffdb\ufffd"},
	} {
		if got := cleanText(tc.in); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := cleanLine("a\x1b[2K\nb\tc"); got != "a b c" {
		t.Errorf("cleanLine: %q", got)
	}

	// Whatever comes in, nothing a terminal acts on comes out, and in JSON
	// nothing changes.
	rng := rand.New(rand.NewPCG(1, 2))
	parts := []string{"\x1b", "[", "]", "P", "\\", "3", ";", "m", " ", "\n", "\r", "\x07", "\x7f", "\u009b", "\u009c", "\u009d", "\x9b", "\x9d", "\xc2", "é", "x", "\x00"}
	for range 20000 {
		var b strings.Builder
		for range rng.IntN(12) {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		in := b.String()
		got := cleanText(in)
		if c := firstControl(got); c != "" || !utf8.ValidString(got) || cleanText(got) != got {
			t.Fatalf("%q became %q", in, got)
		}
		doc := []byte("{" + strconv.Quote("k") + ":" + string(mustJSON(in)) + "}")
		escaped := escapeJSON(doc)
		var before, after map[string]string
		if json.Unmarshal(doc, &before) != nil || json.Unmarshal(escaped, &after) != nil || before["k"] != after["k"] || firstControl(string(escaped)) != "" {
			t.Fatalf("%q became %q", doc, escaped)
		}
	}
	if got := string(escapeJSON([]byte("{\"a\":\"\x7f\u009b\x9b\"}"))); got != `{"a":"\u007f\u009b\ufffd"}` {
		t.Errorf("escapeJSON: %s", got)
	}
}

// firstControl is the first character of s a terminal would act on, quoted;
// empty when there is none. Newlines and tabs are part of every layout.
func firstControl(s string) string {
	for i := 0; i < len(s); {
		r, size := runeAt(s, i)
		if isControl(r) && r != '\n' && r != '\t' {
			return strconv.Quote(s[max(i-20, 0):min(i+20, len(s))])
		}
		i += size
	}
	return ""
}

// hostile is what hostileText adds to a site's text: a colour, erasing the
// screen, a window title and a clipboard write in the forms a terminal
// knows, and the characters that move the cursor.
const hostile = "\x1b[35m\x1b[2J\x1b]0;owned\x07\x1b]52;c;owned\x1b\\\x1bPowned\x1b\\\u009b2J\u009d0;owned\u009c\x7f\x08\rHOSTILE\u009b35m"

// hostileText is a site whose every text for people carries hostile:
// each string with a space in it, and each title, name and label.
type hostileText struct{}

func (hostileText) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		return resp, err
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var body any
	if dec.Decode(&body) == nil {
		// json.Marshal leaves DEL and the C1 range as they are, as
		// WordPress's JSON_UNESCAPED_UNICODE does.
		if raw, err = json.Marshal(withHostile("", body)); err != nil {
			return nil, err
		}
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	resp.ContentLength = int64(len(raw))
	resp.Header.Set("Content-Length", strconv.Itoa(len(raw)))
	return resp, nil
}

func withHostile(key string, v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, value := range v {
			v[k] = withHostile(k, value)
		}
	case []any:
		for i, value := range v {
			v[i] = withHostile(key, value)
		}
	case string:
		if key == "title" || key == "name" || key == "label" || strings.Contains(v, " ") {
			return v + hostile
		}
	}
	return v
}

// screenCommands are commands that print a site's text in every way there
// is: views and tables, the raw document, a diff in colour, summaries, the
// progress line, notes on stderr and errors.
var screenCommands = []struct {
	args   []string
	exit   int
	before func(*fakesite.Site)
}{
	{[]string{"status"}, 0, nil},
	{[]string{"coverage"}, 0, nil},
	{[]string{"whoami"}, 0, nil},
	{[]string{"editions", "list"}, 0, nil},
	{[]string{"editions", "show", "de"}, 0, nil},
	{[]string{"editions", "delete", "es"}, 1, nil},
	{[]string{"editions", "create", "xx yy"}, 1, nil},
	{[]string{"content", "list"}, 0, nil},
	{[]string{"content", "show", "12"}, 0, nil},
	{[]string{"content", "show", "999"}, 5, nil},
	{[]string{"diff", "40", "--edition", "de"}, 0, nil},
	{[]string{"segments", "get", "12", "--edition", "de"}, 0, nil},
	{[]string{"conflicts", "list", "40", "--edition", "de"}, 0, nil},
	{[]string{"mark-up-to-date", "12", "--edition", "de", "--dry-run"}, 0, nil},
	{[]string{"translations", "unlink", "post", "12", "--dry-run"}, 0, nil},
	{[]string{"translate", "21", "23", "--edition", "de", "--source", "wordpress-ai"}, 1, nil},
	{[]string{"translate", "21", "23", "--edition", "de", "--source", "wordpress-ai", "--yes", "--wait"}, 0, nil},
	{[]string{"jobs", "list"}, 0, nil},
	{[]string{"sources", "list"}, 0, nil},
	{[]string{"strings", "list"}, 0, nil},
	{[]string{"strings", "scan", "--wait"}, 0, nil},
	{[]string{"menus", "list"}, 0, nil},
	{[]string{"site-texts", "get"}, 0, nil},
	{[]string{"settings", "get"}, 0, nil},
	{[]string{"activity"}, 0, nil},
	{[]string{"api", "get", "/content/post/12"}, 0, nil},
	{[]string{"export"}, 0, nil},
	{[]string{"seo", "check-again", "--wait"}, 0, nil},
	{[]string{"seo", "check"}, 0, nil},
	{[]string{"seo", "check-again", "--wait"}, 1, (*fakesite.Site).FailNextSEOCheck},
	{[]string{"doctor"}, 0, nil},
}

// ownCodes are the control characters the CLI writes itself: the colours of
// a diff, and the progress line's way back to its start and its erasing.
var ownCodes = strings.NewReplacer("\x1b[1m", "", "\x1b[31m", "", "\x1b[32m", "", "\x1b[36m", "", "\x1b[0m", "", "\r", "", "\x1b[K", "")

// TestSiteTextOnATerminal runs commands with stdout and stderr as
// terminals against a site whose texts try to control the terminal.
// rungrad cleans nothing then.
func TestSiteTextOnATerminal(t *testing.T) {
	srv := startRunsFake(t, fakesite.Options{})
	d := testDeps()
	d.transport = hostileText{}
	d.terminal = func(io.Writer) bool { return true }
	at := func(e env, args ...string) testutil.Result {
		dir := t.TempDir()
		return runApp(newApp(d), testutil.Options{
			LookupEnv: func(k string) (string, bool) {
				if k == "PAGER" {
					return "", true
				}
				v, ok := e[k]
				return v, ok
			},
			UserConfigDir:     func() (string, error) { return dir, nil },
			TerminalSet:       true,
			OutputTerminalSet: true,
			OutputTerminal:    true,
		}, args...)
	}
	shown := 0
	for _, tc := range screenCommands {
		if tc.before != nil {
			tc.before(srv.Site)
		}
		res := at(loggedIn(srv.URL), tc.args...)
		if res.Exit != tc.exit {
			t.Errorf("%v: exit %d\n%s%s", tc.args, res.Exit, res.Stdout, res.Stderr)
			continue
		}
		for stream, text := range map[string]string{"stdout": res.Stdout, "stderr": res.Stderr} {
			if c := firstControl(ownCodes.Replace(text)); c != "" {
				t.Errorf("%v: %s carries %s", tc.args, stream, c)
			}
			shown += strings.Count(text, "HOSTILE")
		}
	}
	if shown < 100 {
		t.Fatalf("only %d of the site's texts were shown", shown)
	}

	// The CLI's own colours and its progress line work, and the site's
	// text inside them does nothing.
	diff := at(loggedIn(srv.URL), "diff", "40", "--edition", "de").Stdout
	for _, code := range []string{"\x1b[1m---", "\x1b[36m@@", "\x1b[32m+", "\x1b[31m-"} {
		if !strings.Contains(diff, code) {
			t.Errorf("the diff lost its colour %q:\n%q", code, diff)
		}
	}
	progress := at(loggedIn(srv.URL), "seo", "check-again", "--wait").Stderr
	if !strings.HasPrefix(progress, "\r") || !strings.Contains(progress, "HOSTILE\x1b[K") || firstControl(ownCodes.Replace(progress)) != "" {
		t.Errorf("the progress line: %q", progress)
	}

	// So does a question, with what it is about.
	asked := runDeps(t, d, loggedIn(srv.URL), "2\n", true, "editions", "delete", "es", "--reassign-to", "de")
	if asked.Exit != 1 || !strings.Contains(asked.Stderr, "HOSTILE") || !strings.Contains(asked.Stderr, "About to ") || firstControl(asked.Stderr) != "" {
		t.Errorf("a question: exit %d %q", asked.Exit, asked.Stderr)
	}

	// Programs get the site's text unchanged, in JSON that is harmless on
	// a terminal too.
	for _, mode := range [][]string{{"--json"}, {"--jq", "."}} {
		res := at(loggedIn(srv.URL), with([]string{"content", "show", "12"}, mode...)...)
		title, _ := decodeObject(t, res.Stdout)["title"].(string)
		if c := firstControl(res.Stdout); c != "" || !strings.HasSuffix(title, "HOSTILE\u009b35m") {
			t.Errorf("%v: %s, title %q", mode, c, title)
		}
	}
	if res := at(loggedIn(srv.URL), "content", "show", "12", "--template", "{{.title}}"); firstControl(res.Stdout) != "" || !strings.Contains(res.Stdout, "HOSTILE") {
		t.Errorf("--template: %q", res.Stdout)
	}
	res := at(loggedIn(srv.URL), "content", "show", "999", "--json")
	if message, _ := decodeObject(t, res.Stderr)["error"].(string); firstControl(res.Stderr) != "" || !strings.HasSuffix(message, hostile) {
		t.Errorf("an error as JSON: %q", res.Stderr)
	}
	res = at(loggedIn(srv.URL), "seo", "check-again", "--wait", "--progress", "--json")
	if firstControl(res.Stderr) != "" {
		t.Errorf("events: %q", res.Stderr)
	}
}

// TestOnlyScreenWritesToTheTerminal keeps every command on the functions of
// screen.go, which take control characters out of what they print: nothing
// else calls rungrad's writers or writes to a stream itself. errors.go
// renders errors through cleanText, and the MCP server speaks to a program.
func TestOnlyScreenWritesToTheTerminal(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	writers := map[string]bool{
		"WriteResult": true, "WriteResultWithMeta": true, "WriteOutput": true, "WritePreview": true,
		"Infof": true, "Chooser": true, "ConfirmDestructive": true, "Stdout": true, "Stderr": true,
	}
	allowed := map[string][]string{
		"errors.go":  {"ctx.Stderr"},
		"mcp.go":     {"f.Stdout"},
		"wait.go":    {"f.Stderr"},      // asks whether stderr is a terminal
		"version.go": {"f.WriteOutput"}, // prints nothing of a site
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "screen.go" {
			continue
		}
		fset := gotoken.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			on, _ := sel.X.(*ast.Ident)
			call := sel.Sel.Name
			if on != nil {
				call = on.Name + "." + call
			}
			if !writers[sel.Sel.Name] && !(on != nil && on.Name == "fmt" && strings.HasPrefix(sel.Sel.Name, "Print")) {
				return true
			}
			for _, ok := range allowed[name] {
				if call == ok {
					return true
				}
			}
			t.Errorf("%s uses %s; print through screen.go instead", fset.Position(sel.Pos()), call)
			return true
		})
	}
}
