# sitechorus media

Give images versions in other languages

An image with words in it, such as a logo, a featured image with a headline or an infographic, can have an image version in a language other than the main one: another image from the media library that the language's pages show wherever the image appears (featured images, images in content, galleries, the logo, the site icon and the images SEO plugins print), with the image's own texts in that language. For other images their texts are enough.

One level only: a version has no versions of its own, an image with versions is nobody's version, an image stands in for at most one image per language, and the main language always shows the image itself. Stored content, the texts, the admin, the editors, the REST API and WP-CLI see the image as it is.

The commands take image IDs, the attachment IDs of the media library. Apart from `sitechorus seo images`, which lists the images of a language's pages that lack an alt text or a version, no command lists images: ask the person for an ID you do not have.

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
sitechorus media
```

## Examples

```
sitechorus media versions 57
sitechorus media set-version 57 --edition de --image 58 --dry-run
sitechorus media remove-version 57 --edition de --dry-run
```

## Related commands

- sitechorus seo images
- sitechorus translate
