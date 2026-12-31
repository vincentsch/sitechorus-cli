// Command check-release says whether this commit can be released as a
// version: the changelog's newest section is that version with its date,
// and the version's tag does not exist or names this commit. It changes
// nothing. Run it through `make release-version VERSION=…`.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/vincentsch/sitechorus-cli/internal/release"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "check-release:", err)
		os.Exit(1)
	}
}

// run prints the version without a leading v, and nothing else, so that the
// release workflow can take it from there.
func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("check-release", flag.ContinueOnError)
	version := fs.String("version", "", "Version to release, such as 0.2.0")
	changelog := fs.String("changelog", "CHANGELOG.md", "The changelog")
	notes := fs.String("notes", "", "File for the changelog's text about the version")
	if err := fs.Parse(args); err != nil {
		return err
	}
	v, err := release.CheckVersion(*version)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*changelog)
	if err != nil {
		return err
	}
	text, err := release.Notes(string(data), v)
	if err != nil {
		return err
	}
	if err := checkTag(release.Tag(v)); err != nil {
		return err
	}
	if *notes != "" {
		if err := os.WriteFile(*notes, []byte(text), 0o644); err != nil {
			return err
		}
	}
	fmt.Fprintln(stdout, v)
	return nil
}

func checkTag(tag string) error {
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	// for-each-ref prints nothing for a tag that does not exist, so any
	// error is one of Git's own.
	found, err := git("for-each-ref", "--format=%(refname)", "refs/tags/"+tag)
	if err != nil || found == "" {
		return err
	}
	tagged, err := git("rev-parse", "refs/tags/"+tag+"^{commit}")
	if err != nil {
		return err
	}
	if tagged != head {
		return fmt.Errorf("the tag %s exists and names another commit, %s, not this one, %s", tag, tagged, head)
	}
	return nil
}

func git(args ...string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(stderr.String()))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
