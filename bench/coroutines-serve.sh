#!/bin/sh
# Times kc -serve compiling kotlinx-coroutines-core again and again, as
# the Gradle init script runs it, for one or more kc binaries side by
# side (bench/serve.py). Use it to measure a change to kc: build the
# binary before and after the change and time both in one session.
#
#   bench/coroutines-serve.sh                            # the kc of this tree
#   bench/coroutines-serve.sh base=/tmp/kc-old new=/tmp/kc-new
#   ROUNDS=40 OUT=/dev/shm/kc-out PROFILE=/tmp/prof bench/coroutines-serve.sh
#
# ROUNDS: compiles per binary (default 20; the first 2 are left out). JOBS:
# kc's -j (default 1). OUT: where the class files go (default under
# $TMPDIR; a tmpfs such as /dev/shm leaves out the file system). KEEP=1:
# don't delete the output before each compile. DELETE=1: delete it before
# every compile, also with -sync-output, and time the deletion, as Gradle
# does when it reruns the compile task. PROFILE: a directory for a
# CPU profile of each compile, then summarized by bench/kcprofile.py.
#
# It compiles the sources and options of bench/coroutines-time.sh: it
# needs the clone that bench/survey.sh makes, the Kotlin standard library
# (KOTLIN_HOME, or STDLIB for the jar itself) and, for the first run,
# network access to Maven Central (MAVEN_REPO) for the library's
# dependencies. It needs no kotlinc, hyperfine or Gradle.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
: "${TMPDIR:=/tmp}"
tag=${TAG:-1.11.0}
clone="$TMPDIR/kc-survey/kotlinx-coroutines-$tag/kotlinx-coroutines-core"
deps="$TMPDIR/kc-coroutines-deps"
work="$TMPDIR/kc-coroutines-serve"
kotlin_home=${KOTLIN_HOME:-/opt/homebrew/opt/kotlin/libexec}
stdlib=${STDLIB:-$kotlin_home/lib/kotlin-stdlib.jar}
repo=${MAVEN_REPO:-https://repo1.maven.org/maven2/}

[ -d "$clone" ] || { echo "no kotlinx.coroutines clone at $clone: run bench/survey.sh first"; exit 1; }
[ -f "$stdlib" ] || { echo "no Kotlin standard library at $stdlib: set KOTLIN_HOME or STDLIB"; exit 1; }
mkdir -p "$deps" "$work"
cp=$stdlib
for jar in org/jetbrains/kotlinx/atomicfu-jvm/0.32.1/atomicfu-jvm-0.32.1.jar \
	com/google/android/annotations/4.1.1.4/annotations-4.1.1.4.jar \
	org/codehaus/mojo/animal-sniffer-annotations/1.24/animal-sniffer-annotations-1.24.jar; do
	f="$deps/$(basename "$jar")"
	[ -f "$f" ] || curl -fsSL -o "$f" "${repo%/}/$jar"
	cp="$cp:$f"
done

# The same copy of the sources as bench/coroutines-time.sh, without the
# @BuilderInference that Kotlin 2.5 rejects.
sets="common concurrent jvm"
src="$work/src"
rm -rf "$src"
for s in $sets; do
	mkdir -p "$src/$s"
	cp -R "$clone/$s/src" "$src/$s/"
done
f="$src/common/src/channels/Deprecated.kt"
sed 's/@BuilderInference //' "$f" >"$f.new" && mv "$f.new" "$f"
dirs=$(for s in $sets; do echo "$src/$s/src"; done)
optins=$(for o in kotlin.ExperimentalMultiplatform kotlin.experimental.ExperimentalTypeInference kotlinx.coroutines.DelicateCoroutinesApi \
	kotlinx.coroutines.ExperimentalCoroutinesApi kotlinx.coroutines.ObsoleteCoroutinesApi kotlinx.coroutines.InternalCoroutinesApi \
	kotlinx.coroutines.FlowPreview; do printf ' -opt-in=%s' "$o"; done)

if [ $# -eq 0 ]; then
	(cd "$root" && go build -o "$work/kc" ./cmd/kc)
	set -- "kc=$work/kc"
fi
flags=""
[ "${KEEP:-0}" = 1 ] && flags="--keep"
[ "${DELETE:-0}" = 1 ] && flags="--delete"
[ -n "${PROFILE:-}" ] && flags="$flags --profile $PROFILE"
# shellcheck disable=SC2086 # the arguments are words
python3 "$root/bench/serve.py" -n "${ROUNDS:-20}" --out "${OUT:-$work/out}" $flags "$@" -- \
	-j "${JOBS:-1}" -nowarn -module-name kotlinx-coroutines-core -jvm-default=enable -Xmulti-platform $optins \
	-cp "$cp" $dirs
