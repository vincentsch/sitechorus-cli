package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/config"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/credstore"
	"github.com/vincentsch/sitechorus-cli/internal/sites"
	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// siteItem is one saved site in sites list and the other sites results.
type siteItem struct {
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Current  bool     `json:"current"`
	LoggedIn bool     `json:"logged_in"`
	User     *userRef `json:"user"`
}

// siteDetail is the --json result of sites show: a sites list item and
// the settings and login details of the site.
type siteDetail struct {
	Name            string    `json:"name"`
	URL             string    `json:"url"`
	Current         bool      `json:"current"`
	LoggedIn        bool      `json:"logged_in"`
	User            *userRef  `json:"user"`
	RESTRoot        *string   `json:"rest_root"`
	AuthHeader      string    `json:"auth_header"`
	Scopes          *[]string `json:"scopes"`
	AccessExpiresAt *string   `json:"access_expires_at"`
}

// siteChange is the --json result of sites use, rename and remove.
type siteChange struct {
	Action  string   `json:"action"`
	DryRun  bool     `json:"dry_run"`
	Changed bool     `json:"changed"`
	Site    siteItem `json:"site"`
}

type siteList struct {
	Items      []siteItem `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

func itemFor(cfg config.Config, creds credstore.File, s sites.Site) siteItem {
	item := siteItem{Name: s.Name, URL: s.URL, Current: cfg.CurrentProfile == s.Name}
	if e, ok := creds.Entry(s.Name); ok {
		item.LoggedIn = e.LoggedIn()
		if e.User != nil {
			item.User = &userRef{ID: e.User.ID, DisplayName: e.User.DisplayName}
		}
	}
	return item
}

func sitesCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:   "sites",
		Short: "List and manage your saved sites",
		Long: "Each login is saved as a site, named after its address (example.com becomes example-com). Commands work on the current site; --site <name> or SITECHORUS_SITE picks another for one command.\n\n" +
			"--site-url and SITECHORUS_SITE_URL name a site by address instead, for example together with a personal access token in SITECHORUS_TOKEN.",
		Examples: []string{"sitechorus sites list", "sitechorus sites use shop"},
		Related:  []string{"sitechorus login", "sitechorus sites list"},
	}
	cmd.AddCommand(sitesListCommand(), sitesShowCommand(d), sitesUseCommand(), sitesRenameCommand(), sitesRemoveCommand(d))
	return cmd
}

// loadSites reads both files without the lock.
func loadSites(f *rungrad.Factory) (config.Config, credstore.File, error) {
	store := storeFor(f)
	cfg, err := store.LoadConfig()
	if err != nil {
		return config.Config{}, credstore.File{}, fileError(err)
	}
	creds, err := store.LoadCredentials()
	if err != nil {
		return config.Config{}, credstore.File{}, fileError(err)
	}
	return cfg, creds, nil
}

func sitesListCommand() *rungrad.Command {
	return &rungrad.Command{
		Use:         "list",
		Short:       "List your saved sites",
		Long:        "List the saved sites with their address, the WordPress user, whether you are logged in and which one is current (marked with *). It reads only local files.",
		Examples:    []string{"sitechorus sites list", "sitechorus sites list --json"},
		Related:     []string{"sitechorus sites show", "sitechorus sites use"},
		OutputModes: machineModes,
		Args:        cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			cfg, creds, err := loadSites(f)
			if err != nil {
				return err
			}
			list := siteList{Items: []siteItem{}}
			for _, name := range sites.Names(cfg) {
				s, _ := sites.Get(cfg, name)
				list.Items = append(list.Items, itemFor(cfg, creds, s))
			}
			return writeResult(f, list, func(w io.Writer) {
				table := output.Table{Columns: []string{"", "NAME", "URL", "USER", "LOGIN"}, Empty: "No saved sites. Run `sitechorus login <url>` to add one."}
				for _, item := range list.Items {
					mark, user, state := "", "-", "logged out"
					if item.Current {
						mark = "*"
					}
					if item.User != nil {
						user = item.User.DisplayName
					}
					if item.LoggedIn {
						state = "logged in"
					}
					table.Rows = append(table.Rows, []string{mark, item.Name, item.URL, user, state})
				}
				output.RenderTable(w, table)
			})
		},
	}
}

func sitesShowCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:         "show [name]",
		Short:       "Show a saved site",
		Long:        "Show one saved site: its address, API root, the header that carries the token, the user, and the scopes and expiry of its login. Without a name it shows the selected site. It reads only local files.",
		Examples:    []string{"sitechorus sites show", "sitechorus sites show shop --json"},
		Related:     []string{"sitechorus sites list", "sitechorus auth status"},
		OutputModes: machineModes,
		Args:        cobra.MaximumNArgs(1),
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			cfg, creds, err := loadSites(f)
			if err != nil {
				return err
			}
			name, selected := selectedProfile(f)
			if len(args) == 1 {
				name, selected = args[0], true
			}
			if !selected {
				if len(cfg.Profiles) == 0 {
					return wpapi.NotLoggedIn("")
				}
				return noSiteSelected()
			}
			s, ok := sites.Get(cfg, name)
			if !ok {
				return siteNotFound(name)
			}
			item := itemFor(cfg, creds, s)
			detail := siteDetail{
				Name: item.Name, URL: item.URL, Current: item.Current, LoggedIn: item.LoggedIn, User: item.User,
				RESTRoot: optional(s.RESTRoot), AuthHeader: firstNonEmpty(s.AuthHeader, string(wpapi.AuthHeaderAuthorization)),
			}
			entry, _ := creds.Entry(name)
			if entry.LoggedIn() {
				scopes := strings.Fields(entry.Scope)
				detail.Scopes = &scopes
				detail.AccessExpiresAt = optional(entry.ExpiresAt)
			}
			now := d.clock()
			return writeResult(f, detail, func(w io.Writer) {
				current := ""
				if detail.Current {
					current = " (current)"
				}
				fmt.Fprintf(w, "Name: %s%s\n", detail.Name, current)
				fmt.Fprintf(w, "URL: %s\n", detail.URL)
				if detail.RESTRoot != nil {
					fmt.Fprintf(w, "API root: %s\n", *detail.RESTRoot)
				}
				fmt.Fprintf(w, "Token header: %s\n", headerName(detail.AuthHeader))
				if detail.User != nil {
					fmt.Fprintf(w, "User: %s\n", detail.User.DisplayName)
				}
				if !entry.LoggedIn() {
					fmt.Fprintln(w, "Login: logged out")
					return
				}
				fmt.Fprintf(w, "Scopes: %s\n", scopeList(*detail.Scopes))
				if entry.ExpiresAt != "" {
					fmt.Fprintf(w, "Access token: %s\n", accessExpiry(entry.ExpiresAt, now))
				}
			})
		},
	}
}

func headerName(setting string) string {
	if setting == string(wpapi.AuthHeaderSiteChorus) {
		return "X-SiteChorus-Authorization"
	}
	return "Authorization"
}

func sitesUseCommand() *rungrad.Command {
	return &rungrad.Command{
		Use:         "use <name>",
		Short:       "Make a saved site the current site",
		Long:        "Make a saved site the current site, which commands use when no --site is given.",
		Examples:    []string{"sitechorus sites use shop", "sitechorus sites use example-com --dry-run"},
		Related:     []string{"sitechorus sites list", "sitechorus sites show"},
		OutputModes: machineModes,
		Mutates:     true,
		Args:        cobra.ExactArgs(1),
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			name := args[0]
			var result siteChange
			change := func(cfg *config.Config, creds *credstore.File) error {
				s, ok := sites.Get(*cfg, name)
				if !ok {
					return siteNotFound(name)
				}
				result = siteChange{Action: "use", DryRun: f.DryRun(), Changed: cfg.CurrentProfile != name}
				cfg.CurrentProfile = name
				result.Site = itemFor(*cfg, *creds, s)
				return nil
			}
			if err := applyChange(f, change); err != nil {
				return err
			}
			return writeChange(f, result, func(w io.Writer) {
				switch {
				case !result.Changed:
					fmt.Fprintf(w, "%s is already the current site.\n", name)
				case result.DryRun:
					fmt.Fprintf(w, "Would make %s (%s) the current site.\n", name, result.Site.URL)
				default:
					fmt.Fprintf(w, "%s (%s) is now the current site.\n", name, result.Site.URL)
				}
			})
		},
	}
}

func sitesRenameCommand() *rungrad.Command {
	return &rungrad.Command{
		Use:         "rename <old> <new>",
		Short:       "Rename a saved site",
		Long:        "Give a saved site another name. Its login moves with it, and it stays the current site if it was. A name that is already taken is refused and nothing changes.",
		Examples:    []string{"sitechorus sites rename example-com shop", "sitechorus sites rename example-com shop --dry-run"},
		Related:     []string{"sitechorus sites list", "sitechorus sites use"},
		OutputModes: machineModes,
		Mutates:     true,
		Args:        cobra.ExactArgs(2),
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			from, to := args[0], args[1]
			if err := sites.CheckName(to); err != nil {
				return usageError(err.Error() + ".")
			}
			var result siteChange
			change := func(cfg *config.Config, creds *credstore.File) error {
				if _, ok := sites.Get(*cfg, from); !ok {
					return siteNotFound(from)
				}
				if from == to {
					s, _ := sites.Get(*cfg, from)
					result = siteChange{Action: "rename", DryRun: f.DryRun(), Site: itemFor(*cfg, *creds, s)}
					return nil
				}
				if _, taken := sites.Get(*cfg, to); taken {
					return &wpapi.Error{
						Message: fmt.Sprintf("There is already a saved site called %q. Nothing was changed.", to),
						Exit:    rungrad.ExitUsage,
						Code:    wpapi.CodeSiteExists,
					}
				}
				if err := sites.Rename(cfg, from, to); err != nil {
					return usageError(err.Error())
				}
				creds.Rename(from, to)
				s, _ := sites.Get(*cfg, to)
				result = siteChange{Action: "rename", DryRun: f.DryRun(), Changed: true, Site: itemFor(*cfg, *creds, s)}
				return nil
			}
			if err := applyChange(f, change); err != nil {
				return err
			}
			return writeChange(f, result, func(w io.Writer) {
				switch {
				case !result.Changed:
					fmt.Fprintf(w, "%s already has that name.\n", from)
				case result.DryRun:
					fmt.Fprintf(w, "Would rename %s to %s.\n", from, to)
				default:
					fmt.Fprintf(w, "Renamed %s to %s.\n", from, to)
				}
			})
		},
	}
}

func sitesRemoveCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "remove <name>",
		Short: "Log out of a saved site and forget it",
		Long: "Log out of a saved site (ending the login on the site), then forget the site and its login on this computer. If it was the current site, no site is current afterwards.\n\n" +
			"It asks before it acts; without a terminal, with --json or with --no-prompt it needs --confirm. If the site cannot be reached, nothing is removed; --local skips the site for sites that are gone.",
		Examples:    []string{"sitechorus sites remove shop", "sitechorus sites remove old-site --local --confirm", "sitechorus sites remove shop --dry-run"},
		Related:     []string{"sitechorus logout", "sitechorus sites list"},
		OutputModes: machineModes,
		Destructive: true,
		Args:        cobra.ExactArgs(1),
		Configure: func(cmd *cobra.Command) {
			cmd.Flags().Bool("confirm", false, "Remove without asking")
			cmd.Flags().Bool("local", false, "Do not contact the site; only forget it on this computer")
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			name := args[0]
			cfg, creds, err := loadSites(f)
			if err != nil {
				return err
			}
			s, ok := sites.Get(cfg, name)
			if !ok {
				return siteNotFound(name)
			}
			entry, _ := creds.Entry(name)
			f.RegisterSecret(entry.Token)
			f.RegisterSecret(entry.RefreshToken)
			local, _ := cmd.Flags().GetBool("local")
			revoke := entry.LoggedIn() && !local
			if f.DryRun() {
				result := siteChange{Action: "remove", DryRun: true, Changed: true, Site: itemFor(cfg, creds, s)}
				return writeChange(f, result, func(w io.Writer) {
					if revoke {
						fmt.Fprintf(w, "Would end the login to %s on the site%s.\n", s.URL, connectionNote(entry))
					}
					fmt.Fprintf(w, "Would forget the saved site %s and its login on this computer.\n", name)
				})
			}
			confirmed, _ := cmd.Flags().GetBool("confirm")
			if !confirmed && !f.CanPrompt() {
				return confirmationRequired(
					fmt.Sprintf("Removing a saved site needs --confirm when sitechorus cannot ask. Run `sitechorus sites remove %s --confirm`.", name),
					"Ask the person first. If they agree, run it with --confirm.", repeatCommand(cmd, args, "local")+" --confirm")
			}
			if err := confirmDestructive(f, rungrad.ConfirmOptions{Action: "log out of and forget the saved site", Target: name + " (" + s.URL + ")", Confirmed: confirmed}); err != nil {
				return cancelled("Cancelled. Nothing was removed.")
			}
			if revoke {
				if err := revokeLogin(cmd.Context(), d, s, entry); err != nil {
					return logoutError(s.URL, err, fmt.Sprintf("Run `sitechorus sites remove %s --local` to forget it on this computer only.", name))
				}
			}
			var result siteChange
			err = storeFor(f).Update(func(cfg *config.Config, creds *credstore.File) error {
				if s, ok := sites.Get(*cfg, name); ok {
					result = siteChange{Action: "remove", Changed: true, Site: itemFor(*cfg, *creds, s)}
				}
				sites.Delete(cfg, name)
				creds.Delete(name)
				return nil
			})
			if err != nil {
				return storeError(err)
			}
			result.Site.Current, result.Site.LoggedIn = false, false
			return writeResult(f, result, func(w io.Writer) {
				fmt.Fprintf(w, "Removed the saved site %s (%s).\n", name, s.URL)
			})
		},
	}
}

// applyChange runs a local change under the lock, or only computes it
// under --dry-run.
func applyChange(f *rungrad.Factory, change func(*config.Config, *credstore.File) error) error {
	if f.DryRun() {
		cfg, creds, err := loadSites(f)
		if err != nil {
			return err
		}
		return change(&cfg, &creds)
	}
	if err := storeFor(f).Update(change); err != nil {
		var e *wpapi.Error
		if errors.As(err, &e) {
			return err
		}
		return storeError(err)
	}
	return nil
}

func writeChange(f *rungrad.Factory, result siteChange, human func(io.Writer)) error {
	if err := writeResult(f, result, human); err != nil {
		return err
	}
	if result.DryRun {
		infof(f, "Nothing was changed.")
	}
	return nil
}
