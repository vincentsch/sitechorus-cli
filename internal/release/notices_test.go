package release

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// THIRD_PARTY_NOTICES.md holds the licenses of everything that is compiled
// into sitechorus, for any release platform. This test writes it (`make
// notices`) and fails when it is out of date (`make notices-check`).
var (
	update = flag.Bool("update", false, "write THIRD_PARTY_NOTICES.md")
	strict = flag.Bool("strict", false, "fail instead of skipping when a module is not in the module cache")
)

const noticesPath = "../../THIRD_PARTY_NOTICES.md"

const noticesIntro = `# Third-party notices

sitechorus's own source code uses the MIT License in ` + "`LICENSE`" + `. The program
also contains the software below, for at least one of the platforms it is
released for. Each part keeps its own license, which follows here in full.
Every release archive carries this file.

This file is made by ` + "`make notices`" + `. Do not edit it by hand.
`

type module struct{ path, version, dir string }

type notice struct {
	name     string // the file, such as LICENSE or NOTICE
	text     string
	carriers []string // the modules with exactly this text
}

func TestThirdPartyNotices(t *testing.T) {
	got, err := thirdPartyNotices()
	if err != nil && !*update && !*strict && strings.Contains(err.Error(), "module lookup disabled") {
		t.Skipf("a module of another platform is not in the module cache; make notices-check fetches it: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(noticesPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(noticesPath)
	if err != nil || string(want) != got {
		t.Fatalf("THIRD_PARTY_NOTICES.md is out of date (%v). Run make notices and read the diff.", err)
	}
}

func thirdPartyNotices() (string, error) {
	goroot, err := goTool(Platform{}, "env", "GOROOT")
	if err != nil {
		return "", err
	}
	parts := map[string]module{}     // by path
	folders := map[string][]string{} // the folders of a module that are compiled in
	std := "Go's runtime and standard library"
	parts[std] = module{path: std, dir: strings.TrimSpace(goroot)}
	for _, p := range Platforms {
		list, err := goTool(p, "list", "-deps", "-f", "{{$dir := .Dir}}{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}\t{{$dir}}{{end}}{{end}}", "./cmd/sitechorus")
		if err != nil {
			return "", err
		}
		for _, line := range strings.Split(strings.ReplaceAll(list, "\r\n", "\n"), "\n") {
			f := strings.Split(line, "\t")
			if len(f) != 4 {
				continue
			}
			parts[f[0]] = module{f[0], f[1], f[2]}
			for dir := f[3]; !slices.Contains(folders[f[0]], dir); dir = filepath.Dir(dir) {
				folders[f[0]] = append(folders[f[0]], dir)
				if dir == f[2] {
					break
				}
			}
		}
	}
	folders[std] = []string{parts[std].dir}

	var names []string
	for name := range parts {
		names = append(names, name)
	}
	slices.Sort(names)
	var table strings.Builder
	var notices []*notice
	for _, name := range names {
		m := parts[name]
		files, err := licenseFiles(m.dir, folders[name])
		if err != nil {
			return "", err
		}
		var kinds []string
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				return "", err
			}
			text := strings.Trim(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
			rel, err := filepath.Rel(m.dir, file)
			if err != nil {
				return "", err
			}
			rel = filepath.ToSlash(rel)
			if !isNotice(rel) {
				kind, err := licenseKind(text)
				if err != nil {
					return "", fmt.Errorf("%s of %s %s: %w", rel, m.path, m.version, err)
				}
				if !slices.Contains(kinds, kind) {
					kinds = append(kinds, kind)
				}
			}
			carrier := strings.TrimSpace(m.path + " " + m.version)
			if i := slices.IndexFunc(notices, func(n *notice) bool { return n.text == text }); i >= 0 {
				notices[i].carriers = append(notices[i].carriers, carrier)
			} else {
				notices = append(notices, &notice{name: rel, text: text, carriers: []string{carrier}})
			}
		}
		if len(kinds) == 0 {
			return "", fmt.Errorf("%s %s has no license file. Find out what its license is before it is released", m.path, m.version)
		}
		fmt.Fprintf(&table, "| %s | %s | %s |\n", m.path, m.version, strings.Join(kinds, ", "))
	}

	var out strings.Builder
	out.WriteString(noticesIntro + "\n| Part | Version | License |\n| --- | --- | --- |\n" + table.String())
	for _, n := range notices {
		fmt.Fprintf(&out, "\n## %s of %s\n\n```text\n%s\n```\n", n.name, strings.Join(n.carriers, ", "), n.text)
	}
	return out.String(), nil
}

// goTool runs the go command from the repository's root for a platform. It
// downloads nothing unless -update or -strict allows it.
func goTool(p Platform, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+p.OS, "GOARCH="+p.Arch)
	if !*update && !*strict {
		cmd.Env = append(cmd.Env, "GOPROXY=off")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s for %s: %w\n%s", args[0], p.Key(), err, stderr.String())
	}
	return string(out), nil
}

