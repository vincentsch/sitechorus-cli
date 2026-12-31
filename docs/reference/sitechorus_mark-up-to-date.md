# sitechorus mark-up-to-date

Mark a translation as up to date

Tell the site that the translation in --edition matches its original as it is now, for example after checking it by hand. Every part of the original is accepted against the translation's current text, and the text itself does not change. It works for every status except missing, including Not checked yet.

It does not stop the tracking: when the original changes later, the translation shows as outdated again, with the parts that changed. Use it only for a translation the person says is right.

Run it with --dry-run first: the dry run also counts the translation's parts that still have the original's text, such as list items nobody translated, and lists them with their keys. The mark goes ahead all the same and does not change them; `sitechorus segments get <id> --edition <edition>` shows them next to the original, so they can be translated and sent back with segments apply.

The output is the site's own account: those parts first when there are any, what was recorded, then what happens when the original changes. --json prints the site's answer, with recorded (the version of the original the translation now matches), next_change and same_as_original (how many parts still have the original's text, and up to 20 of them).

## Flags

```text
      --edition string           The language of the translation (required)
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
sitechorus mark-up-to-date <id> --edition <edition>
```

## Examples

```
sitechorus mark-up-to-date 12 --edition de --dry-run
sitechorus mark-up-to-date 12 --edition de
sitechorus mark-up-to-date 12 --edition de --dry-run --json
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

- sitechorus diff
- sitechorus content show
