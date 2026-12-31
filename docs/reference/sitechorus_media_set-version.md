# sitechorus media set-version

Show another image in a language wherever this image appears

Set the image that a language's pages show wherever this image appears, with this image's texts in that language. The image and its version are both images of the media library, named by their IDs; the language is not the main one.

--dry-run says what would happen. Both calls print the site's sentence; a version the image already has answers changed: false. --json prints the site's answer: {action, dry_run, changed, versions, summary}.

The site refuses with sitechorus_invalid_media_version and a reason: not_image (the image or the version is not an image, or no image has the ID given with --image), same_image (an image cannot be its own version), chained (a version has no versions of its own, and an image with versions is nobody's version) and taken (the version already stands in for another image in that language); sitechorus_main_edition_media_versions for the main language, which always shows the image itself; and sitechorus_media_versions_full when the versions of all languages together would pass the site's limit of 32 KB, about 500 images. These exit 1. An image ID or language that does not exist exits 5.

## Flags

```text
      --edition string           The language whose pages show the version (required)
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --image int                The ID of the image those pages show instead (required)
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
sitechorus media set-version <id> --edition <edition> --image <id>
```

## Examples

```
sitechorus media set-version 57 --edition de --image 58 --dry-run
sitechorus media set-version 57 --edition de --image 58 --json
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

- sitechorus media versions
- sitechorus media remove-version
- sitechorus seo images
