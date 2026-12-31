# sitechorus menus translate

Make a menu's version in another language

Ask the site to make the version of a main navigation menu in another language. Its items point to the translations of their pages, posts and terms; items without one are left off. Labels, descriptions and title attributes are copied as they are.

After the real call, people also see the texts that are still the same as in the main menu, with the version's item IDs, and the site's next step with the command that sets them, `sitechorus menus texts set`. A dry run names those texts in its summary. --json prints the site's report, where items.untranslated lists the texts (on a dry run with the main menu's item IDs).

## Flags

```text
      --edition string           The language of the new version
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
sitechorus menus translate <id> --edition <id>
```

## Examples

```
sitechorus menus translate 5 --edition de --dry-run
sitechorus menus translate 5 --edition de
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
- sitechorus menus texts set
- sitechorus switcher place
