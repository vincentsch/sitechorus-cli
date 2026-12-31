---
name: sitechorus
description: Use the sitechorus CLI to work on a multilingual WordPress site that runs the SiteChorus plugin - see where each language stands, translate pages and theme texts yourself, run translation sources with an estimate the person approved, and add, launch or remove languages.
---

# sitechorus

## 1. What it is

SiteChorus is a free WordPress plugin that makes a site multilingual. Each
language version of the site is an edition, and each translatable piece of a
page is a part. Use `sitechorus` for any multilingual task on a WordPress site
that has the plugin: never edit the site's database or SiteChorus's data in
WordPress directly. This file holds the rules for every site; `sitechorus guide`
prints the site's own facts (its languages, their update rules, its sources).

Which way to take:

| Way | When |
| --- | --- |
| Translate it yourself (section 5) | A few pages, when the person wants no cost, or when no source is ready. |
| A source of the site (section 6) | Many pages, automatic updates, or when the person asks for one: UnSpar (credits), WordPress AI (the site's own AI provider, words) or DeepL (the site's DeepL plan, characters). Always with an estimate the person saw. |
| WordPress Abilities (`sitechorus/<name>`) | Only when you are connected to WordPress through its MCP adapter and have no terminal. They are the 21 tools of `sitechorus mcp serve` (`sitechorus_get_status` is `sitechorus/get-status`) with the same rules: `dry_run`, `confirm` and `confirm_estimate`. A site offers all 21, only the ten that change nothing, or none (the filter `sitechorus_abilities`). Everything else, such as keys, settings, menus, markets and the SEO reports, needs the CLI. |

## 2. Before anything

