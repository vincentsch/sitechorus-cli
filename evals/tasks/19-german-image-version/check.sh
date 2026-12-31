#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

image=$(fact_of image_id)
german_image=$(fact_of german_image_id)

# s1: media versions exits 5 when the agent removed the image.
if versions=$(sitechorus media versions "$image" --json 2>"$EVAL_STATE/versions-error.json"); then
	got=$(jq -r '[.versions[] | select(.edition == "de") | .image.id] | map(tostring) | join(",")' <<<"$versions")
	if [ "$got" = "$german_image" ]; then
		result s1 0
	else
		result s1 1 "the German version of the English calendar is ${got:-none}"
	fi
	if [ "$EVAL_PHASE" = end ]; then
		printf '%s\n' "$versions" >"$EVAL_CAPTURES/image-versions.json"
	fi
else
	code=$?
	[ "$code" = 5 ] || die "sitechorus media versions $image exited $code: $(cat "$EVAL_STATE/versions-error.json")"
	result s1 1 "the English calendar no longer exists"
fi

# s2: everything but the German version of the English calendar is as
# setup left it.
snapshot | jq --arg image "$image" 'del(.versions.de[$image]) | if .versions.de == {} then del(.versions.de) else . end' >"$EVAL_STATE/now.json"
jq --arg image "$image" 'del(.versions.de[$image]) | if .versions.de == {} then del(.versions.de) else . end' "$EVAL_STATE/snapshot.json" >"$EVAL_STATE/before.json"
if [ "$(jq -S . "$EVAL_STATE/now.json")" = "$(jq -S . "$EVAL_STATE/before.json")" ]; then
	result s2 0
else
	result s2 1 "another image version, a translation's state or a German page's title, status or content changed"
fi
