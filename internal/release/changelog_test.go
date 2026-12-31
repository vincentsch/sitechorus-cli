package release

import (
	"strings"
	"testing"
)

func TestNotes(t *testing.T) {
	const older = "\n## 0.1.0 - 2026-12-01\n\n- First.\n"
	for name, changelog := range map[string]string{
		"newest version":               "# Changelog\n\n## 0.2.0 - 2026-12-29\n\n### New\n\n- Second.\n" + older,
		"an empty Unreleased":          "# Changelog\n\n## Unreleased\n\n## 0.2.0 - 2026-12-29\n\n### New\n\n- Second.\n" + older,
		"line endings from Windows":    strings.ReplaceAll("# Changelog\n\n## 0.2.0 - 2026-12-29\n\n### New\n\n- Second.\n"+older, "\n", "\r\n"),
		"the only version, at its end": "## 0.2.0 - 2026-12-29\n### New\n\n- Second.",
	} {
		if got, err := Notes(changelog, "0.2.0"); err != nil || got != "### New\n\n- Second.\n" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	for name, tc := range map[string]struct{ changelog, want string }{
		"entries wait":       {"## Unreleased\n\n- Third.\n\n## 0.2.0 - 2026-12-29\n\n- Second.\n", "still has entries"},
		"only Unreleased":    {"# Changelog\n\n## Unreleased\n\n- Second.\n", "still has entries"},
		"another version":    {"## 0.3.0 - 2026-12-30\n\n- Third.\n\n## 0.2.0 - 2026-12-29\n\n- Second.\n", `is "0.3.0 - 2026-12-30", not 0.2.0`},
		"a longer version":   {"## 0.2.0-rc.1 - 2026-12-29\n\n- Second.\n", "not 0.2.0"},
		"no date":            {"## 0.2.0\n\n- Second.\n", "needs the release date"},
		"a date in words":    {"## 0.2.0 - today\n\n- Second.\n", "needs the release date"},
		"nothing about it":   {"## 0.2.0 - 2026-12-29\n" + older, "says nothing"},
		"an empty changelog": {"# Changelog\n", "no section"},
	} {
		if got, err := Notes(tc.changelog, "0.2.0"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}
