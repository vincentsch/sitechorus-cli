package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"
	"github.com/vincentsch/rungrad/output"

	"github.com/vincentsch/sitechorus-cli/internal/wpapi"
)

// Codes of the token commands' own refusals.
const (
	codeTokenNotFound = "cli_token_not_found"
	codeNotAToken     = "cli_not_a_token"
)

// connection is one item of GET /connections: a connected tool, a login
// or a personal access token. It never holds a token.
type connection struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	CreatedAt  string   `json:"created_at"`
	ExpiresAt  *string  `json:"expires_at"`
	LastUsedAt *string  `json:"last_used_at"`
	Client     *struct {
		Name string `json:"name"`
	} `json:"client"`
}

// kindPersonal marks a personal access token among the connections.
const kindPersonal = "personal"

// connections reads every page of the caller's connections. The token
// commands filter them here, so no page of connections is left out.
func connections(f *rungrad.Factory, cmd *cobra.Command, d deps) (*wpapi.Client, []json.RawMessage, error) {
	client, _, err := siteClient(f, cmd, d)
	if err != nil {
		return nil, nil, err
	}
	list, err := client.All(cmd.Context(), wpapi.Request{Method: http.MethodGet, Route: "/connections", Query: []wpapi.Param{{Key: "limit", Value: strconv.Itoa(wpapi.MaxLimit)}}})
	if err != nil {
		return nil, nil, err
	}
	return client, list.Items, nil
}

func tokenListCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "list",
		Short: "List your personal access tokens",
		Long: "List the personal access tokens of your WordPress user on the site: ID, name, scopes, when each was created, when it expires and when it was last used. The tokens themselves are never shown; the site does not keep them.\n\n" +
			"It reads every page of the site's connections and keeps only the tokens, so it has no --limit, --all or --cursor. " +
			"--json prints {\"items\": [...], \"next_cursor\": null}, each item with the site's connection fields (id, kind, name, user_id, client, scopes, created_at, expires_at, last_used_at, last_used_from).",
		Examples:     []string{"sitechorus auth token list", "sitechorus auth token list --json"},
		Related:      []string{"sitechorus auth token revoke", "sitechorus auth token create"},
		OutputModes:  machineModes,
		RequiresAuth: true,
		SupportsMeta: true,
		Args:         cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			client, items, err := connections(f, cmd, d)
			if err != nil {
				return err
			}
			kept := []json.RawMessage{}
			var tokens []connection
			for _, raw := range items {
				var c connection
				if json.Unmarshal(raw, &c) == nil && c.Kind == kindPersonal {
					kept = append(kept, raw)
					tokens = append(tokens, c)
				}
			}
			data, _ := json.Marshal(map[string]any{"items": kept, "next_cursor": nil})
			model, err := wpapi.DecodeJSON(data)
			if err != nil {
				return err
			}
			meta := output.Meta{}
			setRequestIDs(&meta, client, nil)
			return writeResultWithMeta(f, model, meta, func(w io.Writer) { renderTokens(w, tokens) })
		},
	}
}

func renderTokens(w io.Writer, tokens []connection) {
	table := output.Table{Columns: []string{"ID", "NAME", "SCOPES", "CREATED", "EXPIRES", "LAST USED"}, Empty: "You have no personal access tokens on this site. Create one with: sitechorus auth token create --name <name>"}
	for _, t := range tokens {
		expires := "never"
		if t.ExpiresAt != nil {
			expires = day(*t.ExpiresAt)
		}
		last := "never"
		if t.LastUsedAt != nil {
			last = day(*t.LastUsedAt)
		}
		table.Rows = append(table.Rows, []string{t.ID, t.Name, strings.Join(t.Scopes, ","), day(t.CreatedAt), expires, last})
	}
	output.RenderTable(w, table)
}

// day is the date of an ISO 8601 time, such as 2026-11-12.
func day(at string) string {
	if len(at) >= 10 {
		return at[:10]
	}
	return at
}

func tokenRevokeCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "revoke <id>",
		Short: "Revoke a personal access token",
		Long: "Revoke one of your personal access tokens by its ID from `sitechorus auth token list`. The token stops working at once, for every script and CI job that uses it.\n\n" +
			"Check first with --dry-run, which shows what the site would do. Like logout, it asks no question: the dry run and the idempotency key are enough. " +
			"The ID must be a personal access token; a connected tool or a login is refused with exit 1 (cli_not_a_token). To end this computer's own login, run `sitechorus logout`. An ID that is not one of your connections exits 5 (cli_token_not_found).",
		Examples: []string{
			"sitechorus auth token revoke 01JC0NNECT10N0000000000012 --dry-run",
			"sitechorus auth token revoke 01JC0NNECT10N0000000000012 --json",
		},
		Related:      []string{"sitechorus auth token list", "sitechorus logout"},
		OutputModes:  machineModes,
		Mutates:      true,
		RequiresAuth: true,
		SupportsMeta: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError("Name the token by its ID, from sitechorus auth token list.")
			}
			return nil
		},
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			key, err := idempotencyKey(cmd)
			if err != nil {
				return err
			}
			client, items, err := connections(f, cmd, d)
			if err != nil {
				return err
			}
			var found *connection
			for _, raw := range items {
				var c connection
				if json.Unmarshal(raw, &c) == nil && c.ID == id {
					found = &c
					break
				}
			}
			req := wpapi.Request{Method: http.MethodDelete, Route: "/connections/" + url.PathEscape(id), DryRun: f.DryRun(), IdempotencyKey: key}
			if found == nil && key != "" && !req.DryRun {
				// An earlier call with this key may have revoked it. The dry
				// run keeps this from ending another person's connection.
				preview := req
				preview.DryRun = true
				if _, err := client.Do(cmd.Context(), preview); mayBeGone(err, key) {
					resp, err := client.Do(cmd.Context(), req)
					if err == nil {
						return writeRevoked(f, client, resp, false, id)
					}
					if !mayBeGone(err, key) {
						return err
					}
				}
			}
			switch {
			case found == nil:
				return &wpapi.Error{
					Message: fmt.Sprintf("You have no personal access token with the ID %q on this site.", id),
					Exit:    rungrad.ExitNotFound,
					Code:    codeTokenNotFound,
					Details: map[string]any{"id": id},
					Next:    &wpapi.NextStep{Text: "List your tokens and use one of their IDs.", CLI: "sitechorus auth token list"},
				}
			case found.Kind != kindPersonal:
				return &wpapi.Error{
					Message: fmt.Sprintf("%s is not a personal access token but the login %q, so nothing was revoked.", id, found.Name),
					Exit:    rungrad.ExitUsage,
					Code:    codeNotAToken,
					Details: map[string]any{"id": id, "kind": found.Kind},
					Next:    &wpapi.NextStep{Text: "To end this computer's own login, run sitechorus logout. Other logins are disconnected on the WordPress profile page.", CLI: "sitechorus logout"},
				}
			}
			resp, err := client.Do(cmd.Context(), req)
			if err != nil {
				return err
			}
			return writeRevoked(f, client, resp, req.DryRun, found.Name)
		},
	}
}

// writeRevoked prints the site's answer to a revoked token: for people the
// site's own words of the real call, or the CLI's sentence for a plugin
// that sends none.
func writeRevoked(f *rungrad.Factory, client *wpapi.Client, resp *wpapi.Response, dryRun bool, name string) error {
	return writeAnswer(f, client, resp, dryRun, func(w io.Writer) {
		if !dryRun && writeSaid(w, summaryOf(resp.Body)) {
			return
		}
		fmt.Fprintf(w, "Revoked the token %q. It stops working at once.\n", name)
	})
}
