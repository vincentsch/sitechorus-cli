package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/vincentsch/sitechorus-cli/internal/release"
)

// releases serves a release manifest for version at /cli/manifest.json.
func releases(t *testing.T, version string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cli/manifest.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name": "sitechorus", "version": version, "released_at": "2026-12-01T10:00:00Z",
			"assets": map[string]any{
				"linux_amd64":   map[string]any{"url": "https://example.test/files/v0.2.0/sitechorus_0.2.0_linux_amd64.tar.gz", "sha256": "00"},
				"windows_amd64": map[string]any{"url": "https://example.test/files/v0.2.0/sitechorus_0.2.0_windows_amd64.zip", "sha256": "00"},
				"windows_arm64": map[string]any{"url": "https://example.test/files/v0.2.0/sitechorus_0.2.0_windows_arm64.zip", "sha256": "00"},
			},
		})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/cli/"
}

func runVersion(t *testing.T, installed string, e env, args ...string) (string, string, int) {
	t.Helper()
	d := testDeps()
	d.build = func() buildInfo { return buildInfo{Version: installed} }
	res := runDeps(t, d, e, "", false, args...)
	return res.Stdout, res.Stderr, res.Exit
}

func TestUpdateCheck(t *testing.T) {
	base := releases(t, "0.2.0")
	e := env{"SITECHORUS_RELEASES_URL": base}

	t.Run("the newest version", func(t *testing.T) {
		out, errOut, code := runVersion(t, "0.2.0", e, "update", "--check")
		if code != 0 || out != "sitechorus 0.2.0 is the newest version.\n" {
			t.Fatalf("exit %d\n%s%s", code, out, errOut)
		}
	})

	t.Run("an older version names the newer one and how to install it", func(t *testing.T) {
		out, errOut, code := runVersion(t, "0.1.0", e, "update", "--check")
		hint := "curl -fsSL " + base + "install.sh | SITECHORUS_RELEASES_URL=" + base + " sh"
		if runtime.GOOS == "windows" {
			hint = "download https://example.test/files/v0.2.0/sitechorus_0.2.0_windows_" + runtime.GOARCH + ".zip and replace sitechorus.exe with the one inside"
		}
		want := "sitechorus 0.2.0 is newer than your 0.1.0.\nInstall it with: " + hint + "\n"
		if code != 0 || out != want {
			t.Fatalf("exit %d\n%s%s", code, out, errOut)
		}
		out, _, _ = runVersion(t, "0.1.0", e, "update", "--check", "--json")
		v := decodeObject(t, out)
		if v["available"] != true || v["latest"] != "0.2.0" || v["current"] != "0.1.0" || v["status"] != "update_available" || v["manifest_url"] != base+"manifest.json" || v["released_at"] != "2026-12-01T10:00:00Z" {
			t.Fatalf("json: %s", out)
		}
	})

	t.Run("the install hint fits the platform", func(t *testing.T) {
		m := &release.Manifest{Version: "0.2.0", Assets: map[string]release.Asset{
			"windows_amd64": {URL: "https://github.com/vincentsch/sitechorus-cli/releases/download/v0.2.0/sitechorus_0.2.0_windows_amd64.zip"},
		}}
		def := "https://www.sitechorus.com/cli/"
		for _, tc := range []struct {
			base string
			m    *release.Manifest
			p    release.Platform
			want string
		}{
			{def, m, release.Platform{OS: "linux", Arch: "amd64"}, "curl -fsSL https://www.sitechorus.com/cli/install.sh | sh"},
			{def, m, release.Platform{OS: "darwin", Arch: "arm64"}, "curl -fsSL https://www.sitechorus.com/cli/install.sh | sh"},
			{"https://example.test/cli/", m, release.Platform{OS: "linux", Arch: "arm64"}, "curl -fsSL https://example.test/cli/install.sh | SITECHORUS_RELEASES_URL=https://example.test/cli/ sh"},
			{def, m, release.Platform{OS: "windows", Arch: "amd64"}, "download https://github.com/vincentsch/sitechorus-cli/releases/download/v0.2.0/sitechorus_0.2.0_windows_amd64.zip and replace sitechorus.exe with the one inside"},
			{def, m, release.Platform{OS: "windows", Arch: "arm64"}, "download the archive for your platform from https://github.com/vincentsch/sitechorus-cli/releases/tag/v0.2.0"},
		} {
			if got := installHint(tc.base, tc.m, tc.p); got != tc.want {
				t.Errorf("%s on %s: got %q, want %q", tc.base, tc.p.Key(), got, tc.want)
			}
		}
	})

	t.Run("a development build", func(t *testing.T) {
		out, _, code := runVersion(t, "dev", e, "update", "--check")
		if code != 0 || out != "This sitechorus is a development build (dev). The newest release is 0.2.0.\n" {
			t.Fatalf("exit %d %s", code, out)
		}
	})

	t.Run("without a network connection it exits 2", func(t *testing.T) {
		_, errOut, code := runVersion(t, "0.2.0", env{"SITECHORUS_RELEASES_URL": "http://127.0.0.1:1/cli/"}, "update", "--check")
		if code != 2 || !strings.Contains(errOut, "Could not check for updates: 127.0.0.1:1 did not answer.") {
			t.Fatalf("exit %d %s", code, errOut)
		}
	})

	t.Run("a missing manifest exits 2", func(t *testing.T) {
		_, errOut, code := runVersion(t, "0.2.0", env{"SITECHORUS_RELEASES_URL": strings.TrimSuffix(base, "cli/") + "other/"}, "update", "--check", "--json")
		if code != 2 || decodeObject(t, errOut)["code"] != "cli_update_check_failed" {
			t.Fatalf("exit %d %s", code, errOut)
		}
	})

	t.Run("it only checks", func(t *testing.T) {
		_, errOut, code := runVersion(t, "0.1.0", e, "update")
		if code != 1 || !strings.Contains(errOut, "Run `sitechorus update --check`.") {
			t.Fatalf("exit %d %s", code, errOut)
		}
	})
}
