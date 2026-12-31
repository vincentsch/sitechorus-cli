# Contributing to sitechorus

sitechorus is a Go program built on [rungrad](https://github.com/vincentsch/rungrad).
Use the Go version from [go.mod](go.mod); with `GOTOOLCHAIN=auto`, Go
downloads it for you.

## Build and check a change

```sh
make build
./bin/sitechorus version
make test race lint docs-check conformance
```

`make lint` runs gofmt and `go vet`, also for Windows. `make race` needs a C
compiler. CI runs the tests on Linux, macOS and Windows, and the full gate on
Linux, which also rehearses a release (`make release-check`).

After changing a dependency, run `make notices`. It writes
`THIRD_PARTY_NOTICES.md`, the licenses of everything compiled into the
program for any release platform, and stops at a license it does not know.
`make notices-check` fails when the file is out of date, and so does
`make build-all`.

After changing a command or flag, run `make docs`. It rewrites the command
reference in `docs/reference/` and the help goldens in `testdata/help/`, and
`make docs-check` fails when either is out of date. Output goldens for the
commands live in `internal/cli/testdata/golden/`; refresh them with
`go test ./internal/cli -update` and read the diff.

A command prints only through the functions of `internal/cli/screen.go`
(`writeResult`, `infof`, `tell`). They take the control characters out of a
site's text, which a terminal would obey; a test fails on any other way out.

## The fake site

Tests never call a real WordPress site. `internal/fakesite` is an httptest
fake of the SiteChorus plugin's API. It follows the plugin's contract, not
its business rules: it keeps just enough state for the CLI's flows. It
serves pretty and plain permalinks, checks tokens and scopes, pages lists,
stores idempotency keys, answers dry runs, and can inject faults (5xx, 429
with and without `Retry-After`, dropped connections, a stripped
`Authorization` header, OAuth errors).

It holds a small site: four editions (one of them, `empty`, has no content
for deletion probes), and posts, pages and categories, some linked as
translations. It serves the edition writes, the content lists with their
edition and status filters, and linking and unlinking. Refusals come from a
few representative cases (an incomplete reorder, deleting a language that
has content, a status filter without an edition), not from a copy of the
plugin's rules.

It also serves the agent workflow: each original has parts, and each
translation keeps the original's text it was made from, its own text, the
parts edited by hand and a pending update, from which statuses, the change
set and decisions follow. Seed posts 40 to 50 cover an outdated
translation with a decision, an up-to-date one with a hand edit, a pending
update and a post of 231 parts. Tests change the site between steps with
`EditPart`, `RemovePart`, `MovePart` and `EditByHand`, or between two
requests of one command with `BeforeAnswer`. Every answer carries a request
ID, errors a next step and dry runs a summary; `Options.Legacy` and the
`/older` mount answer like a plugin before the agent workflow, and
`Options.Features` sets or removes discovery's feature flags.

It also runs the plugin's login server: OAuth metadata, the device login,
refresh tokens that rotate with the 30-second reuse grace, revocation and
personal access tokens. Tests approve or deny a pending login
(`ApproveDevices`, `DenyDevices`, `ApproveAfterPolls`) and move the fake's
clock (`Options.Now`, `Advance`). It records every request, so tests assert
what the CLI sent.

The fake is checked against a copy of the plugin's `docs/openapi.json` in
`internal/fakesite/testdata/`. Every route the fake serves must exist there,
and its answers must carry the fields the document requires. Routes the
plugin has planned but not built are listed in `internal/fakesite/planned.go`
with the plugin work expected to add them; the check reports them as planned
instead of failing. Once the copied document has such a route, the check
fails until it leaves the list, so it is checked for real from then on.
`openapi.source` names the plugin commit the copy came from. Refresh it from
a plugin checkout with:

```sh
make sync-openapi                                # uses ../sitechorus
SITECHORUS_PLUGIN_DIR=/path/to/sitechorus make sync-openapi
```

The same command copies the plugin's table of WordPress abilities for the
test of the MCP tools (see "The MCP server").

When a command needs something the plugin's API does not describe, write it
down as a proposal in the planning notes and build against the fake. Do not
invent server behaviour.

## The conformance check

`make conformance` scores the binary with `rungrad score --strict`. The
scorer starts the binary with an empty environment, so
`scripts/conformance.sh` starts `internal/fakesite/fakeserve` on 127.0.0.1
and runs sitechorus through a small wrapper that sets `SITECHORUS_SITE_URL`
and the fixture token. The probes use `editions list` to read,
`editions create fr ...` to change, `editions show missing` for not found
and `editions delete empty` as the destructive command (the scorer adds
`--dry-run`, `--no-prompt` and `--json` itself). Probes that need a
different answer use the fake's extra sites: `/signed-out` (for `whoami`),
`/read-only` (for `auth token create`), `/broken` and `/rate-limited`. The
secret probe runs `auth status` with the scorer's own token.

## The lab check

`make e2e` runs `scripts/e2e-lab.sh`, the contract test between sitechorus
and the SiteChorus plugin. It builds the CLI and runs it against two
disposable local WordPress sites made by the plugin repository's
`tools/lab.sh`, never against a real site.

What it needs:

- a checkout of the plugin (`SITECHORUS_PLUGIN_DIR`, default `../sitechorus`)
  with `composer install` done and what its `tools/lab.sh` needs;
- WordPress 7 for the main lab: the script asks for the newest WordPress
  the plugin's labs support (`SITECHORUS_WP_NEWEST` in the plugin's
  `tools/lib.sh`; `SITECHORUS_E2E_WP` picks another 7.x);
