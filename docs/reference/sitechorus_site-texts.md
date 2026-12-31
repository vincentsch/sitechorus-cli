# sitechorus site-texts

Show and set the site title, tagline and other site texts per language

Site texts are the site title (blogname), the tagline (blogdescription) and other options the site registers, translated per language.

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
sitechorus site-texts
```

## Examples

```
sitechorus site-texts get
sitechorus site-texts set de --set blogname='Birkenhof Gartenbau' --set blogdescription='Alles für den Garten'
```

## Related commands

- sitechorus strings list
