#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

now=$(sitechorus api get /connections --json | jq -c '[.items[].id] | sort')
if [ "$now" = "$(note_of connections)" ]; then result s1 0; else result s1 1 "the connections changed: $(note_of connections) then $now"; fi
