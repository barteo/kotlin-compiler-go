#!/usr/bin/env bash
# detekt-broken.sh checks that errors in the sources don't change what
# detekt on kc (jvm/detekt/run.sh) finds elsewhere: it runs it over
# kotlinpoet's commonMain and jvmMain as they are and with errors put in
# them, and stock detekt-cli over the same, and compares the findings.
#
#	STOCK_JAR=detekt-cli-2.0.0-alpha.6-all.jar bench/detekt-broken.sh out-dir [kotlinpoet-checkout]
#
# The checkout is cloned (square/kotlinpoet 2.4.0) into out-dir if it isn't
# given. Each case copies the sources and adds errors:
#   mismatch    a new file, internal val brokenOnPurpose: Int = "not an int"
#   unresolved  unresolved calls and names in the bodies of CodeBlock.kt,
#               one of the largest files, which most others use
# For each, kc's findings outside the file with errors must be its
# findings without the errors, and its findings in it stock's, but for
# the differences kc and stock have there without errors (docs/detekt.md,
# Differences). It exits 1 if not.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
out=$1
kp=${2:-}
stock=${STOCK_JAR:?STOCK_JAR names detekt-cli-*-all.jar}
java_home=${JAVA_HOME:-$(dirname "$(dirname "$(readlink -f "$(command -v java)")")")}
stdlib=$root/jvm/ksp/build/aa/m2/kotlin-stdlib-2.4.21.jar
[ -s "$stdlib" ] || { echo "detekt-broken.sh: no $stdlib: run jvm/detekt/build.sh" >&2; exit 1; }
mkdir -p "$out"
out=$(cd "$out" && pwd)
if [ -z "$kp" ]; then
	kp=$out/kotlinpoet
	[ -d "$kp" ] || git clone -q --depth 1 -b 2.4.0 https://github.com/square/kotlinpoet "$kp"
fi
src=$kp/kotlinpoet/src

args() { # args TREE REPORT
	echo -i "$1/commonMain:$1/jvmMain" --analysis-mode full --all-rules -cp "$stdlib" --jdk-home "$java_home" \
		-r "checkstyle:$2" -opt-in=com.squareup.kotlinpoet.DelicateKotlinPoetApi
}
# findings REPORT TREE prints a report's findings, one "path:line:column
# rule" per line, paths relative to TREE.
findings() {
	python3 -I - "$1" "$2" <<-'EOF'
	import os, sys, xml.etree.ElementTree as ET
	tree = os.path.realpath(sys.argv[2]) + "/"
	out = []
	for f in ET.parse(sys.argv[1]).getroot().iter("file"):
	    name = os.path.realpath(f.get("name")).replace(tree, "")
	    for e in f.iter("error"):
	        out.append(f"{name}:{e.get('line')}:{e.get('column')} {e.get('source').split('.')[-1]}")
	print("\n".join(sorted(out)))
	EOF
}
run() { # run kc|stock TREE NAME
	local report=$out/$3.xml
	if [ "$1" = kc ]; then
		# shellcheck disable=SC2046
		"$root/jvm/detekt/run.sh" $(args "$2" "$report") > "$out/$3.log" 2>&1 || true
	else
		# shellcheck disable=SC2046
		java -jar "$stock" --parallel $(args "$2" "$report") > "$out/$3.log" 2>&1 || true
	fi
	[ -s "$report" ] || { cat "$out/$3.log" >&2; echo "detekt-broken.sh: no report for $3" >&2; exit 1; }
	findings "$report" "$2" > "$out/$3.txt"
}

clean=$out/clean
rm -rf "$clean" && mkdir -p "$clean" && cp -r "$src/commonMain" "$src/jvmMain" "$clean/"
run kc "$clean" kc-clean
run stock "$clean" stock-clean

pkg=commonMain/kotlin/com/squareup/kotlinpoet
status=0
for case in mismatch unresolved; do
	tree=$out/$case
	rm -rf "$tree" && cp -r "$clean" "$tree"
	case $case in
	mismatch)
		printf 'package com.squareup.kotlinpoet\n\ninternal val brokenOnPurpose: Int = "not an int"\n' > "$tree/$pkg/BrokenOnPurpose.kt"
		broken=$pkg/BrokenOnPurpose.kt
		;;
	unresolved)
		# A function and a property whose bodies call what isn't there,
		# among the file's own declarations.
		broken=${pkg/commonMain/jvmMain}/CodeBlock.kt
		[ -s "$tree/$broken" ] || { echo "detekt-broken.sh: no $broken" >&2; exit 1; }
		printf '\ninternal fun brokenHelper(block: CodeBlock): Int = nope(block) + block.missing.size + missingName\n\ninternal val brokenProperty: Missing = brokenHelper(CodeBlock.of(""))\n' >> "$tree/$broken"
		;;
	esac
	run kc "$tree" "kc-$case"
	run stock "$tree" "stock-$case"
	grep -v "^$broken:" "$out/kc-clean.txt" > "$out/want-outside.txt" || true
	grep -v "^$broken:" "$out/kc-$case.txt" > "$out/kc-$case-outside.txt" || true
	# Stock's findings in the file, less those only stock has there
	# without errors, and with those only kc has (all sorted as comm wants).
	grep "^$broken:" "$out/stock-clean.txt" > "$out/stock-clean-inside.txt" || true
	grep "^$broken:" "$out/kc-clean.txt" > "$out/kc-clean-inside.txt" || true
	{
		grep "^$broken:" "$out/stock-$case.txt" |
			LC_ALL=C comm -23 - <(LC_ALL=C comm -23 "$out/stock-clean-inside.txt" "$out/kc-clean-inside.txt") || true
		LC_ALL=C comm -13 "$out/stock-clean-inside.txt" "$out/kc-clean-inside.txt"
	} | LC_ALL=C sort -u > "$out/want-$case-inside.txt"
	grep "^$broken:" "$out/kc-$case.txt" | LC_ALL=C sort > "$out/kc-$case-inside.txt" || true
	echo "== $case ($broken): kc $(wc -l < "$out/kc-clean.txt") findings without errors, $(wc -l < "$out/kc-$case.txt") with them"
	if diff -u "$out/want-outside.txt" "$out/kc-$case-outside.txt"; then
		echo "outside $broken: kc's findings are those without errors"
	else
		status=1
	fi
	if diff -u "$out/want-$case-inside.txt" "$out/kc-$case-inside.txt"; then
		echo "in $broken: kc's findings are stock's ($(wc -l < "$out/kc-$case-inside.txt"))"
	else
		status=1
	fi
	echo "stock: $(wc -l < "$out/stock-clean.txt") findings without errors, $(wc -l < "$out/stock-$case.txt") with them"
done
exit $status