- curl, jq, ss and Go.

What it covers:

- the main lab (plain seed, WordPress 7) with the plugin's fake AI client
  (`tools/lab/fake-ai-client.php`), so WordPress AI works without a
  provider;
- a real device-flow login with all four scopes, approved in wp-admin as
  the lab admin through the link sitechorus prints, which must carry the
  code; then `whoami` and `doctor`;
- languages (create, launch, delete with reassignment), linking and
  unlinking, `status` and `coverage`, a copy, `mark-up-to-date`, the parts
  of a long page fetched and applied over several pages and chunks, `diff`,
  an update and a decision about a hand edit;
- sources: list, show, a cap set and removed, a check;
- runs with By hand, then the whole paid path with WordPress AI: a dry run
  in human words, `jobs show` of the estimate as not started, the confirm
  command the dry run printed run as printed, one item made to fail through
  the fake AI client's answer queue, `jobs wait` exiting 1 with
  `cli_run_incomplete` and the retry named, the failed page shown by its
  title, `jobs retry` with its own estimate and its printed command, and no
  raw JSON in any of the human output; then `translate --confirm-estimate`
  with an idempotency key repeated, `translations add --source`,
  `sync --update` with a waiting update applied, and `conflicts resolve
  --take`;
- runs with nothing to do, right after the paid path and never skipped: the
  same run retried once more, as a dry run and for real without `--yes`;
  `translate --status missing` with a `--search` no title matches, with By
  hand as a dry run and in `--json` (`job` null, `changed` false and a
  `note`), and with WordPress AI, `--yes` and `--wait`; and `sync --update`
  of a version that is up to date, as a dry run and for real. Each says why
  there was nothing to do, asks nothing and exits 0, and `jobs list --all`
  then lists as many runs as before. The MCP server's
  `sitechorus_estimate_job` and `sitechorus_create_job` answer the same
  empty selection without an error;
- settings and the glossary with their activity entries, the MCP server
  over standard input and output, strings, menus, site texts and the
  switcher, and the commands the plugin does not serve yet (each prints a
  skip line);
- the plugin's own words for people and agents, on French, which the main
  lab adds hidden next to German: two originals in German and French
  through `segments get` and `segments apply` with several IDs, dry run
  then real, one of them a draft whose output ends with the plugin's next
  step and which `--status publish` then publishes; the `summary` of every
  real `segments apply` in `--json`, and for people the plugin's sentences
  and a `Status:` line, without a dry-run heading; each version's `title`
  in `content show`; `strings list` before
  the first scan with its next step, `strings scan --wait`, and
  `strings list --all` keeping the fields of a page; the KIND column and
  the counting sentence of `coverage`, and `posts`, `terms` and
  `coverage_counted` in `status --json`; French launched and hidden with
  the plugin's summaries, the launch saying what visitors see of
  categories and tags without a French version; a whole-site estimate into
  French (`translate --all --dry-run`) with `outside_coverage` and its
  sentence for people; the German delete's dry run listing the items by
  title, with `group_member` on every moved item and the same members on
  the real delete, and the link step naming its members by title; the
  code's expiry in `login`; and a `--jq` filter that does not fit, exiting
  1 with `cli_jq_failed` on a read and after a real `strings set`;