var licenseName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)`)

func isNotice(name string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(name)), "notice")
}

// licenseFiles lists the license and notice files in the folders of a module
// that are compiled in, the module's own first.
func licenseFiles(root string, folders []string) ([]string, error) {
	var files []string
	for _, dir := range folders {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Type()&fs.ModeType == 0 && licenseName.MatchString(e.Name()) && filepath.Ext(e.Name()) != ".go" {
				files = append(files, filepath.Join(dir, e.Name()))
			}
		}
	}
	slices.SortFunc(files, func(a, b string) int {
		if d := strings.Count(a, string(filepath.Separator)) - strings.Count(b, string(filepath.Separator)); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	return files, nil
}

// known are the licenses that let sitechorus be released under the MIT
// License with this file next to it, each by a sentence of its own.
var known = []struct{ kind, sentence string }{
	{"Apache-2.0", "apache license version 2.0"},
	{"MIT", "permission is hereby granted, free of charge, to any person obtaining a copy"},
	{"BSD-3-Clause", "be used to endorse or promote products derived from"},
	{"BSD-2-Clause", "redistribution and use in source and binary forms, with or without modification"},
}

// refused are words of licenses that ask for more than a notice.
var refused = regexp.MustCompile(`gnu (lesser |affero |library )?general public|mozilla public license|eclipse public license|common development and distribution|server side public|business source license|commons clause|noncommercial`)

// licenseKind names the licenses in a text. An unknown one is an error, so
// that a person reads it before anything with it is released.
func licenseKind(text string) (string, error) {
	flat := strings.ToLower(strings.Join(strings.Fields(text), " "))
	flat = strings.ReplaceAll(flat, "apache license, version", "apache license version")
	if word := refused.FindString(flat); word != "" {
		return "", fmt.Errorf("the license names %q, which sitechorus may not be able to follow. Read it first", word)
	}
	var kinds []string
	for _, k := range known {
		if strings.Contains(flat, k.sentence) && !(k.kind == "BSD-2-Clause" && slices.Contains(kinds, "BSD-3-Clause")) {
			kinds = append(kinds, k.kind)
		}
	}
	if len(kinds) == 0 {
		return "", fmt.Errorf("the license is not one this check knows. Read it first")
	}
	return strings.Join(kinds, ", "), nil
}

func TestLicenseKind(t *testing.T) {
	const (
		mit    = "Permission is hereby granted, free of charge, to any person\nobtaining a copy of this software"
		apache = "        Apache License\n    Version 2.0, January 2004"
		bsd2   = "Redistribution and use in source and binary forms, with or without\nmodification, are permitted"
	)
	for text, want := range map[string]string{
		mit:                      "MIT",
		apache:                   "Apache-2.0",
		apache + "\n---\n" + mit: "Apache-2.0, MIT",
		"MIT and Apache.\n" + mit + "\nLicensed under the Apache License, Version 2.0": "Apache-2.0, MIT",
		bsd2: "BSD-2-Clause",
		bsd2 + "\nNeither the name of X may be used to endorse or promote products derived from\nthis": "BSD-3-Clause",
	} {
		if got, err := licenseKind(text); err != nil || got != want {
			t.Errorf("%q, %v, want %q for\n%s", got, err, want, text)
		}
	}
	for _, text := range []string{"", "All rights reserved.", "GNU GENERAL PUBLIC LICENSE\nVersion 3", mit + "\nMozilla Public License"} {
		if got, err := licenseKind(text); err == nil {
			t.Errorf("accepted as %q:\n%s", got, text)
		}
	}
}
