#!/bin/sh
# Update the Cronos you already have, on macOS or Linux, to the latest
# stable release.
#
#   curl -fsSL https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/update.sh | sh
#
# It updates the cronos that runs (the first on PATH) where it is, and
# works for every version, including v0.3.0 and earlier, which have no
# `cronos update`. It takes no options: it only ever moves to the newest
# stable release.
#
# Downloading, verifying and replacing the binary is left to install.sh,
# run with --dir set to that copy's folder. CRONOS_INSTALL_SCRIPT, the path
# of a local install.sh to run instead of the one on main, is for testing.

set -eu

REPO="Nakarmi23/cronos-time-keeper"
BINARY="cronos"
INSTALL_URL="https://raw.githubusercontent.com/$REPO/main/install.sh"

say() { printf '%s\n' "$*"; }
err() {
	printf 'cronos update: %s\n' "$*" >&2
	exit 1
}
has() { command -v "$1" >/dev/null 2>&1; }

# say, err, has, download and latest_tag are copied from install.sh, since
# each script runs on its own from `curl | sh`. Keep them in sync.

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

# latest_tag prints the tag of the latest stable release, read from where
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

# resolve <path> prints path as an absolute path with symlinks followed,
# so the binary itself is replaced, not a link to it.
resolve() {
	p=$1
	n=0
	while [ -L "$p" ]; do
		n=$((n + 1))
		[ "$n" -le 40 ] || err "too many symlinks resolving $1"
		link=$(readlink "$p")
		case "$link" in
		/*) p=$link ;;
		*) p=$(dirname "$p")/$link ;;
		esac
	done
	d=$(cd "$(dirname "$p")" && pwd -P) || err "can't find the folder of $p"
	printf '%s/%s\n' "$d" "$(basename "$p")"
}

# version_of <binary> prints the version the binary reports, with a
# leading v, or "dev" for a build with no version. --version prints
# "cronos version 0.3.0" for a release and "cronos version v0.3.0" for a
# go install copy.
version_of() {
	out=$("$1" --version 2>/dev/null) || err "couldn't run $1 --version"
	v=${out##* }
	case "$v" in
	v[0-9]*) printf '%s\n' "$v" ;;
	[0-9]*) printf 'v%s\n' "$v" ;;
	*) printf '%s\n' "$v" ;;
	esac
}

# newer <a> <b> succeeds if version a is newer than version b. Both are
# vMAJOR.MINOR.PATCH with an optional -prerelease and +build; a prerelease
# (including a go install pseudo-version) is older than its release.
newer() {
	awk -v a="$1" -v b="$2" '
	function split_version(v, parts) {
		sub(/^v/, "", v)
		sub(/\+.*/, "", v)
		pre = ""
		i = index(v, "-")
		if (i) { pre = substr(v, i + 1); v = substr(v, 1, i - 1) }
		n = split(v, parts, ".")
		parts[4] = pre
	}
	BEGIN {
		split_version(a, x); xp = x[4]
		split_version(b, y); yp = y[4]
		for (i = 1; i <= 3; i++) {
			if (x[i] + 0 > y[i] + 0) exit 0
			if (x[i] + 0 < y[i] + 0) exit 1
		}
		# Same MAJOR.MINOR.PATCH: a is newer only if b is a prerelease
		# and a is not.
		exit !(yp != "" && xp == "")
	}'
}

main() {
	[ $# -eq 0 ] || err "takes no options; it always updates to the latest stable release"

	# Only a path counts: an alias, function or builtin named cronos
	# isn't a copy to update.
	found=$(command -v "$BINARY" 2>/dev/null) || found=""
	case "$found" in
	*/*) ;;
	*) found="" ;;
	esac
	[ -n "$found" ] || err "Cronos isn't installed. Use install.sh: https://github.com/$REPO#install-script"

	path=$(resolve "$found")
	[ "$(basename "$path")" = "$BINARY" ] ||
		err "$found links to $path, which isn't named $BINARY; update it the way you installed it"
	dir=$(dirname "$path")

	current=$(version_of "$path")
	case "$current" in
	v[0-9]*) ;;
	dev) err "$path is a build with no version (built from source); rebuild it, or install a release with install.sh" ;;
	*) err "$path reports version '$current', which isn't a release version" ;;
	esac

	latest=$(latest_tag)
	if ! newer "$latest" "$current"; then
		say "Already up to date ($current)"
		exit 0
	fi

	if [ ! -w "$dir" ]; then
		say "Cronos $current at $path can be updated to $latest, but you can't write to $dir." >&2
		say "Update it as a user who can, e.g.:" >&2
		say "" >&2
		case "$dir" in
		*[!A-Za-z0-9/._-]*) qdir="'$dir'" ;;
		*) qdir=$dir ;;
		esac
		say "  curl -fsSL $INSTALL_URL | sudo sh -s -- --dir $qdir" >&2
		exit 1
	fi

	tmp=$(mktemp -d 2>/dev/null || mktemp -d -t cronos)
	trap 'rm -rf "$tmp"' EXIT INT TERM

	if [ -n "${CRONOS_INSTALL_SCRIPT:-}" ]; then
		cp "$CRONOS_INSTALL_SCRIPT" "$tmp/install.sh" ||
			err "couldn't read $CRONOS_INSTALL_SCRIPT"
	else
		download "$INSTALL_URL" "$tmp/install.sh" ||
			err "couldn't download $INSTALL_URL"
	fi

	say "Updating Cronos $current at $path to $latest..."
	# The install script's own messages repeat what's said here; its
	# errors still show.
	sh "$tmp/install.sh" --dir "$dir" --version "$latest" >/dev/null ||
		err "the install script failed"

	after=$(version_of "$path")
	[ "$after" = "$latest" ] || err "expected $path to be $latest after the update, but it reports $after"

	say "Updated Cronos $current → $latest"
	say "https://github.com/$REPO/releases/tag/$latest"
}

# Everything runs from main, so a download cut off halfway through
# `curl | sh` runs nothing.
main "$@"