- the plugin's newer answers: `content_policy` and a non-empty
  `content_policy_text` on every language of `status --json`,
  `notes.form_of_address_text` in the parts of the long page, a decision's
  dry run whose `status` is the one the real call then answers, the
  `sentences` of `sitechorus api get /switcher/placements --json`, and the
  plugin's own summary after the real unlink (for people, without a dry-run
  heading or sitechorus's own line) and the real delete of German;
- the answers of plugin `9781027` and the commands built on them: an
  unpublished original in `content list --edition de --status missing`
  with its POST STATUS and the sentence about unpublished originals, and
  its `post_status` in `--json`; `strings list --context` with a word from
  a listed text's context, listing only texts whose context holds it, with
  counts that follow; `strings set --plural` once per form as a dry run and
  a `--text` for that text exiting 1 with a next step that names `--plural`
  that many times (skipped with its reason when the lab lists no text with
  plural forms); the main menu read from `.menus`, given an item with a
  label and a description of its own through WP-CLI, `menus translate`
  into German as a dry run and for real with `items.untranslated` listing
  the label and `next_step.api.path` naming `/menus/<id>/texts/de`, the
  version's `untranslated` in `menus list --json`, the table and the texts
  of `menus list` for people, and `menus texts set` as a dry run and for
  real, after which the label is no longer listed; and the token dry run's
  `summary` in `--json` and its dry-run heading for people. All of it runs
  while the client sends `_locale=user` on every request;
- the answers of plugin `dc08998` and the commands built on them: two
  small images imported through WP-CLI, one of them shown in a post that
  German gets through `segments apply` with a bare list of `{key, hash,
  text}` from a fresh `segments get`, which applies, applies again with
  `--status publish`, and has the one part whose original changed since
  refused with `sitechorus_source_changed`; `attention`,
  `auto_translate_new` and `images_missing` in `status --json`, with the
  German image counted and "Needs attention:" for people; `seo links` and
  `seo images --all` listing that image; `translate --kind media` with
  WordPress AI as a dry run with `media_items` and `--kind media` in the
  printed command, and By hand refused with `sitechorus_media_unsupported`;
  `media set-version` as a dry run and for real, `media versions`, a
  `same_image` refusal passed through and `media remove-version`;
  `settings set translation_notes --edition de --readers Austria` as a dry
  run and for real, with translator lines that name the place in
  `editions show`, `notes_changed` for German in `status`, and
  `editions dismiss-offer` as a dry run and for real, after which the row
  is gone; `translate --again` with WordPress AI as a dry run answering
  `operation: "again"` with `--again` in the printed command, and By hand
  refused with `sitechorus_again_unsupported`; `bases_main` in `settings
  get --json`, and `settings set bases --edition de --front thema
  --dry-run`, which says that no address moves while the lab's permalinks
  start with no fixed words; and `jobs dismiss --dry-run` on a finished
  run without a row, answering "Nothing to dismiss.". Each step whose
  route or field the lab's OpenAPI document lacks prints why it is
  skipped;
- the answers of plugin `8efafdd` and the commands built on them:
  `settings get indexnow` while it is off; `settings set indexnow true`
  as a dry run without a key file and for real, each with the plugin's
  sentence, and the key file's address on the site answering with the
  key; `settings set x_default fr` while French is hidden, with the
  plugin's sentence about it, and French's launch dry run with
  `facts.indexnow` and `facts.x_default` and a sentence for each; the
  last request after the plugin's own lab step
  (`tools/lab/settings-scenario.php indexnow on`), and both settings
  turned back. The labs answer IndexNow themselves, so no request leaves
  the machine. Then a German copy of a new post, whose `mark-up-to-date`
  dry run counts and lists the parts that still have the original's
  text with the next step, and `same_as_original` in `--json`, and whose
  real mark goes ahead, says so in the plugin's words and names the next
  step again; `seo titles --all` with two
  English pages that share a title, for people and in `--json`; the real
  `strings set` with the plugin's two-line summary; German's delete,
  whose dry run and real call name the notes for translators and the
  default version for search engines that go with it, after which
  French's reader choices can be set; `editions create 123` refused on
  the dry run with `sitechorus_invalid_edition_id`; and an argument error
  exiting 1 with `cli_usage` and the command's `--help` as its next step.
  These steps too print why they are skipped when the lab's OpenAPI
  document lacks their route or field;
