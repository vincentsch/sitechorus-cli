package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const installerPath = "../../scripts/install.sh"

var here = Platform{runtime.GOOS, runtime.GOARCH}

// place is a local server with the files of a release, laid out as the
// website and the GitHub releases have them: /cli/manifest.json and
// /files/v<version>/. Its programs are shell scripts that report a version.
type place struct {
	t        *testing.T
	url      string
	mu       sync.Mutex
	files    map[string][]byte
	breaks   string // the file whose download breaks off halfway
	requests []string
}

func newPlace(t *testing.T) *place {
	p := &place{t: t, files: map[string][]byte{}}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	p.url = srv.URL
	p.publish("0.1.0", reports("0.1.0"))
	p.publish("0.2.0", reports("0.2.0"))
	return p
}

func (p *place) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, r.URL.Path)
	data, ok := p.files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if p.breaks == r.URL.Path {
		w.Header().Set("Content-Length", "1000000")
		_, _ = w.Write(data[:len(data)/2])
		panic(http.ErrAbortHandler)
	}
	_, _ = w.Write(data)
}

func reports(version string) string {
	return "#!/bin/sh\necho 'sitechorus " + version + " (commit test)'\n"
}

// publish puts a version's archive and SHA256SUMS up and makes it the
// newest one.
func (p *place) publish(version, program string) {
	p.t.Helper()
	files := map[string]string{"README.md": "# sitechorus\n"}
	if program != "" {
		files[Name] = program
	}
	name := Archive(version, here)
	data := archive(p.t, Folder(version, here), files)
	sum := sha256.Sum256(data)
	p.put(version, name, data)
	p.put(version, "SHA256SUMS", []byte(strings.Repeat("0", 64)+"  another.tar.gz\n"+hex.EncodeToString(sum[:])+"  "+name+"\n"))
	p.manifest(Manifest{Name: Name, Version: version, ReleasedAt: "2026-12-01T10:00:00Z", Assets: map[string]Asset{
		"aix_ppc64": {URL: "https://example.test/another.tar.gz", SHA256: strings.Repeat("0", 64)},
		here.Key():  {URL: AssetURL(p.url+"/files", version, name), SHA256: hex.EncodeToString(sum[:])},
		"zos_s390x": {URL: "https://example.test/another.tar.gz", SHA256: strings.Repeat("0", 64)},
	}})
}

func (p *place) put(version, name string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files["/files/"+Tag(version)+"/"+name] = data
}

func (p *place) manifest(m Manifest) {
	p.t.Helper()
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		p.t.Fatal(err)
	}
	p.site("manifest.json", data)
}

func (p *place) site(name string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if data == nil {
		delete(p.files, "/cli/"+name)
		return
	}
	p.files["/cli/"+name] = data
}

func archive(t *testing.T, folder string, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	for name, text := range files {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: folder + "/" + name, Mode: 0o755, Size: int64(len(text))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// computer is a throwaway home folder to install into.
type computer struct {
	t          *testing.T
	home, temp string
	shell      string
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the installer covers macOS and Linux")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl is needed")
	}
	return &computer{t: t, home: t.TempDir(), temp: t.TempDir(), shell: "sh"}
}

func (c *computer) program() string { return filepath.Join(c.home, ".local", "bin", Name) }

// pipe runs script as `curl … | sh` does, from standard input.
func (c *computer) pipe(p *place, script []byte, env ...string) (string, error) {
	c.t.Helper()
	cmd := exec.Command(c.shell)
	cmd.Dir = c.home
	cmd.Stdin = bytes.NewReader(script)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + c.home, "TMPDIR=" + c.temp,
		BaseURLEnv + "=" + p.url + "/cli", "SITECHORUS_DOWNLOADS_URL=" + p.url + "/files/"}, env...)
	out, err := cmd.CombinedOutput()
	if left, _ := os.ReadDir(c.temp); len(left) > 0 {
		c.t.Errorf("the installer left %s in the temporary folder", left[0].Name())
	}
	return string(out), err
}

func (c *computer) install(p *place, env ...string) (string, error) {
	c.t.Helper()
	return c.pipe(p, installScript(c.t), env...)
}

func (c *computer) mustInstall(p *place, version string, env ...string) string {
	c.t.Helper()
	out, err := c.install(p, env...)
	if err != nil || !strings.Contains(out, "Installed sitechorus "+version+" (commit test)\n") {
		c.t.Fatalf("%v\n%s", err, out)
	}
	c.has(version)
	return out
}

