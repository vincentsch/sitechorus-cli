# sitechorus segments get

Fetch the parts of a page that need translating

Fetch the parts of an original for one target language as one sitechorus.segments.v1 document, following every page the site sends. <id> is the original the translation tracks; --edition is the target language.

--only changed returns what an update needs (changed and added parts, plus the parts edited by hand that need a decision), --only missing the parts never translated, and --only conflicts the decisions.

An update also carries over what needs no text: the parts the original removed or moved, and what it changed outside its texts, such as a link's address, an image, a code block or the layout. The document lists them under structure (removed, moved, markup). It can have no parts and still hold such changes: send it back as it is, and `sitechorus segments apply` carries them out.

With --json, or with --out <file>, you get the whole document: translate each part's text, keep its key and hash, and send the document back with `sitechorus segments apply`. With --out <file> and --json, stdout gets {file, parts, structure_changes, batch_id, source_fingerprint} instead of the document, where structure_changes counts what is under structure. Without --json or --out, a short table lists the parts. --out replaces an existing file with that name (a symbolic link too, which it does not follow) once the new one is written in full; --out - prints the document on standard output.

Several originals and languages: name the originals as a comma list (4,5,6) or as separate arguments (4 5 6), and the languages as --edition de,fr,nl. The command fetches each original's parts for each language in turn, the originals in the order given and each original's languages in the order given. With --json or --out you get {"documents": [...]}, one document per original and language in that order, each naming its original (object) and its language (target_edition), which `sitechorus segments apply` takes as it is; with --out <file> and --json, stdout gets {file, documents: [{source_id, target_edition, parts, structure_changes, batch_id, source_fingerprint}]}. Without --json or --out, there is one table per original and language. When one original cannot be fetched (not found, the ID of a translation, a missing permission), the command stops with that error and writes no file.

If the original changes while the pages are fetched, the command stops with sitechorus_source_changed; fetch again.

## Flags

```text
      --edition string   The target language, or a comma list such as de,fr,nl (required)
      --only string      Only changed, missing or conflicts
      --out string       Write the document to this file, which replaces an existing one; - means standard output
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
sitechorus segments get <id>[,<id>...] --edition <edition>[,<edition>...]
```

## Examples

```
sitechorus segments get 41 --edition en --json > todo.json
sitechorus segments get 41 --edition en --only changed --out todo.json
sitechorus segments get 41 --edition de,fr,nl --out todo.json
sitechorus segments get 4,5,6 --edition de --out todo.json
sitechorus segments get 41 --edition en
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

- sitechorus segments apply
- sitechorus diff