- the answers of plugin `a0457ca` and the commands built on them, with the
  plugin's fake DeepL in the main lab (when the checkout ships
  `tools/lab/fake-deepl.php`), so no DeepL account is needed: `sources show
  deepl` without a key; a key DeepL does not know, refused with
  `sitechorus_deepl_key_invalid` and not saved; the fake's test key read
  from standard input, as a dry run and for real, then shown by its last
  four characters with what is left on the plan, and checked with `sources
  test`; a monthly cap in characters; an estimate that names its
  characters and what is left, and the command it printed, whose run ends
  done with `spent` in characters; a run whose plan ran out, with
  `quota_exceeded` on its item and a next step without a command, which
  `jobs retry` then finishes with the fake's other test key; and
  `--remove-key` as a dry run and for real. Then `keep_activity` and
  `keep_old_change_records` as a dry run and for real, a value the site
  refuses, and both read back in words; and an administrator who changes a
  setting with WP-CLI and whose personal data is then erased, after which
  `activity` reads "WP-CLI" for that change and for the erasure. On a
  plugin without DeepL, all of it prints one skip line with the reason;
- a second lab with Polylang data (`--seed polylang --shape small`), its
  own login, `import polylang --confirm --wait` ending `done` or
  `done_with_problems`, and `status` counting imported pairs as not checked
  yet;
- a personal access token created and checked with the skill file's own
  shell command, which passes it through `SITECHORUS_TOKEN` without
  putting it on a later command line, a logout after which the site refuses
  the old tokens, and a check that no token, device code or DeepL key
  appears in the CLI's output or the labs' logs.

It uses its own temporary config directory, so your logins stay untouched,
and it removes both lab sites and its files afterwards, also after a
failure; `KEEP_LAB=1` keeps the lab sites. A run takes 10 to 15
minutes. Two lab checks can run at the same time, also with two checkouts of
the plugin: each gives its labs names of their own, which are their
databases' names too, and random free ports from 20000 to 29999. The check is
not part of `make test` or CI. Run it before a CLI change that touches a
route the plugin serves, and it should pass:

```sh
SITECHORUS_PLUGIN_DIR=/path/to/sitechorus make e2e
```

## The agent evals

`cmd/agent-evals` gives fresh coding agents (Claude Code and Codex) real
tasks on disposable lab sites with nothing but the skill file, the site
address and one task sentence, checks the site and the agent's commands
afterwards, has a reviewer judge what the agent said, and writes a report.
The tasks live in `evals/tasks/`, each with `task.yaml`, `setup.sh`,
`check.sh` and `reference.sh`; `evals/rubric.md` is what the reviewer
judges, and `evals/run.example.yaml` is a run file with every model setting.

- `go run ./cmd/agent-evals verify` runs each authored task's setup,
  reference solution and checks on a fresh lab site, without a model.
- `make evals RUN=<run file>` runs a round. The run file names every model
  setting; the harness has no defaults.
- `go run ./cmd/agent-evals adjudicate --report <report folder>` applies the
  corrections of reviewer verdicts recorded in the report's
  `adjudication.yaml` and shows the raw and the corrected results.

Neither is part of `make test` or CI, because both need a lab site; the
runner's unit tests in `internal/agentevals` are. The comments in
`evals/run.example.yaml` explain every setting of a round, and reports go
into `evals/reports/`, which Git ignores.

## The MCP server

`sitechorus mcp serve` (`internal/mcp`) runs each tool's command inside the
server, through the same command tree as the binary, with `--json` and
`--no-prompt`. A new tool is a typed argument struct and a function that
turns it into the command's arguments; the server adds only the `confirm`
gate and the estimate rule. `internal/mcp/server_test.go` drives every tool
through an in-memory MCP client against the fake site.

