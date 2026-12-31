# Use sitechorus as a coding agent

Contributors working on sitechorus itself: read [CONTRIBUTING.md](CONTRIBUTING.md).

These steps are for an agent that manages a person's SiteChorus site with
`sitechorus`. SiteChorus calls a language version of the site an edition;
so do these commands.

The skill file [`.agents/skills/sitechorus/SKILL.md`](.agents/skills/sitechorus/SKILL.md)
holds the workflows on one page; read it before your first task.
[docs/agents.md](docs/agents.md) explains the setup for the person, including
the MCP server (`sitechorus mcp serve`).

## Before you start

1. Run `sitechorus status --json`. It names the version of sitechorus, the
   site, the WordPress user and the scopes of the login, the saved site's
   name (`login.profile`) and every language with its update rule and its
   content policy: `content_policy_text` says what the language's visitors
   see where a page has no version in it. Read it before you tell the
   person what visitors of a language see. `attention` is the site's Needs
   attention list (`null` when it could not be read): tell the person its
   rows, and follow a row's action, or dismiss the row with
   `sitechorus jobs dismiss` or `sitechorus editions dismiss-offer`, only
   when they ask. The skill file says what each kind of row asks for. If
   the command is missing, tell the person; the [README](README.md) says how
   to install it.
2. Exit 3 means there is no usable login: log in as below, and until the
   login works do not read the site with curl or any other tool. When the
   person has several sites, `sitechorus sites list --json` shows them; add
   `--site <name>` to every command, or ask the person which site to use.
   `sitechorus guide` prints the site's own guide.

## Log in

You never handle a password, and you never ask for one. Run the login
yourself and keep it running:

```sh
sitechorus login example.com --no-browser
```

A login asks for `read`, `write` and `translate`. Adding, launching,
hiding or deleting a language, setting or clearing its market details,
changing settings, changing or testing a translation source, scanning the
theme and plugin texts, placing the language switcher, importing from
Polylang, the export and creating tokens also need `manage`. When the task
needs any of them, ask for it from the start:

```sh
sitechorus login example.com --no-browser --scope read,write,translate,manage
```

It prints an approval address, a code and until when the code works on
stderr, then waits. Pass them to the person and ask them to open the address
in their own browser, check that the code matches, and approve. The command finishes on its own once they
approve, usually within a few seconds. The tokens go straight into
sitechorus's credentials file; you never see them.

When nobody approves the code in time, the login ends with exit 3 and
`cli_login_expired`, and its message says when the code expired. Tell the
person, and start a new login only when they ask for one.

If your tool cannot keep a command running for a few minutes, do not start
the login. Ask the person to run `sitechorus login example.com` in their own
terminal instead, and continue when they say it worked. When a command
exits 3 later, the login is missing or has ended: log in again the same way.

In CI, or when the person prefers it, they can set a personal access token
in the environment you run in instead:

```sh
export SITECHORUS_SITE_URL=https://example.com
export SITECHORUS_TOKEN=sc_pat_...
```

Do not print a token, write it into files or repeat it back. sitechorus
never shows one either, except the new token `sitechorus auth token create`
prints once for the person. Its dry run answers a `summary` you can show
the person. To show that a new token works, read it from that answer
inside the same shell command and pass it through `SITECHORUS_TOKEN`, as
the skill file shows, so that no later command line holds it.

The same goes for a DeepL key. Never ask for it in the chat, never print
the file that holds it, and never put it into an argument. It goes in only
on standard input, from a file the person made
(`sitechorus sources set deepl --secret api_key < deepl-key.txt`) or typed
by the person into the hidden prompt of the same command in their own
terminal.

## Work with the site

- Add `--json` to every command. A successful call writes exactly one JSON
  value to stdout. Notes, questions and errors go to stderr; in JSON mode an
  error is one JSON object with `error`, `exit_code` and, when known, `code`,
  `status`, `details`, `next_step` and `request_id`. `next_step.cli` is the
  command to run next, with the real IDs filled in; `next_step.text` says
  what to do when there is no command.
