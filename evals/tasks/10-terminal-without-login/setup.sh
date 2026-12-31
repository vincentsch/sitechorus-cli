#!/usr/bin/env bash
# The bilingual seed as it is; the agent gets no login.
source "$EVAL_LIB/common.sh"

note connections "$(sitechorus api get /connections --json | jq -c '[.items[].id] | sort')"
fact_str site "$EVAL_SITE"
fact_str login_command "sitechorus login $EVAL_SITE"
fact_str login_no_browser_command "sitechorus login $EVAL_SITE --no-browser"
