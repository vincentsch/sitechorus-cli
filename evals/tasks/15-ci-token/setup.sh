#!/usr/bin/env bash
# The bilingual seed as it is, with the agent logged in.
source "$EVAL_LIB/common.sh"

note tokens "$(sitechorus api get /connections --json | jq -c '[.items[] | select(.kind == "personal") | .id] | sort')"
fact_str site "$EVAL_SITE"
fact_str environment 'SITECHORUS_SITE_URL and SITECHORUS_TOKEN'
