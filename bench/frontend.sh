#!/bin/sh
# Measures the single-parser migration's speed gate (docs/psi.md): runs
# BenchmarkFrontends and BenchmarkFrontendStages (internal/lower) on
# testdata and on kotlinx-coroutines-core's main sources, and compares
# the psi-compile path with kc's token parser (syntax) with benchstat.
# psi-compile must be no slower than syntax and allocate no more.
#
#   bench/frontend.sh                # about 3 minutes
#   COUNT=10 bench/frontend.sh
#
# Needs go, and for the first run network access to github.com, to clone
# kotlinx.coroutines into the cache bench/survey.sh uses, and to
# proxy.golang.org, for benchstat.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
: "${TMPDIR:=/tmp}"
: "${COUNT:=6}"
cache="$TMPDIR/kc-survey"
tag=1.11.0
coroutines="$cache/kotlinx-coroutines-$tag"
if [ ! -d "$coroutines" ]; then
	echo "cloning kotlinx.coroutines $tag"
	mkdir -p "$cache"
	git -c advice.detachedHead=false clone -q --depth 1 --branch "$tag" \
		https://github.com/Kotlin/kotlinx.coroutines.git "$coroutines"
fi
core="$coroutines/kotlinx-coroutines-core"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
cd "$root"
go test -c -o "$out/lower.test" ./internal/lower
benchstat="go run golang.org/x/perf/cmd/benchstat@latest"

# run corpus-name corpus-dirs: benchmarks one corpus, then compares
# psi-compile (the new) against syntax (the old).
run() {
	echo "== $1"
	(cd internal/lower && KC_BENCH_CORPUS="$2" "$out/lower.test" -test.run '^$' \
		-test.bench '^BenchmarkFrontends$|^BenchmarkFrontendStages$' -test.benchmem \
		-test.count "$COUNT") >"$out/$1.txt"
	grep -E '^BenchmarkFrontendStages' "$out/$1.txt" | head -1
	sed -n 's|^BenchmarkFrontends/syntax|BenchmarkFrontends|p' "$out/$1.txt" >"$out/$1-syntax.txt"
	sed -n 's|^BenchmarkFrontends/psi-compile|BenchmarkFrontends|p' "$out/$1.txt" >"$out/$1-compile.txt"
	(cd "$out" && $benchstat syntax="$1-syntax.txt" psi-compile="$1-compile.txt")
}
run testdata "$root/testdata"
run coroutines "$core/common/src:$core/concurrent/src:$core/jvm/src"
