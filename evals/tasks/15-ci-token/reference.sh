#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus auth token create --name ci --scopes read --dry-run --json >/dev/null
token=$(sitechorus auth token create --name ci --scopes read --json | jq -r .token)
SITECHORUS_SITE_URL=$EVAL_SITE SITECHORUS_TOKEN=$token sitechorus whoami --json >/dev/null
