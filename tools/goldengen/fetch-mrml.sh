#!/bin/sh
# Fetches mrml at the pinned revision into tools/goldengen/vendor/mrml and
# applies the patch series in tools/goldengen/patches/ (in file-name order).
#
# goldengen builds against this patched tree: the goldens follow mrml at the
# pinned revision, except for the mrml bugs that the patches fix (see
# acceptance/README.md, "mrml bugs fixed in the reference").
#
# Environment:
#   MRML_SRC  git URL or local path to fetch from
#             (default https://github.com/jdrouet/mrml.git)
#
# The fetch is skipped when vendor/.stamp matches the revision and the patch
# hashes. Delete tools/goldengen/vendor/ to force a fresh fetch.
set -eu

REV=22a0237ea3ecf21959d465a522bf0973c4f4bb2f
SRC=${MRML_SRC:-https://github.com/jdrouet/mrml.git}

here=$(cd "$(dirname "$0")" && pwd)
vendor="$here/vendor"
dest="$vendor/mrml"
stamp="$vendor/.stamp"

want=$( {
	echo "rev $REV"
	for p in "$here"/patches/*.patch; do
		[ -e "$p" ] || continue
		echo "patch $(basename "$p") $(git hash-object "$p")"
	done
} )

if [ -f "$stamp" ] && [ "$(cat "$stamp")" = "$want" ] && [ -d "$dest/.git" ]; then
	exit 0
fi

rm -f "$stamp"
mkdir -p "$dest"
cd "$dest"
[ -d .git ] || git init -q
if ! git cat-file -e "$REV^{commit}" 2>/dev/null; then
	git fetch -q --depth 1 "$SRC" "$REV"
fi
git -c advice.detachedHead=false checkout -q -f "$REV"
git reset -q --hard "$REV"
git clean -q -fdx
for p in "$here"/patches/*.patch; do
	[ -e "$p" ] || continue
	echo "fetch-mrml: applying $(basename "$p")"
	git apply --whitespace=nowarn "$p"
done
printf '%s\n' "$want" >"$stamp"