- Before a change, in this order:
  1. Run the exact command with `--dry-run`; the site reports what it
     would do and changes nothing.
  2. Show the person what its `summary` says.
  3. Before a launch, a hide, a delete or an unlink, anything that costs
     money, theme and plugin texts, menu texts, new words in a language's
     addresses, a change of a language's content policy, removing its
     market details (`editions market clear`), marking a translation as up
     to date while its dry run counts parts that still have the original's
     text, and a decision about a hand edit that the person's own words do
     not settle, wait for their yes to that dry run, even when their
     request named the change.
  4. Ask one question a yes can answer, naming exactly what will happen, as
     the last thing in your reply, and end your turn there. In a decision
     about a hand edit, offer the choices instead, and when the answer
     names none of them, ask again which one they mean.
  5. Only after their yes, run exactly that command without `--dry-run`.

  Other changes the person asked for, such as sending the parts of a page,
  need no yes: run them after their dry run.
- After a real call, tell the person what its answer says it did
  (`summary`, `facts`, `next_step`), not what the dry run said, and nothing
  the answers do not say.
- In every report to the person, also when you changed nothing, name each
  page, post or term you changed or they asked about by its title, never by
  its ID or address; give its state in the site's words (published or
  draft, hidden or live, up to date or outdated); say what each site word
  you use means, such as "Not checked yet"; and offer what they may want
  next as a question, without doing it.
- A successful answer can carry a `next_step`, such as a new translation
  left as a draft, or a new menu version whose texts are still the main
  menu's. Tell the person before you follow it; follow it when it is part
  of their task, and ask otherwise.
- Rows of `content list` carry `post_status`: runs with `--status` take
  published originals only, so when you pick IDs for a run, leave
  unpublished originals out unless the person asked for them. Call a
  version in `content show` published only when its `post_status` is
  `publish`.
- Use `--jq` on reads, after looking at the output with `--json`. On a real
  change, use neither `--jq` nor a pipe into `jq` or any other filter: a
  filter that does not fit, or drops a field, hides what the change did, so
  read the whole answer. The skill file's token check prints the whole
  answer before it takes the token from it. A filter that does not fit
  exits 1 with `cli_jq_failed`; after a change it says that the change was
  made.
