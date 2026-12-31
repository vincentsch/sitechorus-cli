# sitechorus jobs

Follow, stop and retry translation runs

A run (job) translates pages in the background with a source. List the runs, show one with its items, wait for one to end, stop it, start a new run for its failed items, or remove its row from the site's Needs attention list.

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
sitechorus jobs
```

## Examples

```
sitechorus jobs list --status running
sitechorus jobs wait 01JD5A3C9X0000000000000000
```

## Related commands

- sitechorus translate
- sitechorus sources list
