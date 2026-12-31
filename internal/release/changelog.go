package release

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var changelogHeading = regexp.MustCompile(`(?m)^## (.*)$`)

// Notes returns what CHANGELOG.md says about version, for the release's
// page. The version must be the newest in the changelog, with its date
// ("## 0.2.0 - 2026-12-01"), and no entry may still wait under
// "## Unreleased".
func Notes(changelog, version string) (string, error) {
	changelog = strings.ReplaceAll(changelog, "\r\n", "\n")
	headings := changelogHeading.FindAllStringSubmatchIndex(changelog, -1)
	for i, h := range headings {
		end := len(changelog)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		title, text := strings.TrimSpace(changelog[h[2]:h[3]]), strings.TrimSpace(changelog[h[1]:end])
		if title == "Unreleased" {
			if text != "" {
				return "", fmt.Errorf("the changelog still has entries under \"## Unreleased\". Put them under \"## %s - <date>\" first", version)
			}
			continue
		}
		name, date, dated := strings.Cut(title, " - ")
		if name != version {
			return "", fmt.Errorf("the newest version in the changelog is %q, not %s", title, version)
		}
		if _, err := time.Parse(time.DateOnly, date); !dated || err != nil {
			return "", fmt.Errorf("the changelog heading \"## %s\" needs the release date, such as \"## %s - 2026-12-01\"", title, version)
		}
		if text == "" {
			return "", fmt.Errorf("the changelog says nothing about %s", version)
		}
		return text + "\n", nil
	}
	return "", fmt.Errorf("the changelog has no section for %s", version)
}
