# sitechorus settings set

Change one setting

Change one setting. Each call sends exactly that one field.

- delete_data_on_uninstall: true or false.
- translatable_post_types, translatable_taxonomies: names separated by commas, such as post,page,product. --empty translates none; --default goes back to every public type.
- market_page_post_types, market_page_taxonomies: the kinds of pages, and the taxonomies whose archives, a language that shows market pages shows from its fallback language, such as page,post or category. Only translated, public types. --empty (or --default) chooses none, so no page is a market page.
- translatable_meta_keys: custom field names separated by commas, such as subtitle,teaser. --empty for none.
- glossary: the list of terms in a JSON file, --file glossary.json, or --empty. A change replaces the whole glossary.
- translation_notes: the notes by language ID in a JSON file, --file notes.json, or --empty. A change replaces all notes. To change one language's reader choices and keep everything else, name the language with --edition and the choices: --readers (where the readers live: a country or region such as Austria, everywhere, or default for what the language's tag gives), --measurements (original_first keeps the original's values and adds the readers' units in brackets, readers_first gives the readers' units first, as_written keeps them as written) and --local-facts (explain says which country a fact holds in, with a short hint; keep keeps it as the original states it).
- bases: the words of a language's addresses. --edition with --front sets the fixed words at the start of its post addresses and keeps its other words; --front "" removes them. --file sets the other words (category, tag and post type bases, the author, search and page words) and replaces the whole entry of each language the file names, such as {"de": {"front": "artikel", "search": "suche"}}.
- x_default: the language whose version search engines get as the default version of a page (x-default): a language ID, such as fr, or none to leave x-default out. --default goes back to the main language. A hidden language gets no x-default link until it goes live.
- indexnow: true or false, whether SiteChorus tells search engines about new and changed pages through IndexNow. --file takes {"enabled": true}; the object `sitechorus settings get indexnow --json` prints cannot be sent back, because only enabled can be changed.
- keep_activity: how long activity entries are kept: 90_days, 1_year (the default), 2_years or forever. Older entries are deleted once a day.
- keep_old_change_records: how long the change records of older versions are kept: 3_months, 1_year (the default) or forever. The current record of each translation is always kept.
- untranslated_post_types, untranslated_taxonomies, copied_meta_keys, ignored_meta_keys, run_paid_jobs_without_confirmation, suggestion, roles, setup: only as JSON with --file, in the form `sitechorus settings get <field> --json` prints. suggestion, roles and setup change only what the file names. `sitechorus settings get --help` says what each is.

The front: every address of the language that uses it moves (posts, date and author archives, and the archives whose rewrite uses the front; pages and search never carry it), and the old addresses answer one 301, so run the change as a dry run first and tell the person. It has no effect while bases_main.front is empty, because the permalink structure then starts with no fixed words. A page of that language whose slug equals the front keeps its own address, but its child pages, its page 2 and its feed answer 404, because those addresses now lead below the front.

--edition changes only the named language's entry: sitechorus reads the setting, changes what you name and sends the whole entry back. People see the change in words, then what the site adds to it, such as that a hidden language gets no x-default link yet, and after a real change of the reader choices the language's new translator lines (`sitechorus editions show <id>`). --json prints the site's answer, with its summary.

--file holds only the field's value (- reads standard input); `sitechorus settings get <field> --json` prints it in that form. A setting that a newer plugin added works with --file. translated_now, rule_sources, bases_main, bases_previous and bases_active are read-only, and what sources holds changes with `sitechorus sources set`. When the site refuses a value, each problem is shown with its field, such as glossary[2].term or translation_notes.de.readers.

## Flags

```text
      --default                  Go back to the default: every public type for the translated type lists, none for the market page lists, the main language for x_default
      --edition string           With translation_notes or bases: the language whose entry changes; the other languages keep theirs
      --empty                    Send an empty list, or no notes
      --file string              Read the value as JSON from this file, or - for standard input
      --front string             With bases --edition: the fixed words at the start of the language's post addresses; "" removes them
      --idempotency-key string   Key that makes a retried change apply only once (default: a new key)
      --local-facts string       With translation_notes --edition: explain or keep
      --measurements string      With translation_notes --edition: original_first, readers_first or as_written
      --readers string           With translation_notes --edition: where the readers live, as a country or region, everywhere, or default for what the language's tag gives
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
sitechorus settings set <field> [<value>] [--file <path>|-] [--empty] [--default] [--edition <id> --readers|--measurements|--local-facts|--front <value>]
```

## Examples

```
sitechorus settings set translatable_post_types post,page,product
sitechorus settings set translatable_post_types --default
sitechorus settings set market_page_post_types page,post --dry-run
sitechorus settings set glossary --file glossary.json --dry-run
sitechorus settings set translation_notes --edition de --readers Austria --measurements readers_first --dry-run
sitechorus settings set translation_notes --edition de --readers default
sitechorus settings set bases --edition de --front artikel --dry-run
sitechorus settings set indexnow true --dry-run
sitechorus settings set x_default fr --dry-run
sitechorus settings set keep_activity 2_years --dry-run
sitechorus settings set delete_data_on_uninstall false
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

- sitechorus settings get
- sitechorus activity
