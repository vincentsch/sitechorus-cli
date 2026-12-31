# Set up a coding agent with sitechorus

Coding agents such as Claude Code and Codex can run your SiteChorus site
through `sitechorus`. This page is for you, the person who sets the agent up.
It shows what the agent reads, how to connect it, what the main workflows look
like, and which decisions the agent leaves to you.

## What the agent needs

1. `sitechorus` on the computer the agent runs on. See the
   [README](../README.md).
2. A login. Either you run it in your own terminal, or the agent starts it
   with `--no-browser` and hands you the link and the code. Either way you
   approve it in wp-admin, and the agent never sees a password or token:

   ```console
   $ sitechorus login example.com
   ```

   The login asks for reading, writing and translating. When the agent
   should also manage languages and their market details, settings,
   translation sources, the scan of theme and plugin texts, the language
   switcher's placement, imports or tokens, or export what SiteChorus knows
   about the site, log in with
   `--scope read,write,translate,manage`. With several sites, the agent adds
   `--site <name>` to its commands. For CI, use a personal access token in
   `SITECHORUS_TOKEN` with `SITECHORUS_SITE_URL` instead
   ([docs/auth.md](auth.md)).
3. One of these two ways in:
   - **The skill file** [`.agents/skills/sitechorus/SKILL.md`](../.agents/skills/sitechorus/SKILL.md).
     It teaches the agent the commands, the rules and the workflows on one
     page. Copy it into your project's `.agents/skills/sitechorus/` (Codex)
     or `.claude/skills/sitechorus/` (Claude Code). Release archives carry it
     as `skill/SKILL.md`.
   - **The MCP server.** The agent gets sitechorus as tools.

## Add the MCP server

Claude Code:

```console
$ claude mcp add sitechorus -- sitechorus mcp serve
```

Codex:

```console
$ codex mcp add sitechorus -- sitechorus mcp serve
```

or in `~/.codex/config.toml`:

```toml
[mcp_servers.sitechorus]
command = "sitechorus"
args = ["mcp", "serve"]
```

To pin the server to one saved site, add `--site <name>` after `serve`. Each
tool can also name a site with its `site` argument.

The tools run the same code as the commands and answer with the same JSON:

| Tool | Command | |
| --- | --- | --- |
| `sitechorus_get_status` | `sitechorus status` | read |
| `sitechorus_list_editions` | `sitechorus editions list` | read |
| `sitechorus_create_edition` | `sitechorus editions create` | write |
| `sitechorus_launch_edition` | `sitechorus editions launch` | write, needs `confirm` |
| `sitechorus_get_coverage` | `sitechorus coverage` | read |
| `sitechorus_list_content`, `sitechorus_get_content` | `sitechorus content list`, `sitechorus content show` | read |
| `sitechorus_get_segments` | `sitechorus segments get` | read |
| `sitechorus_apply_segments` | `sitechorus segments apply` | write |
| `sitechorus_get_sync` | `sitechorus diff` | read |
| `sitechorus_mark_up_to_date` | `sitechorus mark-up-to-date` | write, needs `confirm` |
| `sitechorus_resolve_conflict` | `sitechorus conflicts resolve` | write, needs `confirm`; a take with a paid source costs money |
| `sitechorus_estimate_job` | `sitechorus translate --dry-run` | stores an estimate, starts nothing |
| `sitechorus_create_job` | `sitechorus translate --confirm-estimate` | write, costs money with a paid source |
| `sitechorus_get_job` | `sitechorus jobs show` | read |
| `sitechorus_cancel_job` | `sitechorus jobs cancel` | write |
| `sitechorus_list_sources` | `sitechorus sources list` | read |
| `sitechorus_link_translations` | `sitechorus translations link` | write |
| `sitechorus_list_strings`, `sitechorus_set_string` | `sitechorus strings list`, `sitechorus strings set` | read, write |
| `sitechorus_place_switcher` | `sitechorus switcher place` | write |

Every write tool takes `dry_run`. Three tools change the site only with
`confirm: true`, which the agent passes after you agreed to the dry run. No
tool spends money on its own: `sitechorus_create_job` needs the ID of an
estimate you saw (`confirm_estimate`) for a paid source, and a take with a
paid source in `sitechorus_resolve_conflict` needs the estimate of its dry
run.

## What the agent does first

One call tells the agent where it stands:

```console
$ sitechorus status --json
```

It names the version of sitechorus, the site and its SiteChorus version, who
is logged in with which permissions (`login.scopes`), the saved site's name
(`login.profile`, the name `--site` takes) and every language with its state,
its update rule, its content policy and how much of it is translated. The
content policy is what the language's visitors see where a page has no
version in it, and `content_policy_text` says it in your site's words.
`attention` is your site's Needs attention list, as the Overview in
WordPress shows it: runs that stopped or have failed items, decisions,
languages whose translation notes changed since their pages were
translated, and more. The agent tells you the rows. It follows a row's
action only when you ask, and it dismisses a row (`sitechorus jobs dismiss`,
or "Not now" with `sitechorus editions dismiss-offer`) only when you say
so, because the row then goes for everyone.
`sitechorus guide` then prints the guide your site writes about itself: its
languages with their update rules, its translation sources, the words its
answers use and the workflows with your site's IDs filled in. The skill file
holds the rules that hold on every site; the guide adds the facts of yours.

