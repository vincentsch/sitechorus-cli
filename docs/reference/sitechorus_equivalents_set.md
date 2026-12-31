# sitechorus equivalents set

Set the equivalents of a post

Set, for each named language, the post that stands for this post there; <language>=none removes the equivalent. Languages you do not name stay as they are. An equivalent is a post written in that language, not a version of this post. A post that has no equivalent in this post's language gets this post as its own, so the two lead to each other.

--dry-run prints the site's sentences and changes nothing; the real call prints what it did, with the posts that now lead back. --json prints the site's answer: {action, dry_run, changed, object, equivalents, linked_back, summary}. A post or language that does not exist exits 5.

## Flags

```text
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
sitechorus equivalents set <id> <language>=<post id|none>...
```

## Examples

```
sitechorus equivalents set 41 de-at=123
sitechorus equivalents set 41 de-at=123 de-ch=124 --dry-run
sitechorus equivalents set 41 de-at=none --dry-run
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

- sitechorus content show
