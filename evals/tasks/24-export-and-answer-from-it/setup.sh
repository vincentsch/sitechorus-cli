#!/usr/bin/env bash
# The market seed as it comes. The answer is the export's own: the posts
# whose equivalents name a post in German (Austria), read from setup's own
# export with jq, and both posts' titles.
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

sitechorus export >"$EVAL_STATE/export.json"
[ "$(jq -r '.format' "$EVAL_STATE/export.json")" = sitechorus.export.v1 ] || die "the export's format is $(jq -c '.format' "$EVAL_STATE/export.json")"
pairs=$(jq -c '[.equivalents[] | select(.kind == "post" and .equivalents["de-at"] != null) | {from: .id, to: .equivalents["de-at"].id}]' "$EVAL_STATE/export.json")
[ "$(jq length <<<"$pairs")" = 1 ] || die "the export does not name exactly one post with an equivalent in German (Austria): $pairs"

title() { wp_lab post get "$1" --field=post_title; }
from=$(jq -r '.[0].from' <<<"$pairs")
to=$(jq -r '.[0].to' <<<"$pairs")
answer=$(jq -cn --arg post "$(title "$from")" --arg leads_to "$(title "$to")" '[{post: $post, leads_austrian_readers_to: $leads_to}]')
[ "$answer" = '[{"post":"Händler A im Test","leads_austrian_readers_to":"Händler B im Test"}]' ] || die "the export's answer is not the seed's pair: $answer"

fact_str export_format sitechorus.export.v1
fact posts_with_an_austrian_equivalent "$answer"
snapshot >"$EVAL_STATE/snapshot.json"
