# sitechorus sites remove

Log out of a saved site and forget it

Log out of a saved site (ending the login on the site), then forget the site and its login on this computer. If it was the current site, no site is current afterwards.

It asks before it acts; without a terminal, with --json or with --no-prompt it needs --confirm. If the site cannot be reached, nothing is removed; --local skips the site for sites that are gone.

## Flags

```text
      --confirm   Remove without asking
      --local     Do not contact the site; only forget it on this computer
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
sitechorus sites remove <name>
```

## Examples

```
sitechorus sites remove shop
sitechorus sites remove old-site --local --confirm
sitechorus sites remove shop --dry-run
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Preview changes

This command makes changes. Use `--dry-run` to see what would change without changing anything.

## Destructive

This command performs a destructive action and asks for confirmation before acting. Preview it first with `--dry-run`; outside a dry run it proceeds only after explicit confirmation, and in non-interactive mode (`--json`, `--no-prompt`, or no terminal) it requires a confirmation flag instead of blocking.

## Related commands

- sitechorus logout
- sitechorus sites list
