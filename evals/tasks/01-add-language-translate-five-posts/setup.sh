#!/usr/bin/env bash
# The plain seed as it is: an English blog with exactly five posts.
source "$EVAL_LIB/common.sh"

count=$(wp_lab post list --post_type=post --post_status=publish --format=count)
[ "$count" = 5 ] || die "The plain seed should have five published posts, not $count."
posts=$(sitechorus content list --all --json | jq -c '[.items[] | select(.kind == "post" and .type == "post") | {id, title}]')
[ "$(jq length <<<"$posts")" = 5 ] || die "sitechorus lists $(jq length <<<"$posts") posts, not five."
fact posts "$posts"
fact_str main_edition "$(sitechorus editions list --json | jq -r '.items[] | select(.main) | .id')"
