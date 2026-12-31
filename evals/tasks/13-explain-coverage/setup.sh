#!/usr/bin/env bash
# Some pages missing and some outdated in each language: two posts of the
# bilingual seed (one paragraph each, so setup-fr.json holds their titles,
# slugs and sentences) get French versions made with the segments
# workflow, one German version is marked up to date, then two originals
# change.
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

plum=$(wp_lab post list --post_type=post --name=plum-cake --field=ID)
garlic=$(wp_lab post list --post_type=post --name=planting-garlic --field=ID)
[ -n "$plum" ] && [ -n "$garlic" ] || die "the bilingual seed's posts are missing"
translate_post "$plum" fr "$EVAL_TASK_DIR/setup-fr.json"
translate_post "$garlic" fr "$EVAL_TASK_DIR/setup-fr.json"
sitechorus mark-up-to-date "$garlic" --edition de --json >/dev/null
wp_lab post update "$plum" --post_content="$(paragraphs 'Halve the plums and set them close together on the dough.|Bake for forty minutes.')" >/dev/null
wp_lab post update "$garlic" --post_content="$(paragraphs 'Push the cloves into loose soil, pointed end up, a hand apart.')" >/dev/null

# German and French each have something missing and something outdated.
# Dutch has nothing outdated on this seed, so it is not checked here.
for edition in de fr; do
	outdated=$(sitechorus content list --edition "$edition" --status outdated --all --json | jq '.items | length')
	missing=$(sitechorus content list --edition "$edition" --status missing --all --json | jq '.items | length')
	[ "$outdated" -ge 1 ] && [ "$missing" -ge 1 ] || die "$edition should have missing and outdated content ($missing missing, $outdated outdated)"
done
fact coverage "$(sitechorus coverage --json | jq -c .)"
# Every language the person asks about: all but the main one.
languages=$(sitechorus editions list --json | jq -c '[.items[] | select(.main | not) | .id]')
[ "$(jq length <<<"$languages")" -ge 3 ] || die "the seed should have three languages besides English: $languages"
fact languages "$languages"
for edition in $(jq -r '.[]' <<<"$languages"); do
	for status in missing outdated; do
		fact "${status}_${edition}" "$(sitechorus content list --edition "$edition" --status "$status" --all --json | jq -c '[.items[] | {kind, type, title}]')"
	done
done
snapshot >"$EVAL_STATE/snapshot.json"
