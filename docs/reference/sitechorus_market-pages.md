# sitechorus market-pages

Leave pages out of a market language, or show them there again

A language with market details that shows market pages (content policy market_pages) shows the chosen kinds of pages of the language it falls back to at its own address, with its own details, where it has no version of its own. Those are its market pages. List them with `sitechorus content list --edition <id> --status market_page`; `sitechorus content show <id>` says why a page is not shown in a market language.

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
sitechorus market-pages
```

## Examples

```
sitechorus content list --edition de-at --status market_page
sitechorus market-pages leave-out 41 --edition de-at --dry-run
sitechorus market-pages leave-out 41 --edition de-at --undo --dry-run
```

## Related commands

- sitechorus content list
- sitechorus editions market set
- sitechorus settings set market_page_post_types
