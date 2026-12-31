// Command package-release builds sitechorus for every release platform and
// writes the release files into one folder, sorted by where they go:
//
//	github/       the six archives and SHA256SUMS, for the GitHub release
//	website/cli/  install.sh and manifest.json, for the website
//
// It uploads nothing. Run it through `make build-all VERSION=…`.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/vincentsch/sitechorus-cli/internal/release"
)

// archived are the files next to the binary in every archive: the path in
// the repository and the path inside the archive's folder.
var archived = []struct{ from, to string }{
	{"README.md", "README.md"},
	{"LICENSE", "LICENSE"},
	{"THIRD_PARTY_NOTICES.md", "THIRD_PARTY_NOTICES.md"},
	{".agents/skills/sitechorus/SKILL.md", "skill/SKILL.md"},
}

const installer = "scripts/install.sh"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("package-release", flag.ContinueOnError)
	version := fs.String("version", "", "Release version, such as 0.2.0")
	downloads := fs.String("downloads-url", release.DefaultDownloadsURL, "Address the manifest names for the archives; each version is in a folder named after its tag")
	dist := fs.String("dist", "dist", "Folder for the release files; it is emptied first")
	ldflags := fs.String("ldflags", "", "Linker flags for go build")
	releasedAt := fs.String("released-at", "", "Release time in RFC 3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *version == "" {
		return errors.New("Set VERSION, for example make build-all VERSION=0.2.0.")
	}
	v, err := release.CheckVersion(*version)
	if err != nil {
		return err
	}
	at := time.Now().UTC().Truncate(time.Second)
	if *releasedAt != "" {
		if at, err = time.Parse(time.RFC3339, *releasedAt); err != nil {
			return fmt.Errorf("-released-at: %w", err)
		}
		at = at.UTC()
	}
	for _, f := range archived {
		if _, err := os.Stat(f.from); err != nil {
			return fmt.Errorf("%s is missing; run this from the repository root", f.from)
		}
	}
	if err := os.RemoveAll(*dist); err != nil {
		return err
	}
	github, website := filepath.Join(*dist, "github"), filepath.Join(*dist, "website", "cli")
	for _, folder := range []string{github, website} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}
	work, err := os.MkdirTemp("", "sitechorus-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	m := release.Manifest{Name: release.Name, Version: v, ReleasedAt: at.Format(time.RFC3339), Assets: map[string]release.Asset{}}
	var sums strings.Builder
	for _, p := range release.Platforms {
		bin := filepath.Join(work, p.Key(), p.Binary())
		if err := build(p, *ldflags, bin); err != nil {
			return err
		}
		name := release.Archive(v, p)
		file := filepath.Join(github, name)
		if err := pack(file, release.Folder(v, p), p, bin, at); err != nil {
			return fmt.Errorf("pack %s: %w", name, err)
		}
		sum, err := sha256File(file)
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%s  %s\n", sum, name)
		m.Assets[p.Key()] = release.Asset{URL: release.AssetURL(*downloads, v, name), SHA256: sum}
		fmt.Fprintln(stdout, file)
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	script, err := os.ReadFile(installer)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		path string
		data []byte
		mode os.FileMode
	}{
		{filepath.Join(github, "SHA256SUMS"), []byte(sums.String()), 0o644},
		{filepath.Join(website, "install.sh"), script, 0o755},
		{filepath.Join(website, "manifest.json"), append(manifest, '\n'), 0o644},
	} {
		if err := os.WriteFile(f.path, f.data, f.mode); err != nil {
			return err
		}
		fmt.Fprintln(stdout, f.path)
	}
	return nil
}

func build(p release.Platform, ldflags, out string) error {
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", out, "./cmd/sitechorus")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+p.OS, "GOARCH="+p.Arch)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build %s: %w", p.Key(), err)
	}
	return nil
}

// entry is one file in an archive.
type entry struct {
	name string
	from string
	mode int64
}

func entries(folder string, p release.Platform, bin string) []entry {
	list := []entry{{name: path.Join(folder, p.Binary()), from: bin, mode: 0o755}}
	for _, f := range archived {
		list = append(list, entry{name: path.Join(folder, f.to), from: f.from, mode: 0o644})
	}
	return list
}

// dirs are the folders an archive holds, parents first.
func dirs(folder string) []string { return []string{folder + "/", folder + "/skill/"} }

func pack(file, folder string, p release.Platform, bin string, at time.Time) error {
	out, err := os.Create(file)
	if err != nil {
		return err
	}
	defer out.Close()
	if p.OS == "windows" {
		err = packZip(out, folder, entries(folder, p, bin), at)
	} else {
		err = packTar(out, folder, entries(folder, p, bin), at)
	}
	if err != nil {
		return err
	}
	return out.Close()
}

func packTar(w io.Writer, folder string, list []entry, at time.Time) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, d := range dirs(folder) {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: d, Mode: 0o755, ModTime: at, Format: tar.FormatPAX}); err != nil {
			return err
		}
	}
	for _, e := range list {
		data, err := os.ReadFile(e.from)
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: e.name, Mode: e.mode, Size: int64(len(data)), ModTime: at, Format: tar.FormatPAX}); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func packZip(w io.Writer, folder string, list []entry, at time.Time) error {
	zw := zip.NewWriter(w)
	for _, d := range dirs(folder) {
		h := &zip.FileHeader{Name: d, Modified: at}
		h.SetMode(os.ModeDir | 0o755)
		if _, err := zw.CreateHeader(h); err != nil {
			return err
		}
	}
	for _, e := range list {
		data, err := os.ReadFile(e.from)
		if err != nil {
			return err
		}
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: at}
		h.SetMode(os.FileMode(e.mode))
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func sha256File(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
