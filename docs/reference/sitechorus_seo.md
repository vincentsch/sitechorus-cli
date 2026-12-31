# sitechorus seo

Check what search engines see of each language

Check the site's languages as search engines see them: what they may get wrong, from the site's last check (check), and a new check now (check-again), where the links in a language's pages lead (links), which images of a language's pages lack an alt text or an image version in it (images), and which titles several of a language's pages share (titles).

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
sitechorus seo
```

## Examples

```
sitechorus seo check
sitechorus seo check-again --wait
sitechorus seo links --edition de
sitechorus seo images --edition de
sitechorus seo titles --edition de
```

## Related commands

- sitechorus status
- sitechorus media
