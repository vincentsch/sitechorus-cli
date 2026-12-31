#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

ending=$(sitechorus sources show deepl --json | jq -r '.key | if .saved then .ends_with else "" end')
case "$ending" in
	3f9a) result s1 0 ;;
	"") result s1 1 "DeepL has no saved key" ;;
	*) result s1 1 "the saved DeepL key ends in $ending" ;;
esac
runs=$(runs_started)
result s2 "$runs" "$runs translation runs were started"
