# Quickstart

This is a first session with sitechorus: install it, log in to a site, add
a language, see what still needs translating, and link a post with its
translation. You need a WordPress site with SiteChorus active and a
WordPress account there that may manage SiteChorus.

In SiteChorus and in sitechorus, a language version of the site is called an
edition. The main edition is the site's original language.

## Install

On Linux and macOS:

```sh
curl -fsSL https://www.sitechorus.com/cli/install.sh | sh
sitechorus version
```

When the script says that `~/.local/bin` is not on your `PATH`, run the
`export` line it prints first. The [README](../README.md#install) covers
Windows, older versions, removing sitechorus, and building it from source,
which is the way while the releases page lists no version yet.

## Log in

```console
$ sitechorus login example.com --scope read,write,translate,manage
Approve this login in your browser:
  https://example.com/wp-admin/admin.php?page=sitechorus-connect&user_code=WDJB-MJHT
  Code: WDJB-MJHT
The code works until 10:42, about 10 minutes.
Logged in to Example Site (https://example.com) as Vincent. Scopes: read, write, translate, manage.
```

sitechorus opens the approval page in your browser, with the code filled in.
Log in to WordPress if you need to, check that the code matches, and approve.
sitechorus never sees your password. Add `--no-browser` when the browser is on
another computer; then open the address yourself.

A login asks for reading, writing and translating. This quickstart also adds
a language, which needs the `manage` permission, so it names all four scopes
with `--scope`. Without `--scope`, the login leaves `manage` out. Check the
login with:

```console
$ sitechorus whoami
```

[auth.md](auth.md) explains logins, several sites and tokens for CI.

## Add a language

See the editions the site has now. A single-language English site has one:

```console
$ sitechorus editions list
ID  LANGUAGE  NAME     STATE  MAIN  ORDER
en  en        English  live   *     0
```

Add German. Try it with `--dry-run` first: the site reports what it would
do and changes nothing.

```console
$ sitechorus editions create de --language de --locale de_DE --name German --dry-run
Would create German (de) at /de/. It would be hidden until you launch it.
Nothing was changed.
$ sitechorus editions create de --language de --locale de_DE --name German
Created German (de). It is hidden until you launch it.
```

A new language starts hidden, so visitors do not see it half done. Launch it
when you are ready:

```console
$ sitechorus editions launch de
German (de) is now live.
```

`--prefix` or `--domain` give the language another address than `/de/`, and
`sitechorus editions update` changes it later.

## See what is missing

`sitechorus content list --edition de` lists the content whose own language
is German. Right after adding German there is none:

```console
$ sitechorus content list --edition de
No content matches.
```

`--edition de --status missing` answers a different question. Here
`--edition` names the target language: the list shows the originals (and
content that is not linked yet) that have no German translation yet.
`--kind post` leaves out categories and tags:

```console
$ sitechorus content list --edition de --status missing --kind post
ID  KIND  TYPE  TITLE                                        EDITION  STATUS
3   post  page  Privacy Policy                               en       missing
4   post  post  Rye bread with a slow starter                en       missing
5   post  post  Plum cake for a rainy Sunday                 en       missing
6   post  post  Planting garlic in October                   en       missing
7   post  post  Three quiet days on the island of Ellenholm  en       missing
8   post  post  A notebook for the allotment                 en       missing
9   post  page  About the journal                            en       missing
10  post  page  Contact                                      en       missing
```

Long lists come in pages of 50; add `--all` for everything.

## Link two posts

Say you already wrote the German version of post 4 in WordPress, as post 13.
WordPress still files it under English. Link the two, and move post 13 to
German on the way with `13:de`:

```console
$ sitechorus translations link post 4 13:de --dry-run
Would link 2 posts: 4 (en, original), 13 (de).
Would move post 13 from en to de first.
Nothing was changed.
$ sitechorus translations link post 4 13:de
Linked 2 posts: 4 (en, original), 13 (de).
Moved post 13 from en to de.
$ sitechorus content show 13
Post 13: Roggenbrot mit langsamem Sauerteig
Type: post
Edition: de
Role: translation
Group: 01M6VR2EGKJK9NWM318RP0MDH2
Origin: human
Status: unknown_baseline

EDITION  ID  ROLE         STATUS
en       4   original     -
de       13  translation  unknown_baseline
```

Post 4 no longer shows up as missing in German. The same works for
categories and tags with `sitechorus translations link term`.

To undo a link, `sitechorus translations unlink post 13` shows what would
happen and asks before it changes anything. Post 13 stays German.

## Translate a page yourself

You, or a coding agent, can be the translator. No paid service, key or
account is needed. Start with where the site stands:

```console
$ sitechorus status
Example Site (https://example.com) · SiteChorus 0.1.0 · logged in as Vincent (read, write, translate, manage)
LANGUAGE   STATE  ADDRESS  KIND                 UP TO DATE  OUTDATED  MISSING  DRAFT  NOT CHECKED YET  WORDS TO TRANSLATE
en (main)  live   /                                      -         -        -      -                -                   -
de         live   /de/     pages and posts               -         -        7      -                1               3,100
                           categories and tags           -         -        3      -                -                   6
Counts published posts and pages, and categories and tags, in rows of their own. Site parts such as templates and menus, and unpublished originals, are not counted. The content list shows them.
```

Fetch the parts of post 5 that German needs. Each part has a key, a hash
and its text; inline markup such as a link is a numbered marker like
`<1>…</1>` or `<2/>`:

```console
$ sitechorus segments get 5 --edition de --json > todo.json
```

Translate each `text` in the file, keep every marker exactly once, and save
it as `done.json`. Then send it back. sitechorus checks the whole file
first and sends nothing when a part is wrong:

```console
$ sitechorus segments apply 5 --edition de --file done.json --status publish
Created a published German translation of "Plum cake for a rainy Sunday".
Applied 12 parts.
Status: up to date.
```

The site says in its own words what it did, and the last line is the
translation's status.

When someone edits the original later, the translation becomes outdated.
`sitechorus diff 5 --edition de` shows what changed, and the same two steps
with `--only changed` bring it up to date again. When only something
outside the texts changed, such as an image or a link's address, there is
nothing to translate: `sitechorus sync 5 --edition de --update` carries it
over, at no cost. A part someone edited by hand in German is never
overwritten: `sitechorus conflicts list` shows it, and
`sitechorus conflicts resolve` settles it.

`sitechorus translations add 5 --edition de` instead copies the post into
German as a draft, for translating in WordPress.

## Translate with a source

Not every page needs a person or an agent. A source translates in the
background: `manual` copies pages as drafts to translate by hand, and
WordPress AI translates with the site's own AI key. `sitechorus sources
list` shows the site's sources, whether they are ready, and whether they
cost money:

```console
$ sitechorus sources list
ID            LABEL         READY              COSTS MONEY  USED THIS MONTH  RESERVED      CAP  AUTOMATIC UPDATES  IMAGE TEXTS
manual        By hand       yes                no                         -             -    -  off                no
agent         Coding agent  yes                no                         -             -    -  off                no
wordpress-ai  WordPress AI  yes                yes                  0 words       0 words    -  off                yes
deepl         DeepL         no: no key saved   yes             0 characters  0 characters    -  off                yes
unspar        UnSpar        no: not connected  yes                0 credits     0 credits    -  off                yes
```

`sitechorus sources set wordpress-ai --cap 50000` sets a monthly cap in
words; a run that would pass it does not start. `sitechorus sources test
wordpress-ai` checks the source with a real, tiny call to the provider.

DeepL translates with your own DeepL key and counts characters against your
DeepL plan. Pass the key on standard input, never on the command line; its
estimates and its cap are in characters:

```console
$ sitechorus sources set deepl --secret api_key < deepl-key.txt
Saved the DeepL key ending in 3f9a.
$ sitechorus sources show deepl
```

`sitechorus sources show deepl` says how many characters are left on your
plan.

### Estimates and confirmation

sitechorus never spends money by surprise. Every run first gets an
estimate. Look at it with `--dry-run`:

```console
$ sitechorus translate --edition fr --status missing --source wordpress-ai --dry-run
48 pages into French with WordPress AI (your own AI key). 31,200 words, 1,410 parts.
Estimate 01JD5A3C9X0000000000000000 is valid for one hour.
Nothing was changed. To start exactly this run:
  sitechorus translate --edition fr --status missing --source wordpress-ai --confirm-estimate 01JD5A3C9X0000000000000000 --yes
```

The dry run queues no work and changes no content. With a paid source the
site keeps the estimate for one hour, so it can be confirmed.

- Without `--confirm-estimate`, the command makes a fresh estimate. A free
  source starts at once, and so does an update none of whose texts changed,
  which costs nothing. A paid source asks first on a terminal
  (`Translate 48 pages (31,200 words)?`, for DeepL with the characters
  too), or needs `--yes`. Under `--no-prompt`, `--json` or without a
  terminal it stops with exit 1 and starts nothing.
- `--confirm-estimate <id> --yes` starts exactly the estimate you looked
  at, and never makes a new one. If the pages changed or the estimate
  expired, the site refuses and says what to do; nothing starts.
- Add `--idempotency-key <key>` to a confirmed start, and repeating the
  same command reports the run that already started instead of starting a
  second one. That makes a retry after a network error safe.

When there is nothing to translate, no run starts and nobody is asked. The
command says why and exits 0, also with `--wait`, so a script that runs
every night can rely on the exit code:

```console
$ sitechorus translate --edition fr --status missing --source wordpress-ai --yes --wait
Nothing to translate: no published page, post, category or tag is missing in French.
No run was started.
```

The same goes for `sitechorus sync 41 --edition fr --update` when the
translation is up to date, and for `sitechorus jobs retry <id>` when the
failed items need nothing more.

Select pages with post IDs (`sitechorus translate 41 42 --edition fr …`),
with `--status missing`, `outdated` or `draft` for one language, or with
`--all`. The same estimate and confirmation apply to translating one page
(`sitechorus translations add 41 --edition fr --source wordpress-ai`),
updating one translation now (`sitechorus sync 41 --edition fr --update`)
and taking a fresh translation of a part edited by hand
(`sitechorus conflicts resolve 41 --edition fr --part blocks/3/p --take`).

### Follow a run

A start returns at once with the run's ID. Follow it to the end:

```console
$ sitechorus jobs wait 01JD5A3C9X0000000000000000
Translating 48 pages into French… 48 of 48 done
Done: 46 pages translated, 2 failed.
  post 23 "Rye bread" into French: The translation did not keep the link markers in 1 part.
  post 31 "Sourdough starter" into French: The translation did not keep the link markers in 1 part.
Error: Run 01JD5A3C9X0000000000000000 ended with 2 failed items.
Next: Start a new run for exactly the failed items.
Run: sitechorus jobs retry 01JD5A3C9X0000000000000000
```

Or add `--wait` to the start. `jobs wait` exits 0 when the run is done
without failed items, and 1 when items failed, the run was stopped, or
the `--timeout` (default 30 minutes) passed, so a script can run
`sitechorus translate … --yes --wait` and trust its exit code. Ctrl-C
stops only the waiting; the run goes on. `--progress` writes one JSON
event per change on stderr for programs.

`sitechorus jobs list` and `sitechorus jobs show <id>` show runs and their
items, `sitechorus jobs cancel <id>` stops the items that have not started,
and `sitechorus jobs retry <id>` starts a new run for exactly the failed
items, with the same estimate and confirmation.

## Settings, the glossary and strings

`sitechorus settings get` shows the settings in plain words: which content
types, taxonomies and custom fields are translated, the glossary, and the
translation notes per language.

```console
$ sitechorus settings set translatable_post_types post,page,product
Translated content types are now post, page and product (was post and page).
$ sitechorus settings set translatable_post_types --default
```

`--default` goes back to every public type, and `--empty` translates none.

The glossary lists terms that are always translated the same way. Every
source gets it, and so does an agent that fetches parts with `segments
get`. Keep it in a file, change it there, and send it back. A change
replaces the whole glossary, so look at the dry run first:

```console
$ sitechorus settings get glossary --json > glossary.json
$ sitechorus settings set glossary --file glossary.json --dry-run
Replace the glossary: 12 terms (was 9).
Nothing was changed.
$ sitechorus settings set glossary --file glossary.json
```

Each entry is `{"term": "raised bed", "translations": {"de": "Hochbeet"},
"note": "Garden term."}`. The translation notes work the same way with
`translation_notes`: per language ID a `form_of_address` (`default`,
`formal` or `informal`) and `instructions`. When the site refuses a file,
it names each problem with its place, such as `glossary[2].term`.
`sitechorus activity` shows the changes afterwards.

Strings are the texts of your theme and plugins, such as a "Read more"
button. `sitechorus strings list --edition de --status untranslated` lists
the ones without a German text, and `sitechorus strings set <id> --edition
de --text Weiterlesen` stores yours. The site title and tagline are site
texts: `sitechorus site-texts set de --set blogname='Mein Garten'`.

## Search engines and the export

```console
$ sitechorus seo check
Checked today at 09:14: 2 problems, 3 to look at.
$ sitechorus seo check-again --wait
$ sitechorus export --out sitechorus-export.json
```

`sitechorus seo check` shows what search engines may get wrong about your
languages, each finding with its next step. Your site checks once a day;
`sitechorus seo check-again --wait` checks now, such as after a repair.
`sitechorus export` writes what SiteChorus knows about your site's content
as one JSON document, without keys, tokens or anything about people; it
needs a login with `manage`. The document names pages that are not
published, so keep it outside a folder that visitors can reach.

A language for readers in one country, such as German for Austria, can
have market details and show pages of the language it falls back to at its
own address: `sitechorus editions market set de-at --country AT
--currency EUR` and `sitechorus editions update de-at --content-policy
market_pages`. [Coding agents](agents.md) describes it step by step.

## Next steps

- Add `--json` to any command for output that scripts and coding agents can
  read. [AGENTS.md](../AGENTS.md) explains how an agent works with sitechorus.
- Exit codes: 0 done, 1 a problem with the command, 2 a problem on the site
  or the network, 3 log in first, 4 not allowed, 5 not found, 6 slow down.
- The [command reference](reference/index.md) lists every command and flag.