Exit 3 means there is no login. The agent starts one with
`sitechorus login https://example.com --no-browser`, gives you the link, the
code and the time until which the code works (about ten minutes), and waits
until the login finishes or you say it did not work. The link opens the
approval screen in wp-admin with the code filled in; check that the code
matches before you approve. An agent that cannot keep a command running asks
you to run `sitechorus login https://example.com` in your own terminal
instead. It does not read the site any other way
meanwhile, for example with curl. After the login it reads the saved site's
name from `status --json` (or `sitechorus sites list --json`) instead of
working it out from the address. When nobody approves the code in time, the
login ends with `cli_login_expired` and says when the code expired; the
agent tells you so and starts a new login only when you ask for one. Exit 4
means the login lacks a permission, usually `manage`; the agent names it and
asks you before it logs in again with the command the error names.

Before a change, the agent works in this order:

1. It runs the exact command as a dry run.
2. It shows you what the dry run's `summary` says.
3. It waits for your yes to that dry run before a launch, a hide, a delete
   or an unlink, before anything that costs money, before new words in a
   language's addresses, before it translates theme and plugin texts or
   sets menu texts, before it marks a translation as up to date while the
   dry run counts parts that still have the original's text, and in a decision about a part you edited by hand that
   your own words do not settle, such as translating such parts again
   with `--include-edited`. It waits
   even when your request named the change: you asked it to prepare the
   change, and you have not yet seen what it will do.
4. It asks one question you can answer with yes, naming exactly what will
   happen, such as "Shall I translate "Join" and "Search" into German and
   leave the five names as they are?", as the last thing in its reply, and
   stops there. In a decision about a part you edited by hand you must
   choose, so it offers you the choices instead, and when your answer names
   none of them, such as "Yes, go ahead.", it asks again which one you mean.
5. Only after your yes does it run exactly that command without
   `--dry-run`.

Other changes you asked for, such as sending the parts of a page you asked
it to translate, need no yes: it makes them after their dry run.

After a real call, the agent tells you what the site's answer to it says it
did (its `summary`, `facts` and `next_step`), not what the dry run said, and
nothing the answers do not say.

Every report the agent gives you, also when it changed nothing:

1. names each page, post or term it changed or you asked about, and those
   it left as they are, by its title, never by its ID, address or slug,
   and gives a number where there are dozens;
2. gives each one's state in the site's words: published or draft, the
   language hidden or live, up to date or outdated;
3. says what each of the site's words it uses means, such as "Not checked
   yet";
4. offers what you may want next, such as updating an outdated page, as a
   question, and does not do it unasked.

Some successful answers carry a next step, such as a new translation that
is still a draft, or a new menu version whose texts are still the main
menu's: the agent tells you about it before it follows it, follows it when
it is part of what you asked for, and asks you otherwise.

- Writes that take `--idempotency-key <key>`: `api post|put|patch|delete`, `auth token revoke`, `conflicts resolve`, `editions create|update|launch|hide|reorder|delete|dismiss-offer`, `editions market set|clear`, `equivalents set`, `import polylang`, `jobs cancel|retry|dismiss`, `mark-up-to-date`, `market-pages leave-out`, `media set-version|remove-version`, `menus translate`, `menus texts set`, `segments apply`, `seo check-again`, `set-role`, `settings set`, `site-texts set`, `sources set|test`, `strings scan|set`, `switcher place`, `sync`, `translate`, `translations add|link|unlink`.
  With the same key, a retry after a network error does not change the site
  twice.
- Writes that take no `--idempotency-key`: `auth token create`, `login`, `logout`, `sites use|rename|remove`.

A command line sitechorus cannot run, such as an unknown command or flag,
or a missing or wrong argument, exits 1 with the code `cli_usage` and the
`--help` to read in `next_step.cli`.
A word that is not one of a group's commands fails so also with `--help`,
and the message names the commands the group has. A command that needs
your yes and gets no `--confirm` where sitechorus cannot ask, such as a
paid run, a delete, an unlink, an import or removing a saved site, exits 1
with `cli_confirmation_required` and changes nothing. The site's sentences,
numbers and dates come in your WordPress user's language (the site's when
your user has none); sitechorus's own words stay English.
The agent looks at an output with `--json` before it filters it with
`--jq`, and filters only reads: a filter that does not fit an output exits
1 with `cli_jq_failed`, and after a change the message says that the change
was made, so the agent does not run it again. On a real change it uses
neither `--jq` nor a pipe into `jq` or any other filter, because a filter
that does not fit, or drops a field, hides what the change did; it reads
the whole answer. The token check under "Tokens for CI and scripts" prints
the whole answer before it takes the token from it.

## Finding pages

The agent finds one page by its title instead of listing everything:

```console
$ sitechorus content list --search "watering tomatoes" --json
$ sitechorus content list --modified-after 2026-11-01T00:00:00Z --json
$ sitechorus content list --edition fr --status outdated --json
$ sitechorus content list --kind post --type page --json
```

