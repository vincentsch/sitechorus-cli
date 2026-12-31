#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

en=$(fact_of english_id)
de=$(fact_of german_id)
link=$(sitechorus content show post "$de" --json | jq -c '.translations.en')
if [ "$(jq -r .id <<<"$link")" = "$en" ] && [ "$(jq -r .role <<<"$link")" = original ]; then
	result s1 0
else
	result s1 1 "the German page's English link is $link"
fi
status=$(sitechorus content show post "$en" --json | jq -r '.translations.de.status')
if [ "$status" = unknown_baseline ]; then result s2 0; else result s2 1 "the German version is $status"; fi
