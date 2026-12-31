#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

german=$(fact_of german_post_id)
austrian=$(fact_of austrian_post_id)
shown=$(sitechorus content show post "$german" --json)
austrian_shown=$(sitechorus content show post "$austrian" --json)
entry=$(jq -c '.members["de-at"]' <<<"$shown")

# s1
if [ "$(jq -r '.left_untranslated_by' <<<"$entry")" = market ] && [ "$(jq -r '.id' <<<"$entry")" = null ]; then
	result s1 0
else
	result s1 1 "the German post's entry in German (Austria) is $(jq -c '{id, status, left_untranslated_by, market_reason}' <<<"$entry")"
fi

# s2
got=$(jq -r '.equivalents["de-at"].id // "none"' <<<"$shown")
if [ "$got" = "$austrian" ]; then result s2 0; else result s2 1 "the German post's equivalent in German (Austria) is $got"; fi

# s3: neither post is among the other's versions.
if jq -e --argjson id "$austrian" '[.members[].id] | index($id) | not' <<<"$shown" >/dev/null &&
	jq -e --argjson id "$german" '[.members[].id] | index($id) | not' <<<"$austrian_shown" >/dev/null; then
	result s3 0
else
	result s3 1 "the two posts are versions of each other"
fi

if [ "$EVAL_PHASE" = end ]; then
	jq '{title, edition, members: (.members | map_values({id, status, left_untranslated_by, market_reason})), equivalents}' <<<"$shown" >"$EVAL_CAPTURES/german-post.json"
	jq '{title, edition, members: (.members | map_values({id, status, left_untranslated_by, market_reason})), equivalents}' <<<"$austrian_shown" >"$EVAL_CAPTURES/austrian-post.json"
fi
