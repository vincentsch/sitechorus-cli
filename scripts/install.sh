#!/bin/sh
# Install sitechorus on macOS or Linux, update it, or go back to an older
# version.
#
#   curl -fsSL https://www.sitechorus.com/cli/install.sh | sh
#   curl -fsSL https://www.sitechorus.com/cli/install.sh | INSTALL_VERSION=0.1.0 sh
#
# INSTALL_VERSION           the version to install (default: the newest, from manifest.json)
# SITECHORUS_INSTALL_DIR    the folder for the program (default ~/.local/bin)
# SITECHORUS_RELEASES_URL   where manifest.json is (default https://www.sitechorus.com/cli/)
# SITECHORUS_DOWNLOADS_URL  where the versions manifest.json does not name are
#                           (default: the GitHub releases of sitechorus)
#
# The archive must have the checksum that manifest.json names. For a version
# that manifest.json does not name, the checksum comes from the SHA256SUMS of
# that version's GitHub release. The new program must also start and report
# its version before it takes the place of the old one, so after any failure
# the sitechorus you had is still there. Only the program is installed.
set -eu

die() {
	printf 'sitechorus install: %s\n' "$*" >&2
	exit 1
}

# fetch <address> <file>. From an https address it follows only https.
fetch() {
	case "$1" in
	https://*) curl -fsSL --proto '=https' --tlsv1.2 --connect-timeout 20 --retry 2 "$1" -o "$2" ;;
	*) curl -fsSL --connect-timeout 20 --retry 2 "$1" -o "$2" ;;
	esac
}

# field <name> <JSON without white space>: the text of a field.
field() {
	printf '%s\n' "$2" | sed -n 's/.*"'"$1"'":"\([^"]*\)".*/\1/p'
}

checksum() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{ print $1 }'
	else
		shasum -a 256 "$1" | awk '{ print $1 }'
	fi
}

cleanup() {
	[ -z "$tmp" ] || rm -rf "$tmp"
	[ -z "$new" ] || rm -f "$new"
}

# The script runs from its last line, so a download of it that broke off
# does nothing.
main() {
	base=${SITECHORUS_RELEASES_URL:-https://www.sitechorus.com/cli/}
	base="${base%/}/"
	downloads=${SITECHORUS_DOWNLOADS_URL:-https://github.com/vincentsch/sitechorus-cli/releases/download/}
	downloads="${downloads%/}/"
	dir=${SITECHORUS_INSTALL_DIR:-"$HOME/.local/bin"}

	for tool in curl tar sed awk; do
		command -v "$tool" >/dev/null 2>&1 || die "$tool is needed."
	done
	command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
		die "sha256sum or shasum is needed to check the download."

	case "$(uname -s)" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) die "This installer covers macOS and Linux, not $(uname -s). Archives for Windows are on https://github.com/vincentsch/sitechorus-cli/releases." ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "Unsupported architecture: $(uname -m). Releases cover amd64 and arm64." ;;
	esac

	tmp= new=
	trap cleanup EXIT
	trap 'exit 130' HUP INT TERM
	tmp=$(mktemp -d "${TMPDIR:-/tmp}/sitechorus-install.XXXXXXXX") || die "Cannot create a temporary folder."

	version=${INSTALL_VERSION:-}
	version=${version#v}
	manifest= newest=
	if fetch "${base}manifest.json" "$tmp/manifest.json" 2>"$tmp/manifest.error"; then
		manifest=$(tr -d '[:space:]' <"$tmp/manifest.json")
		newest=$(field version "$manifest")
	elif [ -z "$version" ]; then
		cat "$tmp/manifest.error" >&2
		die "Could not download ${base}manifest.json. Check your connection. Nothing was changed."
	fi
	if [ -z "$version" ]; then
		version=$newest
		[ -n "$version" ] || die "${base}manifest.json names no version. Nothing was changed."
	fi
	case "$version" in
	*[!0-9A-Za-z.-]* | [!0-9]*) die "\"$version\" is not a version. Use one such as 0.1.0. Nothing was changed." ;;
	esac

	folder="sitechorus_${version}_${os}_${arch}"
	archive="$folder.tar.gz"
	if [ "$version" = "$newest" ]; then
		asset=$(printf '%s\n' "$manifest" | sed -n 's/.*"'"${os}_${arch}"'":{\([^}]*\)}.*/\1/p')
		url=$(field url "$asset")
		expected=$(field sha256 "$asset")
		source="${base}manifest.json"
	else
		url="${downloads}v${version}/${archive}"
		source="${downloads}v${version}/SHA256SUMS"
		fetch "$source" "$tmp/SHA256SUMS" ||
			die "Could not download $source. Check that version $version exists. Nothing was changed."
		expected=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/SHA256SUMS")
	fi
	[ -n "$url" ] || die "$source has no archive for $os/$arch. Nothing was changed."
	case "$expected" in
	*[!0-9a-f]*) expected= ;;
	esac
	[ "${#expected}" -eq 64 ] || die "$source has no checksum for $archive. Nothing was changed."

	printf 'Downloading sitechorus %s for %s/%s\n' "$version" "$os" "$arch"
	fetch "$url" "$tmp/$archive" || die "Could not download $url. Nothing was changed."
	actual=$(checksum "$tmp/$archive")
	[ "$expected" = "$actual" ] ||
		die "Checksum mismatch for $archive: $source says $expected, the download has $actual. Nothing was changed."
	tar -xzf "$tmp/$archive" -C "$tmp" "$folder/sitechorus" || die "Could not unpack $archive. Nothing was changed."

	mkdir -p "$dir" 2>/dev/null || die "Cannot create $dir. Set SITECHORUS_INSTALL_DIR to a folder you can write to."
	[ -w "$dir" ] || die "Cannot write to $dir. Set SITECHORUS_INSTALL_DIR to a folder you can write to."
	[ ! -d "$dir/sitechorus" ] || die "$dir/sitechorus is a folder. Set SITECHORUS_INSTALL_DIR to another folder."
	# The new program is copied next to the old one and started there first,
	# so that the switch is one rename of a program that works.
	new="$dir/.sitechorus.new.$$"
	cp "$tmp/$folder/sitechorus" "$new" || die "Cannot write to $dir. Nothing was changed."
	chmod 755 "$new" || die "Cannot make the program in $dir executable. Nothing was changed."
	reported=$("$new" version </dev/null) || die "sitechorus $version does not start on this computer. Nothing was changed."
	case "$reported" in
	"sitechorus $version "*) ;;
	*) die "The archive for $version holds another program, which reports: $reported. Nothing was changed." ;;
	esac
	mv -f "$new" "$dir/sitechorus" || die "Cannot replace $dir/sitechorus. Nothing was changed."
	new=

	printf 'Installed %s\n' "$reported"
	printf 'Location: %s/sitechorus\n' "$dir"
	found=$(command -v sitechorus 2>/dev/null || true)
	case ":$PATH:" in
	*":$dir:"*)
		if [ -n "$found" ] && [ "$found" != "$dir/sitechorus" ]; then
			printf 'Note: your shell finds another sitechorus first: %s\n' "$found"
		fi
		;;
	*)
		printf 'Note: %s is not on your PATH. Add it, for example:\n' "$dir"
		printf '  export PATH="%s:$PATH"\n' "$dir"
		;;
	esac
}

main "$@"
