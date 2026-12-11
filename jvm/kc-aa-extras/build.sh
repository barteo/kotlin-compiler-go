#!/usr/bin/env bash
# build.sh gets the Kotlin Analysis API 2.5.0 that kc-aa implements: JetBrains'
# public API jars from Maven Central, and the few classes kc-aa and its clients
# need that only JetBrains' implementation jar has, compiled from the Kotlin
# sources.
#
#	jvm/kc-aa-extras/build.sh [workdir]
#
# It downloads into $workdir/m2 (default workdir: jvm/kc-aa-extras/build)
# org.jetbrains.kotlin:kotlin-compiler:2.5.0 (unshaded, with IntelliJ core,
# Guava, ASM and kotlinx-collections-immutable), the Analysis API's
# kotlin-analysis-api-surface and kotlin-analysis-api-platform-interface, and
# kotlin-analysis-api-intellij-api-surface-components, the IntelliJ API they
# are compiled against, which kc compiles against too but doesn't run with:
# kotlin-compiler's IntelliJ core is the one kc-aa runs on.
#
# It writes $workdir/kc-aa-extras-2.5.0.jar: the classes of JetBrains'
# implementation jar that kc-aa and its clients use, which kc-aa.jar
# bundles (jvm/kc-aa/build.sh): the light-classes-base module, the few plain
# value classes of analysis-api-impl-base that clients such as KSP construct
# directly ($implbase below), and the references of analysis-api-standalone-fir
# ($refs below: KtSimpleNameReference and the mainReference helpers, which
# clients such as detekt resolve names through, and which use light-classes-base).
set -euo pipefail

