// Package release describes sitechorus releases: the archive names, the
// platforms they are built for and manifest.json, the one file that the
// release build, the installer and `sitechorus update --check` share.
package release

import (
	"fmt"
	"regexp"
	"strings"
)

// DefaultBaseURL is the website folder that says which version is the
// newest. It holds two small files: manifest.json and install.sh.
const DefaultBaseURL = "https://www.sitechorus.com/cli/"

// BaseURLEnv names the environment variable that replaces DefaultBaseURL.
const BaseURLEnv = "SITECHORUS_RELEASES_URL"

// DefaultDownloadsURL is where the archives and SHA256SUMS of every version
// live: the GitHub releases, each in a folder named after its tag. The
// build's DOWNLOADS_URL replaces it in the manifest, and scripts/install.sh
// holds the same address for the versions the manifest does not name.
const DefaultDownloadsURL = "https://github.com/vincentsch/sitechorus-cli/releases/download/"

// releasePages is where a person finds the files of one version.
const releasePages = "https://github.com/vincentsch/sitechorus-cli/releases/tag/"

// Name is the program's name in archives and the manifest.
const Name = "sitechorus"

// Platform is one operating system and architecture a release is built for.
type Platform struct {
	OS   string
	Arch string
}

// Key names the platform in the manifest's assets, such as linux_amd64.
func (p Platform) Key() string { return p.OS + "_" + p.Arch }

// Binary is the program's file name on the platform.
func (p Platform) Binary() string {
	if p.OS == "windows" {
		return Name + ".exe"
	}
	return Name
}

// Platforms are the six targets of every release.
var Platforms = []Platform{
	{"linux", "amd64"}, {"linux", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
	{"windows", "amd64"}, {"windows", "arm64"},
}

// Folder is the name of the one folder inside an archive, which is also the
// archive's name without its extension: sitechorus_0.2.0_linux_amd64.
func Folder(version string, p Platform) string {
	return fmt.Sprintf("%s_%s_%s_%s", Name, version, p.OS, p.Arch)
}

// Archive is the archive's file name: .zip for Windows, .tar.gz otherwise.
func Archive(version string, p Platform) string {
	if p.OS == "windows" {
		return Folder(version, p) + ".zip"
	}
	return Folder(version, p) + ".tar.gz"
}

// Manifest is manifest.json.
type Manifest struct {
	Name       string           `json:"name"`
	Version    string           `json:"version"`
	ReleasedAt string           `json:"released_at"`
	Assets     map[string]Asset `json:"assets"`
}

// Asset is one platform's archive in the manifest.
type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// BaseURL is base with exactly one trailing slash, or DefaultBaseURL when
// base is empty.
func BaseURL(base string) string { return folderURL(base, DefaultBaseURL) }

func folderURL(address, otherwise string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return otherwise
	}
	return strings.TrimRight(address, "/") + "/"
}

// ManifestURL is the address of the newest version's manifest.
func ManifestURL(base string) string { return BaseURL(base) + "manifest.json" }

// Tag is the Git tag, and with it the GitHub release, of a version.
func Tag(version string) string { return "v" + version }

// AssetURL is the address of a file of one version under downloads, or
// under DefaultDownloadsURL when downloads is empty.
func AssetURL(downloads, version, file string) string {
	return folderURL(downloads, DefaultDownloadsURL) + Tag(version) + "/" + file
}

// PageURL is the page of one version's GitHub release.
func PageURL(version string) string { return releasePages + Tag(version) }

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$`)

// CheckVersion accepts versions such as 0.2.0 or 0.3.0-rc.1, with or
// without a leading v, and returns them without it.
func CheckVersion(v string) (string, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if !versionPattern.MatchString(v) {
		return "", fmt.Errorf("%q is not a release version. Use a version such as 0.2.0", v)
	}
	return v, nil
}
