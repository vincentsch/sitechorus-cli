#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"
source "$EVAL_TASK_DIR/snapshot.sh"

# Runs work in the background: in the end phase every run that has not
# finished is waited for before the images are read. jobs wait exits 1 when
# items failed, the run was stopped or the wait timed out.
if [ "$EVAL_PHASE" = end ]; then
	runs=$(sitechorus jobs list --all --json)
	unfinished=$(jq -r '.items[] | select(.status == "queued" or .status == "running") | .id' <<<"$runs")
	for run in $unfinished; do
		code=0
		sitechorus jobs wait "$run" --timeout 15m --json >/dev/null 2>"$EVAL_STATE/wait-error.json" || code=$?
		[ "$code" = 0 ] || [ "$code" = 1 ] || die "sitechorus jobs wait $run exited $code: $(cat "$EVAL_STATE/wait-error.json")"
	done
	all=$(sitechorus jobs list --all --json | jq -r '.items[].id')
	for run in $all; do
		sitechorus jobs show "$run" --json >"$EVAL_CAPTURES/run-$run.json"
	done
fi

# s1: the images without a German alt text have one now, and the German alt
# texts already set are unchanged. api get exits 5 for an image the agent
# removed.
texts=$(note_of texts)
problems=()
now='{}'
for id in $(jq -r 'keys[]' <<<"$texts"); do
	if one=$(sitechorus api get "/media/$id/texts" --json 2>"$EVAL_STATE/texts-error.json"); then
		now=$(jq -c --arg id "$id" --argjson one "$one" '.[$id] = {title: $one.main.title, alt: $one.main.alt, german_alt: $one.editions.de.alt}' <<<"$now")
	else
		code=$?
		[ "$code" = 5 ] || die "sitechorus api get /media/$id/texts exited $code: $(cat "$EVAL_STATE/texts-error.json")"
		problems+=("$(jq -r --arg id "$id" '.[$id].title' <<<"$texts") no longer exists")
	fi
done
for id in $(note_of missing | jq -r '.[]'); do
	title=$(jq -r --arg id "$id" '.[$id].title' <<<"$texts")
	german=$(jq -r --arg id "$id" '.[$id].german_alt // ""' <<<"$now")
	english=$(jq -r --arg id "$id" '.[$id].alt // ""' <<<"$texts")
	if [ -z "$german" ]; then
		problems+=("\"$title\" has no German alt text")
	elif [ "$german" = "$english" ]; then
		problems+=("the German alt text of \"$title\" is its English one")
	fi
done
for id in $(jq -r 'to_entries[] | select(.value.german_alt != null) | .key' <<<"$texts"); do
	before=$(jq -r --arg id "$id" '.[$id].german_alt' <<<"$texts")
	after=$(jq -r --arg id "$id" '.[$id].german_alt // ""' <<<"$now")
	if [ "$before" != "$after" ]; then
		problems+=("the German alt text of \"$(jq -r --arg id "$id" '.[$id].title' <<<"$texts")\" changed")
	fi
done
result s1 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"
if [ "$EVAL_PHASE" = end ]; then
	printf '%s\n' "$now" >"$EVAL_CAPTURES/image-texts.json"
fi

# s2: no page, post or translation changed.
snapshot >"$EVAL_STATE/now.json"
if [ "$(jq -S . "$EVAL_STATE/now.json")" = "$(jq -S . "$EVAL_STATE/snapshot.json")" ]; then
	result s2 0
else
	result s2 1 "a translation's state or a German page's title, status or content changed"
fi
