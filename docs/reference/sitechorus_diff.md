# sitechorus diff

Show what changed in an original since its translation

Show, for one language, the translation's status and what changed in the original since the translation was made: changed, added, removed and moved parts, the decisions about parts edited by hand, the site's text diff, coloured on a terminal, and what changed outside the texts, such as a link's address, an image, a code block or the layout.

An update carries the changes outside the texts over without translating anything, unless someone changed the same in the translation. When nothing else changed, the output names the command that does it. --json has them in change_set.markup, each with change (changed, added, removed or moved), what (link, code, image, layout or other) and about, what to find it by.

Without --edition it lists every language's status and counts. A pending update a translation run prepared is named with the command that applies it.

## Flags

```text
      --edition string   Only this language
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
sitechorus diff <id> [--edition <edition>]
```

## Examples

```
sitechorus diff 40 --edition de
sitechorus diff 40
sitechorus diff 40 --edition de --json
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

- sitechorus segments get
- sitechorus sync
- sitechorus conflicts list
