# sitechorus editions market clear

Remove a language's market details

Remove the market details of a language, so it is a plain language again: themes and plugins get no market details for it, and translation sources are no longer told about its country. While the language shows market pages the site refuses this (sitechorus_market_required): choose another content policy first with `sitechorus editions update <id> --content-policy hide` or `fallback`.

--dry-run prints the site's sentence and changes nothing; the real call prints what it did. A language without market details answers that it has none, and exits 0. --json prints the site's answer: {action, dry_run, changed, fields, edition, before, summary}. It needs the manage permission; a language that does not exist exits 5.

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
sitechorus editions market clear <id>
```

## Examples

```
sitechorus editions market clear de-ch --dry-run
sitechorus editions market clear de-ch --json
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

- sitechorus editions market set
- sitechorus editions update
