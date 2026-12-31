# sitechorus jobs list

List translation runs, newest first

List the runs of this login, newest first, with their state and progress. --status is queued, running, done, cancelled or failed. --status failed also lists finished runs where some items failed; they are done, and their progress says how many failed. Estimates are not runs and are never listed; `sitechorus jobs show <id>` shows one.

## Flags

```text
      --all             Read every page and join the items
      --cursor string   Start after this next_cursor of an earlier page
      --limit int       Items per page, at most 200
      --status string   Only runs in this state
```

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
sitechorus jobs list [--status <status>]
```

## Examples

```
sitechorus jobs list
sitechorus jobs list --status running --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus jobs show
- sitechorus jobs wait
