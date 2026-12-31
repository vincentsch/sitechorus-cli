# sitechorus sites

List and manage your saved sites

Each login is saved as a site, named after its address (example.com becomes example-com). Commands work on the current site; --site <name> or SITECHORUS_SITE picks another for one command.

--site-url and SITECHORUS_SITE_URL name a site by address instead, for example together with a personal access token in SITECHORUS_TOKEN.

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
sitechorus sites
```

## Examples

```
sitechorus sites list
sitechorus sites use shop
```

## Related commands

- sitechorus login
- sitechorus sites list
