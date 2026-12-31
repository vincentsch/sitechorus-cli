# sitechorus editions dismiss-offer

Say "Not now" to the offer to translate a language again

When a saved change of a language's translation notes or glossary entries changes what its translation sources get, the site offers to translate its pages again (notes_changed in Needs attention, `sitechorus status`). This says "Not now" to that offer for everyone; the language's pages stay as they are. A run that translates the language again (`sitechorus translate --again`) removes the offer too. Dismiss it only when the person says so.

--dry-run says what would happen. Both calls print the site's sentence; a language without an offer answers "Nothing to dismiss." and exits 0. --json prints the site's answer: {action, dry_run, changed, edition, summary}. A language that does not exist exits 5.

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
sitechorus editions dismiss-offer <id>
```

## Examples

```
sitechorus editions dismiss-offer de --dry-run
sitechorus editions dismiss-offer de --json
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
- sitechorus translate
