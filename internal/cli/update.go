package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	updates "github.com/vincentsch/rungrad/update"

	"github.com/vincentsch/sitechorus-cli/internal/release"
	"github.com/vincentsch/sitechorus-cli/internal/version"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

const codeUpdateCheckFailed = "cli_update_check_failed"

// updateCheckTimeout bounds the one request of an update check.
const updateCheckTimeout = 20 * time.Second

// updateCheck is the result of `sitechorus update --check`.
type updateCheck struct {
	Current     string  `json:"current"`
	Latest      string  `json:"latest"`
	Available   bool    `json:"available"`
	Status      string  `json:"status"`
	ReleasedAt  string  `json:"released_at"`
	ManifestURL string  `json:"manifest_url"`
	Install     *string `json:"install"`
}

func updateCommand(d deps) *rungrad.Command {
	about := d.build
	if about == nil {
		about = currentBuild
	}
	return &rungrad.Command{
		Use:   "update --check",
		Short: "Check whether a newer sitechorus exists",
		Long: "Read the manifest of the newest release and say whether this sitechorus is the newest version, or which version is newer and how to install it.\n\n" +
			"It only checks. It never downloads or replaces sitechorus, and it never runs on its own. " +
			"Releases are read from " + release.DefaultBaseURL + ", or from " + release.BaseURLEnv + " when it is set. Without a network connection it exits 2.",
		Examples:    []string{"sitechorus update --check", "sitechorus update --check --json"},
		Related:     []string{"sitechorus version"},
		OutputModes: machineModes,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			if check, _ := cmd.Flags().GetBool("check"); !check {
				return usageError("sitechorus only checks for updates and never replaces itself. Run `sitechorus update --check`.")
			}
			return nil
		},
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().Bool("check", false, "Check for a newer version (required)")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			base := release.BaseURL(getenv(f, release.BaseURLEnv))
			if u, err := url.Parse(base); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				return usageError(fmt.Sprintf("%s must be an http or https address, such as %s.", release.BaseURLEnv, release.DefaultBaseURL))
			}
			m, err := fetchManifest(cmd.Context(), d, release.ManifestURL(base))
			if err != nil {
				return err
			}
			current := about().Version
			result := updates.Evaluate(current, updates.Release{Version: m.Version})
			if result.Status == updates.StatusUnknownLatest {
				return updateError(fmt.Sprintf("The release manifest at %s names no version sitechorus can read.", release.ManifestURL(base)), nil)
			}
			check := updateCheck{
				Current: current, Latest: m.Version, Available: result.Available, Status: string(result.Status),
				ReleasedAt: m.ReleasedAt, ManifestURL: release.ManifestURL(base),
			}
			if result.Available {
				install := installHint(base, m, release.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH})
				check.Install = &install
			}
			return writeResult(f, check, func(w io.Writer) {
				switch result.Status {
				case updates.StatusUpToDate:
					fmt.Fprintf(w, "sitechorus %s is the newest version.\n", current)
				case updates.StatusUpdateAvailable:
					fmt.Fprintf(w, "sitechorus %s is newer than your %s.\n", m.Version, current)
					fmt.Fprintf(w, "Install it with: %s\n", *check.Install)
				case updates.StatusNewerThanLatest:
					fmt.Fprintf(w, "sitechorus %s is newer than the newest release, %s.\n", current, m.Version)
				default:
					fmt.Fprintf(w, "This sitechorus is a development build (%s). The newest release is %s.\n", current, m.Version)
				}
			})
		},
	}
}

// installHint is how to install the newest release on platform p: the
// installer on macOS and Linux, the archive's address on Windows.
func installHint(base string, m *release.Manifest, p release.Platform) string {
	if p.OS == "windows" {
		if a, ok := m.Assets[p.Key()]; ok && a.URL != "" {
			return "download " + a.URL + " and replace sitechorus.exe with the one inside"
		}
		return "download the archive for your platform from " + release.PageURL(m.Version)
	}
	if base == release.DefaultBaseURL {
		return "curl -fsSL " + base + "install.sh | sh"
	}
	return "curl -fsSL " + base + "install.sh | " + release.BaseURLEnv + "=" + shellQuote(base) + " sh"
}

func fetchManifest(ctx context.Context, d deps, address string) (*release.Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, updateCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, updateError(fmt.Sprintf("Could not check for updates: %v.", err), nil)
	}
	req.Header.Set("User-Agent", "sitechorus/"+version.Version)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Transport: d.transport}
	resp, err := client.Do(req)
	if err != nil {
		return nil, updateError(fmt.Sprintf("Could not check for updates: %s did not answer. Check your network connection and try again.", req.URL.Host), nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, updateError(fmt.Sprintf("Could not check for updates: %s answered %d.", address, resp.StatusCode), map[string]any{"status": resp.StatusCode})
	}
	var m release.Manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil {
		return nil, updateError(fmt.Sprintf("Could not check for updates: %s is not a release manifest.", address), nil)
	}
	return &m, nil
}

// getenv reads an environment variable through the factory, so tests can
// set it.
func getenv(f *rungrad.Factory, name string) string {
	lookup := f.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	v, _ := lookup(name)
	return v
}

func updateError(message string, details map[string]any) error {
	e := &wpapi.Error{Message: message, Exit: rungrad.ExitAPI, Code: codeUpdateCheckFailed}
	if details != nil {
		e.Details = details
	}
	return e
}
