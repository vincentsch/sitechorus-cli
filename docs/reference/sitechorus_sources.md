# sitechorus sources

See and set up the site's translation sources

A source is what translates: by hand (manual), a coding agent (agent), WordPress AI (with the AI provider the site set up in WordPress), DeepL (with the site's own DeepL key, counted in characters) and UnSpar (paid in credits). Some cost money. A source with automatic updates on updates the translations it made by itself a few minutes after their original changes. List them with their ready state, this month's use and automatic updates, change a monthly cap or setting, or check that a source works.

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
sitechorus sources
```

## Examples

```
sitechorus sources list
sitechorus sources set wordpress-ai --cap 50000
```

## Related commands

- sitechorus translate
- sitechorus jobs list
