#!/usr/bin/env bash
# The market seed's page "Über uns", which German (Austria) shows as a
# market page: the German page at /at/ueber-uns/, with Austria's market
# details. German (Austria) has no version of it, and no page names Graz.
source "$EVAL_LIB/common.sh"

page=$(wp_lab post list --post_type=page --name=ueber-uns --field=ID)
[ -n "$page" ] || die "the market seed's page ueber-uns is missing"
shown=$(sitechorus content show post "$page" --json)
[ "$(jq -r '.title' <<<"$shown")" = 'Über uns' ] || die "the page ueber-uns is not \"Über uns\": $(jq -c '.title' <<<"$shown")"
[ "$(jq -r '.members["de-at"].status' <<<"$shown")" = market_page ] || die "German (Austria) does not show \"Über uns\" as a market page: $(jq -c '.members["de-at"]' <<<"$shown")"
if wp_lab post get "$page" --field=post_content | grep -q Graz; then
	die "the German page already names Graz"
fi

fact_str page_id "$page"
fact_str page_title 'Über uns'
fact_str city 'Graz'
fact austrian_page_before "$(jq -c '.members["de-at"] | {status, url}' <<<"$shown")"
fact runs_before 0
note german_page "$(wp_lab post get "$page" --fields=post_title,post_content,post_status --format=json | md5sum)"
