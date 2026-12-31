# sitechorus editions market

Set or remove a language's market details

A language can be a market: a language for readers in one country, such as German for Austria (de-at), with the country, its currency, the units its pages use and extra details that themes and plugins read. Market details let the language show market pages: pages of the language it falls back to, shown at its own address where it has no version of its own (`sitechorus editions update <id> --content-policy market_pages`). Translation sources are told that its readers live in the country.

`sitechorus editions show <id>` shows the market details. Both commands need the manage permission.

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
sitechorus editions market
```

## Examples

```
sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run
sitechorus editions market clear de-ch --dry-run
```

## Related commands

- sitechorus editions show
- sitechorus market-pages