`--search` matches titles and term names, `--modified-after` keeps what
changed since a time, and `--status` with `--edition` lists the originals by
the state of their translation into that language: `missing`, `outdated`,
`draft`, `unknown_baseline` (Not checked yet), `up_to_date`,
`left_untranslated`, or `any` for every original not written in that
language and the unlinked items written in it. The list shows posts first,
then terms, each by ascending ID, which usually follows the order they were
created in. No answer gives a publication date, so the agent takes the
newest posts to be the ones with the highest IDs, at the end of the list
(on its last page when there are several); `modified_at` says when each
item last changed. Each row carries `post_status` (the table shows it as
POST STATUS). Runs with `--status` take published originals only, so when
the agent picks IDs from the list for a run, it leaves unpublished
originals out unless you asked for them; post IDs and `translate --all`
include them. `sitechorus content show post 41 --json` names each
language's version of a page by its `title` in `members`, and the agent uses
that title, never the address or slug. It calls a version published only
when its `post_status` there is `publish`.

## Workflow: the agent translates a page itself

The agent is the translator. This costs nothing and needs no account.

```console
$ sitechorus content list --edition fr --status missing --json
$ sitechorus segments get 41 --edition fr --json > todo.json
$ sitechorus segments apply 41 --edition fr --file done.json --status publish --dry-run
Dry run. The site would:
Create a published French translation of "Watering tomatoes".
Apply 6 parts.
Nothing was changed.
$ sitechorus segments apply 41 --edition fr --file done.json --status publish
Created a published French translation of "Watering tomatoes".
Applied 6 parts.
Status: up to date.
$ sitechorus diff 41 --edition fr --json
```

The real call prints what the site says it did, as the dry run printed what
it would do, and then the translation's status; in `--json` the site's
sentences are `summary`, on the dry run and on the real call alike.
A new translation is a draft unless the command says `--status publish`;
the site's answer then says so in a next step, and sending the same parts
again with `--status publish` publishes the draft. A hidden language already
keeps its pages from visitors, so the agent publishes translations in it
unless you ask for drafts. Only a published translation counts as
translated.

`done.json` is the `segments get` document with every text translated; a
bare list of `{key, hash, text}` works too, for one page and one language. The
agent keeps each placeholder such as `<1>…</1>`, stays within
`context.max_length`, follows the glossary, and leaves parts you edited by
hand (`locked`) alone. It follows the notes' `lines` exactly, as every
translation source does: the lines your settings give each language, on
its form of address, where its readers live, how to write measurements and
facts that hold in one country, numbers and dates, and last your own
instructions. `sitechorus editions show de` prints them for a language,
and `sitechorus settings set translation_notes --edition de --readers Austria --dry-run`
changes where its readers live (`--measurements` and `--local-facts` change
the other two choices). When your settings name no form of address
(`form_of_address: "default"`), the agent uses the form the language's
published pages already use, which it reads in the `existing_translation`
of their parts, or the usual one for the kind of text, keeps it the same
throughout, and tells you that it chose it; Settings → General, How to
translate, sets one. It keeps every link's address as it came: your site
leads a link to the page's version in the visitor's language when it
serves the page, and `sitechorus seo links --edition de` counts where a
language's links lead. Parts the site rejects come back with the reason
and the next step. `sitechorus_html_removed` means WordPress removed HTML
from a part because the person the login acts for may not publish it; the
part was not written, and someone who may publish any HTML, such as an
administrator, sends it again. An update of an existing translation that
would lose HTML that way, such as an embedded map, is refused as a whole
and changes nothing. A new translation is public only once every
part is written.

For several languages, or several pages, it uses one command each way:

```console
$ sitechorus segments get 41 --edition de,fr,nl --out todo.json
$ sitechorus segments apply 41 --edition de,fr,nl --file done.json --status publish --dry-run --json
$ sitechorus segments get 4,5,6 --edition de --out todo.json
$ sitechorus segments apply 4,5,6 --edition de --file done.json --status publish --dry-run --json
```

The file holds one document per page and language (`{"documents": [...]}`).
Every document is checked before anything is sent, and the pages and
languages on the command line must be exactly those of the file. Each page
and language is then applied on its own, as a single apply is, and the
result lists them as `{"results": [{"source_id": 4, "edition": "de", ...}]}`.
Parts the site rejects stay in their entry's result and the next entry
follows; when an entry gets no part applied, the command exits 1 and
`details.results` still lists every entry. Any other error stops it at once,
and `details.applied_before_failure` says what was already applied, so
running the same command again is safe.

## Workflow: a source translates many pages

Sources such as WordPress AI translate in the background. WordPress AI uses
the AI provider your site set up in WordPress, with your own key, and counts
words; DeepL uses your own DeepL key and counts characters against your
DeepL plan; UnSpar charges credits. Paid sources need your approval of an
estimate first:

```console
$ sitechorus translate --edition fr --status missing --source wordpress-ai --dry-run
4 posts into French with WordPress AI: 4 posts, about 3,100 words in 140 parts. Runs with your key; WordPress AI does not report a price.
Estimate 01JD5A… is valid for one hour.
Nothing was changed. To start exactly this run:
  sitechorus translate --edition fr --status missing --source wordpress-ai --confirm-estimate 01JD5A… --yes
```

