# sitechorus sources show

Show one translation source

Show one source as `sitechorus sources list` reads it: ready state with the next step when it is not ready, cost, this month's use, cap, automatic updates, whether it fills the empty texts of images, and settings. Settings that hold secrets are only named, never shown.

For DeepL it also shows the saved key (its last four characters, never the key), what was left on the DeepL plan at the last check, and per language which of the translation notes DeepL follows.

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
sitechorus sources show <id>
```

## Examples

```
sitechorus sources show wordpress-ai
sitechorus sources show deepl
sitechorus sources show wordpress-ai --json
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

- sitechorus sources set
- sitechorus sources test
