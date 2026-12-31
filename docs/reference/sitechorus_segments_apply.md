# sitechorus segments apply

Send your translated parts to the site

Send translated parts back to the site. The file is either the document from `sitechorus segments get` with each part's text translated, or a list of {key, hash, text} (alone or as {batch_id, source_fingerprint, segments}). Use - to read standard input. Parts marked locked: true are left out: they need a decision (`sitechorus conflicts list`).

A list without a batch_id, such as a bare list of {key, hash, text}, is sent with the batch_id of the parts sitechorus reads just before. The site still checks each part's hash against the current original and rejects a part whose original moved on (sitechorus_source_changed), and the same list can be sent again, such as with --status publish. A bare list works for one original and one language; for several, use the documents of `sitechorus segments get`.

Before sending anything, sitechorus reads the page's current parts and checks the whole file: every part needs a string key, hash and text, keys appear once and belong to this page, and each part whose hash is still current keeps the original's markers and fits its max_length (counted in characters). If anything is wrong, it lists every problem in details.errors[], sends nothing and exits 1. Parts with an older hash go to the site, which rejects them with their current hash. The slug is offered only while the translation does not exist; once it does, a slug in the file is left out with a note, so a file can be sent again after an interrupted run.

What the original removed, moved or changed outside its texts (a link's address, an image, a code block, the layout) is carried over only when the file has the source_fingerprint of the current original, so the site never applies a change you did not fetch. Changes outside the texts also wait until every new text of the update is there. A file whose document has no parts left still carries them out: send it back as it is.

Large pages are sent in chunks of the site's limit (200 parts unless it says otherwise); with --idempotency-key each chunk gets <key>:1, <key>:2 and so on. The command exits 0 when anything was applied, or when there was nothing to do; rejected parts are listed with their next step. It exits 1 with sitechorus_segments_rejected when nothing could be applied. Any other failure stops it with its usual exit code, and details.applied_before_failure lists what earlier chunks applied; running the same command again is safe.

With --json a single chunk prints the site's answer unchanged. Several chunks print one joined object: applied, skipped and rejected joined, structure, structure_changes added up, and status, needs_update and translation from the last chunk that was applied, plus chunks. A dry run over several chunks keeps every chunk's summary and leaves out the final status, which only the real run knows.

Several languages: --edition de,fr,nl with the {"documents": [...]} file of `sitechorus segments get --edition de,fr,nl`. The languages must be the target_edition values of the documents, each once; otherwise nothing is sent. Every document is checked first, then each is applied to its language exactly as a single apply is, in the order given. With --idempotency-key every request gets <key>:<edition>:<chunk>, such as <key>:de:1. --json prints {"results": [{"source_id": 41, "edition": "de", ...the single-language result...}]}. Rejected parts are recorded in their language's result and the command goes on with the next language. It exits 0 when every language applied a part or had nothing to apply; otherwise it exits 1 with sitechorus_segments_rejected and details.results lists every language. Any other failure stops it at once with its usual exit code; details.applied_before_failure then lists by language what was applied, and running the same command again is safe.

Several originals: name them as a comma list (4,5,6) or as separate arguments, with the file of `sitechorus segments get 4,5,6 --edition ...`. The file must hold exactly one document for each original and language named, each once (its object and its target_edition); otherwise nothing is sent. Each original and language is applied on its own, as several languages are, the originals in the order given: rejected parts stay in that entry's result and the next entry follows. --json prints {"results": [{"source_id": 4, "edition": "de", ...}, ...]}, one entry per original and language. With --idempotency-key every request gets <key>:<id>:<edition>:<chunk>, such as <key>:4:de:1, and details.applied_before_failure lists what was applied by original and language: {"4": {"de": [keys]}}.

A new translation is a draft unless --status publish is given; the site's answer then carries a next step that says so, which people see as a Next: line after each original and language.

## Flags

```text
      --edition string           The target language, or a comma list such as de,fr,nl (required)
      --file string              The translated parts: a file, or - for standard input (required)
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --status string            Publish the translation (publish) or keep it a draft (draft); default: leave it as it is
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
sitechorus segments apply <id>[,<id>...] --edition <edition>[,<edition>...] --file <path|->
```

## Examples

```
sitechorus segments apply 41 --edition en --file done.json
sitechorus segments apply 41 --edition en --file done.json --status publish --dry-run
sitechorus segments apply 41 --edition de,fr,nl --file done.json --status publish --dry-run --json
sitechorus segments apply 4,5,6 --edition de --file done.json --status publish --dry-run --json
cat done.json | sitechorus segments apply 41 --edition en --file - --json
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

- sitechorus segments get
- sitechorus conflicts resolve
