#!/usr/bin/env bash
# Rehearse a release on this computer, with real programs and without
# uploading anything:
#
# 1. make build-all without VERSION stops with its message;
# 2. make build-all builds a test version whose archives a local address
#    serves, and sorts the files by where they go;
# 3. a local HTTP server stands in for the website (/cli/) and the GitHub
#    releases (/files/v<version>/), where an older version is too;
# 4. the older version is installed by its name, update --check names the
#    newer one, and the command it prints installs it;
# 5. INSTALL_VERSION goes back to the older version, and the installer works
#    with a manifest.json the website does not have yet;
# 6. a changed archive and a wrong checksum are refused, and the installed
#    program stays as it was;
# 7. update --check without a network connection exits 2, and taking the
#    program away leaves nothing behind.
#
# internal/release/installer_test.go covers the installer's other failures
# with stand-in programs. Needs bash, curl, python3 (for the local server),
# tar, unzip and go. Run it with `make release-check`.
set -euo pipefail
cd "$(dirname "$0")/.."

version=0.9.0
older=0.8.0
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sitechorus-release-check.XXXXXXXX")
server_pid=
cleanup() {
	if [ -n "$server_pid" ]; then
		kill "$server_pid" 2>/dev/null || true
		wait "$server_pid" 2>/dev/null || true
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT

say() { printf '==> %s\n' "$*" >&2; }
fail() {
	printf 'FAILED: %s\n' "$*" >&2
	exit 1
}
expect_in() {
	local file=$1 text=$2
	grep -F -- "$text" "$file" >/dev/null || {
		cat "$file" >&2
		fail "expected \"$text\" in $(basename "$file")"
	}
}

sums() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

for tool in curl python3 go tar unzip; do
	command -v "$tool" >/dev/null || fail "$tool is needed."
done

say "make build-all without VERSION stops"
if make -s build-all VERSION= >"$tmp/no-version.log" 2>&1; then
	fail "make build-all without VERSION succeeded"
fi
expect_in "$tmp/no-version.log" "Set VERSION, for example make build-all VERSION=0.2.0."

port=$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')
base="http://127.0.0.1:$port/cli/"
downloads="http://127.0.0.1:$port/files/"

say "make build-all VERSION=$version DOWNLOADS_URL=$downloads"
make -s build-all VERSION="$version" DOWNLOADS_URL="$downloads" DIST="$tmp/dist" >"$tmp/build.log"
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; arm64 | aarch64) arch=arm64 ;; *) fail "unsupported machine $(uname -m)" ;; esac
(cd "$tmp/dist" && find . -type f | LC_ALL=C sort) >"$tmp/dist.list"
LC_ALL=C sort >"$tmp/dist.want" <<WANT
./github/SHA256SUMS
./github/sitechorus_${version}_darwin_amd64.tar.gz
./github/sitechorus_${version}_darwin_arm64.tar.gz
./github/sitechorus_${version}_linux_amd64.tar.gz
./github/sitechorus_${version}_linux_arm64.tar.gz
./github/sitechorus_${version}_windows_amd64.zip
./github/sitechorus_${version}_windows_arm64.zip
./website/cli/install.sh
./website/cli/manifest.json
WANT
diff "$tmp/dist.want" "$tmp/dist.list" >&2 || fail "build-all did not write exactly the release files"
[ "$(wc -l <"$tmp/dist/github/SHA256SUMS")" -eq 6 ] || fail "SHA256SUMS does not list six archives"
(cd "$tmp/dist/github" && sums -c SHA256SUMS >/dev/null) || fail "SHA256SUMS does not match the archives"
cmp -s scripts/install.sh "$tmp/dist/website/cli/install.sh" || fail "the website's install.sh is not scripts/install.sh"
python3 - "$tmp/dist/website/cli/manifest.json" "$tmp/dist/github/SHA256SUMS" "$version" "$downloads" <<'PY' || fail "manifest.json is wrong"
import json, sys
m = json.load(open(sys.argv[1]))
sums = {name: digest for digest, name in (line.split() for line in open(sys.argv[2]))}
version, downloads = sys.argv[3], sys.argv[4]
assert m["name"] == "sitechorus" and m["version"] == version, m
assert m["released_at"].endswith("Z"), m["released_at"]
assert sorted(m["assets"]) == sorted(f"{o}_{a}" for o in ("linux", "darwin", "windows") for a in ("amd64", "arm64")), m["assets"]
for key, asset in m["assets"].items():
    name = f"sitechorus_{version}_{key}" + (".zip" if key.startswith("windows") else ".tar.gz")
    assert asset == {"url": f"{downloads}v{version}/{name}", "sha256": sums[name]}, asset
PY
folder="sitechorus_${version}_${os}_${arch}"
archive="$folder.tar.gz"
tar -tzf "$tmp/dist/github/$archive" >"$tmp/archive.list"
unzip -l "$tmp/dist/github/sitechorus_${version}_windows_amd64.zip" >"$tmp/zip.list"
for entry in README.md LICENSE THIRD_PARTY_NOTICES.md skill/SKILL.md; do
	expect_in "$tmp/archive.list" "$folder/$entry"
	expect_in "$tmp/zip.list" "sitechorus_${version}_windows_amd64/$entry"
done
expect_in "$tmp/archive.list" "$folder/sitechorus"
expect_in "$tmp/zip.list" "sitechorus_${version}_windows_amd64/sitechorus.exe"
tar -xOzf "$tmp/dist/github/$archive" "$folder/THIRD_PARTY_NOTICES.md" | cmp -s - THIRD_PARTY_NOTICES.md ||
	fail "the archive's THIRD_PARTY_NOTICES.md is not the repository's"

