# sitechorus equivalents

Set which post stands for a page in another language

A page can have an equivalent in another language: a post written for that language that stands for it there without being a version of it, such as an Austrian imprint for the German one. The language switcher leads to it where the page has neither a version nor a market page in that language; the language links for search engines never name it. `sitechorus content show <id>` lists a post's equivalents with their titles.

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
sitechorus equivalents
```

## Examples

```
sitechorus equivalents set 41 de-at=123 --dry-run
sitechorus equivalents set 41 de-at=none --dry-run
```

## Related commands

- sitechorus content show
