#!/usr/bin/env bash
# Measures kc run on larger programs: bench/vm/programs/interp (a 770-line,
# five-file Kotlin interpreter of a small scripting language) and two real
# libraries run from jars, jsoup (pure Java) and kotlinx-serialization-json
# (Kotlin). See bench/vm/README.md.
#
#   KOTLIN_HOME=/path/to/kotlinc bench/vm/run-large.sh [out-dir]   (default bench/results/vm)
#
# The jars are looked for in JARS (default bench/vm/jars) and fetched from
# Maven Central if missing. REPS is the repetitions of the work in one
# process (default 5): the first is cold (classes load, code decodes), the
# best of the rest is warm.
set -euo pipefail
cd "$(dirname "$0")/../.."
unset JAVA_TOOL_OPTIONS _JAVA_OPTIONS JDK_JAVA_OPTIONS
OUT=${1:-bench/results/vm}
REPS=${REPS:-5}
JARS=${JARS:-bench/vm/jars}
mkdir -p "$OUT" "$JARS"
OUT=$(cd "$OUT" && pwd)
JARS=$(cd "$JARS" && pwd)
: "${KOTLIN_HOME:?set KOTLIN_HOME to an unzipped kotlinc 2.4.21 (for lib/kotlin-stdlib.jar)}"
STDLIB=$KOTLIN_HOME/lib/kotlin-stdlib.jar
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

fetch() { # maven path
	local f=$JARS/$(basename "$1")
	[ -f "$f" ] && return
	echo "fetching $(basename "$1")" >&2
	curl -sSfL -o "$f" "https://repo.maven.apache.org/maven2/$1" ||
		curl -sSfL -o "$f" "https://maven-central.storage-download.googleapis.com/maven2/$1"
}
fetch org/jsoup/jsoup/1.15.3/jsoup-1.15.3.jar
fetch org/jetbrains/kotlinx/kotlinx-serialization-json-jvm/1.6.2/kotlinx-serialization-json-jvm-1.6.2.jar
fetch org/jetbrains/kotlinx/kotlinx-serialization-core-jvm/1.6.2/kotlinx-serialization-core-jvm-1.6.2.jar
JSOUP=$JARS/jsoup-1.15.3.jar
KXS=$JARS/kotlinx-serialization-json-jvm-1.6.2.jar:$JARS/kotlinx-serialization-core-jvm-1.6.2.jar

echo "building kc, the harness and rtime" >&2
go build -o bin/kc ./cmd/kc
go build -o bin/vmharness ./bench/vm/harness
go build -tags vmstats -o bin/vmharness-stats ./bench/vm/harness
go build -o bin/rtime ./bench/vm/rtime
HAVE_JAVA=0
if [ -z "${NOJAVA:-}" ] && command -v java >/dev/null; then HAVE_JAVA=1; fi

minof() { { grep -o "$2=[0-9.]*" "$1" || echo "$2=0"; } | cut -d= -f2 | sort -g | head -1; }
first() { { grep -o "$2=[0-9.]*" "$1" || echo "$2=0"; } | cut -d= -f2 | head -1; }
# best of the reps after the first
warm() { { grep -o "$2=[0-9.]*" "$1" || echo "$2=0"; } | cut -d= -f2 | tail -n +2 | sort -g | head -1; }
ms() { awk -v ns="$1" 'BEGIN{printf "%.1f", ns/1e6}'; }

# name | main class | extra class path | n | sources...
PROGRAMS=(
	"interp|kal.MainKt||6|$(echo bench/vm/programs/interp/*.kt)"
	"jsoup|JsoupKt|$JSOUP|2000|bench/vm/programs/libs/jsoup.kt"
	"json|JsonKt|$KXS|5000|bench/vm/programs/libs/json.kt"
)

