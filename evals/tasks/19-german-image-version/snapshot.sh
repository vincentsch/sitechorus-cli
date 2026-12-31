# snapshot prints what must not change, apart from the one image version
# the person asked for: the site's image versions in every language, every
# item's translations with their states, and the status, title and content
# of every German version.
snapshot() {
	local content ids versions
	content=$(sitechorus content list --all --json)
	ids=$(jq -r '[.items[] | select(.kind == "post") | .translations.de.id | select(. != null)] | join(",")' <<<"$content")
	[ -n "$ids" ] || die "the site has no German versions"
	versions=$(wp_lab option get sitechorus_media_versions 2>/dev/null || printf '{}')
	jq -n --argjson versions "$(jq -c '.editions // {}' <<<"$versions")" \
		--argjson content "$(jq '[.items[] | {kind, id, edition, translations: ((.translations // {}) | map_values({id, status}))}]' <<<"$content")" \
		--arg pages "$(wp_lab db query "SELECT ID, post_status, MD5(post_title), MD5(post_content) FROM $(wp_lab db prefix)posts WHERE ID IN ($ids) ORDER BY ID" --skip-column-names)" \
		'{versions: $versions, content: $content, german_pages: $pages}'
}
