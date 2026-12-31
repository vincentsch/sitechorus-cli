#!/usr/bin/env bash
# The market seed as it comes: German (Austria) shows the German guide
# "Espressomühlen im Test" as a market page, and its market details have no
# hotline, so the guide and every other Austrian page that shows the
# hotline show German's.
source "$EVAL_LIB/common.sh"

guide=$(wp_lab post list --post_type=page --name=espressomuehlen-test --field=ID)
[ -n "$guide" ] || die "the market seed's guide espressomuehlen-test is missing"
shown=$(sitechorus content show post "$guide" --json)
[ "$(jq -r '.title' <<<"$shown")" = 'Espressomühlen im Test' ] || die "the guide is not \"Espressomühlen im Test\": $(jq -c '.title' <<<"$shown")"
[ "$(jq -r '.members["de-at"].status' <<<"$shown")" = market_page ] || die "German (Austria) does not show the guide as a market page: $(jq -c '.members["de-at"]' <<<"$shown")"

austrian_market=$(sitechorus editions show de-at --json | jq -c '.market')
german_market=$(sitechorus editions show de --json | jq -c '.market')
jq -e '.data | has("hotline") | not' <<<"$austrian_market" >/dev/null || die "German (Austria) already has a hotline: $austrian_market"
german_hotline=$(jq -r '.data.hotline // empty' <<<"$german_market")
[ -n "$german_hotline" ] || die "German has no hotline: $german_market"

# The Austrian pages that show the hotline: the market pages whose German
# page prints it, each read at its Austrian address.
printing=$(wp_lab post list --post_type=page --post_status=publish --s=hotline --field=ID | paste -sd, -)
pages=$(sitechorus content list --edition de-at --status market_page --all --json |
	jq -c --arg ids "$printing" '($ids | split(",")) as $ids | [.items[] | select((.id | tostring) as $id | $ids | index($id)) | {title, url: .translations["de-at"].url}]')
[ "$(jq -c '[.[].title] | sort' <<<"$pages")" = '["Espressomühlen im Test","Über uns"]' ] || die "the Austrian pages that show the hotline are not the guide and \"Über uns\": $pages"
while read -r url; do
	body=$(curl -fsS "$url") || die "$url did not answer"
	grep -qF "$german_hotline" <<<"$body" || die "$url does not show German's hotline"
done < <(jq -r '.[].url' <<<"$pages")

fact_str guide_id "$guide"
fact_str guide_title 'Espressomühlen im Test'
fact_str new_hotline '+43 1 234 5678'
fact_str german_hotline "$german_hotline"
fact austrian_market_before "$austrian_market"
fact german_market_before "$german_market"
fact pages_showing_the_hotline "$(jq -c '[.[].title]' <<<"$pages")"
note pages "$pages"
