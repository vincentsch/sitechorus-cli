# sitechorus conflicts

Settle decisions about parts edited by hand

A decision is a part of a translation that someone edited by hand and whose original has changed since, or was removed. Updates never overwrite such a part; settle it by keeping the hand-edited text, writing new text, or removing a part the original no longer has.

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
sitechorus conflicts
```

## Examples

```
sitechorus conflicts list 40 --edition de
sitechorus conflicts resolve 40 --edition de --part blocks/3/p --keep
```

## Related commands

- sitechorus diff
- sitechorus segments get
