# sitechorus jobs dismiss

Remove a run's row from Needs attention

Remove a run that stopped or has failed items from the site's Needs attention list (`sitechorus status`), for everyone who manages the site. The run, its items and `sitechorus jobs retry` stay as they are; a run's row also goes by itself once its failed items are in order. Dismiss a row only when the person says so.

--dry-run says what would happen. Both calls print the site's sentence; a run without a row answers "Nothing to dismiss." and exits 0. --json prints the site's answer: {action, dry_run, changed, job, summary}. A run that does not exist exits 5.

## Flags

```text
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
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
sitechorus jobs dismiss <id>
```

## Examples

```
sitechorus jobs dismiss 01JD5A3C9X0000000000000000 --dry-run
sitechorus jobs dismiss 01JD5A3C9X0000000000000000 --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Preview changes

This command makes changes. Use `--dry-run` to see what would change without changing anything.

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus status
- sitechorus jobs retry
