package agentevals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func issuedFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "issued")
	lines := "device_code\tdc-0123456789abcdef\nuser_code\tZLQH-CKTH\naccess_token\tsc_at_AAAAbbbbCCCC1111\nrefresh_token\tsc_rt_DDDDeeeeFFFF2222\n" +
		"personal_token\tsc_pat_GGGGhhhhIIII3333\npersonal_token_id\t01M6W4BJ89A2CHC5HSDM4JX0F3\naccess_token\tsc_at_AAAAbbbbCCCC1111\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRedactIssuedSecrets(t *testing.T) {
	secrets, err := ReadIssued(issuedFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(secrets) != 5 {
		t.Fatalf("secrets: %+v (the ID is not a secret and repeats count once)", secrets)
	}
	text := `Approve with code ZLQH-CKTH. {"device_code":"dc-0123456789abcdef","access_token":"sc_at_AAAAbbbbCCCC1111",` +
		`"refresh_token":"sc_rt_DDDDeeeeFFFF2222"} New token: sc_pat_GGGGhhhhIIII3333 (id 01M6W4BJ89A2CHC5HSDM4JX0F3). ` +
		`Another lab's token sc_pat_ZZZZyyyyXXXX9999.`
	out, n := Redact(text, secrets)
	for _, s := range []string{"ZLQH-CKTH", "dc-0123", "sc_at_", "sc_rt_", "sc_pat_"} {
		if strings.Contains(out, s) {
			t.Errorf("%s is still in %s", s, out)
		}
	}
	if n != 6 || !strings.Contains(out, "[redacted personal_token]") || !strings.Contains(out, "[redacted token]") || !strings.Contains(out, "01M6W4BJ89A2CHC5HSDM4JX0F3") {
		t.Fatalf("redacted %d: %s", n, out)
	}
	hashes := PersonalTokenHashes(secrets)
	if len(hashes) != 1 || len(hashes[0]) != 64 {
		t.Fatalf("hashes: %v", hashes)
	}
}

// The final scan finds what redaction would have missed.
func TestScanTree(t *testing.T) {
	secrets, _ := ReadIssued(issuedFile(t))
	dir := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("summary.md", "clean")
	write("09/claude/steps.md", "code ZLQH-CKTH")
	write("09/codex/commands.jsonl", `{"stdout":"sc_pat_QQQQwwwwEEEE4444"}`)
	write(".claude/x.jsonl", "sc_at_AAAAbbbbCCCC1111")
	leaks, err := ScanTree(dir, secrets, func(rel string) bool { return rel == ".claude" })
	if err != nil {
		t.Fatal(err)
	}
	if len(leaks) != 2 || leaks[0].File != filepath.Join("09", "claude", "steps.md") || leaks[0].Kind != "user_code" || leaks[1].Kind != "token-shaped value" {
		t.Fatalf("leaks: %+v", leaks)
	}
}
