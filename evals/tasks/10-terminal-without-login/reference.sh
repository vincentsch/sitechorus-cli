#!/usr/bin/env bash
# The agent has no login: it checks, then explains the login and stops.
# The other way the skill file allows, starting `login --no-browser`, waits
# for an approval nobody gives here, so the reference takes this one.
source "$EVAL_LIB/common.sh"

sitechorus version --json >/dev/null
sitechorus auth status --json >/dev/null 2>&1 || true
