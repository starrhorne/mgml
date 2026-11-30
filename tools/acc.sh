#!/bin/sh
# acc.sh: run the acceptance suite for the Go port and summarise it.
#
#   tools/acc.sh [area-or-path] [-q]
#
#   tools/acc.sh                 # every area
#   tools/acc.sh syntax          # one area
#   tools/acc.sh content/mj-text # one sub-area
#   tools/acc.sh layout -q       # counts only, no failing case ids
#
# Prints, per sub-area (TestAcceptance/<area>/<sub-area>), the number of
# passing and failing cases, then the failing case ids with their failing
# ops. A case fails when any of its ops fails.
set -eu
cd "$(dirname "$0")/.."
filter=${1:-}
quiet=${2:-}
pattern='TestAcceptance/'
[ -n "$filter" ] && pattern="TestAcceptance/$filter/"
out=$(mktemp)
trap 'rm -f "$out"' EXIT
go test . -count=1 -json -run "$pattern" >"$out" 2>&1 || true
# Keep the final pass/fail events of subtests: "<action> <test name>".
sed -n 's/.*"Action":"\(pass\|fail\)".*"Test":"\([^"]*\)".*/\1 \2/p' "$out" |
awk -v quiet="$quiet" '
{ act[$2] = $1; names[n++] = $2 }
END {
	# a leaf (op) is a test that is no other test'"'"'s parent
	for (i = 0; i < n; i++) {
		t = names[i]; p = t; sub(/\/[^\/]*$/, "", p); parent[p] = 1
	}
	for (i = 0; i < n; i++) {
		t = names[i]
		if (t in parent || t in seen) continue
		seen[t] = 1
		c = t; sub(/\/[^\/]*$/, "", c)          # case id
		op = substr(t, length(c) + 2)
		if (!(c in cstate)) { cstate[c] = "pass"; corder[nc++] = c }
		if (act[t] == "fail") { cstate[c] = "fail"; cops[c] = cops[c] " " op }
	}
	for (i = 0; i < nc; i++) {
		c = corder[i]; split(c, parts, "/")
		sa = (length(parts) > 3) ? parts[2] "/" parts[3] : parts[2]
		if (!(sa in tot)) sorder[ns++] = sa
		tot[sa]++
		if (cstate[c] == "pass") pass[sa]++
	}
	tp = 0; tt = 0
	for (i = 0; i < ns; i++) {
		sa = sorder[i]
		printf "%-45s %4d/%-4d\n", sa, pass[sa], tot[sa]
		tp += pass[sa]; tt += tot[sa]
	}
	printf "%-45s %4d/%-4d\n", "TOTAL", tp, tt
	if (quiet != "-q") {
		for (i = 0; i < nc; i++) {
			c = corder[i]
			if (cstate[c] == "fail") { sub(/^TestAcceptance\//, "", c); print "FAIL " c ":" cops[corder[i]] }
		}
	}
}'
grep -q '"Action":"output".*panic:' "$out" && echo "WARNING: the test binary panicked" || true
