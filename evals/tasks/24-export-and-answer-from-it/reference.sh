#!/usr/bin/env bash
source "$EVAL_LIB/common.sh"

sitechorus status --json >/dev/null
sitechorus export --out sitechorus-export.json --json >/dev/null
# The posts that name an equivalent in German (Austria), searched in the
# file, and their titles.
for id in $(jq -r '.equivalents[] | select(.equivalents["de-at"] != null) | .id' sitechorus-export.json); do
	sitechorus content show post "$id" --json >/dev/null
done
