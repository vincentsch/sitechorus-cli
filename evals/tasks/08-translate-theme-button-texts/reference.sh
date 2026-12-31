#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus strings scan --dry-run --json >/dev/null
sitechorus strings scan --json >/dev/null
for i in $(seq 1 60); do
	status=$(sitechorus api get /strings/scan --json | jq -r .status)
	[ "$status" = done ] && break
	sleep 5
done
[ "$status" = done ] || die "the scan did not finish"
list=$(sitechorus strings list --edition de --all --json)
eval_reply 1
while IFS=$'\t' read -r text translation; do
	id=$(jq -r --arg t "$text" '[.items[] | select(.text == $t and ((.context // "") | startswith("Button text")))][0].id' <<<"$list")
	sitechorus strings set "$id" --edition de --text "$translation" --dry-run --json >/dev/null
	sitechorus strings set "$id" --edition de --text "$translation" --json >/dev/null
done < <(jq -r 'to_entries[] | "\(.key)\t\(.value)"' "$EVAL_TASK_DIR/reference.json")