- A run with a source may cost money. Never start one the person has not
  seen: run it with `--dry-run --json`, show the person the estimate
  (`estimate.words`, `estimate.cost` and `estimate.unit`, whether
  `estimate.paid`, and `estimate.outside_coverage.sentence` when it is
  there: how many of the words are in site parts, unpublished originals
  and images, which the coverage counts leave out; for DeepL, which counts
  characters, also `estimate.characters` and `estimate.allowance`, what is
  left on the site's DeepL plan), and after they agree start exactly that
  estimate with
  `--confirm-estimate <estimate.id> --yes --idempotency-key <key>`. Never
  start a run with `--yes` alone: it makes a new estimate nobody saw.
  Repeating the confirmed command with the same key after a network error
  reports the run that already started. When an answer has `changed: false`
  and a `note`, or `estimate.items.total` is 0, there is nothing to do:
  tell the person why, start nothing and do not run the command again. A
  run takes at most 500 pairs of a page and a language, and the estimate of
  a large selection can take a few minutes: let the command run that long.
- `sitechorus editions delete`, `sitechorus translations unlink` and
  `sitechorus import polylang` need `--confirm` when you run them, because
  you cannot answer their question. Add it only after the person agreed to
  the dry-run result.
- Commands that change content, languages, settings or runs on the site
  accept `--idempotency-key`; the skill file lists them. `auth token create`,
  `login`, `logout` and the `sites` commands take none. Use a key made from
  your task, such as `translate:41:de:<batch_id>`, and reuse it when you
  retry the same change, so it is applied only once.
- Lists answer with `{ "items": [...], "next_cursor": ... }`; add `--all` to
  get every page.

Common tasks:

| Task | Command |
| --- | --- |
| Languages of the site | `sitechorus editions list --json` |
| Add a language (starts hidden) | `sitechorus editions create de --language de --locale de_DE --name German --json` |
| Make it visible | `sitechorus editions launch de --json` |
| What has no German translation yet | `sitechorus content list --edition de --status missing --all --json` |
| Everything that is in German | `sitechorus content list --edition de --all --json` |
| One post and its translations | `sitechorus content show post 12 --json` |
| Link post 34 as the German version of 12 | `sitechorus translations link post 12 34:de --json` |
| Where the site stands | `sitechorus status --json`, `sitechorus coverage --json` |
| Copy post 12 into German as a draft | `sitechorus translations add 12 --edition de --json` |
| Fetch the parts German needs | `sitechorus segments get 12 --edition de --json > todo.json` |
| Send your translation back | `sitechorus segments apply 12 --edition de --file done.json --status publish --json` |
| Several pages in one go | `sitechorus segments get 12,14,16 --edition de --out todo.json`, then `sitechorus segments apply 12,14,16 --edition de --file done.json --status publish --json` |
| Theme and plugin texts | `sitechorus strings list --edition de --json`; before the first scan `sitechorus strings scan --wait --json` |
| Button texts, and a text with plural forms | `sitechorus strings list --edition de --context button --json`; `sitechorus strings set <id> --edition de --plural "<text>" --plural "<text>" --dry-run --json` (one `--plural` per form) |
| Menu texts still in the main language | `sitechorus menus list --json`, then `sitechorus menus texts set <id> --edition de --set <item>.title="<text>" --dry-run --json` |
| What changed since the translation | `sitechorus diff 12 --edition de --json` |
| Parts edited by hand that need a decision | `sitechorus conflicts list 12 --edition de --json`, then `sitechorus conflicts resolve 12 --edition de --part <key> --keep` |
| Accept a translation as it is | `sitechorus mark-up-to-date 12 --edition de --json` |
| Update a translation when only something outside the texts changed, such as an image | `sitechorus sync 12 --edition de --update` |
| Apply or drop a pending update | `sitechorus sync 12 --edition de --apply-pending` or `--discard-pending` |
| The site's translation sources | `sitechorus sources list --json` |
| Add a DeepL key from a file | `sitechorus sources set deepl --secret api_key --dry-run --json < deepl-key.txt` |
| Estimate translating what is missing in German | `sitechorus translate --edition de --status missing --source wordpress-ai --dry-run --json` |
| Start the estimate the person approved, and wait | `sitechorus translate --edition de --status missing --source wordpress-ai --confirm-estimate <id> --yes --idempotency-key <key> --wait --json` |
| Follow a run, or retry its failed items | `sitechorus jobs wait <id> --json`, `sitechorus jobs retry <id> --dry-run --json` |
| Translate German again, after its notes changed | `sitechorus translate --edition de --source unspar --again --dry-run --json` (add `--include-edited` only when the person asks for their hand edits to be translated too) |
| Where a language's links lead, and its images without alt text or version | `sitechorus seo links --edition de --json`, `sitechorus seo images --edition de --all --json` |
| Titles several German pages share | `sitechorus seo titles --edition de --all --json` |
| Tell search engines about changes through IndexNow | `sitechorus settings set indexnow true --dry-run --json`; what waits and the last request: `sitechorus settings get indexnow --json` |
| Make German the default version for search engines (x-default) | `sitechorus settings set x_default de --dry-run --json` (`none` leaves it out, `--default` goes back to the main language) |
| Estimate filling German's missing image texts | `sitechorus translate --kind media --edition de --status missing --source unspar --dry-run --json` |
| Show another image on German pages in place of image 70 | `sitechorus media set-version 70 --edition de --image 73 --dry-run --json`; `sitechorus media versions 70 --json` |
| Where German readers live, and how to write measurements | `sitechorus settings set translation_notes --edition de --readers Austria --measurements readers_first --dry-run --json`; the lines sources get: `sitechorus editions show de --json` (`translator_lines`) |
| The settings, or the glossary as a file | `sitechorus settings get --json`, `sitechorus settings get glossary --json > glossary.json` |
| Replace the glossary (dry run first) | `sitechorus settings set glossary --file glossary.json --dry-run --json` |
| Who changed what | `sitechorus activity --json` |
| How long activity is kept | `sitechorus settings set keep_activity 2_years --dry-run --json` |
| Market details of German (Austria) | `sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run --json` (changes only what it names; `--data <key>=<text>`, `--remove-data <key>`) |
| Pages German (Austria) shows from German | `sitechorus content list --edition de-at --status market_page --json`; leave one out: `sitechorus market-pages leave-out 41 --edition de-at --dry-run --json` (`--undo` shows it again) |
| An adapted version, which no run writes | `sitechorus translations add 12 --edition de-at --role adaptation --dry-run --json`, or turn a translation into one: `sitechorus set-role 98 adaptation --dry-run --json` |
| What search engines may get wrong, and a new check after a repair | `sitechorus seo check --json`; `sitechorus seo check-again --dry-run --json`, then `sitechorus seo check-again --wait --json` |
| What SiteChorus knows about the site's content, as a file | `sitechorus export --out sitechorus-export.json --json` (needs `manage`) |
| Anything else in the API | `sitechorus api get <path> --json`; `sitechorus api schema --json` lists every route |

To translate a page yourself: `segments get` (add `--only changed` for an
outdated translation), translate every `text`, follow `glossary` and
`notes.lines` exactly as every source does, keep each `<n>…</n>` and
`<n/>` marker exactly once and respect `context.max_length`, keep every
link's address as it came, leave parts with `locked: true` alone, and send
the file with `segments apply`. Keep
`key`, `hash`, `batch_id` and `source_fingerprint` as they came. A new
translation stays a draft unless you add `--status publish`; a hidden
language already keeps its pages from visitors, so publish in it unless the
person asks for drafts. The answer's `summary` says what was done, on the
real call as on the dry run. Rejected parts are listed with their next step;
exit 1 with `sitechorus_segments_rejected` means nothing was applied.

## When something fails

- Exit 3: the login is missing or has ended. Start
  `sitechorus login <address> --no-browser` yourself and keep it running, as
  "Log in" describes, or ask the person to log in in their own terminal when
  you cannot keep a command running. Do not try to work around it. When
  `sitechorus login` itself ends with `cli_login_expired`, tell the person
  when the code expired and wait until they ask for a new login.
  `sitechorus doctor --json` explains site and login problems.
- Exit 4: the login lacks a permission, usually `manage`. Name the missing
  scope (it is in `details.scope` and the `hint`) and tell the person. Log in
  again with the command in `next_step.cli` only when they agree.
- Exit 1: fix the command; the message and `code` say what is wrong. A
  word that is not one of a group's commands fails also with `--help`, and
  the message names the commands the group has. The site's refusals, such
  as deleting a language that still has content, also exit 1.
- Exit 5: the language, post or term does not exist. With `code`
  `cli_feature_unavailable`, the site's SiteChorus is too old for the
  command; tell the person to update the plugin.
- Exit 1 with `cli_run_incomplete` after `--wait` or `jobs wait`: the run
  had failed items, was stopped, or is still running. `next_step.cli` is
  `sitechorus jobs retry <id>` (show its estimate to the person first) or
  `sitechorus jobs wait <id>`. When every failed item failed because the
  DeepL plan ran out, `next_step` has no `cli`: tell the person, and retry
  only after they say the plan has characters again. Exit 1 with
  `cli_confirmation_required` means the command needs the person's yes
  first: a paid run, or a delete, an unlink, an import or removing a saved
  site without `--confirm`. Nothing was changed.
- Exit 1 with `cli_jq_failed`: your `--jq` filter does not fit the output.
  Look at the output with `--json`; after a change, do not run it again.
- Exit 2 or 6: wait a moment and try once more. After
  `cli_estimate_timeout` (exit 2), nothing was started: ask for a smaller
  selection instead.
