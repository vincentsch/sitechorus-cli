# sitechorus export

Write what SiteChorus knows about the site's content as JSON

Write what SiteChorus knows about the site's content as one JSON document: the languages, which pages are translations of each other and where they came from, the choices you made, translated texts and settings. Keys, passwords, tokens, connected tools and anything about people are never in it, and the pages, menus and images themselves are in WordPress's own export.

It needs the manage permission and changes nothing. The document goes to standard output, or to the file named with --out. Only you can read that file; on Windows it has the permissions of its folder. An existing file with that name is replaced once the new one is written in full, so a full disk or a stopped command leaves it as it was. A symbolic link is replaced, not followed. --out - means standard output.

Keep the file outside a folder that visitors of a website can reach: the export also names pages that are not published.

With --out <file> and --json, the result is {"file": <path>, "bytes": <size>}.

## Flags

```text
      --out string   Write the document to this file, which replaces an existing one; - means standard output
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
sitechorus export [--out <file>]
```

## Examples

```
sitechorus export --out sitechorus-export.json
sitechorus export > sitechorus-export.json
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

- sitechorus settings get
