# sitechorus mcp serve

Serve sitechorus as MCP tools over standard input and output

Run a local MCP server over standard input and output for a coding agent. The agent starts it; you do not run it yourself.

Each tool runs its sitechorus command inside the server, such as sitechorus_get_status for `sitechorus status` and sitechorus_apply_segments for `sitechorus segments apply`, and answers with the command's JSON. Every write tool takes dry_run. sitechorus_launch_edition, sitechorus_mark_up_to_date and sitechorus_resolve_conflict change the site only with confirm: true. No tool spends money without an estimate: sitechorus_create_job needs confirm_estimate for a paid source.

Starting the server and listing its tools need no login. Tools use the current site, the site given with --site here, or the site argument of each call. Log in first with `sitechorus login <url>` in your own terminal.

Add it to Claude Code:

  claude mcp add sitechorus -- sitechorus mcp serve

Add it to Codex:

  codex mcp add sitechorus -- sitechorus mcp serve

or in ~/.codex/config.toml:

  [mcp_servers.sitechorus]
  command = "sitechorus"
  args = ["mcp", "serve"]

## Inherited flags

```text
      --auth-file string   Path to the credentials file
      --config string      Path to the config file
      --dry-run            Show what a change would do without changing anything
      --include-meta       Wrap machine output as {data, meta} (commands that expose request metadata)
      --jq string          Transform stable JSON output with a jq expression (commands with machine output)
      --json               Output stable JSON instead of the human view
      --no-ansi            Disable all ANSI/control sequences in human output
      --no-color           Disable color in human output
      --no-pager           Never use a pager for long human output
      --no-prompt          Never block on an interactive prompt
      --plain              Print unstyled, copy-safe text (commands with human output)
      --quiet              Suppress non-essential output
      --site string        Saved site to use (default: the current site)
      --site-url string    Address of the WordPress site, such as https://example.com
      --template string    Render stable JSON output through a Go text/template (commands with machine output)
```

## Usage

```
sitechorus mcp serve
```

## Examples

```
claude mcp add sitechorus -- sitechorus mcp serve
codex mcp add sitechorus -- sitechorus mcp serve
claude mcp add shop -- sitechorus mcp serve --site shop
```

## Related commands

- sitechorus login
- sitechorus status
