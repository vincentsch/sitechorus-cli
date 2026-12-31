# sitechorus media remove-version

Show the image itself again in a language

Remove the image version a language's pages show instead of this image, so they show the image itself again. --dry-run says what would happen. Both calls print the site's sentence; an image without a version in the language answers changed: false. --json prints the site's answer: {action, dry_run, changed, versions, summary}. The main language is refused with sitechorus_main_edition_media_versions (exit 1); an image ID or language that does not exist exits 5.

## Flags

```text
      --edition string           The language whose version is removed (required)
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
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
sitechorus media remove-version <id> --edition <edition>
```

## Examples

```
sitechorus media remove-version 57 --edition de --dry-run
sitechorus media remove-version 57 --edition de --json
```

## Output

Shows text you can read in your terminal.

Use --json to get JSON for scripts and other programs.

Use --jq to filter the JSON output with a jq expression.

Use --template to format the output with a Go template.

## Authentication

This command requires a credential.

## Preview changes

This command makes changes. Use `--dry-run` to see what would change without changing anything.

## Metadata

This command can attach request metadata. In advanced-output apps, add `--include-meta` to a supported machine output mode to wrap the result as `{data, meta}`.

## Related commands

- sitechorus media versions
- sitechorus media set-version