The plugin offers the same tools inside WordPress, as abilities:
`sitechorus_get_status` is `sitechorus/get-status` there.
`internal/mcp/abilities_test.go` compares the tools with
`internal/mcp/testdata/AbilityTable.php`, a copy of the plugin's table that
`make sync-openapi` refreshes: names, titles, kinds (read, write,
destructive), descriptions, and when a paid source needs
`confirm_estimate`. `AbilityTable.source` names the plugin commit. When the
test fails:

- after a change in `tools.go`, write the change down as a proposal for the
  plugin in the planning notes, and add the difference with its reason to
  `knownDifferences` in the test until the plugin follows;
- after a refresh, follow the plugin's change in `tools.go`, or propose the
  CLI's text to the plugin and list the difference;
- when it says that a listed difference is gone, remove it from the list;
- when it says that the table's form changed, teach `parseAbilities` the new
  form.

## Guides

The agent skill file `.agents/skills/sitechorus/SKILL.md`, `docs/agents.md`
and `AGENTS.md` name commands and flags in their code. The test
`TestGuidesNameRealCommands` walks each `sitechorus …` in them through the
command tree, so renaming a command or flag fails until the guides follow.

## Releases

What lives where:

| Files | Place |
| --- | --- |
| six archives, `SHA256SUMS` | the GitHub release `v<version>`, and nowhere else |
| `install.sh`, `manifest.json` | the website, at `https://www.sitechorus.com/cli/` |

`manifest.json` names the newest version with the address and checksum of
each archive. `sitechorus update --check` and the installer
(`scripts/install.sh`) read it, so a version is announced when the website
gets its manifest, not when the GitHub release appears. For a version the
manifest does not name (`INSTALL_VERSION`), the installer takes the checksum
from the `SHA256SUMS` of that version's GitHub release. Each archive holds
the program, `README.md`, `LICENSE`, `THIRD_PARTY_NOTICES.md` and the skill
file as `skill/SKILL.md`.

```sh
make release-check                    # rehearses all of it with a local server
make release-version VERSION=0.2.0    # may this commit be released as 0.2.0?
make build-all VERSION=0.2.0          # dist/github/ and dist/website/cli/
```

None of them uploads anything. The installer's failures (a wrong checksum, a
download that breaks off, a program that does not start) are tested in
`internal/release/installer_test.go`, with stand-in programs and a local
server.

To release:

1. Give the changelog's newest section the version and the date
   (`## 0.2.0 - 2026-12-01`), with no entry left under `## Unreleased`, and
   push it to `main`. The section becomes the text of the GitHub release.
2. Start the Release workflow by hand on `main`, with the version. Nothing
   else starts it. It checks the version against the changelog and the tags,
   runs the CI checks once, builds the files, and creates the tag and the
   GitHub release. The files of the website are the run's artifact
   `website`.
3. Try the new manifest before anybody sees it:
   `SITECHORUS_RELEASES_URL="file://$PWD/website/cli/" sh website/cli/install.sh`.
4. Put `install.sh` on the website, and when it is live, `manifest.json`
   last.
5. Start the Install workflow by hand. It installs the new version on clean
   Linux, macOS and Windows computers, the way the README says.

A release that turns out bad stays where it is. Put the manifest of the
version before it back on the website, and publish a new version. People go
back with `INSTALL_VERSION`.

## Where things are

| Path | What it holds |
| --- | --- |
| `cmd/sitechorus` | the binary |
| `cmd/generate-command-docs` | writes and checks `docs/reference/` |
| `cmd/package-release` | builds and packs the release files for `make build-all` |
| `cmd/check-release` | checks a version against the changelog and the tags |
| `internal/cli` | the commands, output and error rendering |
| `internal/wpapi` | the API client: discovery, URLs, retries, idempotency keys, renewing a refused token, errors |
| `internal/oauth` | the login client: metadata, device login, refresh and revoke |
| `internal/credstore` | `credentials.json`, the lock file and renewing a login under the lock |
| `internal/sites` | saved sites in `config.yaml` and their names |
| `internal/fakesite` | the fake site and its `fakeserve` runner |
| `internal/mcp` | the MCP server and its tools |
| `internal/release` | archive names, platforms, `manifest.json`, and the tests of the installer, the notices and the workflows |
| `.agents/skills/sitechorus` | the agent skill file |
| `scripts` | the conformance check, the lab check, the installer and the release rehearsal |
| `internal/version` | build metadata |
