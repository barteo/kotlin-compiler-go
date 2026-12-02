#!/usr/bin/env bash
# kcrun.sh runs detekt on kc, as build.sh built it, under kc run: kc's
# own JVM interpreter, with no java running. kc-aa's calls into libkc are
# answered inside kc run's process.
#
#	jvm/detekt/kcrun.sh test        the fork's fixture, with and without a JDK, compared with kc/test/want.txt
#	jvm/detekt/kcrun.sh bench [N]   kc run against java (JIT and -Xint), N runs each (default 3)
#	jvm/detekt/kcrun.sh -- ARGS     detekt-cli with ARGS
#
# The JDK's files are only data for the analysis (--jdk-home): JAVA_HOME,
# or the JDK of java on PATH. Without --jdk-home, detekt passes kc run's
# java.home, and kc's analysis uses kc's runtime library as the JDK. bench
# needs java itself, for its JVM rows.
# It runs over the fixture and over the fork's detekt-rules-style
# sources, with and without --parallel, and prints each one's median wall
# time and peak resident memory.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out=$here/build
src=$out/detekt
[ -s "$out/classpath.txt" ] || { echo "kcrun.sh: run jvm/detekt/build.sh first" >&2; exit 1; }
cp=$(cat "$out/classpath.txt")
stdlib=$root/jvm/ksp/build/aa/m2/kotlin-stdlib-2.4.21.jar
java_home=${JAVA_HOME:-}
if [ -z "$java_home" ] && command -v java > /dev/null; then
	java_home=$(dirname "$(dirname "$(readlink -f "$(command -v java)")")")
fi
[ -n "$java_home" ] && [ -f "$java_home/lib/modules" ] || { echo "kcrun.sh: no JDK to analyze against: set JAVA_HOME" >&2; exit 1; }

go build -o "$out/kc" "$root/cmd/kc"
unset JAVA_TOOL_OPTIONS _JAVA_OPTIONS
export LC_ALL=C.UTF-8

# kcrun runs detekt-cli under kc run.
kcrun() {
	"$out/kc" run -cp "$cp" -main dev.detekt.cli.Main "$out/detekt.jar" "$@"
}

# fixture runs detekt over the fork's fixture, with the further arguments,
# and compares its findings with kc/test/want.txt. With no --jdk-home, it
# runs with no JAVA_HOME and no java on PATH.
fixture() {
	local name=$1 dir=$out/kcrun/test/$1
	shift
	mkdir -p "$dir"
	rm -f "$dir/findings.xml"
	if [ $# -eq 0 ]; then
		env -u JAVA_HOME PATH=/nonexistent "$out/kc" run -cp "$cp" -main dev.detekt.cli.Main "$out/detekt.jar" \
			-i "$src/kc/test/src" --analysis-mode full --all-rules -cp "$stdlib" \
			-r checkstyle:"$dir/findings.xml" > "$dir/run.txt" 2>&1 || true
	else
		kcrun -i "$src/kc/test/src" --analysis-mode full --all-rules -cp "$stdlib" "$@" \
			-r checkstyle:"$dir/findings.xml" > "$dir/run.txt" 2>&1 || true
	fi
	[ -s "$dir/findings.xml" ] || { cat "$dir/run.txt" >&2; echo "kcrun.sh: detekt wrote no report ($name)" >&2; exit 1; }
	# detekt reports paths relative to the working directory; want.txt
	# names them relative to the fixture.
	python3 -I - "$dir/findings.xml" "$src/kc/test/src" > "$dir/findings.txt" <<-'EOF'
	import os, sys, xml.etree.ElementTree as ET
	root = os.path.realpath(sys.argv[2])
	out = []
	for f in ET.parse(sys.argv[1]).getroot().iter("file"):
	    name = os.path.relpath(os.path.realpath(f.get("name")), root)
	    for e in f.iter("error"):
	        out.append(f"{name}:{e.get('line')}:{e.get('column')} {e.get('source').split('.')[-1]}")
	print("\n".join(sorted(out)))
	EOF
	sort "$src/kc/test/want.txt" > "$dir/want.txt"
	if diff -u "$dir/want.txt" "$dir/findings.txt"; then
		echo "kcrun: fixture $name ok ($(wc -l < "$dir/findings.txt") findings)"
	else
		echo "kcrun.sh: detekt's findings under kc run differ ($name)" >&2
		exit 1
	fi
}

case ${1:-test} in
--)
	shift
	kcrun "$@"
	;;
