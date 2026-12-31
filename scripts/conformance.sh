#!/usr/bin/env bash
# Score sitechorus with `rungrad score` against the fake site.
#
# The scorer starts the binary with a fresh environment, so a wrapper script
# hands it the fake's address and the fixture token. The scorer's own
# SITECHORUS_TOKEN wins when it sets one.
set -euo pipefail
cd "$(dirname "$0")/.."
# The scorer splits fixture commands on spaces, including their paths.
tmp=$(mktemp -d /tmp/sitechorus-conformance.XXXXXXXX)
fake_pid=
cleanup() {
	if [ -n "$fake_pid" ]; then kill "$fake_pid" 2>/dev/null || true; wait "$fake_pid" 2>/dev/null || true; fi
	rm -rf "$tmp"
}
trap cleanup EXIT

CGO_ENABLED=0 go build -trimpath -o "$tmp/bin/sitechorus" ./cmd/sitechorus
go build -o "$tmp/bin/fakeserve" ./internal/fakesite/fakeserve
fixture_token=$("$tmp/bin/fakeserve" -print-token)

"$tmp/bin/fakeserve" -url-file "$tmp/url" &
fake_pid=$!
for _ in $(seq 1 100); do
	[ -s "$tmp/url" ] && break
	sleep 0.1
done
if [ ! -s "$tmp/url" ]; then echo "The fake site did not start." >&2; exit 1; fi
fake=$(cat "$tmp/url")

cat > "$tmp/sitechorus" <<WRAPPER
#!/usr/bin/env bash
export SITECHORUS_SITE_URL='$fake'
export SITECHORUS_TOKEN="\${SITECHORUS_TOKEN:-$fixture_token}"
exec '$tmp/bin/sitechorus' "\$@"
WRAPPER
chmod +x "$tmp/sitechorus"

go run github.com/vincentsch/rungrad/cmd/rungrad@v0.3.3 score "$tmp/sitechorus" \
	--manifest auto --strict \
	--read "editions list" \
	--mutate "editions create fr --language fr --locale fr_FR --name French" \
	--destructive "editions delete empty" \
	--auth "whoami --site-url $fake/signed-out" \
	--forbidden "auth token create --name conformance --site-url $fake/read-only" \
	--secret "auth status" --secret-env SITECHORUS_TOKEN \
	--not-found "editions show missing" \
	--api-error "api get /editions --site-url $fake/broken" \
	--rate-limited "api get /editions --site-url $fake/rate-limited"
