# sitechorus editions

Add, change and remove the site's languages

An edition is one language version of the site, such as German or English. The main edition is the site's original language; it is always live and cannot be deleted.

New editions start hidden. Launch one when its content is ready.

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
sitechorus editions
```

## Examples

```
sitechorus editions list
sitechorus editions create de --language de --locale de_DE --name German
sitechorus editions launch de
```

## Related commands

- sitechorus content list
- sitechorus translations link
