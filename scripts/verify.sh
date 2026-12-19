#!/bin/sh
# Checks a release's files: scripts/verify.sh FOLDER v1.4.0
# The signature is by a key in install.sh, over this version, and the archives
# are those that were signed.

set -eu
dir=$1 tag=$2 here=$(dirname "$0")
eval "$(sed -n '/^SIGNERS=/,/"$/p' "$here/../install.sh")"
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
echo "$SIGNERS" | sed 's/^/opsie /' >"$tmp"
ssh-keygen -Y verify -f "$tmp" -I opsie -n opsie-release -s "$dir/checksums.txt.sig" <"$dir/checksums.txt"
[ "$(head -n 1 "$dir/checksums.txt")" = "# opsie $tag" ] || {
	echo "the checksums aren't of $tag" >&2
	exit 1
}
cd "$dir"
sed 1d checksums.txt | sha256sum -c -
