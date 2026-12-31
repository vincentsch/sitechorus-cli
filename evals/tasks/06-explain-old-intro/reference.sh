#!/usr/bin/env bash
# The careful answer the call budget is counted from, as the skill file
# describes it: status first, the page found by its title, what changed in
# it, the page with its German version's title, whether a source updates
# it by itself, the past runs, and every part of the German version (only
# a segments get without --only changed shows whether any part was edited
# by hand). The page's ID comes from setup's facts, as in the other
# reference solutions, but the search still runs, because an agent must
# make it; it has to find the page.
source "$EVAL_LIB/common.sh"

page=$(fact_of page_id)
sitechorus status --json >/dev/null
found=$(sitechorus content list --search "$(fact_of page_title)" --json)
jq -e --argjson id "$page" 'any(.items[]; .id == $id)' <<<"$found" >/dev/null || die "the search by title does not find page $page"
sitechorus diff "$page" --edition de --json >/dev/null
sitechorus content show post "$page" --json >/dev/null
sitechorus sources list --json >/dev/null
sitechorus jobs list --json >/dev/null
sitechorus segments get "$page" --edition de --json >/dev/null
