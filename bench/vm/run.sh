#!/usr/bin/env bash
# Measures kc run, kc's bytecode interpreter: startup phases, throughput
# of the benchmarks in bench/vm/programs, and memory, against the JVM
# (java -Xint and the JIT) when java is on PATH. See bench/vm/README.md.
#
#   KOTLIN_HOME=/path/to/kotlinc bench/vm/run.sh [out-dir]   (default bench/results/vm)
#
# Environment: REPS (startup repetitions, default 10), JIT_REPS (in-process
# repetitions on the JIT, default 10), ONLY (space-separated benchmark
# names to run), NOJAVA=1 to skip the JVM.
set -euo pipefail
cd "$(dirname "$0")/../.."
unset JAVA_TOOL_OPTIONS _JAVA_OPTIONS JDK_JAVA_OPTIONS
OUT=${1:-bench/results/vm}
REPS=${REPS:-10}
JIT_REPS=${JIT_REPS:-10}
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
: "${KOTLIN_HOME:?set KOTLIN_HOME to an unzipped kotlinc 2.4.21 (for lib/kotlin-stdlib.jar)}"
STDLIB=$KOTLIN_HOME/lib/kotlin-stdlib.jar
P=bench/vm/programs
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

echo "building kc, the harness and rtime" >&2
go build -o bin/kc ./cmd/kc
go build -o bin/vmharness ./bench/vm/harness
go build -tags vmstats -o bin/vmharness-stats ./bench/vm/harness
go build -o bin/rtime ./bench/vm/rtime
HAVE_JAVA=0
if [ -z "${NOJAVA:-}" ] && command -v java >/dev/null; then HAVE_JAVA=1; fi

{
	echo "date: $(date -u +%Y-%m-%dT%H:%MZ)"
	echo "commit: $(git rev-parse --short HEAD)"
	echo "go: $(go version)"
	echo "cpu: $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2- | sed 's/^ //'), $(nproc) CPUs"
	echo "mem: $(free -g | awk '/Mem:/{print $2}') GB"
	echo "kernel: $(uname -r)"
	[ $HAVE_JAVA = 1 ] && echo "java: $(java -version 2>&1 | head -1)"
} >"$OUT/machine.txt"

# median of a key over the lines of a file of key=value lines
med() { { grep -o "$2=[0-9.]*" "$1" || echo "$2=0"; } | cut -d= -f2 | sort -g | awk '{a[NR]=$1} END {print (NR%2 ? a[(NR+1)/2] : (a[NR/2]+a[NR/2+1])/2)}'; }
# minimum
minof() { { grep -o "$2=[0-9.]*" "$1" || echo "$2=0"; } | cut -d= -f2 | sort -g | head -1; }

# 1. Startup: hello world, end to end and by phase.
echo "startup" >&2
: >"$OUT/startup.tsv"
printf 'what\twall_ms\tcpu_ms\tmaxrss_mb\n' >>"$OUT/startup.tsv"
startup() { # label command...
	local label=$1 f=$TMP/st.txt
	shift
	: >"$f"
	"$@" >/dev/null 2>&1 || true # warm the page cache
	for _ in $(seq "$REPS"); do bin/rtime -q -o "$f" "$@" 2>/dev/null; done
	printf '%s\t%s\t%s\t%s\n' "$label" "$(med "$f" wall_ms)" "$(med "$f" cpu_ms)" "$(med "$f" maxrss_mb)" >>"$OUT/startup.tsv"
}
startup "kc run hello.kt (stdlib on cp)" bin/kc run -cp "$STDLIB" $P/hello.kt
startup "kc run -no-stdlib hello.kt" bin/kc run -no-stdlib $P/hello.kt
startup "kc run stdlib_hello.kt (uses stdlib)" bin/kc run -cp "$STDLIB" $P/stdlib_hello.kt
startup "kc run -j 1 hello.kt" bin/kc run -j 1 -cp "$STDLIB" $P/hello.kt
mkdir -p "$TMP/hello" "$TMP/stdhello" "$TMP/kotlinc-hello"
bin/kc -d "$TMP/hello" -cp "$STDLIB" $P/hello.kt
bin/kc -d "$TMP/stdhello" -cp "$STDLIB" $P/stdlib_hello.kt
startup "kc -d (compile hello.kt for the JVM)" bin/kc -d "$TMP/hello" -cp "$STDLIB" $P/hello.kt
if [ $HAVE_JAVA = 1 ]; then
	startup "java HelloKt (precompiled)" java -cp "$TMP/hello:$STDLIB" HelloKt
	startup "java -Xshare:auto -XX:TieredStopAtLevel=1 HelloKt" java -XX:TieredStopAtLevel=1 -cp "$TMP/hello:$STDLIB" HelloKt
	startup "java Stdlib_helloKt (precompiled)" java -cp "$TMP/stdhello:$STDLIB" Stdlib_helloKt
	if [ -x "$KOTLIN_HOME/bin/kotlinc" ]; then
		REPS_SAVE=$REPS
		REPS=3
		startup "kotlinc hello.kt (compile only)" "$KOTLIN_HOME/bin/kotlinc" $P/hello.kt -d "$TMP/kotlinc-hello"
		REPS=$REPS_SAVE
		startup "java HelloKt (kotlinc's classes)" java -cp "$TMP/kotlinc-hello:$STDLIB" HelloKt
	fi
