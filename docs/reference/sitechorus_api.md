# sitechorus api

Call the SiteChorus API directly

Send a request straight to the site's SiteChorus API (sitechorus/v1) and print the answer.

Paths are relative to the API, such as /editions or /editions/de. Full addresses, .. segments and other WordPress APIs are refused. The commands for logging in and creating tokens are not reachable here: use sitechorus login, sitechorus logout and sitechorus auth token create. Writes that may start a paid translation run (POST /jobs, translating with a source, sync updates and taking a fresh translation of a part) are refused unless they are dry runs: use sitechorus translate, jobs retry, translations add --source, sync --update and conflicts resolve --take, which show the estimate and ask first.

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
sitechorus api
```

## Examples

```
sitechorus api get /editions
sitechorus api schema --jq '.paths | keys'
```

## Related commands

- sitechorus api get
- sitechorus api schema