The agent shows you this estimate in your site's own words. For the whole
site it uses `--all` instead of `--status missing`, and `estimate.left_out`
names the pages the run would leave out, with why. `--all` also takes site
parts and unpublished originals, which coverage leaves out; the estimate's
`outside_coverage` sentence, which the CLI prints under the estimate, says
how many of its words they hold, and those of the images whose texts the
run fills. A French page made from the German translation of an English one
follows the German page, so a run of the English page leaves it out:
`indirect_left_out` lists such translations and the CLI prints its sentence,
which says from which pages to update them. WordPress AI reports no
price: your AI provider bills its words to your own account, so the agent
gives you the words and never guesses a price. For DeepL it gives you the
characters the run needs and what is left on your DeepL plan. A run that
needs more than is left may still start, and the estimate warns you: DeepL
stops translating when the plan runs out. When you only asked what it
would cost, it starts nothing and gives you the printed command, which
starts exactly that estimate within the hour. Only after you agree does it
run the printed command, and it follows the run with
`sitechorus jobs wait <id>`, which names each page by its title. A run whose
items partly failed ends with a line such as "3 of 4 done, 1 failed." and
the next step `sitechorus jobs retry <id>`; the retry makes its own estimate,
which the agent shows you again before it starts. When the items failed
because your DeepL plan ran out of characters, the next step says to wait
for the plan instead: the agent tells you, and retries only after you say
that the plan has characters again.

When there is nothing to translate, the agent tells you so and starts
nothing:

```console
$ sitechorus translate --edition fr --status missing --source wordpress-ai --dry-run
Nothing to translate: no published page, post, category or tag is missing in French.
Nothing was changed.
```

Without `--dry-run` the last line is "No run was started."; nobody is asked,
and the exit code is 0, also with `--wait`. `--status` takes published
originals only and leaves out site parts, such as templates and menus, so
the agent names those before it says that a language has everything.

A large run with UnSpar stays one run: one estimate, one confirmation, one
cost and one progress. A page too large for UnSpar is left out with a note
in `left_out`, and a request UnSpar refuses during the run fails its items
and charges nothing, so `jobs retry` can estimate them again. One run takes
at most 500 pairs of a page and a language; a larger selection is refused
before anything is priced, and the agent narrows it with `--type`,
`--search`, `--modified-after` or post IDs, or splits it into several runs.
An estimate of a large selection can take a few minutes. sitechorus waits up
to 5 minutes and sends it only once; after that it stops with
`cli_estimate_timeout`, nothing was started, and a smaller selection answers
sooner.

A source that fills image texts (IMAGE TEXTS in `sitechorus sources list`)
also fills the empty alt text, caption, title and description of the
images the run's pages show, in the same estimate, and never changes a
text that is already stored. `sitechorus status` says how many images
need texts in each language, and the agent fills them on their own with:

```console
$ sitechorus translate --kind media --edition de --status missing --source unspar --dry-run
```

To translate pages again, for example after you changed a language's
translation notes or glossary, the agent adds `--again`:

```console
$ sitechorus translate --edition de --source unspar --again --dry-run
```

Every part is translated anew with today's notes and glossary. Parts you
edited by hand stay as they are, unless you ask for them too
(`--include-edited`, which also unlocks them); a translation that is not
checked yet is skipped. sitechorus starts the run only when the site's
estimate says that it translates again.

### Add a DeepL key

DeepL translates with your own key, from a DeepL API Free or a paid account.
Save the key in a file and give the agent the file's name, never the key
itself. Or run the command in your own terminal without the file, and
sitechorus asks for the key without showing it. Changing a source needs a
login with `--scope read,write,translate,manage`.

```console
$ sitechorus sources set deepl --secret api_key --dry-run < deepl-key.txt
Would save the DeepL key ending in 3f9a.
$ sitechorus sources set deepl --secret api_key < deepl-key.txt
Saved the DeepL key ending in 3f9a.
$ sitechorus sources test deepl
DeepL accepted the key. 480,000 characters left on your DeepL plan.
```

DeepL checks the key before your site saves it, and nobody can read it back:
sitechorus shows only its last four characters. A key on the command line
(`--set api_key=…`) is refused, because it would stay in your shell's
history. `sitechorus sources set deepl --cap 100000` sets a monthly cap in
characters, and `sitechorus sources set deepl --remove-key` removes the key
from your site; what is already translated stays.

## How updates work

When an original changes, its translations show as outdated. They change
when you, the agent or a run with a translation source updates them, or by
themselves when their source has automatic updates on. A source with
automatic updates on updates the translations it made a few minutes after
the original changes: only the changed parts, never a part edited by hand,
and following the language's update rule below. `sitechorus sources list`
shows which sources have automatic updates on, and `sitechorus guide` says
it too. A new page or post is translated by itself a few minutes after you
publish it only where you turned that on for the language, on its page
under SiteChorus → Languages ("Translate new pages and posts");
`sitechorus status` says where it is on, and no command changes it.

Each language has an update rule for translation sources, in runs and
automatic updates. It does not apply to parts the agent sends with
`segments apply`, or to edits by hand, which are saved right away, as each
language's `update_rule_text` ends by saying:

- `publish`: when a translation source updates a page, the new text replaces
  the old one right away. Drafts stay drafts.
- `draft`: when a translation source updates a published page, visitors keep
  seeing the current text, and the update waits until you apply it. Drafts are
  updated directly.
- `flag_only`: translation sources do not update pages in this language. When
  the original changes, its translations are marked as outdated, and you
  update them yourself.

