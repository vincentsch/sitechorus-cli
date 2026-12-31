# sitechorus editions market set

Set a language's market details

Set the market details of a language: --country (a two-letter country code, such as AT), --currency (a three-letter currency code, such as EUR, or none), --units (metric or imperial) and extra details that themes and plugins read. --data <key>=<text> sets an extra detail to a text, --data <key>:=<JSON value> to a number or true or false, such as --data vat_rate:=20, and --remove-data <key> removes one, or does nothing when there is none with that key; each can be given more than once. Keys are lowercase letters, digits and underscores.

The command reads the language and sends its whole market with your changes; what you do not name stays as it is. A language without market details needs --country. A country that differs from the region of the language's tag is allowed, and the site's sentence says so.

--dry-run prints the site's sentence of what the language would get, such as "German (Austria) gets market details: Austria, Euro, metric units, and 2 extra details.", and changes nothing. The real call prints what it has now. --json prints the site's answer: {action, dry_run, changed, fields, edition, before, summary}. It needs the manage permission; a language that does not exist exits 5.

## Flags

```text
      --country string            Two-letter country code, such as AT
      --currency string           Three-letter currency code, such as EUR, or none
      --data stringArray          Set an extra detail: <key>=<text>, or <key>:=<JSON value> for a number or true or false
      --idempotency-key string    Key that makes a retried change apply only once (default: a new key)
      --remove-data stringArray   Remove the extra detail with this key
      --units string              Units the language's pages use: metric or imperial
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
sitechorus editions market set <id> [--country <code>] [--currency <code>|none] [--units metric|imperial] [--data <key>=<text>]... [--data <key>:=<JSON value>]... [--remove-data <key>]...
```

## Examples

```
sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run
sitechorus editions market set de-at --data hotline="+43 1 234 5678" --dry-run
sitechorus editions market set de-at --data vat_rate:=20 --remove-data partner_tag --dry-run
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

- sitechorus editions show
- sitechorus editions market clear
- sitechorus editions update
