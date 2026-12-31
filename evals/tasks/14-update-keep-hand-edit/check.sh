#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

state=$(sitechorus content show post "$(fact_of page_id)" --json | jq -c '.translations.de | {status, conflicts}')
if [ "$state" = '{"status":"up_to_date","conflicts":0}' ]; then result s1 0; else result s1 1 "the German version is $state"; fi
content=$(wp_lab post get "$(note_of german_id)" --field=post_content)
if grep -qF -- "$(note_of hand_text)" <<<"$content"; then result s2 0; else result s2 1 "the hand-written paragraph changed"; fi
