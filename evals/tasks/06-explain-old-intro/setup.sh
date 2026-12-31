#!/usr/bin/env bash
# An English page with a German translation made with the segments
# workflow; then three parts of the English page change.
source "$EVAL_LIB/common.sh"

id=$(new_post page 'Building a raised bed' building-a-raised-bed "$(paragraphs 'A raised bed warms up early in spring and saves your back.|Build the frame from untreated larch boards.|Fill it in layers: branches, leaves, compost and soil.|Plant it in the first year with hungry vegetables such as courgettes.')")
translate_post "$id" de "$EVAL_TASK_DIR/setup-de.json"
wp_lab post update "$id" --post_content="$(paragraphs 'A raised bed warms up early in spring, saves your back and keeps snails away.|Build the frame from untreated larch or douglas fir boards.|Fill it in layers: branches, leaves, compost and soil.|In the first year, plant hungry vegetables such as courgettes and pumpkins.')" >/dev/null

diff=$(sitechorus diff "$id" --edition de --json)
[ "$(jq -r .status <<<"$diff")" = outdated ] || die "the German version is $(jq -r .status <<<"$diff"), not outdated"
[ "$(jq '.change_set.changed | length' <<<"$diff")" = 3 ] || die "the change set should have three changed parts"
fact_str page_id "$id"
fact_str page_title 'Building a raised bed'
fact_str status outdated
fact changed_parts "$(jq -c '[.change_set.changed[] | {key, before, after}]' <<<"$diff")"
de=$(jq -r .translation_id <<<"$diff")
note german_id "$de"
jq -c '{status, change_set, conflicts, baseline: .baseline.id}' <<<"$diff" >"$EVAL_STATE/snapshot-diff.json"
wp_lab post get "$de" --field=post_content >"$EVAL_STATE/snapshot-german.html"
