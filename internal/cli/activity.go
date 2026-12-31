package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"
)

// activityEntry is one entry of GET /activity.
type activityEntry struct {
	CreatedAt string `json:"created_at"`
	Action    string `json:"action"`
	Object    *struct {
		Kind string `json:"kind"`
		ID   int    `json:"id"`
	} `json:"object"`
	Edition string `json:"edition"`
	UserID  int    `json:"user_id"`
	Channel string `json:"channel"`
	Client  string `json:"client"`
	Message string `json:"message"`
}

// who names who made an entry the way the site's own activity screen
// does, with a person's user ID in place of their name: the person and
// the tool they used, SiteChorus for an automatic update (and the person
// it ran for), and where the entry came from when it names no person,
// such as an entry of a person whose personal data was erased.
func (e activityEntry) who() string {
	person := "SiteChorus"
	if e.UserID > 0 {
		person = fmt.Sprintf("user %d", e.UserID)
	}
	switch {
	case e.Client != "":
		return person + " with " + e.Client
	case e.Channel == "automatic" && e.UserID > 0:
		return "SiteChorus, for " + person
	case e.Channel == "automatic":
		return "SiteChorus"
	case e.UserID > 0:
		switch e.Channel {
		case "admin":
			return person + " in wp-admin"
		case "cli":
			return person + " with WP-CLI"
		case "api":
			return person + " with the API"
		}
		return person
	}
	switch e.Channel {
	case "admin":
		return "a removed user in wp-admin"
	case "cli":
		return "WP-CLI"
	case "api":
		return "a connected tool"
	}
	return "SiteChorus"
}

func (e activityEntry) object() string {
	switch {
	case e.Object != nil && e.Edition != "":
		return fmt.Sprintf("%s %d (%s)", e.Object.Kind, e.Object.ID, e.Edition)
	case e.Object != nil:
		return fmt.Sprintf("%s %d", e.Object.Kind, e.Object.ID)
	case e.Edition != "":
		return e.Edition
	}
	return "-"
}

func activityCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "activity",
		Short: "Show what SiteChorus changed or was told to change, newest first",
		Long: "Show the site's activity log, newest first: when, who (the person, and the tool they used), what happened, and the post, term or language it was about. " +
			"Reading it needs the manage permission in WordPress. The log never holds a token. " +
			"The entries of a person whose personal data was erased name no person: they say only where the change came from, such as \"a removed user in wp-admin\", \"WP-CLI\" or \"a connected tool\".",
		Examples: []string{
			"sitechorus activity",
			"sitechorus activity --limit 10 --json",
			"sitechorus activity --all",
		},
		Related:      []string{"sitechorus settings get"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			_, err := pagingQuery(cmd, nil)
			return err
		},
		Configure: addPagingFlags,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			req, err := listRequest(cmd, "/activity", nil)
			if err != nil {
				return err
			}
			return featureList(f, cmd, d, featureActivity, req, func(w io.Writer, page listPage[activityEntry]) {
				table := output.Table{Columns: []string{"TIME", "WHO", "WHAT", "OBJECT"}, Empty: "Nothing yet. Changes to languages and translations show up here."}
				for _, e := range page.Items {
					table.Rows = append(table.Rows, []string{shortTime(e.CreatedAt), e.who(), e.Message, e.object()})
				}
				output.RenderTable(w, table)
			})
		},
	}
}