MAVEN=${MAVEN_REPO:-https://repo1.maven.org/maven2}

here=$(cd "$(dirname "$0")" && pwd)
# The Kotlin version and the commit of its tag (jvm/ksp/build.sh).
VERSION=$(sed -n 's/^VERSION=//p' "$here/../ksp/build.sh")
KOTLIN_TAG=$(sed -n 's/^KOTLIN_TAG=//p' "$here/../ksp/build.sh")
KOTLIN_COMMIT=$(sed -n 's/^KOTLIN_COMMIT=//p' "$here/../ksp/build.sh")
work=${1:-$here/build}
mkdir -p "$work/m2"
work=$(cd "$work" && pwd)
export JAVA_TOOL_OPTIONS=${KC_JAVA_TOOL_OPTIONS:-}

# fetch downloads a Maven artifact into $work/m2, retrying on the 429s
# Maven Central sends to busy clients.
fetch() {
	local path=$1 out=$work/m2/$(basename "$1")
	[ -s "$out" ] && return
	for i in 1 2 3 4 5 6 7 8; do
		curl -sSfL -o "$out.tmp" "$MAVEN/$path" && mv "$out.tmp" "$out" && return
		sleep $((i * 3))
	done
	echo "build.sh: can't download $MAVEN/$path" >&2
	exit 1
}
fetch org/jetbrains/kotlin/kotlin-compiler/$VERSION/kotlin-compiler-$VERSION.jar
for a in kotlin-analysis-api-surface kotlin-analysis-api-platform-interface kotlin-analysis-api-intellij-api-surface-components; do
	fetch org/jetbrains/kotlin/$a/$VERSION/$a-$VERSION.jar
done
fetch org/jetbrains/kotlin/kotlin-stdlib/$VERSION/kotlin-stdlib-$VERSION.jar
fetch org/jetbrains/kotlin/kotlin-reflect/$VERSION/kotlin-reflect-$VERSION.jar
fetch org/jetbrains/kotlinx/kotlinx-coroutines-core-jvm/1.8.0/kotlinx-coroutines-core-jvm-1.8.0.jar
fetch org/jetbrains/annotations/23.0.0/annotations-23.0.0.jar
# The versions gradle/libs.versions.toml pins at $KOTLIN_TAG.
fetch com/github/ben-manes/caffeine/caffeine/2.9.3/caffeine-2.9.3.jar
fetch org/checkerframework/checker-qual/3.12.0/checker-qual-3.12.0.jar
fetch io/opentelemetry/opentelemetry-api/1.41.0/opentelemetry-api-1.41.0.jar
fetch io/opentelemetry/opentelemetry-context/1.41.0/opentelemetry-context-1.41.0.jar

# A sparse, blobless, shallow checkout of the modules' sources.
src=$work/kotlin
modules="analysis/light-classes-base"
implbase_dir=analysis/analysis-api-impl-base/src/org/jetbrains/kotlin/analysis/api/impl/base
implbase="annotations/KaAnnotationImpl.kt annotations/KaBaseNamedAnnotationValue.kt types/KaBaseTypeProjection.kt"
refs=analysis/analysis-api-standalone/analysis-api-standalone-fir/src/org/jetbrains/kotlin/idea/references
if [ "$(git -C "$src" rev-parse HEAD 2>/dev/null)" != $KOTLIN_COMMIT ] || [ ! -d "$src/$implbase_dir" ] || [ ! -d "$src/$refs" ] \
	|| ! (for m in $modules; do [ -d "$src/$m" ] || exit 1; done); then
	rm -rf "$src"
	git init -q "$src"
	git -C "$src" remote add origin https://github.com/JetBrains/kotlin.git
	# Some of the modules' test data paths are longer than Windows allows by default.
	git -C "$src" config core.longpaths true
	git -C "$src" sparse-checkout set $modules $implbase_dir/annotations $implbase_dir/types $refs
	git -C "$src" fetch -q --depth 1 --filter=blob:none origin $KOTLIN_COMMIT
	git -C "$src" checkout -q FETCH_HEAD
fi

# The sources, with mechanical changes for kotlin-compiler's copy of IntelliJ
# core. It has the bodies of the inline service()/serviceOrNull() and
# thisLogger() helpers stripped, so calls to them can't be inlined; they
# become what the helpers do (getService calls on the declared return type,
# Logger.getInstance). It lacks the NlsSafe and IntellijInternalApi
# annotations, which are dropped.
patched=$work/src
rm -rf "$patched"
for m in $modules; do
	mkdir -p "$patched/$m"
	cp -R "$src/$m/src" "$patched/$m/"
done
for f in $implbase; do
	mkdir -p "$(dirname "$patched/$implbase_dir/$f")"
	cp "$src/$implbase_dir/$f" "$patched/$implbase_dir/$f"
done
mkdir -p "$patched/$refs"
cp "$src/$refs"/*.kt "$patched/$refs/"
find "$patched" -name '*.kt' -print0 | xargs -0 perl -0777 -pi -e '
	s/(\):\s*([\w.]+)(?:<[^=\n]*>)?\??\s*=[^\n]*?(?:\n\s*)?[\w.()]+?)\.(?:service|serviceOrNull)\(\)/$1.getService(${2}::class.java)/g;
	s/\.(?:service|serviceOrNull)<([\w.]+)>\(\)/.getService(${1}::class.java)/g;
	s/(?<![\w.])service<([\w.]+)>\(\)/com.intellij.openapi.application.ApplicationManager.getApplication().getService(${1}::class.java)/g;
	s/^import com\.intellij\.openapi\.util\.NlsSafe\n//mg;
	s/\@NlsSafe\s+//g;
	s/^import com\.intellij\.openapi\.util\.IntellijInternalApi\n//mg;
	s/^\s*\@(?:OptIn\(IntellijInternalApi::class\)|IntellijInternalApi)\n//mg;
	s/(?<![\w.])thisLogger\(\)/com.intellij.openapi.diagnostic.Logger.getInstance(this::class.java)/g;'
# native_paths prints the paths on its input as the JVM reads them: on
# Windows (Git Bash) as Windows paths, since the shell converts the paths in
# a command's arguments but not those in an @argfile.
native_paths() { if command -v cygpath >/dev/null 2>&1; then cygpath -m -f -; else cat; fi; }
find "$patched" -name '*.kt' -o -name '*.java' | native_paths > "$work/sources.txt"
find "$patched" -name '*.java' | native_paths > "$work/java-sources.txt"

lib=$work/m2
runtime=$lib/kotlin-compiler-$VERSION.jar:$lib/kotlin-stdlib-$VERSION.jar:$lib/kotlin-reflect-$VERSION.jar:$lib/kotlinx-coroutines-core-jvm-1.8.0.jar:$lib/annotations-23.0.0.jar
# JetBrains' Analysis API jars after kotlin-compiler, whose PSI and IntelliJ
# classes they have copies of: kc-aa runs on kotlin-compiler's.
aa=$lib/kotlin-analysis-api-surface-$VERSION.jar:$lib/kotlin-analysis-api-platform-interface-$VERSION.jar:$lib/kotlin-analysis-api-intellij-api-surface-components-$VERSION.jar
classpath=$runtime:$aa:$lib/caffeine-2.9.3.jar:$lib/checker-qual-3.12.0.jar:$lib/opentelemetry-api-1.41.0.jar:$lib/opentelemetry-context-1.41.0.jar
optins=
for m in KaImplementationDetail KaNonPublicApi KaIdeApi KaExperimentalApi KaPlatformInterface KaContextParameterApi KaSpiExtensionPoint; do
	optins="$optins -opt-in=org.jetbrains.kotlin.analysis.api.$m"
done
out=$work/classes
rm -rf "$out"
java -Xmx4g -cp "$runtime" org.jetbrains.kotlin.cli.jvm.K2JVMCompiler \
	-no-stdlib -no-reflect -cp "$classpath" -d "$out" \
	-module-name kc-aa-extras -jvm-target 17 \
	-Xcontext-parameters -XXLanguage:+NameBasedDestructuring $optins \
	-nowarn @"$work/sources.txt"
# light-classes-base's few Java classes, against the Kotlin ones.
javac -nowarn -encoding UTF-8 --release 17 -cp "$out:$classpath" -d "$out" @"$work/java-sources.txt"
for m in $modules; do
	[ -d "$src/$m/resources" ] && cp -R "$src/$m/resources/." "$out/"
done
jar=$work/kc-aa-extras-$VERSION.jar
rm -f "$jar"
(cd "$out" && jar cf "$jar" .)
echo "$jar"
