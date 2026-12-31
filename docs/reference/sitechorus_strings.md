# sitechorus strings

List and set the texts of the theme and plugins

Strings are the texts your theme and plugins show, such as button labels, translated per language so a visitor never meets an English button on a German page. Content lives in `sitechorus content`; the site title and tagline in `sitechorus site-texts`.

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
sitechorus strings
```

## Examples

```
sitechorus strings list --edition de --status untranslated
sitechorus strings list --edition de --context button
sitechorus strings set 101 --edition de --text Weiterlesen
```

## Related commands

- sitechorus site-texts get
- sitechorus menus list
