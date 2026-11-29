#!/usr/bin/env bash
# run.sh runs detekt on kc, as build.sh built it, with the fork's
# kc/run.sh. Arguments are detekt-cli's.
#
#	jvm/detekt/run.sh -i src --analysis-mode full -cp ... --jdk-home ...
#
# It runs detekt with --parallel, a class-data sharing archive and the
# parallel collector. KC_JAVA_OPTS adds JVM options: -Dkc.trace=true
# prints kc's timings, the Analysis API members it doesn't answer and how
# often it answers the others, and -Dkc.strict=true makes the unanswered
# ones fail.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
src=${DETEKT_SRC:-$here/build/detekt}
[ -x "$src/kc/run.sh" ] || { echo "run.sh: run build.sh first" >&2; exit 1; }
KC_DETEKT_OUT=$here/build exec "$src/kc/run.sh" "$@"
