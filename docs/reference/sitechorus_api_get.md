# sitechorus api get

Read from the SiteChorus API

Read from the SiteChorus API.

Each --field becomes a query parameter. Lists answer with {"items": [...], "next_cursor": ...}; --all reads every page and joins the items.

## Flags

```text
      --all                 Read every page and join the items
      --cursor string       Start after this next_cursor of an earlier page
  -f, --field stringArray   A field as key=value, or key:=JSON for a typed body value (repeatable)
      --limit int           Items per page, at most 200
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
sitechorus api get <path>
```

## Examples

```
sitechorus api get /editions
sitechorus api get /editions --all --json
sitechorus api get /editions/de --jq .name
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus api post
- sitechorus api schema