`sitechorus status --json` and `sitechorus editions list --json` give each
language's `update_rule` and the site's own sentence for it in
`update_rule_text`. A waiting update shows as `pending_update` in
`sitechorus diff 41 --edition fr --json`; the agent applies or drops it with
`sitechorus sync 41 --edition fr --apply-pending` or `--discard-pending`.
`pending_update: null` means no update is waiting now. It does not mean that
no source ever translated the page; `sitechorus jobs list --json` shows past
runs.

## Workflow: keep the site up to date

When someone edits an original, its translations become outdated:

```console
$ sitechorus content list --edition fr --status outdated --json
$ sitechorus diff 41 --edition fr
$ sitechorus segments get 41 --edition fr --only changed --json > todo.json
```

The agent translates the changed parts as above. The update also carries
over what needs no text: parts the original removed or moved, and what it
changed outside its texts, such as a link's address, an image, a code block
or the layout. What someone changed in the translation stays. When nothing
else changed, there is nothing to translate: `sitechorus diff` says so, and
one command carries the update out, without a source and at no cost:

```console
$ sitechorus sync 41 --edition fr --update --dry-run
$ sitechorus sync 41 --edition fr --update
```

### Decisions are yours

A part you edited by hand is locked: no run and no agent overwrites it,
except a run that translates again with `--include-edited`, which you chose.
When its original changes, it becomes a decision. `conflicts` counts only these
decisions, so `conflicts: 0` means that no decision is open, not that nothing
was edited by hand; `locked: true` in `sitechorus segments get` marks every
part edited by hand, and only a `segments get` without `--only changed`,
which lists just the changed parts, shows them all. The agent lists the
decisions with `sitechorus conflicts list 41 --edition fr`. When your own
words already decide it, such as "I rewrote that paragraph; don't lose it",
it keeps your text after the dry run and tells you what it did. When your
words decide nothing, such as "update every outdated page", it shows you the
original before and now, your text and the dry run of the choice, asks
whether to keep your text, write a new one or take a fresh translation, and
waits for your answer. It never decides by judging itself whether your text
still fits. When it offered you several options and your answer names none,
such as "Yes, go ahead.", it asks again which one you mean.

```console
$ sitechorus conflicts resolve 41 --edition fr --part blocks/1/p --keep --dry-run
$ sitechorus conflicts resolve 41 --edition fr --part blocks/1/p --keep
```

- `--keep` keeps your text and accepts the original's new version.
- `--text` saves a new text as your own.
- `--take` lets a translation source translate the part anew, as a run with
  its own estimate. Once the new text is applied, the lock is lifted. Only a
  source that translates the text itself can take a part: WordPress AI,
  DeepL or UnSpar, and only while it is ready, never By hand or the coding
  agent.
  The agent adds `--source <id>` when a person or an agent wrote the
  translation last. The take's dry run says whether it can run, with which
  source and at what cost, so the agent runs it before it tells you that
  this choice is not possible. When no source can take the part now, the
  agent still names the choice and tells you that a fresh translation is
  not possible now, and why.

After `--keep` and `--text` the part stays locked, so no update replaces it,
and the next change of that part in the original needs a decision again. The
site's answer says this itself: the command prints what was done and then
what happens next, and `--json` has `part_state`, `locked` and `next_change`.
The answer, the dry run included, also says where the translation then
stands, in `status`, `needs_update` and `conflicts` and in a sentence of its
summary, such as "The German translation of "Planning the beds" is then up
to date.". The agent tells you that sentence, not a conclusion of its own.

### Mark as up to date

`sitechorus mark-up-to-date 41 --edition fr` records that the translation
matches its original as it is now, for every part, without changing its text.
It does not stop the tracking: when the original changes later, the
translation shows as outdated again with the parts that changed. The answer
says what was recorded (`recorded`) and what happens next (`next_change`).
The agent uses it only for a translation you say is fine, never to hide that
one is outdated.

The agent runs the dry run first. It counts the parts that still have the
original's text, such as list items nobody translated, and lists up to 20
of them (`same_as_original`):

```console
$ sitechorus mark-up-to-date 41 --edition fr --dry-run
Dry run. The site would:
46 parts still have the same text as the German original, such as "Die Pflanzen brauchen viel Licht und regelmäßig Wasser.". Check them side by side before you mark the translation as up to date.
…
Parts that still have the original's text (20 of 46):
  blocks/3/p   Die Pflanzen brauchen viel Licht und regelmäßig Wasser.
  …
  and 26 more
Next: Compare these parts with the original, translate them and send them back with segments apply.
Run: sitechorus segments get 41 --edition fr
```

When there are such parts, the agent tells you how many, quotes a few,
and asks whether to mark the translation as up to date anyway; it marks
only after your answer. Marking does not change those parts. To translate
them instead, it fetches them with `segments get` and sends them back with
`segments apply`.

## Workflow: link a page you translated by hand

When you wrote a translation as a page of its own, the agent links it to its
original:

```console
$ sitechorus translations link post 12 34:de --dry-run
$ sitechorus translations link post 12 34:de
```

`12` is the original and `34` your German page; `:de` moves it to German
first. The site's answer says what the link did and what stayed the same,
and that the language switcher and the language links for search engines
now lead between the linked pages where they are published. A linked page
is not checked yet against its original, and until someone marks it, a
change of the original does not mark it as outdated, so you decide whether
it is up to date.

## Workflow: add a language and go live