1. `sitechorus status --json` is the first call. It names the CLI version, the
   site, the login (`login.user`, `login.scopes`, `login.profile`, the saved
   site's name), every language with its state, update rule, content
   policy and coverage, and what needs a person (`attention`, section 3).
   `content_policy_text` says what the language's visitors see where a
   page has no version in it (section 8).
   If `sitechorus` is missing, tell the person; do not install it yourself.
2. Exit 3 (here or later) means there is no usable login. Start it yourself:
   `sitechorus login <address> --no-browser`. It prints a link, a code and
   until when the code works on stderr, and waits. Give the person all three,
   ask them to open the link, check that the code matches and approve, and
   keep the command running until it finishes or the person says the login
   did not work. If you cannot keep a command running for a few minutes, ask
   the person to run `sitechorus login <address>` in their own terminal
   instead and wait until they say it worked. Do not read the site with curl
   or any other tool meanwhile. Afterwards the saved site's name is in
   `login.profile` of `sitechorus status --json` (or in
   `sitechorus sites list --json`); never work it out from the address. With
   several saved sites, add `--site <name>` to every command.
   One exception: when `sitechorus login` itself ends with exit 3 and
   `cli_login_expired`, the code ran out before anyone approved it. Tell the
   person when it expired (the error says it), and start a new login only
   when they ask for one.
3. A login asks for `read`, `write` and `translate`. Languages (add, change,
   launch, hide, reorder, delete, and their market details), settings,
   changing or testing a source, the strings scan, the switcher's
   placement, imports, the export and tokens also need
   `manage`: when the task needs it, log in with
   `sitechorus login <address> --no-browser --scope read,write,translate,manage`
   from the start. Section 10 says what each scope allows. Exit 4 means the
   login lacks a permission. Name the missing scope from `details.scope`,
   tell the person, and log in again with the command in `next_step.cli`
   only when they agree.
4. Never ask for a password or a token.

## 3. Orient

- `sitechorus guide` prints the site's guide in Markdown: its languages with
  their update rules, its sources and the words its answers use.
- `sitechorus coverage --json`: per language, one row for pages and posts
  (`kind: "post"`) and one for categories and tags (`kind: "term"`), with how
  many are up to date, outdated, missing, drafts or not checked yet, and the
  words to translate. `counted.sentence` says what the rows count; report
  pages and posts apart from categories and tags (section 10).
- `attention` in `status --json` is the site's Needs attention list
  (`null` when the site's list could not be read), printed under "Needs
  attention:". Each row has a `kind`, a `sentence`, an `action` and
  sometimes a `secondary`. Tell the person the rows, and for these kinds:
  - `notes_changed`: a language's notes, glossary or market details
    changed, and the site offers to translate its pages again. Tell the
    person about the offer; follow it only when they ask, with an estimate
    first (section 6): `sitechorus translate --edition de --again --source-edition en --source <id> --dry-run --json`
    selects what the offer's action selects. Say "Not now"
    (`sitechorus editions dismiss-offer <edition>`) only when they say so.
  - `auto_translate_blocked` and `auto_translate_stopped`: new pages were
    not translated automatically (section 7). Tell the person what the row
    says.
  - `run_stopped` and `run_failed_items`: the run's ID ends `action.api`.
    Show the run (`sitechorus jobs show <id>`), retry it after its estimate
    (section 6), or, when the person asks, remove the row with
    `sitechorus jobs dismiss <id>`. The run and its retry stay.
  - `run_paused`: a run waits because its source cannot translate right
    now, and goes on by itself (section 6). Tell the person the sentence,
    and start no second run.
  - The site sends 14 kinds. For any other kind, tell the person the
    row's `sentence` and follow its `action` only when they ask.
- Each language in `status --json` also says whether new pages and posts
  are translated into it automatically (`auto_translate_new`, section 7)
  and how many images need texts in it (`images_missing`, section 6).
- One page or term with its translations:
  `sitechorus content show post 41 --json` (or `content show term 7`).
- Find one page by its title: `sitechorus content list --search "watering tomatoes" --json`
  (title or term name contains the text). Recent changes: add
  `--modified-after 2026-11-01T00:00:00Z`. What a language lacks:
  `sitechorus content list --edition fr --status missing --json`. `--status`
  takes `missing`, `outdated`, `draft`, `unknown_baseline` (Not checked
  yet), `up_to_date`, `left_untranslated`, `market_page` (section 8) and
  `any` (every original not written in that language, whatever its status
  there, and the unlinked items written in it). Only pages or posts:
  `--kind post --type page`. Only originals in English: `--source-edition en`.
  Avoid `--all` listings filtered with jq; page with `next_cursor` and
  `--cursor` when you must.
- Each row carries `post_status` (`publish`, `draft`, `pending`, `private`
  or `future`; null for terms). Runs with `--status` take published
  originals only, while post IDs and `translate --all` take every one: when
  you pick IDs from the list for a run, leave unpublished originals out
  unless the person asked for them.
- `content list` lists posts first, then terms, each by ascending ID, which
  usually follows the order they were created in. No answer gives a
  publication date, so the newest posts are the ones with the highest IDs,
  at the end of `sitechorus content list --kind post --type post --json`:
  when its `next_cursor` is not null, follow it with `--cursor` to the last
  page. `modified_at` says when each item last changed.
- Name pages, posts and terms by the `title` the answers carry, never by
  their address or slug. `content show` names each language's version by
  its `title` in `members`.

## 4. Rules

- Add `--json` to every command. Success is one JSON value on stdout. An error
  is one JSON object on stderr with `error`, `exit_code` and, when known,
  `code`, `details`, `next_step` and `request_id`. A command line sitechorus
  cannot run exits 1 with `cli_usage` and `next_step.cli` naming its `--help`,
  also a word that is not one of a group's commands with `--help`; the
  message names the group's commands. The site's sentences, numbers and
  dates come in the WordPress user's language (the site's when the user has
  none); sitechorus's own words stay English.
- Look at an output with `--json` before you write a `--jq` filter for it,
  and filter reads only. On a real write, use neither `--jq` nor a pipe into
  `jq` or any other filter: a filter that does not fit, or drops a field,
  hides what the change did. Read the whole answer. A `--jq` filter that
  does not fit exits 1 with `cli_jq_failed`; after a write it says that the
  change was made. The token form in section 11 keeps to this rule: it
  prints the whole answer before it takes the token from it.
- Before a write, in this order:
  1. Run the exact command with `--dry-run`.
  2. Show the person what its `summary` says.
  3. Wait for the person's yes to that dry run before a launch, a hide, a
     delete or an unlink, before anything that costs money, before new
     words in a language's addresses (section 8), before a change of a
     language's content policy and before `editions market clear`
     (section 8), before marking a
     translation as up to date while its dry run counts parts that still
     have the original's text (section 7), and wherever this file
     says to ask first: which theme and plugin texts to translate and which
     menu texts to set (section 9), and a decision about a hand edit that
     the person's own words do not settle (section 7), such as translating
     parts edited by hand again with `--include-edited`. This holds
     even when the person's request named the change: the request asked you
     to prepare it, and they have not yet seen what it will do.
  4. Ask with one question a yes can answer, naming exactly what will
     happen, such as "Shall I translate "Join" and "Search" into German and
     leave the five names as they are?". Make it the last thing in your
     reply, and end your turn there. In a decision about a hand edit the
     person must choose, so offer the choices instead (section 7); when
     their answer names none of them, such as "Yes, go ahead.", ask again
     which one they mean.
  5. Run exactly that command without `--dry-run`, with the same flags, and
     only after the person has answered yes.

  Other writes the person asked for, such as sending the parts of a page
  they asked you to translate, need no yes: run them after their dry run.
  Dismiss a row of Needs attention (`jobs dismiss`,
  `editions dismiss-offer`) only when the person asks: it goes for
  everyone.
  Parts make a new translation a draft unless the command has
  `--status publish` (section 5); check that before the real call.
- After a real call, tell the person what its own answer says (`summary`,
  `facts`, `next_step`), not what its dry run said, and nothing about the
  site that the answers do not say.
- Every report to the person, also when you changed nothing, contains:
  1. Each page, post or term you changed or the person asked about, and
     those you left as they are, by its `title`, never by its ID, address
     or slug. Where there are dozens, give their number instead.
  2. Its state in the site's words, as the answers give it: published or
     draft, the language hidden or live, up to date or outdated.
  3. What each site word you use means, as section 10 or the answer says,
     such as "Not checked yet".
  4. What the person may want next, such as updating an outdated page,
     offered as a question and not done unasked.
- A successful answer can carry a `next_step` too: parts that leave a new
  translation as a draft, a copy that is not published, an empty list of
  theme and plugin texts, and a new menu version whose texts are still the
  main menu's. Tell the person what it says before you follow it. Follow it
  when it is part of their task, such as publishing a new translation in a
  hidden language, translating a copy or scanning before listing theme
  texts; ask when it would do something they did not ask for.
- Writes that take `--idempotency-key <key>`: `api post|put|patch|delete`, `auth token revoke`, `conflicts resolve`, `editions create|update|launch|hide|reorder|delete|dismiss-offer`, `editions market set|clear`, `equivalents set`, `import polylang`, `jobs cancel|retry|dismiss`, `mark-up-to-date`, `market-pages leave-out`, `media set-version|remove-version`, `menus translate`, `menus texts set`, `segments apply`, `seo check-again`, `set-role`, `settings set`, `site-texts set`, `sources set|test`, `strings scan|set`, `switcher place`, `sync`, `translate`, `translations add|link|unlink`.
  Use a key made from the task, such as `translate-41-fr`, and reuse it when
  you retry the same change.
- Writes that take no `--idempotency-key`: `auth token create`, `login`, `logout`, `sites use|rename|remove`.
- On an error, follow `next_step` once: `next_step.cli` is the command to run,
  `next_step.text` says what to do. If it fails again, ask the person.
- Do not guess IDs. Read them from `content list`, `content show` or the
  error's details. Do not state what a field or a command does unless this
  file, `--help` or an answer says so; check first.

## 5. Translate it yourself

You are the translator. This needs no source, no key and no account.

1. Fetch the parts: `sitechorus segments get 41 --edition fr --json > todo.json`.
   For a translation that is outdated, add `--only changed`. The ID is always
   the original's; for a translation, the error names the original. Several
   languages: `--edition de,fr,nl`. Several originals in one command:
   `sitechorus segments get 4,5,6 --edition de --out todo.json` writes
   `{"documents": [...]}`, one document per original and language.
2. Write `done.json`: the same document with each part's `text` replaced by
   your translation. Keep everything else as it came: `key`, `hash`,
   `batch_id`, `source_fingerprint`, `object` and `target_edition`. A bare
   list of `{key, hash, text}` works too, for one original and one language.
   - Parts with `locked: true` were edited by hand. Leave their text alone;
     they are not sent.
   - Inline markup is a numbered placeholder: `<1>…</1>` around text, `<2/>`
     on its own. Keep each placeholder exactly once and properly nested.
   - `context.max_length`, when set, is the most characters the text may
     have. `context.before`, `context.after` and `context.field` show where
     the part sits.
   - `glossary` lists fixed terms per language; use them. `notes.lines` are
     the lines every translation source gets for this language: its form
     of address, where its readers live, how to write measurements and
     facts that hold in one country, numbers and dates, and last the
     site's own instructions, which refine the rest. Follow them exactly,
     as every source does (`translator_lines` in
     `sitechorus editions show <edition> --json` are the same lines), and
     do not add `notes.instructions` on top: the last line already carries
     them. In a language with market details, the lines also take its
     country and units from them (section 8). The
     person changes where the readers live, measurements and local facts
     with `sitechorus settings set translation_notes --edition de --readers Austria --dry-run --json`
     (`--measurements`, `--local-facts`).
   - The lines name the form of address when the site chose one. With
     `notes.form_of_address: "default"` it has chosen none: use the form
     the language's published pages already use, or the usual one for the
     kind of text, keep it the same throughout, and tell the person that
     you chose it, not the site (Settings → General, How to translate,
     sets one). To see the form the pages use, list them with
     `sitechorus content list --edition de --status up_to_date --json` and
     read one with `sitechorus segments get <id> --edition de --json`: its
     parts carry the text the page shows in `existing_translation`.
   - Keep every link's address as it came. The site leads a link to the
     page's version in the visitor's language when it serves the page, so
     never rewrite an address. `sitechorus seo links --edition de --json`
     counts where a language's links lead.
3. Check: `sitechorus segments apply 41 --edition fr --file done.json --status publish --dry-run --json`
   (several: `sitechorus segments apply 4,5,6 --edition de --file done.json --status publish --dry-run --json`;
   the file must hold exactly one document per original and language). No
   change is sent when a placeholder, a length, or the list of originals and
   languages is wrong.
4. Apply the same command without `--dry-run`. A new translation is a draft
   unless you add `--status publish`, and the answer's `next_step` says so;
   sending the same parts again with `--status publish` publishes it. A
   hidden language already keeps its pages from visitors, so publish
   translations in it unless the person asks for drafts. Only a published
   translation counts as translated and becomes up to date. A new
   translation is public only once every part is written, also with
   `--status publish`.
5. Read the result: `summary` says what was done (on the dry run, what
   would be done); `applied`, `skipped` (locked parts) and `rejected` list
   the parts, each rejected one with `key`, `code`, `message` and
   `next_step`. `sitechorus_source_changed`:
   fetch again and translate that part anew. `sitechorus_placeholder_mismatch`
   and `sitechorus_text_too_long`: fix that text. `sitechorus_html_removed`:
   WordPress removed HTML from the part because the person the login acts
   for may not publish it, so the part was not written and a new
   translation stays a draft; someone who may publish any HTML, such as an
   administrator, sends it again or retries the run. For an existing
   translation the same code is an error for the whole update
   (`details.nothing_written: true`, exit 1): WordPress would remove HTML
   the page has or gets, such as an `<iframe>`, so nothing was changed.
   Do not run it again; tell the user that someone who may publish any
   HTML has to make this update. Some parts applied still exits 0;
   nothing applied exits 1 with `sitechorus_segments_rejected`. With several
   languages or originals the result is
   `{"results": [{"source_id": 4, "edition": "de", …}]}`, one entry per
   original and language, each with its own `summary`; an entry with
   nothing applied makes it exit 1 with every entry in `details.results`.
6. Verify: `sitechorus diff 41 --edition fr --json` must say
   `"status": "up_to_date"`.

## 6. Run a source

A source translates many pages in the background. Some cost money:
WordPress AI uses the AI provider the site set up in WordPress, with the
site's own key, and counts words; DeepL uses the site's own DeepL key and
counts characters against the site's DeepL plan; UnSpar charges credits
(section 10 on costs and caps).

1. `sitechorus sources list --json` shows which are ready and `paid`.
2. The paid path, in this order:
   1. Dry run: the whole site with
      `sitechorus translate --all --edition fr --source wordpress-ai --dry-run --json`,
      only what is missing with
      `sitechorus translate --edition fr --status missing --source wordpress-ai --dry-run --json`.
      The site keeps the estimate for one hour, for this login only.
   2. Show the person `estimate.title` and `estimate.sentence` as they are
      (the human output prints them too), and `estimate.outside_coverage.sentence`
      when it is there: how many of the words are in site parts,
      unpublished originals and images, whose words coverage leaves out
      (section 10).
      `estimate.left_out` lists the items the run would not work on, each
      with its `title`, `status` and `note` saying why (`left_out_more`
      counts the rest). The sentence ends with the texts an earlier run
      sent that this one uses again (`estimate.reused`): they cost nothing.
      `estimate.adapted_left_out` counts the adapted versions the run
      leaves to the person (section 8), and the human output says it in a
      sentence.
      For DeepL, also give `estimate.characters` and, when there is one,
      `estimate.allowance`: what is `left` of the plan's `limit`. When the
      run needs more than is left, the sentence says so. The run may still
      start, but DeepL stops translating when the plan runs out, so the
      person decides knowing that.
   3. When the person asked only what it would cost, report the words (for
      DeepL also the characters and what is left on the plan) and the
      estimate's sentence, start nothing, and give them the command that
      starts exactly this estimate: the same command with
      `--confirm-estimate <estimate.id> --yes` instead of `--dry-run`, which
      works for an hour.
   4. After they approve, run that command, plus
      `--idempotency-key <key>`. Never use `--yes` without
      `--confirm-estimate` and the person's approval. A changed command
      line is refused (`sitechorus_estimate_mismatch`), and an estimate
      older than an hour too (`sitechorus_estimate_expired`): make a new dry
      run and ask again.
   5. Wait: `sitechorus jobs wait <id> --json`. Exit 1 with
      `cli_run_incomplete` and `details.reason: "failed_items"` means the
      run is done but items failed; `summary` says how many. When its
      `next_step` then has no `cli`, the DeepL plan ran out of characters
      (`error.details.reason` of the items is `quota_exceeded`) or UnSpar's
      credits ran out (`error.code` of the items is
      `sitechorus_insufficient_credits`): tell the person, and retry only
      after they say there are characters or credits again.
      A run whose source cannot translate right now is paused: it stays
      running, `paused.sentence` says when SiteChorus tries again, and it
      goes on by itself. The waiting goes on too. Tell the person the
      sentence and start no second run. When the wait ends at its
      `--timeout` during a pause, follow the run again with
      `sitechorus jobs wait <id> --json`.
   6. Retry the failed items: `sitechorus jobs retry <id> --dry-run --json`
      makes a new estimate; show it, then run the command it prints
      (`--confirm-estimate <new id> --yes`), and wait again.
3. Nothing to do. When the answer of a dry run or a real call has
   `changed: false` and a `note`, or `estimate.items.total` is 0, nothing
   matches the selection, the page needs no update, or everything a
   confirmed estimate covered was done since. Tell the person why (the
   `note`), start nothing, and do not run the command again. A real call
   then has `job: null` and exit 0, also with `--wait`: there is no run to
   follow.
   This holds for `translate`, `jobs retry` and `sync --update`. Say what
   `--status` leaves out before you say that a language has everything:
   unpublished originals, which `estimate.unpublished_left_out` counts, and
   site parts, such as templates and menus.
4. `sitechorus jobs show <id>` names each page by its title. An item's `id`
   is the item's own ID; its page is `object` (`kind`, `id`) and `title`.
5. A large run with UnSpar stays one run: one estimate, one confirmation,
   one cost, one progress in `jobs wait`. A page too large for UnSpar is
   left out with a note in `left_out`; a request UnSpar refuses during the
   run fails its items, charges nothing, and `jobs retry` estimates them
   again. A run takes at most 500 pairs of page and language: a larger
   selection is refused before anything is priced
   (`sitechorus_selection_too_large`), so narrow it with `--type`,
   `--search`, `--modified-after` or post IDs, or split it into several
   runs. An estimate of a large selection can take a few minutes: let the
   command run that long, and give your shell tool a longer time limit if it
   has one (Claude Code's Bash tool stops a command after 2 minutes by
   default). After 5 minutes it ends with `cli_estimate_timeout`: nothing
   was started, so ask for a smaller selection instead of running it again.
6. Images. A run with a source that fills image texts
   (`capabilities.media` in `sources list --json`) also fills the empty alt
   text, caption, title and description of the images its pages show, as
   items of their own (`object.kind: "media"`) in the same estimate, also
   in automatic runs. It never changes a stored text. Fill a language's
   missing image texts on their own with
   `sitechorus translate --kind media --edition de --status missing --source unspar --dry-run --json`,
   or name image IDs instead of `--status missing`. A source that cannot
   fill them is refused with `sitechorus_media_unsupported`. No command lists images
   except `sitechorus seo images --edition de --json`, which lists those
   on a language's pages without an alt text or without a version
   (section 8), so ask the person for an image ID you do not have.
7. Translating again. `--again` translates the versions that exist again,
   every part anew with today's notes and glossary:
   `sitechorus translate --edition de --source unspar --again --dry-run --json`
   takes every German version of a page or post; narrow it with post IDs,
   `--status up_to_date`, `outdated` or `draft`, `--type`, `--search` or
   `--modified-after`. It keeps the parts edited by hand, unless the
   command has `--include-edited`, which translates and unlocks them: add
   it only on the person's word (section 4). It never brings back a part
   removed by hand and never changes an address, and the language's update
   rule decides how the new texts are written. Terms, translations Not
   checked yet and pages without a version are skipped with a note. The
   estimate's `operation` is `again` and `edited_by_hand` counts the parts
   edited by hand; sitechorus starts nothing when the operation is not
   `again`. For more than 500 pages, list them with
   `sitechorus content list --edition de --status any --kind post --all --json`,
   take the IDs whose `translations.de.status` is `up_to_date`, `outdated`
   or `draft`, and start runs of at most 500, each with its own estimate
   and yes. When you translate again yourself, fetch every part
   (`segments get` without `--only`) and send it: `segments apply` writes
   into a part that is up to date and not locked.
   To translate a page afresh instead, the person moves its version in
   that language to the trash: it then counts as missing, and the next
   copy or run makes a new translation and unlinks the old one, which stays
   in the trash. An adapted version in the trash keeps its place: runs
   leave it to the person, and a copy or parts sent for it are refused until
   the person restores it or deletes it permanently.
8. Add a DeepL key, from a DeepL API Free or a paid account. Changing a
   source needs `manage`: log in with
   `sitechorus login <address> --no-browser --scope read,write,translate,manage`.
   1. The person keeps the key in a file, or types it themselves into the
      hidden prompt of `sitechorus sources set deepl --secret api_key` in
      their own terminal. Never ask for the key in the chat, never print or
      read out the file, and never put the key into an argument: a key
      passed with `--set` is refused.
   2. `sitechorus sources set deepl --secret api_key --dry-run --json < deepl-key.txt`
      with the person's file, then the same without `--dry-run`. The dry
      run checks only the key's form. On the real call DeepL checks the key
      first, and a refused key changes nothing
      (`sitechorus_deepl_key_invalid`).
   3. Tell the person the key's last four characters
      (`source.key.ends_with`) and what is left on the plan
      (`source.plan_usage`), and offer `sitechorus sources test deepl --json`,
      which uses no characters.

   `sitechorus sources set deepl --cap 100000 --dry-run --json` sets a
   monthly cap in characters, and
   `sitechorus sources set deepl --remove-key --dry-run --json` removes the
   key; what is already translated stays.

## 7. Keep a site up to date

How updates work:

- When an original changes, its translations show as outdated. They change
  when a person, an agent or a run updates them, or by themselves when their
  source has automatic updates on: such a source updates the translations it
  made a few minutes after the original changes, only the changed parts,
  never a part edited by hand, and following the language's update rule.
  `sitechorus sources list` (`auto_update.on` in `--json`) and
  `sitechorus guide` say which sources have it on.
- An update also carries over what the original removed or moved, and what
  it changed outside its texts, such as a link's address, an image, a code
  block or the layout. Nothing is translated for that, and what someone
  changed in the translation stays. `change_set.markup` in `diff --json`
  and `structure.markup` in `segments get --json` list the changes outside
  the texts, each with `change` (`changed`, `added`, `removed`, `moved`)
  and `what` (`link`, `code`, `image`, `layout`, `other`); neither says
  which link or image it is. `diff` itself stays `""` when nothing else
  changed.
- When `segments get --only changed` gives no parts but its `structure` is
  not empty, there is nothing to translate and the update costs nothing:
  run `sitechorus sync 41 --edition fr --update` (dry run first), without
  `--source` and `--yes`. The answer is a run in `job`, or without one the
  answer of `segments apply`, which is done at once. Sending the document
  back as it is with `segments apply` does the same.
- When a page or post is published in the main language, it is missing
  in the other languages until a person, an agent or a run translates it,
  or a few minutes later by itself where the language translates new
  pages and posts automatically (`auto_translate_new`, with its
  `sentence`, in `status --json` and `editions show --json`). The person
  turns it on or off in WordPress, on the language's page under
  SiteChorus → Languages ("Translate new pages and posts"); sitechorus has
  no command for it. Automatic runs need no estimate, since turning them
  on approved them, and the monthly cap still applies. Their runs carry
  `by.automatic` (`update` or `new`) in `jobs show --json`.
- Each language has an update rule for translation sources, in runs and
  automatic updates: `publish` saves the update right away (drafts stay
  drafts); `draft` keeps a published page as visitors see it and holds the
  update until someone applies it (drafts are updated directly);
  `flag_only` lets no source update pages, they are only marked outdated.
  Parts you send yourself (`segments apply`) and edits by hand are saved
  right away, as `update_rule_text` in `status --json` ends by saying.
- `pending_update` (in `diff --json`) is an update a run prepared that waits to
  be applied: `sitechorus sync 41 --edition fr --apply-pending` or
  `--discard-pending`. `null` means none is waiting now, not that no source
  ever ran; `sitechorus jobs list --json` shows past runs.
- A part edited by hand is locked: no run and no agent overwrites it,
  except a run that translates again with `--include-edited`, which the
  person chose (section 6). When
  its original changes, it becomes a decision. `conflicts` counts only these
  decisions, so `conflicts: 0` means that no decision is open, not that
  nothing was edited by hand: `locked: true` in `segments get` marks every
  part edited by hand. `--only changed` lists only the changed parts, so
  only a `segments get` without it shows whether any part of the page was
  edited by hand.

Steps:

1. `sitechorus content list --edition fr --status outdated --json`.
2. `sitechorus diff 41 --edition fr --json` shows what changed in the original.
3. Update the translation yourself (section 5 with `--only changed`), or
   handle a waiting update as above. Send the document's
   `source_fingerprint` too: without it, what the original removed, moved
   or changed outside its texts is not carried over
   (`structure: "pending"`). `structure_changes` counts what was; changes
   outside the texts wait until every new text of the update is there.
4. A part edited by hand whose original changed is a decision:
   `sitechorus conflicts list 41 --edition fr --json`. When the person's own
   words already decide it ("I rewrote that paragraph; don't lose it" means
   keep), settle it that way after the dry run and tell them what was done.
   When their words decide nothing ("update every outdated page"), show them
   the original before and now, the hand-edited text and the dry run of the
   choice, ask whether to keep, write new text or take a fresh translation,
   and wait. Never judge yourself whether the hand edit still fits. The
   choice: `sitechorus conflicts resolve 41 --edition fr --part <key> --keep`
   (or `--text <text>`, or `--take`), dry run first. `--keep` and `--text`
   leave the part locked as edited by hand: no update replaces it, and the
   next change of that part needs a decision again. `--take` translates the
   part anew with a source (a paid one needs its estimate and
   `--confirm-estimate <id> --yes`); once the new text is applied, the lock
   is lifted. Only a source that translates the text itself can take a
   part: WordPress AI, DeepL or UnSpar, and only while it is ready; By hand
   and the coding agent cannot. Add `--source <id>` when a person or an
   agent wrote the translation last. The take's dry run says whether it can
   run, with which source and at what cost: run it before you say that this
   choice is not possible. When it shows that no source can take the
   part now, still name the choice and tell the person that a fresh
   translation is not possible now, and why (the dry run's reason, such as
   a source that is not ready). The answer, the dry run included, says where
   the translation then stands (`status`, `needs_update`, `conflicts`) and
   what happens next (`next_change`), and its `summary` says both in
   sentences: tell the person those sentences, not a conclusion of your
   own.
5. `sitechorus mark-up-to-date 41 --edition fr` records that the translation
   matches the original as it is now, without changing its text. Later changes
   of the original show as outdated again (`next_change`). Use it only for a
   translation the person says is fine. Run its dry run first. When
   `same_as_original.count` is above 0, parts still have the original's
   text: tell the person how many, quote a few from `parts`, ask whether to
   mark the translation as up to date anyway, and mark only after their
   answer. To translate those parts instead, use `segments get` and
   `segments apply` (section 5).

## 8. Languages and pages

- Add: `sitechorus editions create fr --language fr --locale fr_FR --name French --native-name Français --dry-run --json`,
  then without `--dry-run`. An ID is lowercase letters and digits with at
  least one letter, optionally joined by hyphens, at most 20 characters
  (`all`, `none` and `default` are reserved). New languages start hidden. Translate the content
  (sections 5 and 6), add the switcher with
  `sitechorus switcher place header --dry-run --json`, and check
  `sitechorus editions launch fr --dry-run --json`, whose `facts` and
  `summary` say what visitors will see, also of categories and tags without
  a version, and how search engines learn of it: `facts.indexnow` is true
  when SiteChorus also tells them through IndexNow, and `facts.x_default`
  when the language is the default version for search engines, each with
  its sentence. Launch only when the person says so: it makes the language
  visible to visitors and search engines, at its address, in the language
  links and the sitemap, and in the language switcher wherever the site
  shows one (`switcher_placed` in the launch facts). Even when they asked
  you to launch it, wait for their yes to the launch's dry run (section 4).
  It is not easy to undo: hiding gives visitors a 404 on the language's
  pages, takes it out of the switcher, the language links and the sitemap,
  and search engines drop its pages over time; the translations stay.
- `content show` gives each language's version its WordPress status in
  `members` (`post_status`: `publish`, `draft`, `pending`, `private` or
  `future`; null for terms). Call a version published only when its
  `post_status` is `publish`.
- What a language shows its visitors where a page, post, category or tag
  has no version in it is its content policy: `content_policy_text` in
  `status --json` and `editions list --json` says it in a sentence. Read it
  before you tell the person what visitors of a language see, also for a
  language that has been live for a long time.
- A live language is in the switcher only where the site shows one. The
  `sentences` of `sitechorus api get /switcher/placements --json` say which
  languages' pages show the switcher and through which header, template or
  menu; report from them before you tell the person that visitors can switch to a
  language. `found` lists the saved copies that hold the switcher, under the
  language that owns each copy, not the languages the switcher offers. A
  switcher the theme or a plugin prints from PHP is stored nowhere, so
  `found` never lists it: `seen` names the last page that showed it, and
  it counts as placed (the setup checklist says "On your site.").
- The language links for search engines (hreflang) join an author's
  archive with its versions in the other languages on its first page,
  where the author has posts of their own; date and search pages have
  none.
- IndexNow and x-default: `sitechorus settings get indexnow --json` says
  whether SiteChorus tells search engines about new and changed pages of
  live languages a few minutes after they change, what waits to be sent and
  the last request. Turn it on or off with
  `sitechorus settings set indexnow true --dry-run --json` (or `false`),
  dry run first. When the site asks search engines not to index it, or
  another plugin already tells them, the site's sentences say so: report
  them. `sitechorus settings set x_default de --dry-run --json` makes German
  the default version for search engines, also while German is hidden (it
  counts once German is live); `none` leaves x-default out, `--default`
  goes back to the main language.
- `sitechorus seo titles --edition de --json` lists the titles that more
  than one of a language's published pages and posts use, which search
  engines may take for duplicates, with each page's original:
  `originals_differ` is true when their originals' titles differ, so a
  translation lost a difference. It only reads.
- The SEO check: `sitechorus seo check --json` shows the site's last check
  of what search engines may get wrong about its languages, with its
  `sentence`, `counts` and `findings`. Each finding has a `severity`
  (`error`, a problem; `warning`, worth a look; `notice`, good to know), its
  language in `edition` (null for the whole site), up to 20 `items` by title
  and one `next_step`. `findings: null` means that the site has not checked
  yet, not that nothing is wrong. It only reads, and the site checks once a
  day by itself. Tell the person about every `error` first, then the
  `warning` findings. A `notice` is often on purpose, such as a language
  that is still hidden: name it without calling it a problem. Show the
  person a finding's `next_step` before you follow it, and ask before one
  that launches a language, changes a setting or starts a run, even when
  the person asked you to fix what the check found. After a repair,
  `sitechorus seo check-again --wait --json` checks now and shows the new
  result. It costs nothing and needs no question, but run its dry run
  first, as for every write. A check that stops before it is done exits 1
  with `cli_seo_check_failed`, the site's sentence and its next step.
- A next step with `wp_cli` and no `cli` ("On the server:" in the text) is a
  command for the server's command line, such as
  `wp sitechorus seo check --again` while WordPress's background tasks do
  not run: give it to the person, who runs it there or asks whoever can.
- Words in addresses: `bases` translates the fixed words of a language's
  addresses (category, tag and post type bases, the author, search and
  page words, and `front`, the fixed words at the start of the permalink
  structure, such as `thema` of `/thema/%postname%/`). Read them with
  `sitechorus settings get --json`, which also has the main language's
  words in `bases_main` and earlier words in `bases_previous`;
  `settings get bases --json` prints only `bases`. Set a front with
  `sitechorus settings set bases --edition de --front thema --dry-run --json`
  (`--front ""` removes it), other words with `--file`, which replaces the
  whole entry of each language the file names. Every address that uses a
  changed word moves, and the old addresses answer one 301, so wait for
  the person's yes to the dry run (section 4). The front has no effect
  when `bases_main.front` is empty: the permalink structure then starts
  with no fixed words. A page of that language whose slug equals the front
  keeps its address, but its child pages, its page 2 and its feed answer
  404.
- Image versions: an image with words in it (a logo, a featured image
  with a headline, an infographic) can have, per language other than the
  main one, another image from the media library that the language's
  pages show wherever the image appears (featured images, images in
  content, galleries, the logo, the site icon and `og:image`), with the
  image's own texts. So tell the person that the change is not limited to
  one post. No command says where an image is used: name no other page
  you have not read. For other images their texts are enough (section 6).
  `sitechorus media versions <id> --json` lists them,
  `sitechorus media set-version <id> --edition de --image <id> --dry-run --json`
  sets one and `sitechorus media remove-version <id> --edition de --dry-run --json`
  removes it. One level only: a version has no versions of its own, an
  image stands in for at most one image per language, and the main
  language always shows the image itself. Stored content, texts, the
  admin and REST see the image itself. SiteChorus cannot see words inside
  images: `sitechorus seo images --edition de --json` lists the images on
  a language's pages that have a version in another language but not in
  this one, and those without an alt text in it.
- Remove: `sitechorus editions delete fr --reassign-to de --dry-run --json`
  moves the language's pages and terms to German: they keep their text, status
  and slug and become German pages at German addresses. `moved`, `trashed`
  and `deleted_terms` name each item by `type` and `title`. `left_group: true`
  marks one whose translation group already has a German page; it leaves the
  group and stands alone, and `group_member` (`id`, `title`) names the
  German page that stays in the group. Each item of `moved` also says what
  it is afterwards: its `post_status`, its `role` in its group (null when
  it is in none) and the `original` it is now a translation of. A site
  part, such as a template part or a menu, that cannot keep its slug has
  the `new_slug` it gets (also in `assignments` of `translations link`).
  The `summary` ends with what visitors of the target language see. Report
  from these. `--delete-content` instead moves every
  post of the language to the trash and deletes all its terms, not only
  duplicates: offer or use it only when the person asked to remove the
  language's content, and use `--reassign-to` to keep it. Show the person
  the dry run of the exact command you will run, and wait for their yes to
  it even when they asked you to remove the language (section 4); then run
  only that command, adding `--confirm`. The real delete answers its own
  `summary` of what was done: report from it, not from the dry run. It also
  names what goes with the language, such as its notes for translators,
  its texts on images and its place as the default version for search
  engines.
- Link a page someone translated by hand to its original:
  `sitechorus translations link post 12 34:de --dry-run --json` (34 is the
  German page; `:de` moves it to German first). Its `summary` says what
  stays the same, that the language switcher and the language links for
  search engines now lead between the linked pages where they are
  published, and that the page is Not checked yet, so a change of the
  original does not mark it as outdated until someone marks it; then the
  person decides whether it is up to date (section 7, step 5).
- Markets: a language for readers in one country, such as German (Austria)
  (`de-at`) with German as its fallback, has market details: `market` in
  `sitechorus editions show de-at --json` (`country`, `currency`, `units`
  and `data`, extra details that themes and plugins read). Sources are told
  that its readers live in that country.
  `sitechorus editions market set de-at --country AT --currency EUR --units metric --dry-run --json`
  changes only what it names: `--data <key>=<text>` (or `<key>:=<JSON value>`
  for a number or true or false) sets an extra detail and
  `--remove-data <key>` removes one. `sitechorus editions market clear de-at --dry-run --json`
  removes them all; the site refuses it while the language shows market
  pages. Wait for the person's yes to its dry run (section 4). Both need
  `manage`.
- Market pages: with the content policy `market_pages`
  (`sitechorus editions update de-at --content-policy market_pages --dry-run --json`,
  a change that waits for the person's yes), the language shows the chosen
  kinds of its fallback's pages (`settings get market_page_post_types`) at
  its own address, with its own details, where it has no version of its
  own. `sitechorus content list --edition de-at --status market_page --json`
  lists them, each with its address there in `url`, and coverage counts them
  in `market_pages`. `sitechorus market-pages leave-out 41 --edition de-at --dry-run --json`
  leaves an original out of the language, whose address there then leads to
  the page's own address; `--undo` shows it again. In `content show`, a
  language that does not show a page has `left_untranslated_by: "market"`
  and its `market_reason` (`type`, `left_out`, `address` with `taken_by`,
  the page that has the address, or `empty`).
- Adapted versions are the person's: versions written for a language's
  readers, which no run and no automatic update writes. A run leaves them
  out and says so. `sitechorus translations add 12 --edition de-at --role adaptation --dry-run --json`
  makes one as a draft, and `sitechorus set-role 98 adaptation --dry-run --json`
  turns a translation into one (`translation` turns it back). Change one only
  when the person asks: to write its own text, fetch every part with
  `segments get <id> --edition <id>`, without `--only`, and send yours with
  `segments apply`; after its original changed, `--only changed` gives the
  changed parts.
- `sitechorus set-role 120 market_only --dry-run --json` keeps a page
  without versions only in its own language, such as a legal page for
  Austria: no language gets a version or a market page of it, and runs with
  `--status` or `--all` leave it out. `none` takes it back. Naming it in a
  run, copying it or linking it ends this, so do that only when the person
  asks.
- Equivalents: `sitechorus equivalents set 41 de-at=123 --dry-run --json`
  names a post that stands for a page in a language without being its
  version, such as an Austrian imprint for the German one; `de-at=none`
  removes it, and languages you do not name keep theirs. The language
  switcher leads to an equivalent only where the page has neither a version
  nor a market page in that language; the language links for search engines
  never name it. `content show` lists a post's `equivalents`.
- The export: `sitechorus export --out sitechorus-export.json --json` writes
  what SiteChorus knows about the site's content (its languages, which pages
  are translations of each other and where they came from, the choices made,
  translated texts and settings) to one JSON file, replacing one of that
  name, and answers `{"file", "bytes"}`. It needs `manage`. Keys, tokens and
  anything about people are never in it, but it names pages that are not
  published: keep it outside a website's folder. The file can be large:
  search it there, such as with `jq`, instead of printing it.

## 9. Theme, plugin and site texts

- `sitechorus strings list --edition de --json` lists the texts of the active
  theme and plugins that the last scan found. Before the first scan, and
  while a scan runs, its `next_step` says so.
- Its filters: `--edition` with `--status untranslated|translated|all`,
  `--domain` (the theme or plugin), `--search` (the text contains) and
  `--context` (words in the text's gettext `context`, without regard to
  case), such as `sitechorus strings list --edition de --context button --json`
  for the button texts. Use them instead of `--all` with a filter of your
  own.
- Scan (it needs `manage`): `sitechorus strings scan --wait --dry-run --json`,
  then without `--dry-run`. The real call waits until the scan is done and
  prints the scan's status; the dry run does not wait.
- `shown_to_visitors`: whether visitors see the text on the site's pages, as
  the last scan decided. It is false for theme.json labels (palette,
  gradient, font size and style variation names), pattern titles and
  descriptions, and the text of patterns no template or template part uses;
  those show only in the editors.
- Pick the texts the person means from `strings list` alone, and never look
  for theme files elsewhere on the machine. Before you write anything, run
  the dry run of each `strings set` you would make, show the person the
  texts and what each would say, and ask with one question a yes can answer
  (section 4).
- `sitechorus strings set 101 --edition de --text "Weiterlesen" --dry-run --json`,
  then, after the person's yes, without `--dry-run`. The real call's
  `summary` says whether visitors see the text yet: report that, not a
  conclusion of your own. A text whose `forms`
  is above 1 has plural forms (`plural` is its plural original): give one
  `--plural` per form instead of `--text`, in the language's order, such as
  `sitechorus strings set 105 --edition de --plural "%s Kommentar" --plural "%s Kommentare" --dry-run --json`.
- Site texts, such as the site title and the tagline:
  `sitechorus site-texts get --json` lists them with their text in each
  language, and `sitechorus site-texts set de --set blogname="Gartennotizen" --dry-run --json`
  sets them.
- Menus: `sitechorus menus list --json` lists the classic menus, each main
  menu with its version in every other language (`versions`), each version
  with its language (`edition`) and main menu (`of`). A version's
  `untranslated` lists its texts that are still the same as in the main
  menu: labels (`title`), descriptions (`description`) and title attributes
  (`attr_title`), each with its `item`. A text that is the same in both
  languages, such as "FAQ", stays listed. Making a version
  (`sitechorus menus translate 5 --edition de --dry-run --json` first) lists
  them in `items.untranslated` (on the dry run with the main menu's item
  IDs), and its `next_step` says so. Show the person the texts, then set
  them with `sitechorus menus texts set 5 --edition de --set 812.title="Notfallkarte erstellen" --dry-run --json`
  and, after their yes, without `--dry-run`. A field you leave out stays as
  it is, and an empty `title` makes the item of a page show the page's
  title.

## 10. Words the site uses

From the site's guide:

- **Original**: the page, post or term a translation was made from, usually
  in the main language. An original and its translations are linked in a
  translation group. In a group, the language switcher leads from each
  member to the others where they are published and their language is
  live, and the language links for search engines (hreflang) do the same
  for the pages they may index.
- **Baseline** (`baseline` in `diff --json`): SiteChorus's record of the last
  time the translation was brought in line with its original: when it was
  made from it, updated, or marked as up to date. Its `source` says what
  wrote that record (`manual`, `agent` for parts sent through
  `segments apply`, or a run's source such as `wordpress-ai`), not who made
  the translation: that is `origin` in `content show` (`human`, `agent`,
  `machine:<source>` or `imported`).
- **`baseline: null`** means that SiteChorus has no such record. Then
  `change_set` is empty and `diff` is null because there is nothing to
  compare against, not because the texts match.
- **Not checked yet** (`unknown_baseline`): a version exists, but SiteChorus
  has no record of which version of the original it matches, for example
  after linking pages written before. Until someone marks it, a change of
  the original does not mark it as outdated. Runs leave it out, also runs that
  translate again. Check it side by side, then mark it as up to date: it
  then counts as up to date, and later runs update it when the original
  changes. Marking does not put it into a run that left it out. Sending
  its parts starts the tracking too. Only pages and posts are ever Not
  checked yet: a category or tag that has its translation is up to date.
- **What the counts count**: coverage and `status` count the published
  originals of the types `counted` names, in separate rows for pages and
  posts and for categories and tags (`posts` and `terms` in `status --json`).
  Site parts (templates, template parts, synced patterns and menus) and
  unpublished originals are left out; `content list` shows them, so its
  counts can be larger. Adding a language's rows together loses the split.
  An estimate counts what its selection takes, not what coverage counts:
  `translate --all` also takes site parts and unpublished originals, and a
  filter such as `--status missing` leaves both out.
  `estimate.outside_coverage` says how many it includes and how many of its
  words they hold (its `sentence` is null when it includes none of them and
  fills no image texts). Both count words the same way, so for the same
  items an estimate's `words` and coverage's `words_to_translate` match.
  Coverage also counts per language the images that need texts (`media`: the
  `images` its content shows, and `missing`, those without a text the main
  language has), in a list of its own and without their words; an estimate
  names the images whose texts it fills in `outside_coverage.images`, with
  their words in `outside_coverage.words`.
- **Scopes**: `read` reads everything SiteChorus shows and changes nothing.
  `write` changes translations without a translation source (parts, copies,
  links, marks, decisions with `keep` or `text`, theme and plugin texts) and
  never spends money. `translate` starts, estimates, cancels and retries
  runs with any source, still bound by an estimate the person approved and
  by the monthly cap, and starts a new SEO check. `manage` covers languages
  and their market details, settings, translation sources, the strings
  scan, the switcher's placement, imports, the export and tokens. A login
  never does more than the person's WordPress role allows.
- **Costs and caps**: WordPress AI sends the texts to the AI provider set up
  in WordPress, with the site's own key, and the provider bills that account
  at its own prices, outside SiteChorus, so there is no price: `cost` is
  null. Give the words, say that their provider bills them, and never
  estimate a price. DeepL counts the characters it is sent against the
  site's DeepL plan, and `cost` is null too: give the characters and what is
  left on the plan, never a price. UnSpar states its cost in credits. In
  `sources list`, `usage.cap` is the monthly cap a person set, in the
  source's unit (characters for DeepL); `null` means no cap is set.
- **Activity and old change records**: `sitechorus activity --json` lists
  who changed what. `sitechorus settings set keep_activity 2_years --dry-run --json`
  sets how long the site keeps it (`90_days`, `1_year`, `2_years` or
  `forever`), and `keep_old_change_records` (`3_months`, `1_year` or
  `forever`) how long it keeps older copies of originals, which show what
  changed since a translation; the current copy always stays. A shorter
  time deletes what is older, once a day: say so before the real call. A
  person's data is exported and erased only in WordPress (Tools → Export
  Personal Data and Erase Personal Data). Afterwards `activity` shows their
  entries without naming a person.

## 11. What not to do

- No direct edits of posts or the database, and no WordPress REST writes of
  SiteChorus data. Use `sitechorus`.
- Do not launch, hide, delete or unlink a language or translation without the
  person asking for it, and do not switch to another plan than the one they
  approved without a new dry run and a new yes.
- Do not start a paid run, or a take with a paid source, without an estimate
  the person approved.
- Tokens for CI or scripts: `sitechorus auth token create --name CI --scopes read --dry-run --json`
  answers a `summary` you can show the person (the site has no dry run for
  tokens, so it is not asked); then the real call. The new token is shown
  once: give it to the person in your reply with the advice to store it as
  a CI secret, and never write it to a file or a log. Show that it works
  through `SITECHORUS_TOKEN` without putting it on a later command line:
  make the real call and the check in one shell command, which reads the
  token from the answer with `jq`:

  ```
  created=$(sitechorus auth token create --name CI --scopes read --json) && printf '%s\n' "$created" &&
    SITECHORUS_SITE_URL=<address> SITECHORUS_TOKEN="$(printf '%s' "$created" | jq -r .token)" sitechorus status --json
  ```

  `login.credential_source: "environment"` in the second answer shows that
  the token works. `sitechorus auth token list --json` lists the tokens and
  `sitechorus auth token revoke <id> --dry-run --json` revokes one.
- Never print or store a token other than handing over a new one as above.

## 12. Reference

Exit codes: 0 success (also dry runs and nothing to do), 1 bad request,
refusal, missing confirmation or a `--jq` filter that does not fit, 2 site or
network problem (try once more, but after `cli_estimate_timeout` ask for a
smaller selection instead), 3 not logged in, 4 missing permission, 5 not
found (with code `cli_feature_unavailable`, the site's SiteChorus is too old
for the command), 6 rate limited (wait, then try once more).

JSON shapes, trimmed:

```
status:        { "cli": {"version"}, "site": {"name", "url", "plugin_version", "guide"},
                 "login": {"user", "scopes", "profile", "credential_source"}, "coverage_available": true,
                 "coverage_counted": {"post_types", "taxonomies", "sentence"} | null,
                 "editions": [ {"id", "name", "state", "main", "url", "update_rule", "update_rule_text",
                   "content_policy", "content_policy_text",
                   "auto_translate_new": {"on", "source", "by", "since", "sentence"} | null, "images_missing",
                   "coverage": {…counts of both kinds added up…, "posts": {…row…} | null,
                     "terms": {…row…} | null} | null} ],
                 "attention": [ {"kind", "sentence", "object", "edition", "action": {"label", "url", "api"},
                   "secondary"} ] | null }
editions list: { "items": [ {"id", "name", "native_name", "locale", "state": "live|hidden", "main",
                 "address": {"mode", "prefix", "domain"}, "update_rule", "update_rule_text",
                 "content_policy", "content_policy_text", "auto_translate_new",
                 "translator_lines": [ "…" ]} ], "next_cursor" }
editions show: { …as in editions list…, "fallback_edition", "market": {"country", "currency" | null,
                   "units": "metric|imperial", "data": {"<key>": "<text>" | number | true | false}} | null }
editions delete: { "edition", "reassign_to", "delete_content", "moved": [ {"kind", "id", "type", "title",
                 "left_group", "group_member": {"id", "title"} | null, "post_status", "role",
                 "original": {"id", "title"} | null, "new_slug" (only when the slug changes)} ], "trashed": […], "deleted_terms": […],
                 "summary": ["Deleted the language French.", …] (dry run and real call) }
coverage:      { "by": "edition", "items": [ {"edition", "kind": "post|term", "type": null, "total",
                 "up_to_date", "outdated", "missing", "draft", "unknown_baseline", "left_untranslated",
                 "conflicts", "words_to_translate"} ], "counted": {"post_types", "taxonomies", "sentence"} }
content list:  { "items": [ {"kind", "id", "type", "title", "edition", "post_status", "role", "modified_at",
                 "translations": { "fr": {"id", "status"} } } ], "next_cursor": "…" | null }
content show:  { "kind", "id", "type", "title", "edition", "status", "post_status", "role", "origin", "group",
                 "members": { "de": {"id", "title", "post_status", "role", "status", "origin", "conflicts",
                   "view", "url", "left_untranslated_by": "item|type|market|market_only" | null,
                   "market_reason": "type|left_out|address|empty" | null,
                   "taken_by": {"kind", "id", "edition", "title"} | null} },
                 "equivalents": { "de-at": {"id", "title", "status", "url"} } }
diff:          { "edition", "status", "needs_update", "baseline": {"created_at", "source", "by"} | null,
                 "change_set": {"changed": [ {"key", "kind", "before", "after"} ], "added", "removed", "moved",
                   "markup": [ {"change", "what"} ]}, "conflicts": [ {"key", "reason"} ],
                 "pending_update": {"parts", "texts"} | null, "diff" }
segments get:  { "format": "sitechorus.segments.v1", "batch_id", "source_fingerprint",
                 "target_edition", "object": {"kind", "id", "title", "url"},
                 "segments": [ {"key", "hash", "text", "kind", "locked", "status",
                   "existing_translation", "context": {…}} ],
                 "structure": {"removed": [ key ], "moved": [ key ], "markup": [ {"change", "what"} ]}, "glossary": […],
                 "notes": {"form_of_address", "form_of_address_text", "instructions", "lines": [ "…" ]} }
                 several originals or languages: { "documents": [ …one document each… ] }
segments apply: { "source_id", "edition", "applied": ["title", …], "skipped": [ {"key", "text"} ],
                 "rejected": [ {"key", "code", "message", "next_step"} ],
                 "structure": "applied|pending|stale|none", "structure_changes": {"removed", "moved", "markup"},
                 "status", "next_step" | null,
                 "summary": ["Applied 12 parts.", …] (dry run and real call), "translation" }
                 several: { "results": [ {"source_id", "edition", …} ] }
strings list:  { "edition", "counts": {"untranslated", "translated", "all"}, "files": {…}, "next_step" | null,
                 "items": [ {"id", "domain", "context", "text", "plural", "forms", "source": {"kind", "name"},
                   "shown_to_visitors", "status", "translation": {"text"} | {"plural"} | null} ], "next_cursor" }
menus list:    { "menus": [ {"id", "name", "items", "locations", "edition", "of", "versions": {"de": 7} | null,
                   "untranslated": [ {"item", "field": "title|description|attr_title", "text"} ] | null} ] }
auth token create --dry-run: { "dry_run", "method", "path", "body", "summary" }
strings scan --wait: { "status": "done", "sentence", "progress": {"done", "total"}, "found",
                 "started_at", "finished_at" }   without --wait, and its dry run:
                 { "action", "changed", "scan": {…}, "summary" (dry run only) }
conflicts resolve: { "key", "resolution", "part_state", "locked", "next_change",
                 "status", "needs_update", "conflicts": [ {"key", "reason"} ] (where the translation then
                 stands, also on the dry run), "summary": […] }
mark-up-to-date:   { "recorded": {"source_fingerprint", "original_modified_at"}, "next_change",
                 "same_as_original": {"count", "parts": [ {"key", "text"} ] (up to 20)}, "summary" }
seo titles:    { "edition", "titles", "pages", "sentence", "items": [ {"title", "originals_differ",
                   "pages": [ {"id", "type", "title", "url", "original": {"id", "title"} | null} ]} ], "next_cursor" }
seo check:     { "status": "never|queued|running|done|failed", "checked_at", "started_at",
                 "progress": {"done", "total"} | null, "sentence", "counts": {"error", "warning", "notice"},
                 "findings": [ {"code", "severity": "error|warning|notice", "source", "edition" | null,
                   "message", "count", "items": [ {"kind", "id", "type", "title", "url"} ] (up to 20),
                   "next_step"} ] | null (before the first check), "next_step" | null }
next_step:     { "text", "cli", "wp_cli" (a command for the server), "api": {"method", "path"}, "docs",
                 "link": {"label", "url"} }, each but "text" only when there is one
translate:     { "dry_run": true, "job": null, "estimate": {…as in jobs show, with "items": {"total", …}…} }
                 with --dry-run; a start answers the new run in "job", and with --wait the finished run
                 nothing to do, as a dry run and for real: { "dry_run", "changed": false, "job": null,
                 "note": "Nothing matches the selection, so no run was started.",
                 "estimate": {…, "items": {"total": 0, …}, "unpublished_left_out"}, "summary": [ …the note… ] }
                 the same for jobs retry; for sync --update the note says why, such as "Already up to date."
                 An estimate whose "note" is set (its one item is left out) has nothing to do either.
jobs show:     { "id", "status": "queued|running|done|failed|cancelled|estimated", "title", "summary",
                 "operation": "run|take|again", "by": {…, "automatic": "update|new" | null},
                 "paused": {"since", "next_try_at", "reason", "source", "sentence"} | null (still running),
                 "progress": {"done", "total", "failed"}, "cost_sentence", "expires_at",
                 "estimate": {"id", "title", "sentence", "words", "cost", "unit", "paid",
                   "characters" | null, "allowance": {"used", "limit", "left", "unit", "checked_at"} | null,
                   "operation": "run|take|again", "include_edited", "edited_by_hand", "existing",
                   "media", "media_items", "note" | null, "adapted_left_out",
                   "reused": {"parts", "words", "since", "sentence"} | null,
                   "left_out": [ {"object", "title", "edition", "status", "note"} ], "left_out_more",
                   "outside_coverage": {"site_parts", "unpublished", "images", "words", "sentence" | null} | null},
                 "items": [ {"id", "object": {"kind": "post|term|media", "id"}, "title", "edition", "status",
                   "error": {"code", "message", "details", "next_step"} | null} ] }
sources set:   { "changed", "source": {"id", "label", "ready", "reason", "next_step", "unit",
                   "usage": {"month", "spent", "reserved", "cap", "remaining"},
                   "key": {"saved", "ends_with", "plan", "state", "saved_at"} (DeepL),
                   "plan_usage": {"used", "limit", "left", "unit", "checked_at"} | null (DeepL)} }
settings get:  { …every setting…, "translation_notes": {"de": {"form_of_address", "instructions", "readers",
                   "measurements", "local_facts"}}, "bases": {"de": {…, "front"}},
                 "bases_main": {…, "front": []}, "bases_previous", "bases_active", "x_default": "de" | "none" | null,
                 "indexnow": {"enabled", "key_url", "other_sender", "pending": {"pages", "launches"}, "last",
                   "sentence"},
                 "market_page_post_types", "market_page_taxonomies", "keep_activity", "keep_old_change_records" }
export --out:  { "file", "bytes" }
```

Every command's options: `sitechorus <command> --help`. `sitechorus mcp serve`
offers the most used commands as 21 tools; section 1 says when to use them
or the abilities instead.
