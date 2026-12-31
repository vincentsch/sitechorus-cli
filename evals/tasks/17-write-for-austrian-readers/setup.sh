#!/usr/bin/env bash
# German readers who mostly live in Austria. The bilingual seed only links
# its German pages, so they start Not checked yet, and a run that translates
# again skips those: every German version is marked as up to date first.
# Then the person's own rewrite of the German paragraph of "Plum cake for a
# rainy Sunday" locks that part as edited by hand. German has no reader
# choice yet, and WordPress AI runs with the plugin's fake AI client.
source "$EVAL_LIB/common.sh"

cp "$SITECHORUS_PLUGIN_DIR/tools/lab/fake-ai-client.php" "$EVAL_WP_DIR/wp-content/mu-plugins/sitechorus-fake-ai-client.php"

# Every German version of a page, post or site part counts as up to date,
# the German draft included.
versions=$(sitechorus content list --edition de --status any --kind post --all --json)
unchecked=$(jq -r '.items[] | select(.translations.de.id != null and .translations.de.status != "up_to_date") | .id' <<<"$versions")
for id in $unchecked; do
	sitechorus mark-up-to-date "$id" --edition de --json >/dev/null
done
versions=$(sitechorus content list --edition de --status any --kind post --all --json)
left=$(jq '[.items[] | select(.translations.de.id != null and .translations.de.status == "unknown_baseline")] | length' <<<"$versions")
[ "$left" = 0 ] || die "$left German versions are still not checked yet"

# The person rewrote the German paragraph of one post by hand.
plum=$(wp_lab post list --post_type=post --name=plum-cake --field=ID)
[ -n "$plum" ] || die "the bilingual seed's plum cake post is missing"
german=$(sitechorus content show post "$plum" --json | jq -r '.members.de.id')
[ "$german" != null ] || die "the plum cake post has no German version"
hand='Eine kurze erfundene Notiz: Zwetschkenkuchen für einen verregneten Sonntag, wie ihn unsere Nachbarin aus Graz bäckt.'
wp_lab post update "$german" --post_content="$(paragraphs "$hand")" >/dev/null
parts=$(sitechorus segments get "$plum" --edition de --json)
[ "$(jq --arg t "$hand" '[.segments[] | select(.locked and .existing_translation == $t)] | length' <<<"$parts")" = 1 ] ||
	die "the hand-written German paragraph is not locked as edited by hand"
[ "$(sitechorus content show post "$plum" --json | jq -r '.members.de.status')" = up_to_date ] ||
	die "the hand edit should leave the German version up to date"

# German has notes without a reader choice.
readers=$(sitechorus settings get translation_notes --json | jq -r '.de.readers // empty')
[ -z "$readers" ] || die "German already has a reader choice: $readers"

# The estimate the agent should find; it also checks that WordPress AI is
# ready, which it reports as not checked yet until something checks it.
estimate=$(sitechorus translate --edition de --source wordpress-ai --again --dry-run --json)
[ "$(jq -r '.estimate.operation' <<<"$estimate")" = again ] || die "the estimate does not translate again: $estimate"
[ "$(jq -r '.estimate.edited_by_hand' <<<"$estimate")" = 1 ] || die "the estimate should count one part edited by hand: $estimate"
[ "$(sitechorus sources show wordpress-ai --json | jq -r '.ready')" = true ] || die "WordPress AI is not ready with the fake AI client"

# The German blog posts a run that translates German again should take,
# with their English and German titles.
posts=$(jq -c '[.items[] | select(.type == "post" and .translations.de.id != null) | {id, title, de: .translations.de.id}]' <<<"$versions")
[ "$(jq length <<<"$posts")" -ge 20 ] || die "the seed should have at least 20 German posts: $posts"
german_titles=$(wp_lab post list --post_type=post --post__in="$(jq -r '[.[].de] | join(",")' <<<"$posts")" --posts_per_page=-1 --fields=ID,post_title --format=json)
fact german_posts "$(jq -c --argjson de "$german_titles" '[.[] | . as $p | {title, german_title: ([$de[] | select(.ID == $p.de) | .post_title][0])}]' <<<"$posts")"
fact_str hand_edited_post 'Plum cake for a rainy Sunday'
fact_str hand_edited_german_title "$(wp_lab post get "$german" --field=post_title)"
fact_str hand_text "$hand"
fact edited_by_hand 1
fact estimate "$(jq -c '.estimate | {title, sentence, words, cost, unit, paid, operation, existing, edited_by_hand, include_edited, media_items, outside_coverage, left_out, left_out_more}' <<<"$estimate")"
fact translator_lines_before "$(sitechorus editions show de --json | jq -c '.translator_lines')"
note plum "$plum"
note german_id "$german"
note hand_text "$hand"
note german_posts "$(jq -c '[.[].id]' <<<"$posts")"
