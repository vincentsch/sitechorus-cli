# sitechorus update

Check whether a newer sitechorus exists

Read the manifest of the newest release and say whether this sitechorus is the newest version, or which version is newer and how to install it.

It only checks. It never downloads or replaces sitechorus, and it never runs on its own. Releases are read from https://www.sitechorus.com/cli/, or from SITECHORUS_RELEASES_URL when it is set. Without a network connection it exits 2.

## Flags

```text
      --check   Check for a newer version (required)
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
sitechorus update --check
```

## Examples

```
sitechorus update --check
sitechorus update --check --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Related commands

- sitechorus version
