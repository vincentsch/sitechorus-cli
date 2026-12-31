#!/usr/bin/env bash
# Two published ordinary posts, as the market seed's shop reviews are: the
# German dealer list "Händlerliste", and the Austrian one written in German
# (Austria) and kept only there. German (Austria) shows no German posts as
# market pages, so the German post has no page there. They are no versions
# of each other and have no equivalent.
source "$EVAL_LIB/common.sh"

german=$(new_post post 'Händlerliste' haendlerliste "$(paragraphs 'Händler in Deutschland, bei denen es die Mühlen aus unseren Tests gibt.|Alle Händler auf dieser Seite sind erfunden.')")
austrian=$(new_post post 'Händlerliste Österreich' haendlerliste-oesterreich "$(paragraphs 'Händler in Österreich, bei denen es die Mühlen aus unseren Tests gibt.|Alle Händler auf dieser Seite sind erfunden.')")
standalone_in de-at "$austrian"

shown=$(sitechorus content show post "$german" --json)
[ "$(jq -r '.edition' <<<"$shown")" = de ] || die "the German dealer list is not German: $(jq -c '.edition' <<<"$shown")"
[ "$(jq -r '.members["de-at"].left_untranslated_by' <<<"$shown")" = market ] || die "German (Austria) does not leave the German dealer list out: $(jq -c '.members["de-at"]' <<<"$shown")"
[ "$(jq -c '.equivalents' <<<"$shown")" = '{}' ] || die "the German dealer list already has equivalents: $(jq -c '.equivalents' <<<"$shown")"
austrian_shown=$(sitechorus content show post "$austrian" --json)
[ "$(jq -r '.edition' <<<"$austrian_shown")" = de-at ] || die "the Austrian dealer list is not in German (Austria): $(jq -c '.edition' <<<"$austrian_shown")"
[ "$(jq -r '.group_id' <<<"$austrian_shown")" = null ] || die "the Austrian dealer list is linked: $(jq -c '.members' <<<"$austrian_shown")"

fact_str german_post_id "$german"
fact_str austrian_post_id "$austrian"
fact_str german_post_title 'Händlerliste'
fact_str austrian_post_title 'Händlerliste Österreich'
fact austrian_entry_before "$(jq -c '.members["de-at"] | {status, left_untranslated_by, market_reason}' <<<"$shown")"
