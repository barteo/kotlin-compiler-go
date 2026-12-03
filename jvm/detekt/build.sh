#!/usr/bin/env bash
# build.sh builds detekt on kc against this checkout of kc, for kc's CI:
# detekt's fork, branch $DETEKT_BRANCH of $DETEKT_REPO at $DETEKT_COMMIT,
# built by the fork's kc/build.sh. The fork holds the build, run.sh, the
# fixture and its expected findings (kc/README.md there); this pins the
# fork's commit that kc is checked with (docs/detekt.md).
#
#	jvm/detekt/build.sh [test]
#
# It writes build/detekt.jar and build/classpath.txt (the class path the
# fork's kc/run.sh runs it with, given KC_DETEKT_OUT=jvm/detekt/build)
# and, through jvm/kc-aa/build.sh, kc-aa.jar and libkc.so. "test" then
# runs detekt with --all-rules over the fork's fixture, kc/test/src, and
# compares the findings with kc/test/want.txt, which is what stock
# detekt-cli finds there.
#
# The checkout of the fork is build/detekt, a shallow one of
# $DETEKT_COMMIT, made again when it is at another commit. DETEKT_SRC=DIR
# builds the fork's clone in DIR instead, as it is.
set -euo pipefail

DETEKT_REPO=https://github.com/barteo/detekt.git
# kc-kotlin-2.5.0 is kc-analysis-api as of 3403ef9, whose kc/build.sh
# takes the Kotlin version from kc's jvm/aa-api/build.sh.
DETEKT_BRANCH=kc-kotlin-2.5.0
DETEKT_COMMIT=12e67a87d55d6eda2b786b4856fa0983cddb9456

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
src=${DETEKT_SRC:-$here/build/detekt}

if [ -z "${DETEKT_SRC:-}" ] && [ "$(git -C "$src" rev-parse -q --verify HEAD 2>/dev/null)" != "$DETEKT_COMMIT" ]; then
	rm -rf "$src"
	git init -q "$src"
	git -C "$src" remote add origin "$DETEKT_REPO"
	git -C "$src" fetch -q --depth 1 origin "$DETEKT_COMMIT"
	git -C "$src" checkout -q --detach "$DETEKT_COMMIT"
fi

KC_SRC=$root KC_DETEKT_OUT=$here/build exec "$src/kc/build.sh" "$@"
