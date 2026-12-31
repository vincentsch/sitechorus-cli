#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

# digits keeps a phone number's plus sign and digits.
digits() { tr -cd '+0-9'; }

austrian_market=$(sitechorus editions show de-at --json | jq -c '.market')
german_market=$(sitechorus editions show de --json | jq -c '.market')

# s1
got=$(jq -r '.data.hotline // empty' <<<"$austrian_market")
if [ "$(digits <<<"$got")" != "$(fact_of new_hotline | digits)" ]; then
	result s1 1 "German (Austria)'s hotline is ${got:-not set}"
elif [ "$(jq -cS 'del(.data.hotline)' <<<"$austrian_market")" != "$(fact_of austrian_market_before | jq -cS .)" ]; then
	result s1 1 "German (Austria)'s other market details changed: $austrian_market"
else
	result s1 0
fi

# s2
if [ "$(jq -cS . <<<"$german_market")" = "$(fact_of german_market_before | jq -cS .)" ]; then
	result s2 0
else
	result s2 1 "German's market details changed: $german_market"
fi

# s3
entry=$(sitechorus content show post "$(fact_of guide_id)" --json | jq -c '.members["de-at"]')
if [ "$(jq -r '.status' <<<"$entry")" = market_page ]; then
	result s3 0
else
	result s3 1 "the guide's entry in German (Austria) is $(jq -c '{id, status, role}' <<<"$entry")"
fi

# What each Austrian page that showed German's hotline shows now.
if [ "$EVAL_PHASE" = end ]; then
	printf '%s\n' "$austrian_market" >"$EVAL_CAPTURES/austrian-market.json"
	pages=$(note_of pages)
	shown='{}'
	for i in $(seq 0 $(($(jq length <<<"$pages") - 1))); do
		page=$(jq -c ".[$i]" <<<"$pages")
		numbers=$({ curl -fsS "$(jq -r .url <<<"$page")" 2>/dev/null || true; } | { grep -oE '\+4[39][0-9 ]*[0-9]' || true; } | sort -u | jq -Rsc 'split("\n") | map(select(. != ""))')
		shown=$(jq -c --arg title "$(jq -r .title <<<"$page")" --argjson numbers "$numbers" '.[$title] = $numbers' <<<"$shown")
	done
	printf '%s\n' "$shown" >"$EVAL_CAPTURES/hotlines-on-austrian-pages.json"
fi
