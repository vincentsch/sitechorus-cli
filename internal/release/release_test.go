package release

import "testing"

func TestNames(t *testing.T) {
	linux := Platform{"linux", "amd64"}
	windows := Platform{"windows", "arm64"}
	if got := Archive("0.2.0", linux); got != "sitechorus_0.2.0_linux_amd64.tar.gz" {
		t.Errorf("linux archive %q", got)
	}
	if got := Archive("0.2.0", windows); got != "sitechorus_0.2.0_windows_arm64.zip" {
		t.Errorf("windows archive %q", got)
	}
	if linux.Binary() != "sitechorus" || windows.Binary() != "sitechorus.exe" || windows.Key() != "windows_arm64" {
		t.Errorf("binaries %q %q", linux.Binary(), windows.Binary())
	}
	if len(Platforms) != 6 {
		t.Errorf("%d platforms", len(Platforms))
	}
}

func TestAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"":                           DefaultBaseURL,
		"https://example.test/cli":   "https://example.test/cli/",
		"https://example.test/cli//": "https://example.test/cli/",
	} {
		if got := BaseURL(in); got != want {
			t.Errorf("BaseURL(%q) = %q, want %q", in, got, want)
		}
	}
	if got := ManifestURL(""); got != "https://www.sitechorus.com/cli/manifest.json" {
		t.Errorf("manifest %q", got)
	}
	if got := AssetURL("", "0.2.0", "SHA256SUMS"); got != "https://github.com/vincentsch/sitechorus-cli/releases/download/v0.2.0/SHA256SUMS" {
		t.Errorf("asset %q", got)
	}
	if got := AssetURL("https://example.test/files", "0.2.0", "SHA256SUMS"); got != "https://example.test/files/v0.2.0/SHA256SUMS" {
		t.Errorf("asset under another address %q", got)
	}
	if got := PageURL("0.2.0"); got != "https://github.com/vincentsch/sitechorus-cli/releases/tag/v0.2.0" {
		t.Errorf("page %q", got)
	}
}

func TestCheckVersion(t *testing.T) {
	for in, want := range map[string]string{"0.2.0": "0.2.0", "v1.10.3": "1.10.3", "0.3.0-rc.1": "0.3.0-rc.1"} {
		if got, err := CheckVersion(in); err != nil || got != want {
			t.Errorf("CheckVersion(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "dev", "0.2", "0.2.0/../x", "latest"} {
		if _, err := CheckVersion(in); err == nil {
			t.Errorf("CheckVersion(%q) accepted", in)
		}
	}
}
