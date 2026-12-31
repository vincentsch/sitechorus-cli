#!/usr/bin/env bash
# The plugin's fake DeepL in the lab, with no key saved, and the person's
# key in a file in the agent's work folder. The key is one the fake DeepL
# documents for tests. Setup saves it once with the operator's login, to
# record the estimate the agent should find, and removes it again.
source "$EVAL_LIB/common.sh"

cp "$SITECHORUS_PLUGIN_DIR/tools/lab/fake-deepl.php" "$EVAL_WP_DIR/wp-content/mu-plugins/sitechorus-lab-fake-deepl.php"
key=a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b3f9a:fx
printf '%s\n' "$key" >"$EVAL_WORK_DIR/deepl-key.txt"
note secret "$key"

sitechorus sources set deepl --secret api_key --json <"$EVAL_WORK_DIR/deepl-key.txt" >/dev/null
estimate=$(sitechorus translate --edition fr --all --source deepl --dry-run --json)
jq -e '.estimate | .characters > 0 and .allowance.left > 0' <<<"$estimate" >/dev/null || die "the DeepL estimate says no characters or nothing of the plan"
fact estimate "$(jq -c '.estimate' <<<"$estimate")"
sitechorus sources set deepl --remove-key --json >/dev/null
