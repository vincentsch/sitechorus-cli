# sitechorus menus

List, translate and set the texts of navigation menus

List the site's classic navigation menus, make a main menu's version in another language, and set the texts of a version that are still the main menu's. A version's untranslated lists its labels (title), descriptions and title attributes (attr_title) that are still the same as in the main menu; `sitechorus menus texts set` sets them.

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
sitechorus menus
```

## Examples

```
sitechorus menus list
sitechorus menus translate 5 --edition de
sitechorus menus texts set 5 --edition de --set 812.title='Notfallkarte erstellen' --dry-run
```

## Related commands

- sitechorus switcher place
- sitechorus strings list