test)
	# Twice: with the JDK's files as data, and with no JDK at all, when
	# detekt hands the compiler kc run's java.home and kc's analysis takes
	# the JDK's classes from kc's runtime library.
	fixture with-jdk --jdk-home "$java_home"
	fixture no-jdk
	;;
bench)
	runs=${2:-3}
	command -v "$java_home/bin/java" > /dev/null || { echo "kcrun.sh: bench needs java" >&2; exit 1; }
	libkc=$(dirname "$(echo "$cp" | tr ':' '\n' | grep '/kc-aa\.jar$')")/libkc.so
	python3 -I - "$runs" "$out/kc" "$java_home" "$cp" "$out/detekt.jar" "$libkc" "$stdlib" \
		"$src/kc/test/src" "$src/detekt-rules-style/src/main/kotlin" "$out/kcrun/bench" <<-'EOF'
	import os, statistics, subprocess, sys, time
	runs, kc, jhome, cp, jar, libkc, stdlib, fixture, style, tmp = sys.argv[1:]
	runs = int(runs)
	os.makedirs(tmp, exist_ok=True)
	java = os.path.join(jhome, "bin", "java")
	def detekt(inp, parallel, report):
	    a = ["-i", inp, "--analysis-mode", "full", "--all-rules", "-cp", stdlib,
	         "--jdk-home", jhome, "-r", "checkstyle:" + report]
	    return a + (["--parallel"] if parallel else [])
	vms = {
	    "kc run": lambda a: [kc, "run", "-cp", cp, "-main", "dev.detekt.cli.Main", jar] + a,
	    "java -Xint": lambda a: [java, "-Xint", "-Dkc.lib=" + libkc, "-cp", cp + ":" + jar, "dev.detekt.cli.Main"] + a,
	    "java": lambda a: [java, "-Dkc.lib=" + libkc, "-cp", cp + ":" + jar, "dev.detekt.cli.Main"] + a,
	}
	def run(cmd):
	    t = time.monotonic()
	    p = subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
	    _, status, ru = os.wait4(p.pid, 0)
	    wall = time.monotonic() - t
	    code = os.waitstatus_to_exitcode(status)
	    if code not in (0, 2):  # 2: detekt found issues
	        sys.exit(f"kcrun.sh: {' '.join(cmd[:2])} exited with {code}")
	    return wall, ru.ru_maxrss / 1024
	print(f"{'input':8} {'parallel':8} {'vm':10} {'wall':>9} {'peak':>8} {'findings':>8}")
	for name, inp in (("fixture", fixture), ("style", style)):
	    for parallel in (False, True):
	        reports = {}
	        for vm, cmd in vms.items():
	            report = os.path.join(tmp, f"{name}-{parallel}-{vm.replace(' ', '')}.xml")
	            res = [run(cmd(detekt(inp, parallel, report))) for _ in range(runs)]
	            wall = statistics.median(r[0] for r in res)
	            rss = statistics.median(r[1] for r in res)
	            with open(report, "rb") as f:
	                body = f.read()
	            reports[vm] = body
	            same = "" if body == reports["kc run"] else "  (findings differ from kc run's)"
	            print(f"{name:8} {str(parallel).lower():8} {vm:10} {wall:8.2f}s {rss:6.0f}MB {body.count(b'<error '):8}{same}", flush=True)
	EOF
	;;
*)
	echo "usage: kcrun.sh [test | bench [N] | -- detekt-args...]" >&2
	exit 2
	;;
esac
