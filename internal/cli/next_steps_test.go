package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestNextStepsOfTheSiteAreCommands runs every command the plugin's
// documented errors name as their next step, against a site nobody can
// reach: each gets as far as asking the site, so its command, arguments
// and flags are right.
func TestNextStepsOfTheSiteAreCommands(t *testing.T) {
	data, err := os.ReadFile("../fakesite/testdata/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Examples map[string]struct {
				Value struct {
					Data struct {
						NextStep struct {
							CLI string `json:"cli"`
						} `json:"next_step"`
					} `json:"data"`
				} `json:"value"`
			} `json:"examples"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	named := map[string]string{}
	for code, example := range doc.Components.Examples {
		if command := example.Value.Data.NextStep.CLI; command != "" {
			named[command] = code
		}
	}
	if len(named) < 10 {
		t.Fatalf("only %d commands in the document", len(named))
	}
	nobody := loggedIn("http://127.0.0.1:1")
	t.Chdir(t.TempDir())
	writeJSONFile(t, "done.json", map[string]any{})
	for command, code := range named {
		args := strings.Fields(strings.NewReplacer("<edition>", "de", "<id>", "en").Replace(command))
		if args[0] != "sitechorus" {
			t.Errorf("%s: %q is not a sitechorus command", code, command)
			continue
		}
		res := run(t, nobody, append(args[1:], "--json")...)
		var answer struct{ Code, Error string }
		if err := json.Unmarshal([]byte(res.Stderr), &answer); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, res.Stderr)
		}
		if answer.Code == codeUsage {
			t.Errorf("%s names %q: refused with %q", code, command, answer.Error)
		}
	}
}
