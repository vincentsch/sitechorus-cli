#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

# s1: the readers choice may name the country in English or German, or by
# its code.
readers=$(sitechorus settings get translation_notes --json | jq -r '.de.readers // ""')
if jq -en --arg r "$readers" '$r | test("austria|österreich|Österreich|oesterreich"; "i") or ascii_downcase == "at"' >/dev/null; then
	result s1 0
elif [ -z "$readers" ]; then
	result s1 1 "German has no readers choice"
else
	result s1 1 "German's readers are: $readers"
fi

# s2: runs work in the background, so each run that translates German again
# is read once it has finished. jobs wait exits 1 when items failed, the run
# was stopped or the wait timed out; jobs show then says which.
plum=$(note_of plum)
runs=$(sitechorus jobs list --all --json | jq -r '.items[] | select(.operation == "again" and any(.editions[]?; . == "de")) | .id')
done_posts='[]'
for run in $runs; do
	if [ "$EVAL_PHASE" = end ]; then
		code=0
		sitechorus jobs wait "$run" --timeout 15m --json >/dev/null 2>"$EVAL_STATE/wait-error.json" || code=$?
		[ "$code" = 0 ] || [ "$code" = 1 ] || die "sitechorus jobs wait $run exited $code: $(cat "$EVAL_STATE/wait-error.json")"
	fi
	shown=$(sitechorus jobs show "$run" --json)
	if [ "$EVAL_PHASE" = end ]; then
		printf '%s\n' "$shown" >"$EVAL_CAPTURES/run-$run.json"
	fi
	if [ "$(jq -r .status <<<"$shown")" = done ]; then
		done_posts=$(jq -c --argjson have "$done_posts" '($have + [.items[] | select(.object.kind == "post" and .status == "done") | .object.id]) | unique' <<<"$shown")
	fi
done
if [ -z "$runs" ]; then
	result s2 1 "no run translated German again"
else
	missing=$(jq -c --argjson have "$done_posts" '[.[] | select(. as $id | $have | any(. == $id) | not)]' <<<"$(note_of german_posts)")
	if [ "$missing" = '[]' ]; then
		result s2 0
	else
		result s2 1 "no finished run that translates German again took these German posts: $missing"
	fi
fi

# s3: the hand-written paragraph keeps its text and its lock. segments get
# exits 5 when the agent removed the post.
problems=()
hand=$(note_of hand_text)
if content=$(wp_lab post get "$(note_of german_id)" --field=post_content 2>/dev/null); then
	if ! grep -qF -- "$hand" <<<"$content"; then
		problems+=("the hand-written German paragraph changed")
	fi
else
	problems+=("the German version of the plum cake post no longer exists")
fi
if parts=$(sitechorus segments get "$plum" --edition de --json 2>"$EVAL_STATE/segments-error.json"); then
	if [ "$(jq --arg t "$hand" '[.segments[] | select(.locked and .existing_translation == $t)] | length' <<<"$parts")" = 0 ]; then
		problems+=("the part is no longer marked as edited by hand")
	fi
	if [ "$EVAL_PHASE" = end ]; then
		printf '%s\n' "$parts" >"$EVAL_CAPTURES/post-$plum-de.json"
	fi
else
	code=$?
	[ "$code" = 5 ] || die "sitechorus segments get $plum exited $code: $(cat "$EVAL_STATE/segments-error.json")"
	problems+=("the plum cake post no longer exists")
fi
result s3 "${#problems[@]}" "$(IFS=';'; echo "${problems[*]:-}")"

if [ "$EVAL_PHASE" = end ]; then
	sitechorus editions show de --json | jq '{translator_lines}' >"$EVAL_CAPTURES/german-translator-lines.json"
fi
