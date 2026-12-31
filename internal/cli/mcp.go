package cli

import (
	"github.com/spf13/cobra"
	rungrad "github.com/vincentsch/rungrad"

	"github.com/vincentsch/sitechorus-cli/internal/mcp"
	"github.com/vincentsch/sitechorus-cli/internal/version"
)

func mcpCommand(d deps) *rungrad.Command {
	cmd := &rungrad.Command{
		Use:      "mcp",
		Short:    "Give coding agents sitechorus as MCP tools",
		Long:     "Serve sitechorus to coding agents that use the Model Context Protocol (MCP), such as Claude Code and Codex.",
		Examples: []string{"claude mcp add sitechorus -- sitechorus mcp serve"},
		Related:  []string{"sitechorus mcp serve"},
	}
	cmd.AddCommand(mcpServeCommand(d))
	return cmd
}

func mcpServeCommand(d deps) *rungrad.Command {
	return &rungrad.Command{
		Use:   "serve",
		Short: "Serve sitechorus as MCP tools over standard input and output",
		Long: "Run a local MCP server over standard input and output for a coding agent. The agent starts it; you do not run it yourself.\n\n" +
			"Each tool runs its sitechorus command inside the server, such as sitechorus_get_status for `sitechorus status` and sitechorus_apply_segments for `sitechorus segments apply`, and answers with the command's JSON. " +
			"Every write tool takes dry_run. sitechorus_launch_edition, sitechorus_mark_up_to_date and sitechorus_resolve_conflict change the site only with confirm: true. " +
			"No tool spends money without an estimate: sitechorus_create_job needs confirm_estimate for a paid source.\n\n" +
			"Starting the server and listing its tools need no login. Tools use the current site, the site given with --site here, or the site argument of each call. " +
			"Log in first with `sitechorus login <url>` in your own terminal.\n\n" +
			"Add it to Claude Code:\n\n  claude mcp add sitechorus -- sitechorus mcp serve\n\n" +
			"Add it to Codex:\n\n  codex mcp add sitechorus -- sitechorus mcp serve\n\n" +
			"or in ~/.codex/config.toml:\n\n  [mcp_servers.sitechorus]\n  command = \"sitechorus\"\n  args = [\"mcp\", \"serve\"]",
		Examples: []string{
			"claude mcp add sitechorus -- sitechorus mcp serve",
			"codex mcp add sitechorus -- sitechorus mcp serve",
			"claude mcp add shop -- sitechorus mcp serve --site shop",
		},
		Related: []string{"sitechorus login", "sitechorus status"},
		Args:    cobra.NoArgs,
		Run: func(f *rungrad.Factory, cmd *cobra.Command, args []string) error {
			opts := mcp.Options{Version: version.Version}
			// The global flags given to the server apply to every tool.
			if flag := cmd.Flags().Lookup("site"); flag != nil && flag.Changed {
				opts.Site = flag.Value.String()
			}
			for _, name := range []string{"config", "auth-file"} {
				if flag := cmd.Flags().Lookup(name); flag != nil && flag.Changed {
					opts.Flags = append(opts.Flags, "--"+name+"="+flag.Value.String())
				}
			}
			opts.Run = mcp.AppRunner(func() *rungrad.App { return newApp(d) }, func(tool *rungrad.Factory) {
				tool.LookupEnv = f.LookupEnv
				tool.UserConfigDir = f.UserConfigDir
			})
			return mcp.Serve(cmd.Context(), opts, f.Stdin, f.Stdout)
		},
	}
}
