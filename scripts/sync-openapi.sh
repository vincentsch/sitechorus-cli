#!/usr/bin/env bash
# Refresh the copies of the plugin's contract files from a plugin checkout
# (default ../sitechorus, or SITECHORUS_PLUGIN_DIR): the OpenAPI document
# the fake site follows, and the ability table the MCP tools are compared
# with. Each copy gets a source note naming the last plugin commit that
# changed the file.
set -euo pipefail
cd "$(dirname "$0")/.."
plugin=${SITECHORUS_PLUGIN_DIR:-../sitechorus}

# The last plugin commit that changed a file, with a note when the
# checkout has uncommitted changes to it.
plugin_commit() {
	local file=$1 commit
	commit=$(git -C "$plugin" log -1 --format=%H -- "$file")
	if [ -n "$(git -C "$plugin" status --porcelain -- "$file")" ]; then
		commit="$commit (with uncommitted changes)"
	fi
	printf '%s' "$commit"
}

if [ ! -f "$plugin/docs/openapi.json" ]; then
	echo "No plugin checkout with docs/openapi.json at $plugin. Set SITECHORUS_PLUGIN_DIR." >&2
	exit 1
fi
if [ ! -f "$plugin/src/Abilities/AbilityTable.php" ]; then
	echo "No src/Abilities/AbilityTable.php in the plugin checkout at $plugin. Use a checkout with the WordPress Abilities (SITECHORUS_PLUGIN_DIR)." >&2
	exit 1
fi

openapi_commit=$(plugin_commit docs/openapi.json)
abilities_commit=$(plugin_commit src/Abilities/AbilityTable.php)

cp "$plugin/docs/openapi.json" internal/fakesite/testdata/openapi.json
cat > internal/fakesite/testdata/openapi.source <<SOURCE
Copied from the SiteChorus plugin repository, docs/openapi.json.
Plugin commit: $openapi_commit
Refresh with: make sync-openapi
SOURCE

mkdir -p internal/mcp/testdata
cp "$plugin/src/Abilities/AbilityTable.php" internal/mcp/testdata/AbilityTable.php
cat > internal/mcp/testdata/AbilityTable.source <<SOURCE
Copied from the SiteChorus plugin repository, src/Abilities/AbilityTable.php.
Plugin commit: $abilities_commit
Refresh with: make sync-openapi
SOURCE

echo "Copied openapi.json from plugin commit $openapi_commit."
echo "Copied AbilityTable.php from plugin commit $abilities_commit."