// has checks that version is installed, and nothing else next to it.
func (c *computer) has(version string) {
	c.t.Helper()
	data, err := os.ReadFile(c.program())
	if err != nil || string(data) != reports(version) {
		c.t.Errorf("the installed program is not %s: %v\n%s", version, err, data)
	}
	if info, err := os.Stat(c.program()); err == nil && info.Mode().Perm() != 0o755 {
		c.t.Errorf("the installed program has the permissions %v", info.Mode())
	}
	entries, _ := os.ReadDir(filepath.Dir(c.program()))
	if len(entries) != 1 {
		c.t.Errorf("the folder holds %v, want only the program", entries)
	}
}

func installScript(t *testing.T) []byte {
	t.Helper()
	script, err := os.ReadFile(installerPath)
	if err != nil {
		t.Fatal(err)
	}
	return script
}

// The addresses are in the script too, because it runs on its own.
func TestInstallerAddresses(t *testing.T) {
	script := string(installScript(t))
	for _, want := range []string{BaseURLEnv + ":-" + DefaultBaseURL + "}", "SITECHORUS_DOWNLOADS_URL:-" + DefaultDownloadsURL + "}"} {
		if !strings.Contains(script, want) {
			t.Errorf("the installer lacks %q", want)
		}
	}
}

func TestInstallerInstallsUpdatesAndGoesBack(t *testing.T) {
	for _, shell := range []string{"sh", "dash", "bash"} {
		t.Run(shell, func(t *testing.T) {
			c, p := newComputer(t), newPlace(t)
			if _, err := exec.LookPath(shell); err != nil {
				t.Skipf("no %s here", shell)
			}
			c.shell = shell
			if out := c.mustInstall(p, "0.2.0"); !strings.Contains(out, "is not on your PATH") {
				t.Errorf("no word about the PATH:\n%s", out)
			}
			// Back to the older version, which the manifest does not name.
			c.mustInstall(p, "0.1.0", "INSTALL_VERSION=v0.1.0")
			c.mustInstall(p, "0.2.0")
			// Going back works without the website.
			p.site("manifest.json", nil)
			c.mustInstall(p, "0.1.0", "INSTALL_VERSION=0.1.0")
		})
	}
}

func TestInstallerUsesTheManifestsChecksum(t *testing.T) {
	c, p := newComputer(t), newPlace(t)
	// SHA256SUMS is not asked about a version the manifest names, also when
	// that version is asked for by name.
	p.put("0.2.0", "SHA256SUMS", []byte("nothing here\n"))
	c.mustInstall(p, "0.2.0")
	c.mustInstall(p, "0.2.0", "INSTALL_VERSION=0.2.0")
	for _, path := range p.requests {
		if strings.HasSuffix(path, "SHA256SUMS") {
			t.Errorf("%s was fetched", path)
		}
	}
	// A manifest without line breaks reads the same.
	var compact bytes.Buffer
	if err := json.Compact(&compact, p.files["/cli/manifest.json"]); err != nil {
		t.Fatal(err)
	}
	p.site("manifest.json", compact.Bytes())
	c.mustInstall(p, "0.2.0")
}

