# sitechorus market-pages leave-out

Leave an original out of a market language

Leave an original page or post, and with it its versions, out of a market language: the language then shows no market page of it, and the page's address there leads to its own address. --undo shows it there again. Name the original, not one of its versions. The mark can be set before the language shows market pages.

Where another published page already has the address it would get there, the site refuses --undo (sitechorus_slug_taken) and names that page: link the two, or change the address of one of them.

--dry-run prints the site's sentence of what visitors would get, such as "/at/impressum/ would lead to /impressum/.", and changes nothing; the real call prints what visitors get now. --json prints the site's answer: {action, dry_run, changed, object, edition, shown, status, left_untranslated_by, market_reason, taken_by, url, summary}.

## Flags

```text
      --edition string           The market language (required)
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --undo                     Show the page in the market language again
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
sitechorus market-pages leave-out <id> --edition <edition> [--undo]
```

## Examples

```
sitechorus market-pages leave-out 41 --edition de-at --dry-run
sitechorus market-pages leave-out 41 --edition de-at --undo --json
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

- sitechorus content list
- sitechorus content show
