# snapshot prints what must not change: the site's SiteChorus export
# without the time it was made, and the type, status, title, content and
# last change of every post, revisions and caches left out.
snapshot() {
	local export
	export=$(sitechorus export | jq -cS 'del(.exported_at)')
	jq -n --argjson export "$export" \
		--arg posts "$(wp_lab db query "SELECT ID, post_type, post_status, MD5(post_title), MD5(post_content), post_modified_gmt FROM $(wp_lab db prefix)posts WHERE post_type NOT IN ('revision', 'oembed_cache', 'customize_changeset') ORDER BY ID" --skip-column-names)" \
		'{export: $export, posts: $posts}'
}