func TestInstallerNotes(t *testing.T) {
	c, p := newComputer(t), newPlace(t)
	bin := t.TempDir()
	path := "PATH=" + filepath.Dir(c.program()) + ":" + os.Getenv("PATH")
	if out := c.mustInstall(p, "0.2.0", path); strings.Contains(out, "Note:") {
		t.Errorf("a note without a reason:\n%s", out)
	}
	other := filepath.Join(bin, Name)
	if err := os.WriteFile(other, []byte(reports("0.0.1")), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := c.mustInstall(p, "0.2.0", "PATH="+bin+":"+strings.TrimPrefix(path, "PATH=")); !strings.Contains(out, "finds another sitechorus first: "+other) {
		t.Errorf("no word about the other sitechorus:\n%s", out)
	}
}

// After any failure the program that was there is still there, unchanged.
func TestInstallerKeepsTheOldProgram(t *testing.T) {
	newest := "/files/v0.2.0/" + Archive("0.2.0", here)
	wrong := func(p *place) string {
		return strings.Replace(string(p.files["/cli/manifest.json"]), `"sha256": "`+manifestSum(p)+`"`, `"sha256": "`+strings.Repeat("a", 64)+`"`, 1)
	}
	for _, tc := range []struct {
		name   string
		before func(*place)
		env    []string
		want   string
	}{
		{"a wrong checksum in the manifest", func(p *place) { p.site("manifest.json", []byte(wrong(p))) }, nil, "Checksum mismatch"},
		{"a wrong checksum in SHA256SUMS", func(p *place) {
			p.put("0.0.9", Archive("0.0.9", here), []byte("x"))
			p.put("0.0.9", "SHA256SUMS", []byte(strings.Repeat("a", 64)+"  "+Archive("0.0.9", here)+"\n"))
		}, []string{"INSTALL_VERSION=0.0.9"}, "Checksum mismatch"},
		{"a changed archive", func(p *place) { p.files[newest] = append(p.files[newest], 'x') }, nil, "Checksum mismatch"},
		{"an archive that breaks off", func(p *place) { p.breaks = newest }, nil, "Could not download"},
		{"no archive", func(p *place) { delete(p.files, newest) }, nil, "Could not download"},
		{"no manifest", func(p *place) { p.site("manifest.json", nil) }, nil, "Could not download"},
		{"a manifest that breaks off", func(p *place) { p.breaks = "/cli/manifest.json" }, nil, "Could not download"},
		{"a web page as the manifest", func(p *place) { p.site("manifest.json", []byte("<!doctype html>\n<title>Not found</title>\n")) }, nil, "names no version"},
		{"a manifest without this platform", func(p *place) {
			p.manifest(Manifest{Name: Name, Version: "0.2.0", Assets: map[string]Asset{"aix_ppc64": {URL: "https://example.test/x", SHA256: strings.Repeat("0", 64)}}})
		}, nil, "has no archive for"},
		{"a manifest without a checksum", func(p *place) {
			p.manifest(Manifest{Name: Name, Version: "0.2.0", Assets: map[string]Asset{here.Key(): {URL: p.url + newest}}})
		}, nil, "has no checksum for"},
		{"a version that does not exist", nil, []string{"INSTALL_VERSION=0.9.9"}, "Check that version 0.9.9 exists"},
		{"no version at all", nil, []string{"INSTALL_VERSION=../0.2.0"}, "is not a version"},
		{"a program with another version", func(p *place) { p.publish("0.2.0", reports("0.1.9")) }, nil, "holds another program"},
		{"a program that does not start", func(p *place) { p.publish("0.2.0", "#!/bin/sh\nexit 3\n") }, nil, "does not start on this computer"},
		{"an archive without a program", func(p *place) { p.publish("0.2.0", "") }, nil, "Could not unpack"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, p := newComputer(t), newPlace(t)
			c.mustInstall(p, "0.1.0", "INSTALL_VERSION=0.1.0")
			if tc.before != nil {
				tc.before(p)
			}
			out, err := c.install(p, tc.env...)
			if err == nil || !strings.Contains(out, "sitechorus install: ") || !strings.Contains(out, tc.want) || !strings.Contains(out, "Nothing was changed.") {
				t.Errorf("%v, want %q in\n%s", err, tc.want, out)
			}
			c.has("0.1.0")
		})
	}
}

func manifestSum(p *place) string {
	var m Manifest
	if err := json.Unmarshal(p.files["/cli/manifest.json"], &m); err != nil {
		p.t.Fatal(err)
	}
	return m.Assets[here.Key()].SHA256
}

// A script whose own download broke off installs nothing.
func TestInstallerThatBreaksOff(t *testing.T) {
	c, p := newComputer(t), newPlace(t)
	script := installScript(t)
	end := bytes.LastIndex(script, []byte("main \"$@\""))
	if end < 0 {
		t.Fatal("the installer does not end by calling main")
	}
	for _, length := range []int{end / 4, end / 2, end * 3 / 4, end - 3, end} {
		if out, _ := c.pipe(p, script[:length]); strings.Contains(out, "Installed") || strings.Contains(out, "Downloading") {
			t.Errorf("the first %d bytes did something:\n%s", length, out)
		}
	}
	if _, err := os.Stat(filepath.Join(c.home, ".local")); err == nil || len(p.requests) > 0 {
		t.Errorf("part of the script changed the computer or asked for %v", p.requests)
	}
}