printf 'program\tsource_lines\tkrt_ms\tcompile_ms\tclasses\tclass_ms\tdecoded\tdecode_ms\tbytecodes\tcalls\tnative_calls\tmbc_per_s\tkc_cold_ms\tkc_warm_ms\tkc_run_wall_ms\tkc_run_cpu_ms\tkc_run_maxrss_mb\talloc_mb\tgc_cycles\tgc_cpu_pct\tpeak_heap_mb\txint_cold_ms\txint_warm_ms\tjit_cold_ms\tjit_warm_ms\tjava_wall_ms\tjava_cpu_ms\tjava_maxrss_mb\n' >"$OUT/large.tsv"
mkdir -p "$OUT/prof"
for p in "${PROGRAMS[@]}"; do
	IFS='|' read -r name main xcp n srcs <<<"$p"
	echo "  $name" >&2
	cp=$STDLIB${xcp:+:$xcp}
	lines=$(cat $srcs | wc -l)
	# phases and counters, in-process
	bin/vmharness-stats -q -cp "$cp" -main "$main" $srcs -- "$n" 1 2>"$TMP/st.txt" >/dev/null
	cat "$TMP/st.txt" | sed "s/^/$name /" >>"$OUT/raw-large-stats.txt"
	g() { grep -o " $1=[0-9.]*" "$TMP/st.txt" | head -1 | cut -d= -f2; }
	# plain build: compile time, cold and warm reps in one VM, memory
	: >"$TMP/kc.txt"
	for _ in 1 2 3; do bin/vmharness -cp "$cp" -main "$main" $srcs -- "$n" "$REPS" >>"$TMP/kc.txt" 2>&1; done
	sed "s/^/$name /" "$TMP/kc.txt" >>"$OUT/raw-large-kc.txt"
	compile=$(minof "$TMP/kc.txt" compile_ms)
	krt=$(minof "$TMP/kc.txt" krt_ms)
	cold=$(ms "$(grep -o 'ns=[0-9]*' "$TMP/kc.txt" | awk -F= -v r="$REPS" 'NR%r==1{print $2}' | sort -g | head -1)")
	warmv=$(ms "$(grep -o 'ns=[0-9]*' "$TMP/kc.txt" | awk -F= -v r="$REPS" 'NR%r!=1{print $2}' | sort -g | head -1)")
	alloc=$(minof "$TMP/kc.txt" alloc_mb)
	gcc=$(minof "$TMP/kc.txt" gc_cycles)
	gcp=$(minof "$TMP/kc.txt" gc_cpu_pct)
	heap=$(minof "$TMP/kc.txt" peak_heap_mb)
	run1=$(grep -o ' run_ms=[0-9.]*' "$TMP/st.txt" | cut -d= -f2)
	mbc=$(awk -v bc="$(g ops)" -v run="$run1" 'BEGIN{printf "%.0f", bc/(run*1e3)}')
	# kc run end to end, one rep of the work
	: >"$TMP/rt.txt"
	for _ in 1 2 3; do bin/rtime -q -o "$TMP/rt.txt" bin/kc run -cp "$cp" -main "$main" $srcs -- "$n" 1; done
	kwall=$(minof "$TMP/rt.txt" wall_ms) kcpu=$(minof "$TMP/rt.txt" cpu_ms) krss=$(minof "$TMP/rt.txt" maxrss_mb)
	xc=- xw=- jc=- jw=- jwall=- jcpu=- jrss=-
	if [ $HAVE_JAVA = 1 ]; then
		mkdir -p "$TMP/j/$name"
		bin/kc -d "$TMP/j/$name" -cp "$cp" $srcs
		java -Xint -cp "$TMP/j/$name:$cp" "$main" "$n" 2 >"$TMP/xint.txt"
		xc=$(ms "$(first "$TMP/xint.txt" ns)") xw=$(ms "$(warm "$TMP/xint.txt" ns)")
		java -cp "$TMP/j/$name:$cp" "$main" "$n" 10 >"$TMP/jit.txt"
		jc=$(ms "$(first "$TMP/jit.txt" ns)") jw=$(ms "$(warm "$TMP/jit.txt" ns)")
		sed "s/^/$name xint /" "$TMP/xint.txt" >>"$OUT/raw-large-java.txt"
		sed "s/^/$name jit /" "$TMP/jit.txt" >>"$OUT/raw-large-java.txt"
		: >"$TMP/jrt.txt"
		for _ in 1 2 3; do bin/rtime -q -o "$TMP/jrt.txt" java -cp "$TMP/j/$name:$cp" "$main" "$n" 1; done
		jwall=$(minof "$TMP/jrt.txt" wall_ms) jcpu=$(minof "$TMP/jrt.txt" cpu_ms) jrss=$(minof "$TMP/jrt.txt" maxrss_mb)
	fi
	printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
		"$name" "$lines" "$krt" "$compile" "$(g classes)" "$(g class_ms)" "$(g decoded)" "$(g decode_ms)" "$(g ops)" "$(g calls)" "$(g native_calls)" "$mbc" \
		"$cold" "$warmv" "$kwall" "$kcpu" "$krss" "$alloc" "$gcc" "$gcp" "$heap" "$xc" "$xw" "$jc" "$jw" "$jwall" "$jcpu" "$jrss" >>"$OUT/large.tsv"
	bin/vmharness -q -cp "$cp" -main "$main" -cpuprofile "$OUT/prof/$name.cpu" -memprofile "$OUT/prof/$name.mem" $srcs -- "$n" 1 2>/dev/null
	go tool pprof -top -nodecount=30 bin/vmharness "$OUT/prof/$name.cpu" 2>/dev/null >"$OUT/prof/$name.cpu.txt" || true
	go tool pprof -top -cum -nodecount=40 bin/vmharness "$OUT/prof/$name.cpu" 2>/dev/null >"$OUT/prof/$name.cpu-cum.txt" || true
	go tool pprof -top -sample_index=alloc_space -nodecount=15 bin/vmharness "$OUT/prof/$name.mem" 2>/dev/null >"$OUT/prof/$name.mem.txt" || true
done
cat "$OUT/large.tsv" >&2
echo "results in $OUT/large.tsv" >&2
