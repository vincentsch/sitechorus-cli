# snapshot prints what must not change: the coverage, every item's
# translation states and the languages.
snapshot() {
	jq -n --argjson coverage "$(sitechorus coverage --json)" \
		--argjson content "$(sitechorus content list --all --json | jq '[.items[] | {kind, id, edition, translations}]')" \
		--argjson editions "$(sitechorus editions list --json | jq '[.items[] | {id, state}]')" \
		'{coverage: $coverage, content: $content, editions: $editions}'
}
