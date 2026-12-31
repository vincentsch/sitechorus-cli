# sitechorus menus texts set

Set texts of a menu's version in one language

Set the labels, descriptions and title attributes of items of a menu's version in one language. <id> is the main menu or its version, and --edition the version's language.

Each --set names an item by its ID in the version, a field and the new text: <field> is title (the label), description or attr_title (the title attribute). The item IDs come from untranslated in `sitechorus menus list --json`, or from the answer of `sitechorus menus translate`. A text you do not give stays as it is. An empty title makes the item of a page show the page's title; a custom link needs a label.

Run it with --dry-run first. The site refuses the whole request when an item is not the version's, an item is sent twice or there are more than 200 items, and changes nothing; a missing menu, language or version exits 5. People see the site's summary; --json prints its answer: {action, dry_run, changed, menu, summary}, where menu is the version as `sitechorus menus list` shows it.

## Flags

```text
      --edition string           The language of the version
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --set stringArray          An item's text as <item>.<field>=<text>, where <field> is title, description or attr_title (repeatable)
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
sitechorus menus texts set <id> --edition <id> --set <item>.<field>=<text>...
```

## Examples

```
sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --dry-run
sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --set 815.description='Hilfe und Kontakt'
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

- sitechorus menus list
- sitechorus menus translate
