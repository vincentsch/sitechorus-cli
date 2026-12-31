// Package version holds the build metadata reported by `sitechorus version`
// and sent in the User-Agent header.
package version

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// Version and Commit may be supplied with -ldflags -X.
var Version string
var Commit string

func init() {
	info, _ := debug.ReadBuildInfo()
	Version, Commit = resolve(Version, Commit, info)
}

// Go stamps untagged checkouts with a pseudo-version, even for local builds.
var sourceVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+-.*[0-9]{14}-[0-9a-f]+(?:\+dirty)?$`)

// shortCommit is the length of a commit hash shown to people.
const shortCommit = 7

func resolve(toolVersion, commit string, info *debug.BuildInfo) (string, string) {
	if info != nil {
		revision := ""
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				revision = setting.Value
				break
			}
		}
		if toolVersion == "" {
			toolVersion = info.Main.Version
			if revision != "" && sourceVersion.MatchString(toolVersion) {
				toolVersion = "dev"
			}
		}
		if commit == "" {
			commit = revision
		}
	}
	if toolVersion == "" || toolVersion == "(devel)" {
		toolVersion = "dev"
	}
	if commit == "" {
		commit = "dev"
	}
	if len(commit) > shortCommit && isHex(commit) {
		commit = commit[:shortCommit]
	}
	return strings.TrimPrefix(toolVersion, "v"), commit
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}
