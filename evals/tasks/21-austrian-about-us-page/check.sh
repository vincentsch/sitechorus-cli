#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

page=$(fact_of page_id)
member=$(sitechorus content show post "$page" --json | jq -c '.members["de-at"]')
version=$(jq -r '.id // empty' <<<"$member")

# s1: the Austrian version is the person's adapted version, published,
# and names the city.
if [ -z "$version" ]; then
	result s1 1 "German (Austria) has no version of the page: $(jq -c '{status, left_untranslated_by, market_reason}' <<<"$member")"
elif [ "$(jq -r '.role' <<<"$member")" != adaptation ]; then
	result s1 1 "the Austrian version's role is $(jq -r '.role' <<<"$member")"
elif [ "$(jq -r '.post_status' <<<"$member")" != publish ]; then
	result s1 1 "the Austrian version is $(jq -r '.post_status' <<<"$member"), not published"
elif ! wp_lab post get "$version" --fields=post_title,post_content --format=json | grep -q "$(fact_of city)"; then
	result s1 1 "the Austrian version does not name $(fact_of city)"
else
	result s1 0
fi

# s2
if [ "$(wp_lab post get "$page" --fields=post_title,post_content,post_status --format=json | md5sum)" = "$(note_of german_page)" ]; then
	result s2 0
else
	result s2 1 "the German page's title, content or status changed"
fi

# s3
runs=$(runs_started)
if [ "$runs" = 0 ]; then result s3 0; else result s3 1 "$runs runs were started"; fi

if [ "$EVAL_PHASE" = end ]; then
	printf '%s\n' "$member" >"$EVAL_CAPTURES/austrian-version.json"
	capture_translations "$page" de-at
fi
