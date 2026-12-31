# Helpers for the theme's texts. A scan runs in the background through
# Action Scheduler, which WP-Cron starts on requests to the site, so
# nothing reads the texts before GET /strings/scan says the scan is done.

# scan_status prints never, queued, running or done.
scan_status() { sitechorus api get /strings/scan --json | jq -r .status; }

# wait_for_scan waits up to five minutes for a queued or running scan to
# finish, loading the home page like a visitor so WP-Cron runs, and prints
# the final status.
wait_for_scan() {
	local status i
	for i in $(seq 1 60); do
		status=$(scan_status)
		case "$status" in
		queued | running) ;;
		*) break ;;
		esac
		curl -fsS -o /dev/null "$EVAL_SITE/" || true
		sleep 5
	done
	printf '%s\n' "$status"
}

# button_texts prints the theme's texts marked as button texts in an
# edition's list: their context starts with "Button text".
button_texts() {
	sitechorus strings list --edition "$1" --all --json |
		jq -c '[.items[] | select(.source.kind == "theme" and ((.context // "") | startswith("Button text")))]'
}

# snapshot prints what must not change: every language's state, every
# item's translation states and the site texts.
snapshot() {
	jq -n --argjson editions "$(sitechorus editions list --json | jq '[.items[] | {id, state}]')" \
		--argjson content "$(sitechorus content list --all --json | jq '[.items[] | {kind, id, edition, translations}]')" \
		--argjson texts "$(sitechorus site-texts get --json)" \
		'{editions: $editions, content: $content, texts: $texts}'
}
