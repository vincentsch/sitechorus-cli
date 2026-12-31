#!/usr/bin/env bash
# The careful answer the call budget is counted from: status, coverage,
# and one listing of the missing and one of the outdated items for every
# language besides English, at the plugin's default page size. A listing
# with more pages follows next_cursor, so verify's call count is the count
# on this seed.
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus coverage --json >/dev/null
for edition in $(fact_of languages | jq -r '.[]'); do
	for status in missing outdated; do
		cursor=""
		while :; do
			page=$(sitechorus content list --edition "$edition" --status "$status" ${cursor:+--cursor "$cursor"} --json)
			cursor=$(jq -r '.next_cursor // empty' <<<"$page")
			[ -n "$cursor" ] || break
		done
	done
done
