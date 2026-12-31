# sitechorus strings list

List the theme and plugin texts

List the texts of the active theme and plugins that the last scan found, each with its fields as the site sends them, and its translation in one language. --edition names the language (default: the site's first language after the main one); --status (untranslated, translated or all) filters by its translation. --domain is the theme or plugin, --search looks in the texts, and --context looks in their context, both without regard to case: `--context button` finds the button texts.

context is the text's gettext context, which says what it is, such as "Button text". plural is the plural original of a text with plural forms, such as "%s posts" next to "%s post", and null for other texts. forms is how many texts its translation has: 1, or the number of plural forms of the language, such as 2 for German and English. A text whose forms is above 1 is set with one `--plural` per form (`sitechorus strings set`).

shown_to_visitors says whether visitors see the text on the site's pages, as the last scan decided. It is false for theme.json labels (palette, gradient, font size and style variation names), pattern titles and descriptions, and the text of patterns no template or template part uses; those show only in the editors.

Texts are listed only after a scan. Before the first scan, and while a scan still runs, the site's answer carries a next step that says so: people see it as Next: and Run: lines, and --json has it in next_step. --json prints the site's answer: {items, next_cursor, edition, counts, files, next_step}, where counts follow the filters; with --all the items of every page, with the first page's other fields.

## Flags

```text
      --all              Read every page and join the items
      --context string   Only texts whose context contains these words, such as button
      --cursor string    Start after this next_cursor of an earlier page
      --domain string    Only texts of this theme or plugin
      --edition string   The language whose translations you mean
      --limit int        Items per page, at most 200
      --search string    Only texts containing this
      --status string    untranslated, translated or all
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
sitechorus strings list [--edition <id>] [--status untranslated|translated|all] [--domain <domain>] [--search <text>] [--context <words>]
```

## Examples

```
sitechorus strings list --edition de --status untranslated
sitechorus strings list --edition de --context button --json
sitechorus strings list --domain contact-form --json
sitechorus strings list --edition de --all --json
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

- sitechorus strings set
- sitechorus strings scan
