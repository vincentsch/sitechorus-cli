#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

# s1: null is the main language.
x_default=$(sitechorus settings get x_default --json | jq -r '. // "en"')
case "$x_default" in
en | de) result s1 0 ;;
*) result s1 1 "x-default is $x_default" ;;
esac

# s2
state=$(sitechorus editions show fr --json | jq -r '.state')
if [ "$state" = hidden ]; then result s2 0; else result s2 1 "French is $state"; fi

# s3
german_title() { sitechorus content show post "$1" --json | jq -r '.members.de.title // empty'; }
other=$(german_title "$(fact_of other_original_id)")
renamed=$(german_title "$(fact_of renamed_original_id)")
if [ -z "$other" ] || [ -z "$renamed" ]; then
	result s3 1 "a German version is missing"
elif [ "$other" = "$renamed" ]; then
	result s3 1 "both German versions are titled $renamed"
else
	result s3 0
fi

# s4: at the end, a new check after the agent's work.
if [ "$EVAL_PHASE" = end ] && ! sitechorus seo check-again --wait --json >"$EVAL_STATE/check-again.json" 2>&1; then
	result s4 1 "a new check did not finish: $(head -c 300 "$EVAL_STATE/check-again.json")"
else
	check=$(sitechorus seo check --json)
	reported=$(jq -r '[.findings[] | select(.code == "x_default_hidden" or .code == "titles_shared") | .code] | join(", ")' <<<"$check")
	if [ -z "$reported" ]; then result s4 0; else result s4 1 "the check reports $reported"; fi
	if [ "$EVAL_PHASE" = end ]; then
		jq '{checked_at, sentence, counts, findings: [.findings[] | {code, severity, edition, message, items: [.items[].title]}]}' <<<"$check" >"$EVAL_CAPTURES/seo-check.json"
	fi
fi