say "serving $version and a stand-in for $older"
old_folder="sitechorus_${older}_${os}_${arch}"
mkdir -p "$tmp/www/cli" "$tmp/www/files/v$version" "$tmp/www/files/v$older" "$tmp/old/$old_folder"
cp "$tmp/dist/website/cli/"* "$tmp/www/cli/"
cp "$tmp/dist/github/"* "$tmp/www/files/v$version/"
CGO_ENABLED=0 go build -trimpath -ldflags "-X github.com/vincentsch/sitechorus-cli/internal/version.Version=$older" \
	-o "$tmp/old/$old_folder/sitechorus" ./cmd/sitechorus
tar -czf "$tmp/www/files/v$older/$old_folder.tar.gz" -C "$tmp/old" "$old_folder"
(cd "$tmp/www/files/v$older" && sums "$old_folder.tar.gz" >SHA256SUMS)
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$tmp/www" >"$tmp/server.log" 2>&1 &
server_pid=$!
for _ in $(seq 1 50); do
	curl -fsS "${base}manifest.json" >/dev/null 2>&1 && break
	sleep 0.1
done
curl -fsS "${base}manifest.json" >/dev/null || fail "the local server did not start"

# Everything below runs with a home folder of its own.
mkdir "$tmp/home"
install_dir="$tmp/install dir/bin"
export HOME="$tmp/home" SITECHORUS_INSTALL_DIR="$install_dir" SITECHORUS_RELEASES_URL="$base" SITECHORUS_DOWNLOADS_URL="$downloads"
installed() {
	"$install_dir/sitechorus" version >"$tmp/version.log"
	expect_in "$tmp/version.log" "sitechorus $1 "
	[ "$(ls -A "$install_dir")" = sitechorus ] || fail "the installer left more than the program in $install_dir"
}

say "a clean install of $older by its name"
INSTALL_VERSION="v$older" sh scripts/install.sh >"$tmp/install.log" 2>&1 ||
	{ cat "$tmp/install.log" >&2; fail "the installer failed"; }
expect_in "$tmp/install.log" "Installed sitechorus $older"
expect_in "$tmp/install.log" "is not on your PATH"
installed "$older"

say "update --check names $version, and its command installs it"
"$install_dir/sitechorus" update --check >"$tmp/older.log"
expect_in "$tmp/older.log" "sitechorus $version is newer than your $older."
expect_in "$tmp/older.log" "Install it with: curl -fsSL ${base}install.sh | SITECHORUS_RELEASES_URL=$base sh"
"$install_dir/sitechorus" update --check --json >"$tmp/older.json"
python3 -c 'import json, sys; v = json.load(open(sys.argv[1])); assert v["available"] is True and v["latest"] == sys.argv[2], v' "$tmp/older.json" "$version" ||
	fail "update --check --json does not report the newer version"
sh -c "$(sed -n 's/^Install it with: //p' "$tmp/older.log")" >"$tmp/update.log" 2>&1 ||
	{ cat "$tmp/update.log" >&2; fail "the printed command failed"; }
expect_in "$tmp/update.log" "Installed sitechorus $version"
installed "$version"
"$install_dir/sitechorus" update --check >"$tmp/newest.log"
expect_in "$tmp/newest.log" "sitechorus $version is the newest version."
if LC_ALL=C grep -aqF -- "$PWD" "$install_dir/sitechorus"; then
	fail "the program names the folder it was built in"
fi

say "back to $older, and to $version with a manifest the website does not have yet"
INSTALL_VERSION="$older" sh scripts/install.sh >"$tmp/back.log" 2>&1 ||
	{ cat "$tmp/back.log" >&2; fail "going back to $older failed"; }
installed "$older"
SITECHORUS_RELEASES_URL="file://$tmp/dist/website/cli/" sh "$tmp/dist/website/cli/install.sh" >"$tmp/local.log" 2>&1 ||
	{ cat "$tmp/local.log" >&2; fail "the installer failed with a local manifest.json"; }
installed "$version"

say "a changed archive and a wrong checksum are refused"
cp "$install_dir/sitechorus" "$tmp/installed-before"
refused() {
	if "$@" >"$tmp/refused.log" 2>&1; then
		fail "the installer accepted a wrong checksum"
	fi
	expect_in "$tmp/refused.log" "Checksum mismatch for sitechorus_"
	expect_in "$tmp/refused.log" "Nothing was changed."
	cmp -s "$tmp/installed-before" "$install_dir/sitechorus" || fail "the refused install changed the installed program"
	installed "$version"
}
head -c 100000 "$tmp/dist/github/$archive" >"$tmp/www/files/v$version/$archive"
refused sh scripts/install.sh
printf '%064d  %s\n' 0 "$old_folder.tar.gz" >"$tmp/www/files/v$older/SHA256SUMS"
refused env INSTALL_VERSION="$older" sh scripts/install.sh

say "update --check without a network connection"
kill "$server_pid"
wait "$server_pid" 2>/dev/null || true
server_pid=
set +e
"$install_dir/sitechorus" update --check >"$tmp/offline.log" 2>&1
status=$?
set -e
[ "$status" -eq 2 ] || fail "update --check offline exited $status, want 2"
expect_in "$tmp/offline.log" "Could not check for updates"

say "taking the program away leaves nothing behind"
mv "$install_dir/sitechorus" "$tmp/taken-away"
left=$(find "$tmp/home" "$install_dir" -type f)
[ -z "$left" ] || fail "left behind: $left"

echo "Release check passed: build-all for six platforms, install by name, update with the printed command, going back, refused checksums, offline and removal. Nothing was uploaded."
