# sitechorus menus list

List the menus, their versions and the texts still in the main language

List the site's classic navigation menus: each main menu with its version in every other language, and each version with its language and its main menu. The list is not paged.

A version's untranslated lists its texts that are still the same as in the main menu: labels (title), descriptions (description) and title attributes (attr_title), each with the version's item ID. A text that is the same in both languages, such as "FAQ", stays listed. Set them with `sitechorus menus texts set`.

People see a table with ID, NAME, LANGUAGE, VERSION OF, VERSIONS and UNTRANSLATED (how many of a version's texts are still the main menu's), then each version's untranslated texts with their item ID, field and text. --json prints the site's answer: {menus: [{id, name, items, locations, edition, of, versions, untranslated}]}.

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
sitechorus menus list
```

## Examples

```
sitechorus menus list
sitechorus menus list --json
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

- sitechorus menus translate
- sitechorus menus texts set
