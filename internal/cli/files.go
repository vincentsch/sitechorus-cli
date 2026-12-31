package cli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// outUsage is the description of every --out flag.
const outUsage = "Write the document to this file, which replaces an existing one; - means standard output"

// stdoutName is the --out that names standard output.
const stdoutName = "-"

// outFlag reads --out: a file, stdoutName, or empty when it is not given.
// What exists there and is no file, such as a folder or a device, is
// refused, since it could not be replaced.
func outFlag(cmd *cobra.Command) (string, error) {
	out, _ := cmd.Flags().GetString("out")
	switch {
	case out == "" && cmd.Flags().Changed("out"):
		return "", usageError("--out needs a file name, or - for standard output.")
	case out == "" || out == stdoutName:
		return out, nil
	}
	info, err := os.Stat(out)
	// /dev/stdout and its kind are links that may lead to a file.
	stream := filepath.Dir(filepath.Clean(out)) == "/dev"
	switch {
	case err == nil && info.IsDir():
		return "", usageError(fmt.Sprintf("%s is a folder. Give --out a file name.", out))
	case stream || err == nil && !info.Mode().IsRegular():
		return "", usageError(fmt.Sprintf("%s is not a file, so --out cannot replace it. --out - writes to standard output.", out))
	}
	return out, nil
}

// replaceFile writes data to a hidden file in the folder of name and then
// gives it that name, so a full disk or a stopped command leaves an
// existing file as it was. A symbolic link of that name is replaced, not
// followed. what says in an error what could not be written.
func replaceFile(name string, data []byte, perm os.FileMode, what string) error {
	err := writeAndRename(name, data, perm)
	if err == nil {
		return nil
	}
	// The cause without the hidden file's name, which nobody knows.
	cause := err
	var path *fs.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		cause = path.Err
	case errors.As(err, &link):
		cause = link.Err
	}
	return &wpapi.Error{Message: fmt.Sprintf("%s could not be written to %s: %v.", what, name, cause), Exit: rungrad.ExitUsage, Code: wpapi.CodeFileError, Err: err}
}

func writeAndRename(name string, data []byte, perm os.FileMode) error {
	var random [6]byte
	_, _ = rand.Read(random[:])
	hidden := filepath.Join(filepath.Dir(name), "."+filepath.Base(name)+"."+hex.EncodeToString(random[:])+".tmp")
	file, err := os.OpenFile(hidden, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(hidden, name)
	}
	if err != nil {
		_ = os.Remove(hidden)
	}
	return err
}
