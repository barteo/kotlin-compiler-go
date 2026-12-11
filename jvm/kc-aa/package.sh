#!/usr/bin/env bash
# package.sh lays out the files of kc's Maven artifacts for jvm/publish,
# which publishes them (docs/analysis-api.md, "Published artifacts"):
#
#	io.github.barteo.kc:kc-aa        build/kc-aa.jar (build.sh) and its sources, with
#	                                 the extras jvm/kc-aa-extras compiles from JetBrains' sources
#	io.github.barteo.kc:kc-aa-standalone
#	                                 the standalone session builder's implementation on kc
#	                                 (jvm/kc-aa-standalone/build.sh) and its sources
#	io.github.barteo.kc:libkc        a natives jar per platform (jvm/libkc/natives.sh)
#
#	jvm/kc-aa/package.sh [OUT_DIR]
#
# It runs build.sh and jvm/kc-aa-standalone/build.sh, then writes OUT_DIR
# (default build/publish): kc-aa.jar, kc-aa-sources.jar, kc-aa-standalone.jar,
# kc-aa-standalone-sources.jar and natives/libkc-natives-<platform>.jar for
# the host. Natives jars of
# other platforms, as the release workflow builds them on their own
# runners, go in OUT_DIR/natives too: KC_NATIVES=DIR copies those in DIR.
# KC_VERSION is the version (default <kotlin>-SNAPSHOT); it goes into
# kc-aa.jar's manifest, and OUT_DIR/version.txt has it for jvm/publish.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
dst=${1:-$here/build/publish}
export KC_VERSION=${KC_VERSION:-$(sed -n 's/^  KOTLIN_VERSION: *//p' "$root/.github/workflows/pr-checks.yml")-SNAPSHOT}
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git -C "$root" log -1 --format=%ct)}

"$here/build.sh" >/dev/null
"$here/../kc-aa-standalone/build.sh" >/dev/null
aa=$here/../ksp/build/aa
out=$here/build

rm -rf "$dst"
mkdir -p "$dst/natives"
dst=$(cd "$dst" && pwd)
echo "$KC_VERSION" > "$dst/version.txt"

# jar --date is JDK 19 and later.
date=$(date -u -d "@$SOURCE_DATE_EPOCH" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r "$SOURCE_DATE_EPOCH" +%Y-%m-%dT%H:%M:%SZ)
dateopt=--date=$date
jar --help 2>&1 | grep -q -- --date || dateopt=
# pack [-m MANIFEST] JAR DIR... writes JAR of the contents of each DIR, in
# sorted order, with MANIFEST's entries in its manifest, or with no manifest.
pack() {
	local mf=(--no-manifest) jar tmp
	if [ "$1" = -m ]; then
		mf=(--manifest "$2")
		shift 2
	fi
	jar=$1
	shift
	tmp=$(mktemp -d)
	for d; do cp -R "$d/." "$tmp/"; done
	(cd "$tmp" && find . -type f | LC_ALL=C sort | sed 's|^\./||' > "$tmp.list" &&
		jar --create $dateopt --file "$jar" "${mf[@]}" @"$tmp.list")
	rm -rf "$tmp" "$tmp.list"
}

kotlin_commit=$(sed -n 's/^KOTLIN_COMMIT=//p' "$here/../kc-aa-extras/build.sh")
kotlin_tag=$(sed -n 's/^KOTLIN_TAG=//p' "$here/../kc-aa-extras/build.sh")

# kc-aa: its classes, and its sources with the generated stubs. It bundles
# the classes of JetBrains' Analysis API implementation that kc-aa and its
# clients use (jvm/kc-aa-extras's extras), compiled from JetBrains' sources: the
# license and a notice of where they come from go with both jars.
meta=$(mktemp -d)
mkdir -p "$meta/META-INF"
cp "$root/LICENSE" "$meta/META-INF/LICENSE"
cat > "$meta/META-INF/NOTICE" <<-EOF
kc-aa bundles classes of the Kotlin Analysis API's implementation (the
light-classes-base module, a few classes of analysis-api-impl-base and the
references of analysis-api-standalone-fir) compiled by kotlin-compiler-go's
jvm/kc-aa-extras/build.sh from the sources of JetBrains/kotlin at $kotlin_tag
($kotlin_commit), against org.jetbrains.kotlin:kotlin-compiler and
JetBrains' Analysis API jars. The one change to the sources is mechanical:
calls of the inline service() and serviceOrNull() helpers of IntelliJ core,
whose bodies kotlin-compiler's copy doesn't have, are getService calls.

