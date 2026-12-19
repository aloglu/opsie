#!/bin/sh
# Keeps docs/overhaul/PROGRESS.md true. Whoever picks this work up next knows
# only what it says, so the code and the log are stamped together.
#
#   make handoff        stamp: the log describes the code as it is now
#   make handoff-check  fail when the code changed after the last stamp
#                       (part of make check, and of CI)
#
# Stamping wants a new entry at the top of the log with every field filled in,
# and "Where it stands" filled in. Don't write the stamp by hand.
set -eu
export LC_ALL=C
cd "$(dirname "$0")/../.."
log=docs/overhaul/PROGRESS.md

fail() { echo "handoff: $1" >&2; echo "See docs/overhaul/README.md, \"Rules for every agent\"." >&2; exit 1; }

# What the stamp covers: the code and the docs, all but the log itself.
# Files git ignores are left out, so a checkout elsewhere gives the same.
code() {
	git ls-files -co --exclude-standard -- cmd internal docs .github AGENTS.md README.md Makefile go.mod go.sum install.sh scripts | sort -u |
		while IFS= read -r f; do
			[ "$f" != "$log" ] && [ -f "$f" ] || continue
			printf '%s ' "$f"
			sha256sum <"$f"
		done | sha256sum | cut -c1-16
}
entries() { grep -cE '^### [0-9]{4}-' "$log" || true; }
stamp() { sed -n "s/^<!-- handoff: .*$1=\([0-9a-f]*\).*/\1/p" "$log"; }
newest() { awk '/^### [0-9][0-9][0-9][0-9]-/{n++} n==1' "$log"; }
standing() { awk '/^## /{on=($0=="## Where it stands")} on' "$log"; }

filled() { # filled TEXT FIELD WHERE
	printf '%s\n' "$1" | grep -Eq "^- \*\*$2:\*\* *[^ ]" || fail "\"$2\" is missing or empty in $3"
}

case "${1:-check}" in
stamp)
	[ "$(entries)" -gt "$(stamp entries)" ] || fail "add an entry at the top of the log in $log first"
	for f in Who Did Checked Left; do filled "$(newest)" "$f" "the newest log entry"; done
	for f in "Working on" "Next step" "Half done" "Broken"; do filled "$(standing)" "$f" "\"Where it stands\""; done
	new="<!-- handoff: code=$(code) entries=$(entries) -->"
	tmp=$(mktemp)
	sed "s/^<!-- handoff: .* -->\$/$new/" "$log" >"$tmp"
	cat "$tmp" >"$log"
	rm -f "$tmp"
	echo "handoff: stamped"
	;;
check)
	[ "$(code)" = "$(stamp code)" ] || fail "the code or docs changed after the last stamp of $log.
Bring \"Where it stands\" and the checklist up to date, add a log entry, and run: make handoff"
	;;
*) fail "say stamp or check" ;;
esac