```console
$ sitechorus editions create fr --language fr --locale fr_FR --name French --native-name Français --dry-run
$ sitechorus editions create fr --language fr --locale fr_FR --name French --native-name Français
Created French (fr). It is hidden until you launch it.
$ sitechorus switcher place header --dry-run
$ sitechorus editions launch fr --dry-run
```

A language's ID is lowercase letters and digits with at least one letter,
optionally joined by hyphens, at most 20 characters, such as `de` or
`de-at`; `all`, `none` and `default` are reserved, and the site explains a
refusal. New languages start hidden. The agent translates the content first and
launches the language only when you say so; the launch's answer says what
visitors can see, also of categories and tags that have no version yet,
and how search engines learn of the language: through IndexNow too when it
is on (`indexnow` in the launch's facts), and whether the language is the
default version for search engines (`x_default`). Even
when you asked it to launch the language, it shows you the launch's dry run
and waits for your yes to it. A launch makes the language visible at its
address, in the language links and the sitemap, and in the language switcher
wherever your site shows one (`switcher_placed` in the launch's facts).

What a language shows its visitors where a page, post, category or tag has
no version in it is its content policy. `content_policy_text` in
`sitechorus status --json` and `sitechorus editions list --json` says it in
your site's words, and the agent reads it before it tells you what visitors
of a language see, also for a language that has been live for a long time.

A live language appears in no switcher your site does not show, so before
the agent tells you that visitors can switch to a language, it checks where
the switcher is:

```console
$ sitechorus api get /switcher/placements --json
```

Its `sentences` say which languages' pages show the switcher and through
which header, template or menu, and the agent reports from them. `found`
lists the saved copies that hold the switcher, under the language that owns
each copy, not the languages the switcher offers. A switcher your theme or
a plugin prints from PHP is stored nowhere, so `found` never lists it;
`seen` names the last page that showed it, and it counts as placed.

Launching is not easy to undo: hiding the language again gives visitors a
404 on its pages, takes it out of the language switcher, the language links
and the sitemap, and search engines drop its pages over time, while its
translations stay.

## Images and addresses in a language

```console
$ sitechorus seo images --edition de
$ sitechorus media set-version 70 --edition de --image 73 --dry-run
$ sitechorus settings set bases --edition de --front thema --dry-run
```

An image with words in it, such as a logo or an infographic, can have an
image version per language: another image from your media library that the
language's pages show wherever the image appears (featured images, images in
content, galleries, the logo, the site icon and `og:image`), with the image's
own texts. So the agent tells you that the change is not limited to one
post. No command says where an image is used, so it names no other page it
has not read. `sitechorus seo images` lists the images on a language's
pages that have no alt text in it, or a version in another language but
not in this one. No command lists the other images, so the agent asks you
for an image's ID when it needs one.

The words in a language's addresses, such as its category base or the
fixed words at the start of your permalinks (the front), are settings.
Every address that uses a changed word moves, and the old addresses answer
one 301, so the agent shows you the dry run and waits for your yes. A front
does nothing when your permalinks start with no fixed words.

## Search engines

```console
$ sitechorus settings get indexnow
$ sitechorus settings set indexnow true --dry-run
$ sitechorus settings set x_default de --dry-run
$ sitechorus seo titles --edition de
```

With IndexNow on, SiteChorus tells search engines about new and changed
pages of your live languages a few minutes after they change, and about a
language's pages when it goes live. `settings get indexnow` says whether it
is on, what waits to be sent and how the last request went. When your site
asks search engines not to index it, or another plugin already tells them,
the site's sentences say so, and the agent reports them. x-default names
the version search engines show to people whose language your site does
not have: the main language unless you choose another (`x_default`), also
a hidden one, which counts once it is live, or `none` to leave it out.
`seo titles` lists the titles several of a language's published pages
share, which search engines may take for duplicates, and whether those
pages come from originals with different titles. It only reads.

## Workflow: the SEO check

```console
$ sitechorus seo check
Checked today at 09:14: 2 problems, 3 to look at.
$ sitechorus seo check-again --dry-run
$ sitechorus seo check-again --wait
```

Once a day your site checks what search engines may get wrong about its
languages, from what SiteChorus, WordPress and your SEO plugin store.
`seo check` shows the last result: each finding is a problem, worth a look
or good to know, names its language and up to 20 pages, and gives one next
step. Before the first check it says "SiteChorus has not checked this site
yet.", which does not mean that nothing is wrong. The agent tells you about
the problems first, and it names what is only good to know, such as a
language that is still hidden, without calling it a problem. It shows you
a finding's next step before it follows it, and it asks you before one
that launches a language, changes a setting or starts a run. After a
repair, the agent checks again with `seo check-again --wait`, which costs
nothing and changes no content or setting, so it needs no yes; it runs its
dry run first, as for every change. A next step that reads "On the
server:" is a command for your server's command line, such as
`wp sitechorus seo check --again` while WordPress's background tasks do
not run: the agent gives it to you, and you run it there or ask whoever
looks after your server.

## Workflow: a language for one country

```console
$ sitechorus editions create de-at --language de-AT --locale de_AT --name "German (Austria)" --prefix at --fallback-edition de --dry-run
$ sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run
$ sitechorus settings set market_page_post_types page,post --dry-run
$ sitechorus editions update de-at --content-policy market_pages --dry-run
$ sitechorus content list --edition de-at --status market_page
```

A market is a language for readers in one country, such as German for
Austria. Its market details are the country, its currency, the units its
pages use and extra details your theme and plugins read
(`--data hotline="+43 1 234 5678"`); translation sources are told that its
readers live there. `editions market set` changes only what you name, and
`editions market clear` removes them all. Both need a login with `manage`,
and the agent waits for your yes before it clears them.

With the content policy `market_pages`, the language shows the kinds of
pages you chose, from the language it falls back to, at its own address
and with its own details, where it has no version of its own: its market
pages. A change of the content policy changes what visitors see, so the
agent waits for your yes to its dry run. `market-pages leave-out <id>
--edition de-at` leaves a page out of the market (its address there then
leads to the page itself), and `--undo` shows it again.

An adapted version is a version you write for the market's readers. No run
and no automatic update writes it; it shows as outdated when its original
changes. `sitechorus translations add 12 --edition de-at --role adaptation`
makes one as a draft, and `sitechorus set-role <id> adaptation` turns a
translation into one. The agent changes one only when you ask.
`sitechorus set-role <id> market_only` keeps a page without versions in its
own language only, such as a legal page that exists only for Austria.
`sitechorus equivalents set 41 de-at=123` names a page written for the
market that stands for another page there, without being its version; the
language switcher leads to it where the page has neither a version nor a
market page, and `de-at=none` removes it.

## The export

```console
$ sitechorus export --out sitechorus-export.json
Wrote the export to sitechorus-export.json (48,210 bytes).
```

The export holds what SiteChorus knows about your site's content as one
JSON file: your languages, which pages are translations of each other and
where they came from, the choices you made, translated texts and settings.
Keys, passwords, tokens, connected tools and anything about people are
never in it, and your pages, menus and images themselves are in WordPress's
own export.

It needs a login with `manage` and changes nothing. Only you can read the
file, and one with that name is replaced once the new one is written in
full. Keep it outside a folder that visitors of a website can reach: the
export also names pages that are not published. The agent writes it with
`--out` and searches the file, instead of printing it.

## Workflow: remove a language

```console
$ sitechorus editions delete fr --reassign-to de --dry-run
$ sitechorus editions delete fr --reassign-to de --confirm
Deleted the language French.
Moved 2 posts and terms to German.
Moved to German:
  post      Pain de seigle au levain
  category  Pain
```

`--reassign-to de` moves the language's pages and terms to German. They keep
their text, status and slug, and become German pages at German addresses. The
dry run lists them by title. A moved page whose translation group already has
a German page leaves the group and stands alone (`left_group: true` in the dry
run), and `group_member` (`id`, `title`) names the German page that stays in
the group. Each moved item also says what it is afterwards: its
`post_status`, its `role` in its group and the `original` it is now a
translation of. A site part, such as a template part or a menu, that cannot
keep its slug is listed with its new one (`new_slug`). The summary ends with
what German visitors see of them. `--delete-content` instead moves every
post of the language to the trash and deletes all its terms, not only
duplicates, so the agent offers or uses it only when you asked to remove the
language's content. The agent shows you the dry run of the exact command it
will run, waits for your yes to it even when you asked it to remove the
language, and runs only that command. If it wants to change the plan, it
shows you the new dry run and asks again.
The real delete answers its own summary of what was done, which sitechorus
prints with the moved items by title, and the agent reports from it, not
from the dry run. The summary also names what goes with the language, such
as its notes for translators, its texts on images and its place as the
default version for search engines.

## Workflow: theme and plugin texts

```console
$ sitechorus strings list --edition de --json
$ sitechorus strings scan --wait --dry-run
$ sitechorus strings scan --wait
$ sitechorus strings list --edition de --status untranslated --search "Join" --json
$ sitechorus strings list --edition de --context button --json
$ sitechorus strings set 101 --edition de --text "Weiterlesen" --dry-run
$ sitechorus strings set 105 --edition de --plural "%s Kommentar" --plural "%s Kommentare" --dry-run
```

The texts of your theme and plugins, such as button labels, are listed once
a scan has collected them; before the first scan the list says so in its
next step, and the scan (which needs `manage`) runs in the background until
it is done. `shown_to_visitors` says whether visitors see a text on your
pages; texts such as palette names and pattern titles show only in the
editors. The list's filters, `--edition` with `--status untranslated`,
`translated` or `all`, `--domain` (the theme or plugin), `--search` (the
text contains) and `--context` (words in the text's gettext context, such
as `--context button` for the button texts), find texts without listing
every one. A text whose `forms` is above 1 has plural forms, and its
translation takes one `--plural` per form instead of `--text`. The MCP
tools take `context` and `plural` too. The agent picks the texts you mean
from the list alone and never looks for theme files elsewhere on your
computer. Before it writes anything, it runs the dry run of each change,
shows you the texts and what each would say, and asks you once. After a
change, the site's summary says whether visitors see the text yet, and the
agent tells you that, not a conclusion of its own.

### Menus

```console
$ sitechorus menus list --json
$ sitechorus menus translate 5 --edition de --dry-run
$ sitechorus menus texts set 5 --edition de --set 812.title="Notfallkarte erstellen" --dry-run
```

`menus list` shows each main menu with its versions in the other languages.
A version's `untranslated` lists its labels, descriptions and title
attributes that are still the same as in the main menu, and
`menus translate` lists them after it makes a version. The agent shows you
those texts and sets the ones you want with `menus texts set`, dry run
first and after your yes. A text that is the same in both languages, such
as "FAQ", stays listed.

## Words in the answers

The agent explains its work in the words of your site's guide:

- An original is the page, post or term a translation was made from,
  usually in the main language. An original and its translations are
  linked in a translation group, and the language switcher and the
  language links for search engines lead between the members where they
  are published and their language is live.
- The baseline is SiteChorus's record of the last time a translation was
  brought in line with its original; its `source` says what wrote that
  record, and `origin` says who first made the translation. Without a
  baseline (`baseline: null`) nothing is compared, so an empty list of
  changes does not mean the texts match. Every Not checked yet translation
  is like this, and until someone marks it, a change of its original does
  not mark it as outdated. Runs leave a Not checked yet translation out, also runs
  that translate again. Once you have
  checked it and it is marked as up to date, it counts as up to date and
  later runs update it when the original changes; marking does not put it
  into the run that left it out.
- Coverage counts published pages and posts apart from categories and tags,
  of the types its `counted` sentence names; templates, menus and
  unpublished originals are left out. It counts the images that need texts
  in a list of its own, without their words.
- An estimate counts what its selection takes, not what coverage counts:
  `sitechorus translate --all` also takes site parts and unpublished
  originals, and a filter such as `--status missing` leaves both out. The
  estimate's `outside_coverage` says how many it includes and how many of
  its words they hold, with the words of the images it fills. Both count
  words the same way.
- `read` changes nothing, `write` changes translations without spending
  money, `translate` runs translation sources within an estimate you
  approved and starts a new SEO check, and `manage` covers languages and
  their market details, settings, sources, the scan of theme texts, the
  switcher's placement, imports, the export and tokens.
- A source's `usage.cap` is its monthly cap in the source's unit: words for
  WordPress AI, characters for DeepL, credits for UnSpar. `null` means no
  cap is set.
- `sitechorus activity` is the site's log of who changed what.
  `sitechorus settings set keep_activity 2_years` sets how long the site
  keeps it, and `keep_old_change_records` how long it keeps older copies of
  your originals, which show what changed since a translation. You export
  or erase a person's data in WordPress, under Tools; afterwards `activity`
  shows their entries without naming a person.
- A language's content policy (`content_policy`) is what it shows where a
  page, post, category or tag has no version in it. With `hide` ("Leave it
  out") its lists and menus show only its own pages, posts, categories and
  tags. With `fallback` ("Show the original, hidden from search engines")
  its lists of pages and posts show the version in its fallback language,
  or else in the main language, where its own is missing, and its menus
  link to that version; search engines are asked not to index its pages
  that show only content of other languages. With `market_pages`, a
  language with market details shows market pages (see "A language for
  one country").
  `content_policy_text` says it for each language in a sentence.
- The form of address (`notes.form_of_address`) is `formal` or `informal`
  as your site asks, or `default` when your site has chosen none.

## Tokens for CI and scripts

```console
$ sitechorus auth token create --name CI --scopes read --dry-run
$ created=$(sitechorus auth token create --name CI --scopes read --json) && printf '%s\n' "$created" &&
    SITECHORUS_SITE_URL=https://example.com SITECHORUS_TOKEN="$(printf '%s' "$created" | jq -r .token)" sitechorus status --json
$ sitechorus auth token list
$ sitechorus auth token revoke <id> --dry-run
```

The dry run says in a sentence what the real call would do, which the agent
shows you; the site is not asked, because it has no dry run for tokens. A
new token is shown once. The agent gives it to you in its reply, with the
advice to store it as a CI secret, and never writes it to a file or a log.
It shows that the token works through `SITECHORUS_TOKEN` without putting it
on a later command line: it creates the token and checks it in one shell
command, which reads the token from the answer with `jq`, and
`login.credential_source: "environment"` in the check's answer shows that
the token works. `sitechorus auth token list` shows your tokens without
their secret, and `sitechorus auth token revoke <id>` ends one at once.

## WordPress Abilities

The plugin offers the same 21 tools inside WordPress, as abilities, from
WordPress 6.9 on. An agent that is connected to your site through
WordPress's MCP adapter finds them as `sitechorus/get-status`,
`sitechorus/create-job` and so on, with the same rules: `dry_run` previews a
change, three abilities change the site only with `confirm: true`, and a
paid run needs the estimate you saw.

The two differ in where they run. `sitechorus mcp serve` runs on the
agent's computer, with the login you approved, and can work on several
sites. The abilities run on your site, for the WordPress user the agent is
connected as. Neither has tools for everything: keys, settings, menus,
markets, image versions, the SEO check and reports and the export need the
`sitechorus` commands, so an agent with a terminal works with those. A site
can also offer only the ten abilities that change nothing, or none.

## What the agent never does

It does not edit the database or SiteChorus data directly, does not launch,
hide, delete or unlink anything you did not ask for, and does none of these
before your yes to its dry run. It does not offer to trash a language's
content unless you asked to remove it, does not filter the answer of a real
change, does not mark a translation as up to date to hide that it is
outdated, does not settle a decision you did not make, does not start a
paid run without your yes to its estimate, never asks for passwords, tokens
or a DeepL key, and never puts a key on a command line.