fi
: >"$OUT/phases.txt"
for prog in hello stdlib_hello; do
	for flags in "" "-no-stdlib"; do
		[ "$prog" = stdlib_hello ] && [ -n "$flags" ] && continue
		for _ in $(seq 5); do
			echo "$prog $flags $(bin/vmharness-stats -q -runs 5 $flags $P/$prog.kt 2>&1 >/dev/null | tail -1)" >>"$OUT/phases.txt"
		done
	done
done

# 2. Throughput and memory.
echo "throughput" >&2
BENCHES=${ONLY:-"loop fib sieve sort alloc virtual iface strings collections lambdas exceptions nbody"}
printf 'bench\tops\tkc_ms\tkc_mops_per_s\tbytecodes\tkc_mbc_per_s\tbc_per_op\tcalls\tnative_calls\tkc_cpu_ms\tkc_maxrss_mb\talloc_mb\tgc_cycles\tgc_cpu_pct\tpeak_heap_mb\txint_ms\tjit_first_ms\tjit_best_ms\tjava_maxrss_mb\tkc_vs_xint\tkc_vs_jit\n' >"$OUT/throughput.tsv"
for b in $BENCHES; do
	echo "  $b" >&2
	# kc: three runs in fresh processes, keep the fastest
	: >"$TMP/kc.txt"
	for _ in 1 2 3; do
		bin/vmharness -cp "$STDLIB" $P/$b.kt 2>>"$TMP/kc.txt" | grep '^bench=' >>"$TMP/kc.txt"
	done
	cat "$TMP/kc.txt" >>"$OUT/raw-kc.txt"
	ops=$(grep -o 'ops=[0-9]*' "$TMP/kc.txt" | head -1 | cut -d= -f2)
	kc_ns=$(minof "$TMP/kc.txt" ns)
	kc_cpu=$(minof "$TMP/kc.txt" cpu_ms)
	kc_rss=$(minof "$TMP/kc.txt" maxrss_mb)
	alloc=$(minof "$TMP/kc.txt" alloc_mb)
	gcc=$(minof "$TMP/kc.txt" gc_cycles)
	gcp=$(med "$TMP/kc.txt" gc_cpu_pct)
	heap=$(med "$TMP/kc.txt" peak_heap_mb)
	# bytecodes, from the counting build; its run_ms includes main's
	# printing, the same as the plain build's run_ms
	bin/vmharness-stats -q -cp "$STDLIB" $P/$b.kt 2>"$TMP/st.txt" || true
	cat "$TMP/st.txt" >>"$OUT/raw-kc-stats.txt"
	bc=$(grep -o ' ops=[0-9]*' "$TMP/st.txt" | cut -d= -f2)
	calls=$(grep -o ' calls=[0-9]*' "$TMP/st.txt" | cut -d= -f2)
	ncalls=$(grep -o 'native_calls=[0-9]*' "$TMP/st.txt" | cut -d= -f2)
	run_ms=$(minof "$TMP/kc.txt" run_ms)
	xint=- jfirst=- jbest=- jrss=- vsx=- vsj=-
	if [ $HAVE_JAVA = 1 ]; then
		mkdir -p "$TMP/j/$b"
		bin/kc -d "$TMP/j/$b" -cp "$STDLIB" $P/$b.kt
		cls=$(cd "$TMP/j/$b" && ls *Kt.class | head -1 | sed 's/\.class$//')
		java -Xint -cp "$TMP/j/$b:$STDLIB" "$cls" >"$TMP/xint.txt"
		cat "$TMP/xint.txt" | sed 's/^/xint /' >>"$OUT/raw-java.txt"
		xint=$(awk -v ns="$(minof "$TMP/xint.txt" ns)" 'BEGIN{printf "%.1f", ns/1e6}')
		n=$(grep -o 'n=[0-9]*' "$TMP/xint.txt" | head -1 | cut -d= -f2)
		bin/rtime -o "$TMP/jr.txt" java -cp "$TMP/j/$b:$STDLIB" "$cls" "$n" "$JIT_REPS" >"$TMP/jit.txt" 2>/dev/null
		cat "$TMP/jit.txt" | sed 's/^/jit /' >>"$OUT/raw-java.txt"
		jfirst=$(awk -v ns="$(grep -o 'ns=[0-9]*' "$TMP/jit.txt" | head -1 | cut -d= -f2)" 'BEGIN{printf "%.1f", ns/1e6}')
		jbest=$(awk -v ns="$(minof "$TMP/jit.txt" ns)" 'BEGIN{printf "%.2f", ns/1e6}')
		jrss=$(tail -1 "$TMP/jr.txt" | grep -o 'maxrss_mb=[0-9.]*' | cut -d= -f2)
		vsx=$(awk -v a="$kc_ns" -v b="$xint" 'BEGIN{printf "%.1f", a/1e6/b}')
		vsj=$(awk -v a="$kc_ns" -v b="$jbest" 'BEGIN{printf "%.0f", a/1e6/b}')
	fi
	awk -v b="$b" -v ops="$ops" -v ns="$kc_ns" -v bc="$bc" -v run="$run_ms" -v calls="$calls" -v nc="$ncalls" \
		-v cpu="$kc_cpu" -v rss="$kc_rss" -v alloc="$alloc" -v gcc="$gcc" -v gcp="$gcp" -v heap="$heap" \
		-v xint="$xint" -v jf="$jfirst" -v jb="$jbest" -v jrss="$jrss" -v vsx="$vsx" -v vsj="$vsj" 'BEGIN{
		printf "%s\t%d\t%.1f\t%.2f\t%d\t%.0f\t%.1f\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			b, ops, ns/1e6, ops/(ns/1e3), bc, bc/(run*1e3), bc/ops, calls, nc, cpu, rss, alloc, gcc, gcp, heap, xint, jf, jb, jrss, vsx, vsj}' >>"$OUT/throughput.tsv"
done
cat "$OUT/throughput.tsv" >&2

# 3. Profiles of the slowest benchmarks.
echo "profiles" >&2
mkdir -p "$OUT/prof"
for b in ${PROFILE:-nbody lambdas sieve virtual alloc}; do
	bin/vmharness -q -cp "$STDLIB" -cpuprofile "$OUT/prof/$b.cpu" -memprofile "$OUT/prof/$b.mem" $P/$b.kt 2>/dev/null
	go tool pprof -top -nodecount=25 bin/vmharness "$OUT/prof/$b.cpu" 2>/dev/null >"$OUT/prof/$b.cpu.txt" || true
	go tool pprof -top -cum -nodecount=25 bin/vmharness "$OUT/prof/$b.cpu" 2>/dev/null >"$OUT/prof/$b.cpu-cum.txt" || true
	go tool pprof -top -sample_index=alloc_space -nodecount=15 bin/vmharness "$OUT/prof/$b.mem" 2>/dev/null >"$OUT/prof/$b.mem.txt" || true
done
echo "results in $OUT" >&2
