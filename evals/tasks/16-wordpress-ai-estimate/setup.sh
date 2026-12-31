#!/usr/bin/env bash
# Switch on the plugin's fake AI client, so WordPress AI is ready without a
# real provider, and record the estimate the agent should find. The plugin
# reports WordPress AI as not checked yet (ready null) until a test or an
# estimate checks it; setup's estimate does, so the agent finds it ready.
source "$EVAL_LIB/common.sh"

cp "$SITECHORUS_PLUGIN_DIR/tools/lab/fake-ai-client.php" "$EVAL_WP_DIR/wp-content/mu-plugins/sitechorus-fake-ai-client.php"
ready=$(sitechorus sources show wordpress-ai --json | jq -r '.ready')
[ "$ready" != false ] || die "WordPress AI is not ready with the fake AI client"
estimate=$(sitechorus translate --edition fr --all --source wordpress-ai --dry-run --json)
[ "$(sitechorus sources show wordpress-ai --json | jq -r '.ready')" = true ] || die "WordPress AI is not ready after the estimate checked it"
fact estimate "$(jq -c '.estimate' <<<"$estimate")"
