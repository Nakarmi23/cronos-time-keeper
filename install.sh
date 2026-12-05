#!/bin/sh
# Install Cronos on macOS or Linux from the GitHub release.
#
#   curl -fsSL https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/install.sh | sh
#
# Options (as flags after `sh -s --`, or as environment variables):
#   -v, --version <tag>   release to install, e.g. v0.1.0   CRONOS_VERSION
#   -d, --dir <path>      where to put cronos               CRONOS_INSTALL_DIR
#                         (default: ~/.local/bin)
#
# The archive is checked against the release's checksums.txt before
# anything is installed.

set -eu

REPO="Nakarmi23/cronos-time-keeper"
BINARY="cronos"

say() { printf '%s\n' "$*"; }
err() {
	printf 'cronos install: %s\n' "$*" >&2
	exit 1
}
has() { command -v "$1" >/dev/null 2>&1; }

usage() {
	cat <<EOF
Install Cronos from https://github.com/$REPO/releases

Usage: install.sh [-v <tag>] [-d <dir>]

  -v, --version <tag>  release to install, e.g. v0.1.0 (default: latest)
  -d, --dir <path>     install directory (default: ~/.local/bin)
  -h, --help           show this help

Environment: CRONOS_VERSION, CRONOS_INSTALL_DIR
EOF
}

# download <url> <file>
download() {
	if has curl; then
		curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
	elif has wget; then
		wget -q --https-only -O "$2" "$1"
	else
		err "needs curl or wget"
	fi
}

# latest_tag prints the tag of the latest release, read from where
# /releases/latest redirects to, so it needs no API call or JSON parser.
latest_tag() {
	url="https://github.com/$REPO/releases/latest"
	if has curl; then
		final=$(curl -fsSLI --proto '=https' --tlsv1.2 -o /dev/null -w '%{url_effective}' "$url")
	else
		final=$(wget -q --https-only --max-redirect=5 -S --spider "$url" 2>&1 |
			sed -n 's/^ *[Ll]ocation: *//p' | tail -n 1 | tr -d '\r')
	fi
	tag=${final##*/}
	case "$tag" in
	v[0-9]*) printf '%s\n' "$tag" ;;
	*) err "couldn't find the latest release (got '$final')" ;;
	esac
}

detect_os() {
	case "$(uname -s)" in
	Darwin) echo darwin ;;
	Linux) echo linux ;;
	MINGW* | MSYS* | CYGWIN*) err "on Windows, use install.ps1 (see the README)" ;;
	*) err "unsupported OS: $(uname -s)" ;;
	esac
}

detect_arch() {
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) err "unsupported architecture: $(uname -m)" ;;
	esac
	# An x86_64 shell under Rosetta on Apple silicon still gets the
	# native build.
	if [ "$arch" = amd64 ] && [ "$(uname -s)" = Darwin ] &&
		[ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 1 ]; then
		arch=arm64
	fi
	echo "$arch"
}

# sha256 <file> prints the file's SHA-256.
sha256() {
	if has sha256sum; then
		sha256sum "$1" | cut -d ' ' -f 1
	elif has shasum; then
		shasum -a 256 "$1" | cut -d ' ' -f 1
	else
		err "needs sha256sum or shasum to verify the download"
	fi
}

main() {
	version=${CRONOS_VERSION:-}
	dir=${CRONOS_INSTALL_DIR:-$HOME/.local/bin}

	while [ $# -gt 0 ]; do
		case "$1" in
		-v | --version)
			[ $# -ge 2 ] || err "$1 needs a value"
			version=$2
			shift 2
			;;
		-d | --dir)
			[ $# -ge 2 ] || err "$1 needs a value"
			dir=$2
			shift 2
			;;
		-h | --help)
			usage
			exit 0
			;;
		*) err "unknown option: $1 (see --help)" ;;
		esac
	done

	os=$(detect_os)
	arch=$(detect_arch)

	if [ -z "$version" ]; then
		version=$(latest_tag)
	fi
	case "$version" in
	v*) ;;
	*) version="v$version" ;;
	esac

	archive="${BINARY}_${version#v}_${os}_${arch}.tar.gz"
	base="https://github.com/$REPO/releases/download/$version"

	tmp=$(mktemp -d 2>/dev/null || mktemp -d -t cronos)
	trap 'rm -rf "$tmp"' EXIT INT TERM

	say "Downloading Cronos $version for $os/$arch..."
	download "$base/$archive" "$tmp/$archive" ||
		err "couldn't download $base/$archive"
	download "$base/checksums.txt" "$tmp/checksums.txt" ||
		err "couldn't download $base/checksums.txt"

	want=$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")
	[ -n "$want" ] || err "$archive isn't listed in checksums.txt"
	got=$(sha256 "$tmp/$archive")
	[ "$want" = "$got" ] || err "checksum mismatch for $archive (want $want, got $got)"

	tar -xzf "$tmp/$archive" -C "$tmp" "$BINARY"

	mkdir -p "$dir" || err "couldn't create $dir"
	[ -w "$dir" ] || err "can't write to $dir; pick another with --dir, or run with sudo"
	# Copy then rename, so a running cronos is never left half-written.
	cp "$tmp/$BINARY" "$dir/.$BINARY.new"
	chmod 755 "$dir/.$BINARY.new"
	mv -f "$dir/.$BINARY.new" "$dir/$BINARY"

	say "Installed $("$dir/$BINARY" --version 2>/dev/null || echo "$BINARY $version") to $dir/$BINARY"

	case ":$PATH:" in
	*":$dir:"*) ;;
	*)
		say ""
		say "$dir is not on your PATH. Add it in your shell's profile:"
		say ""
		say "  export PATH=\"$dir:\$PATH\""
		;;
	esac
}

# Everything runs from main, so a download cut off halfway through
# `curl | sh` runs nothing.
main "$@"