Copyright 2010-2025 JetBrains s.r.o. and Kotlin Programming Language
contributors. Licensed under the Apache License, Version 2.0 (LICENSE).
EOF
classes=$(mktemp -d)
(cd "$classes" && jar xf "$out/kc-aa.jar" && mv META-INF/MANIFEST.MF "$classes.mf")
pack -m "$classes.mf" "$dst/kc-aa.jar" "$classes" "$meta"
srcs=$(mktemp -d)
cp -R "$here/src/." "$srcs/"
cp -R "$here/../libkc/src/." "$srcs/"
mkdir -p "$srcs/io/github/barteo/kc/aa"
cp "$out/Stubs.kt" "$srcs/io/github/barteo/kc/aa/Stubs.kt"
cp "$root/LICENSE" "$srcs/LICENSE"
# The extras' sources by their packages: jvm/kc-aa-extras has them under the
# Kotlin repository's module paths, <module>/src/<package path>.
(cd "$aa/src" && find . -type f -path '*/src/*' | while read -r f; do
	p=${f#*/src/}
	mkdir -p "$srcs/$(dirname "$p")" && cp "$f" "$srcs/$p"
done)
pack "$dst/kc-aa-sources.jar" "$srcs" "$meta"
rm -rf "$classes" "$classes.mf" "$srcs" "$meta"

# kc-aa-standalone: its classes, and its sources, kc's and the JetBrains
# sources it compiles unchanged, with the license and a notice of where
# those come from.
standalone=$here/../kc-aa-standalone
meta=$(mktemp -d)
mkdir -p "$meta/META-INF"
cp "$root/LICENSE" "$meta/META-INF/LICENSE"
cat > "$meta/META-INF/NOTICE" <<-EOF
kc-aa-standalone implements the Kotlin Analysis API's standalone session
builder (org.jetbrains.kotlin:kotlin-analysis-api-standalone-surface) on kc.
Some of its classes are compiled by kotlin-compiler-go's
jvm/kc-aa-standalone/build.sh, unchanged, from the sources of
JetBrains/kotlin at $kotlin_tag ($kotlin_commit): analysis-api-standalone-fir's
service registration, project structure, library scopes, package provider,
annotations resolver, Java module and JVM index classes, and
analysis-api-impl-base's LibraryUtils and JdkClassFinder. Its
StandaloneProjectFactory is JetBrains', changed as its header says.

Copyright 2010-2026 JetBrains s.r.o. and Kotlin Programming Language
contributors. Licensed under the Apache License, Version 2.0 (LICENSE).
EOF
classes=$(mktemp -d)
(cd "$classes" && jar xf "$standalone/build/kc-aa-standalone.jar" && mv META-INF/MANIFEST.MF "$classes.mf")
pack -m "$classes.mf" "$dst/kc-aa-standalone.jar" "$classes" "$meta"
# JetBrains' sources by their packages, as kc's are: build/src has them
# under the Kotlin repository's module paths, <module>/src/<package path>.
srcs=$(mktemp -d)
cp -R "$standalone/src/." "$srcs/"
(cd "$standalone/build/src" && find . -type f -path '*/src/*' | while read -r f; do
	p=${f#*/src/}
	mkdir -p "$srcs/$(dirname "$p")" && cp "$f" "$srcs/$p"
done)
pack "$dst/kc-aa-standalone-sources.jar" "$srcs" "$meta"
rm -rf "$classes" "$classes.mf" "$srcs" "$meta"

# libkc's sources: cmd/libkc, the JNI side, and the Java side of it.
srcs=$(mktemp -d)
mkdir -p "$srcs/cmd/libkc"
cp "$root"/cmd/libkc/*.go "$srcs/cmd/libkc/"
cp -R "$here/../libkc/src/." "$srcs/"
cp "$root/LICENSE" "$srcs/LICENSE"
pack "$dst/libkc-sources.jar" "$srcs"
rm -rf "$srcs"

# libkc: the host's natives jar, and those of KC_NATIVES.
"$here/../libkc/natives.sh" "$out/$(cd "$out" && ls libkc.so libkc.dylib kc.dll 2>/dev/null | head -1)" \
	"$dst/natives/host.jar" >/dev/null
# Its platform is in its manifest; jar reads it, as the Git Bash of
# GitHub's Windows runners has no unzip.
mf=$(mktemp -d)
(cd "$mf" && jar xf "$dst/natives/host.jar" META-INF/MANIFEST.MF)
platform=$(sed -n 's/^Kc-Platform: *//p' "$mf/META-INF/MANIFEST.MF" | tr -d '\r')
rm -rf "$mf"
[ -n "$platform" ] || { echo "package.sh: no Kc-Platform in natives/host.jar's manifest" >&2; exit 1; }
mv "$dst/natives/host.jar" "$dst/natives/libkc-natives-$platform.jar"
if [ -n "${KC_NATIVES:-}" ]; then
	cp "$KC_NATIVES"/libkc-natives-*.jar "$dst/natives/"
fi
ls "$dst"/*.jar "$dst"/natives/*.jar
