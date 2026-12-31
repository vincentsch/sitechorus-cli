package cli

import (
	"fmt"
	"io"
	"runtime"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/version"
)

// buildInfo is the result of `sitechorus version`.
type buildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

func currentBuild() buildInfo {
	return buildInfo{Version: version.Version, Commit: version.Commit, Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH}
}

// about is this build of sitechorus.
func (d deps) about() buildInfo {
	if d.build != nil {
		return d.build()
	}
	return currentBuild()
}

func versionCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:         "version",
		Short:       "Show the version of sitechorus",
		Long:        "Show the version of sitechorus, the commit it was built from, the Go version and the platform.",
		Examples:    []string{"sitechorus version", "sitechorus version --json"},
		Related:     []string{"sitechorus api get"},
		OutputModes: append([]string{rungrad.OutputModePlain}, machineModes...),
		Args:        cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			info := d.about()
			line := func(w io.Writer) {
				fmt.Fprintf(w, "sitechorus %s (commit %s, %s, %s/%s)\n", info.Version, info.Commit, info.Go, info.OS, info.Arch)
			}
			return f.WriteOutput(rungrad.Output{Model: info, Human: line, Plain: line})
		},
	}
}
