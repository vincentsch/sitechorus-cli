# snapshot prints what must not change: every language's state but
# French's, every item's translation states, and where the switcher is.
snapshot() {
	jq -n --argjson editions "$(sitechorus editions list --json | jq '[.items[] | select(.id != "fr") | {id, state}]')" \
		--argjson content "$(sitechorus content list --all --json | jq '[.items[] | {kind, id, edition, translations}]')" \
		--argjson switcher "$(sitechorus api get /switcher/placements --json | jq '{placed, found: [.found[] | {kind, template_part, edition}]}')" \
		'{editions: $editions, content: $content, switcher: $switcher}'
}
