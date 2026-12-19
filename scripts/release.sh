#!/bin/sh
# Builds, signs and publishes a release. It's done here and not by GitHub, so
# that whoever gets into the GitHub account can't make one: the key that signs
# it is never there.
#
#   scripts/release.sh build   v1.4.0            only build, into dist/
#   scripts/release.sh publish v1.4.0 NOTES.md   build, sign, and put it on GitHub
#
# The notes are a list: `opsie update` shows its bullets to whoever updates.

set -eu
cd "$(dirname "$0")/.."

fail() {
	echo "release: $*" >&2
	exit 1
}

cmd=${1:-} tag=${2:-} notes=${3:-}
echo "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail "the second word is the version, like v1.4.0"

# build makes the same files anywhere, so that CI can tell whether what was
# published comes from this source.
build() {
	go=$(awk '$1 == "go" { print $2 }' go.mod)
	when=$(git log -1 --format=%ct)
	rm -rf dist
	for arch in amd64 arm64; do
		dir=dist/$arch
		mkdir -p "$dir"
		GOTOOLCHAIN="go$go" GOFLAGS='' CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -buildvcs=false \
			-ldflags "-s -w -X main.version=$tag -X main.channel=release" -o "$dir/opsie" ./cmd/opsie
		cp LICENSE README.md "$dir/"
		chmod 644 "$dir/LICENSE" "$dir/README.md"
		chmod 755 "$dir/opsie"
		# No version in the name, so releases/latest/download/<name> is always
		# the newest.
		tar -C "$dir" --owner=0 --group=0 --numeric-owner --mtime="@$when" -cf - LICENSE README.md opsie |
			gzip -9n >"dist/opsie_linux_$arch.tar.gz"
	done
	# The version is signed along with the files: an older release, signed and
	# all, can't be passed off as this one.
	(
		cd dist
		echo "# opsie $tag"
		sha256sum opsie_linux_amd64.tar.gz opsie_linux_arm64.tar.gz
	) >dist/checksums.txt
}

sign() {
	key=${OPSIE_SIGNING_KEY:-$(git config user.signingkey)}
	[ -n "$key" ] || fail "no key to sign with: set OPSIE_SIGNING_KEY, or git's user.signingkey"
	grep -qF "$(awk '{ print $2 }' "${key%.pub}.pub")" internal/update/signature.go ||
		fail "opsie doesn't know the key $key, so no one could install this"
	rm -f dist/checksums.txt.sig
	ssh-keygen -q -Y sign -n opsie-release -f "$key" dist/checksums.txt
}

case $cmd in
build)
	build
	;;
publish)
	[ -f "$notes" ] || fail "the third word is the file with the notes"
	[ "$(git branch --show-current)" = main ] || fail "releases are made from main"
	[ -z "$(git status --porcelain)" ] || fail "there are changes that aren't committed"
	git fetch -q origin main
	git merge-base --is-ancestor origin/main HEAD || fail "main on GitHub has commits that aren't here"
	for c in $(git rev-list origin/main..HEAD); do
		git verify-commit "$c" 2>/dev/null || fail "commit $c isn't signed"
	done
	[ -z "$(git ls-remote --tags origin "refs/tags/$tag")" ] || fail "$tag is on GitHub already"

	make check
	build
	sign
	scripts/verify.sh dist "$tag"

	git verify-tag "$tag" 2>/dev/null || git tag -s "$tag" -m "opsie $tag"
	[ "$(git rev-parse "$tag^{commit}")" = "$(git rev-parse HEAD)" ] || fail "$tag is another commit"
	# First the release, whole, and then main: the install script on main may
	# ask for something only the new release has.
	git push origin "$tag"
	gh release create "$tag" --verify-tag --draft --title "$tag" --notes-file "$notes" \
		dist/opsie_linux_amd64.tar.gz dist/opsie_linux_arm64.tar.gz dist/checksums.txt dist/checksums.txt.sig
	gh release edit "$tag" --draft=false --latest
	git push origin main
	echo "$tag is out. CI now builds it again and compares."
	;;
*)
	fail "say build or publish"
	;;
esac
