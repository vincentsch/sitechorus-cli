package agentevals

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The harness reads the login code from the line that starts with
// indentation and "Code: ". The CLI's login output, as its golden file
// pins it, has the code there, and the line after it that says until when
// the code works is not taken for a code.
func TestLoginCodeReadsTheCodeLine(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "cli", "testdata", "golden", "login.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, stderr, ok := strings.Cut(string(data), "--- stderr\n")
	if !ok || !strings.Contains(stderr, "The code works until ") {
		t.Fatalf("the login golden has no expiry line:\n%s", data)
	}
	var codes []string
	sc := bufio.NewScanner(strings.NewReader(stderr))
	for sc.Scan() {
		if m := loginCode.FindStringSubmatch(sc.Text()); m != nil {
			codes = append(codes, m[1])
		}
	}
	if len(codes) != 1 || codes[0] != "WDJB-MJHT" {
		t.Fatalf("codes read: %v", codes)
	}
}
