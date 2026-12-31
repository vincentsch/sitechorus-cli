# sitechorus settings

Show and change the site's SiteChorus settings

Show and change the settings: which content types, taxonomies and custom fields are translated, the glossary and the translation notes every translation source gets, the words of each language's addresses, the default version for search engines (x-default), whether SiteChorus tells search engines about changes (IndexNow), how long activity and old change records are kept (keep_activity, keep_old_change_records), and whether SiteChorus's data is deleted with the plugin.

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
sitechorus settings
```

## Examples

```
sitechorus settings get
sitechorus settings set translatable_post_types post,page,product
sitechorus settings set glossary --file glossary.json --dry-run
sitechorus settings set translation_notes --edition de --readers Austria --dry-run
sitechorus settings set bases --edition de --front artikel --dry-run
sitechorus settings set indexnow true --dry-run
sitechorus settings set x_default fr --dry-run
sitechorus settings set keep_activity 2_years --dry-run
```

## Related commands

- sitechorus activity
