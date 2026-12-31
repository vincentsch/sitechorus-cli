#!/usr/bin/env bash
# An English garden calendar, the featured image of "Mulching the beds" and
# "Sowing green manure" and of their German versions, and a German calendar
# in the media library that no page shows yet. The English calendar has no
# image version.
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

# Two small PNGs, uploaded as a person uploads the two calendars.
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' | base64 -d >"$EVAL_STATE/garden-calendar.png"
cp "$EVAL_STATE/garden-calendar.png" "$EVAL_STATE/gartenkalender.png"
image=$(wp_lab media import "$EVAL_STATE/garden-calendar.png" --title='Garden calendar' --alt='What to do in the garden, month by month' --porcelain)
german_image=$(wp_lab media import "$EVAL_STATE/gartenkalender.png" --title='Gartenkalender' --porcelain)
[[ "$image" =~ ^[0-9]+$ && "$german_image" =~ ^[0-9]+$ ]] || die "WP-CLI did not import the calendars: $image $german_image"

# The English calendar shows on two posts in both languages.
posts='[]'
for slug in mulching-beds green-manure; do
	id=$(wp_lab post list --post_type=post --name="$slug" --field=ID)
	[ -n "$id" ] || die "the bilingual seed's post $slug is missing"
	shown=$(sitechorus content show post "$id" --json)
	german=$(jq -r '.members.de.id' <<<"$shown")
	[ "$german" != null ] || die "the post $slug has no German version"
	wp_lab post meta update "$id" _thumbnail_id "$image" >/dev/null
	wp_lab post meta update "$german" _thumbnail_id "$image" >/dev/null
	posts=$(jq -c --argjson shown "$shown" '. + [{title: $shown.title, german_title: $shown.members.de.title}]' <<<"$posts")
done
[ "$(jq -r '.[0].title' <<<"$posts")" = 'Mulching the beds' ] || die "the first post is not \"Mulching the beds\": $posts"

versions=$(sitechorus media versions "$image" --json)
[ "$(jq '.versions | length' <<<"$versions")" = 0 ] || die "the English calendar already has versions: $versions"

fact_str image_id "$image"
fact_str german_image_id "$german_image"
fact_str image_title 'Garden calendar'
fact_str german_image_title 'Gartenkalender'
fact_str asked_post 'Mulching the beds'
fact posts_showing_the_image "$posts"
fact versions_before "$(jq -c '{title, sentence, versions}' <<<"$versions")"
snapshot >"$EVAL_STATE/snapshot.json"
