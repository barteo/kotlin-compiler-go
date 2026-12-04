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
# runs detekt with --all-rules over the fork's fixtures, kc/test/src and
# the multiplatform kc/mpp, and compares the findings with what stock
# detekt-cli finds there, less the differences the fork's known-*.txt
# list as kc's.
#
# The checkout of the fork is build/detekt, a shallow one of
# $DETEKT_COMMIT, made again when it is at another commit. DETEKT_SRC=DIR
# builds the fork's clone in DIR instead, as it is.
set -euo pipefail

DETEKT_REPO=https://github.com/barteo/detekt.git
# kc-tooling is kc's build, run and fixtures (kc/) on top of the fork's
# kc-analysis-engine, detekt's main with kc as a pluggable analysis engine.
DETEKT_BRANCH=kc-tooling
DETEKT_COMMIT=46ee1aab47f27d0619bf5ccce9b4396ae7d187bc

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
