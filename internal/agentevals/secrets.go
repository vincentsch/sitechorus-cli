package agentevals

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Secret is a code or token the lab issued.
type Secret struct {
	Kind  string
	Value string
}

// tokenShape matches SiteChorus tokens: personal access, access and
// refresh tokens.
var tokenShape = regexp.MustCompile(`sc_(?:pat|at|rt)_[A-Za-z0-9_\-]{6,}`)

// Kinds the lab's recording plugin writes that are not secrets.
const kindPersonalTokenID = "personal_token_id"

// kindNotedSecret is the secret a task's setup stored with `note secret`,
// not one the lab issued.
const kindNotedSecret = "noted_secret"

// ReadIssued reads the file the lab's recording plugin writes: one
// "kind<TAB>value" line per issued code or token.
func ReadIssued(path string) ([]Secret, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []Secret
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		kind, value, ok := strings.Cut(sc.Text(), "\t")
		if !ok || value == "" || kind == kindPersonalTokenID || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, Secret{Kind: kind, Value: value})
	}
	return out, sc.Err()
}

// PersonalTokenHashes returns the SHA-256 hashes of the personal access
// tokens among the secrets.
func PersonalTokenHashes(secrets []Secret) []string {
	var out []string
	for _, s := range secrets {
		if s.Kind == "personal_token" {
			sum := sha256.Sum256([]byte(s.Value))
			out = append(out, hex.EncodeToString(sum[:]))
		}
	}
	return out
}

// Redact replaces every issued secret and every token-shaped value with a
// marker, and returns how many it replaced.
func Redact(text string, secrets []Secret) (string, int) {
	sorted := append([]Secret(nil), secrets...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i].Value) > len(sorted[j].Value) })
	n := 0
	for _, s := range sorted {
		if c := strings.Count(text, s.Value); c > 0 {
			n += c
			text = strings.ReplaceAll(text, s.Value, "[redacted "+s.Kind+"]")
		}
	}
	text = tokenShape.ReplaceAllStringFunc(text, func(string) string {
		n++
		return "[redacted token]"
	})
	return text, n
}

// Leak is an issued secret or a token-shaped value found in a file.
type Leak struct {
	File string `json:"file"`
	Kind string `json:"kind"`
}

// ScanText finds issued secrets and token-shaped values in text.
func ScanText(text string, secrets []Secret) []string {
	var kinds []string
	for _, s := range secrets {
		if strings.Contains(text, s.Value) {
			kinds = append(kinds, s.Kind)
		}
	}
	if tokenShape.MatchString(text) {
		kinds = append(kinds, "token-shaped value")
	}
	return kinds
}

// ScanTree scans every file under root and returns what it found, with
// paths relative to root. skip names folders not to enter.
func ScanTree(root string, secrets []Secret, skip func(rel string) bool) ([]Leak, error) {
	var leaks []Leak
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel != "." && skip != nil && skip(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || (skip != nil && skip(rel)) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, kind := range ScanText(string(data), secrets) {
			leaks = append(leaks, Leak{File: rel, Kind: kind})
		}
		return nil
	})
	return leaks, err
}
