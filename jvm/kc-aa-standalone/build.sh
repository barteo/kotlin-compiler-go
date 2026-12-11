#!/usr/bin/env bash
# build.sh builds kc-aa-standalone: the implementation of the Analysis API's
# standalone session builder (buildStandaloneAnalysisAPISession, in JetBrains'
# org.jetbrains.kotlin:kotlin-analysis-api-standalone-surface:2.5.0) on kc, so
# that a tool built on that builder runs on kc-aa when its class path swaps
# JetBrains' implementation jars for kc's, with no change to the tool
# (docs/analysis-api.md, "The standalone session builder").
#
#	jvm/kc-aa-standalone/build.sh [test]
#
# JetBrains' builder doesn't find its implementation through a service
# loader: it calls classes of kotlin-analysis-api-standalone-implementation
# and kotlin-analysis-api-implementation by name. kc-aa-standalone has those
# classes, by the same names and with the same signatures:
#
#   - those that need no FIR, JetBrains' own sources at the Kotlin commit
#     jvm/kc-aa-extras builds from ($copied below), unchanged;
#   - StandaloneProjectFactory, JetBrains' without the FIR implementation's
#     application services (src/.../StandaloneProjectFactory.kt);
#   - FirStandaloneServiceRegistrar, which opens kc's session over the
#     module structure the builder registers (KcStandaloneSessions), and
#     the few FIR and low-level API classes the builder names, as stand-ins
#     (src/).
#
# It writes build/kc-aa-standalone.jar, compiled against kc-aa.jar (built by
# jvm/kc-aa/build.sh when it is missing or older than kc-aa's sources) and
# JetBrains' Analysis API jars. With "test" it then runs test/StandaloneTest.kt
# (compiled against JetBrains' surface jars, as a tool such as detekt is) on
# a class path of JetBrains' three surface jars and its platform interface
# jar, which kc-aa depends on, kc's jars and libkc only:
# a JDK module, a library module and a source module built as detekt builds
# them, and the types, calls and diagnostics of analyze {} over its files.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out=$here/build
mkdir -p "$out/m2"
export JAVA_TOOL_OPTIONS=${KC_JAVA_TOOL_OPTIONS:-}
MAVEN=${MAVEN_REPO:-https://repo1.maven.org/maven2}
# The version of fastutil kc-aa-standalone depends on (jvm/publish reads it here).
FASTUTIL_VERSION=8.5.13
kotlin_version=$(sed -n 's/^VERSION=//p' "$here/../kc-aa-extras/build.sh")
kotlin_commit=$(sed -n 's/^KOTLIN_COMMIT=//p' "$here/../kc-aa-extras/build.sh")

# kc-aa, and the Analysis API jars and libraries it is built with.
kcaa=$here/../kc-aa/build/kc-aa.jar
if [ ! -s "$kcaa" ] || [ -n "$(find "$here/../kc-aa/src" "$here/../libkc/src" "$here/../kc-aa/build.sh" -newer "$kcaa" | head -1)" ]; then
	"$here/../kc-aa/build.sh" >/dev/null
fi
lib=$here/../ksp/build/aa/m2
aa=$lib/kotlin-analysis-api-surface-${kotlin_version}.jar:$lib/kotlin-analysis-api-platform-interface-${kotlin_version}.jar
ijapi=$lib/kotlin-analysis-api-intellij-api-surface-components-${kotlin_version}.jar
runtime=$lib/kotlin-compiler-${kotlin_version}.jar:$lib/kotlin-stdlib-${kotlin_version}.jar:$lib/kotlin-reflect-${kotlin_version}.jar:$lib/kotlinx-coroutines-core-jvm-1.8.0.jar:$lib/annotations-23.0.0.jar
kotlinc() { java -Xmx3g -cp "$runtime" org.jetbrains.kotlin.cli.jvm.K2JVMCompiler -no-stdlib -no-reflect "$@"; }
optins="-opt-in=org.jetbrains.kotlin.CoreEnvironmentDeprecation -opt-in=org.jetbrains.kotlin.psi.KtImplementationDetail"
for m in KaImplementationDetail KaExperimentalApi KaNonPublicApi KaIdeApi KaPlatformInterface; do
	optins="$optins -opt-in=org.jetbrains.kotlin.analysis.api.$m"
done

# JetBrains' sources of the classes that need no FIR: a sparse, blobless,
# shallow checkout at the Kotlin commit jvm/kc-aa-extras compiles kc-aa's extras from.
src=$out/kotlin
standalone=analysis/analysis-api-standalone/analysis-api-standalone-fir/src/org/jetbrains/kotlin/analysis/api/standalone/base
util=analysis/analysis-api-impl-base/src/org/jetbrains/kotlin/analysis/api/impl/base/util
copied=(
	"$standalone/projectStructure/AnalysisApiServiceRegistrar.kt"
	"$standalone/projectStructure/ApplicationServiceRegistration.kt"
	"$standalone/projectStructure/KotlinStaticProjectStructureProvider.kt"
	"$standalone/projectStructure/KaStaticModuleDependentsProvider.kt"
	"$standalone/projectStructure/libraryScopes.kt"
	"$standalone/KotlinStandalonePlatformSettings.kt"
	"$standalone/permissions/KotlinStandaloneAnalysisPermissionOptions.kt"
	"$standalone/modification/KotlinStandaloneModificationTrackerFactory.kt"
	"$standalone/packages/KotlinStandalonePackageProvider.kt"
	"$standalone/declarations/KotlinStandaloneAnnotationsResolver.kt"
	"$standalone/declarations/KotlinStandaloneJvmDependenciesIndex.kt"
	"$standalone/java/KotlinStandaloneJavaModuleAccessibilityChecker.kt"
	"$standalone/java/KotlinStandaloneJavaModuleAnnotationsProvider.kt"
	"$util/LibraryUtils.kt"
	"$util/JdkClassFinder.java"
)
if [ "$(git -C "$src" rev-parse HEAD 2>/dev/null)" != "$kotlin_commit" ] || ! (for f in "${copied[@]}"; do [ -f "$src/$f" ] || exit 1; done); then
	rm -rf "$src"
	git init -q "$src"
	git -C "$src" remote add origin https://github.com/JetBrains/kotlin.git
	git -C "$src" config core.longpaths true
	git -C "$src" sparse-checkout set --no-cone "${copied[@]/#//}"
	git -C "$src" fetch -q --depth 1 --filter=blob:none origin "$kotlin_commit"
	git -C "$src" checkout -q FETCH_HEAD
fi
gen=$out/src
rm -rf "$gen"
for f in "${copied[@]}"; do
	mkdir -p "$(dirname "$gen/$f")"
	cp "$src/$f" "$gen/$f"
done

# The jar: JetBrains' sources and kc's.
classes=$out/classes
rm -rf "$classes"
mkdir -p "$classes"
cp=$kcaa:$runtime:$aa:$lib/caffeine-2.9.3.jar:$lib/checker-qual-3.12.0.jar:$ijapi
kotlinc -cp "$cp" -d "$classes" -module-name kc-aa-standalone -jvm-target 17 -jvm-default=enable $optins -nowarn \
	$(find "$gen" "$here/src" -name '*.kt' -o -name '*.java')
javac -nowarn -encoding UTF-8 --release 17 -cp "$classes:$cp" -d "$classes" $(find "$gen" -name '*.java')
version=${KC_VERSION:-$(sed -n 's/^  KOTLIN_VERSION: *//p' "$root/.github/workflows/pr-checks.yml")-SNAPSHOT}
printf 'Implementation-Title: kc-aa-standalone\nImplementation-Version: %s\nImplementation-Vendor: kotlin-compiler-go\n' "$version" > "$out/manifest.txt"
rm -f "$out/kc-aa-standalone.jar"
(cd "$classes" && jar cfm "$out/kc-aa-standalone.jar" "$out/manifest.txt" .)
echo "$out/kc-aa-standalone.jar"

[ "${1:-}" = test ] || exit 0

# fetch PATH downloads PATH from Maven Central into build/m2, retrying on
# the 429s it sends to busy clients.
fetch() {
	local path=$1 dst=$out/m2/$(basename "$1")
	[ -s "$dst" ] && return
	for i in 1 2 3 4 5 6 7 8; do
		curl -sSfL -o "$dst.tmp" "$MAVEN/$path" && mv "$dst.tmp" "$dst" && return
		sleep $((i * 3))
	done
	echo "build.sh: can't download $MAVEN/$path" >&2
	exit 1
}
# JetBrains' surface jars, which a tool keeps: the builder, the Analysis
# API and the IntelliJ API it is compiled against.
surface=
for a in kotlin-analysis-api-standalone-surface kotlin-analysis-api-surface kotlin-analysis-api-intellij-api-surface-components; do
	fetch org/jetbrains/kotlin/$a/$kotlin_version/$a-$kotlin_version.jar
	surface=$surface:$out/m2/$a-$kotlin_version.jar
done
surface=${surface#:}

# The test, compiled as a tool is: against JetBrains' jars, not kc's.
test=$out/test
rm -rf "$test"
mkdir -p "$test/classes" "$test/lib"
kotlinc -cp "$surface:$runtime" -d "$test/classes" -jvm-target 17 $optins -nowarn "$here/test/StandaloneTest.kt"
# The test's library module: a Kotlin library, compiled here.
kotlinc -cp "$lib/kotlin-stdlib-${kotlin_version}.jar" -d "$test/lib/fixture-lib.jar" -module-name fixture-lib -jvm-target 17 \
	"$here/test/lib/Greeter.kt"

# kc-aa's runtime dependency (jvm/publish): the whole of
# fastutil, of which kotlin-compiler bundles only the classes its IntelliJ
# core uses. JetBrains' IntelliJ API jar, which a tool keeps, uses others
# (ObjectTree, which Disposer makes, an ObjectLinkedOpenCustomHashSet), and
# JetBrains' implementation jar that a tool drops bundled them.
fetch it/unimi/dsi/fastutil/$FASTUTIL_VERSION/fastutil-$FASTUTIL_VERSION.jar

# The tool's class path: its own classes, JetBrains' surface jars and kc's
# artifacts (kc-aa-standalone, kc-aa and their libraries, JetBrains'
# platform interface jar among them), and
# libkc. A build tool may put either first, and a class both have (the
# Analysis API's, IntelliJ's, the PSI's) is the first one's, so the test
# runs on both orders: KC_TEST_ORDER=surface or kc runs one.
for libkc in "$here"/../kc-aa/build/{libkc.so,libkc.dylib,kc.dll}; do [ -f "$libkc" ] && break; done
kc=$out/kc-aa-standalone.jar:$kcaa:$lib/kotlin-analysis-api-platform-interface-${kotlin_version}.jar:$runtime:$lib/caffeine-2.9.3.jar:$out/m2/fastutil-$FASTUTIL_VERSION.jar
java_home=${JAVA_HOME:-$(dirname "$(dirname "$(readlink -f "$(command -v javac)")")")}
for order in ${KC_TEST_ORDER:-surface kc}; do
	case $order in
		surface) cp=$test/classes:$surface:$kc ;;
		kc) cp=$test/classes:$kc:$surface ;;
		*) echo "build.sh: KC_TEST_ORDER is surface or kc" >&2; exit 1 ;;
	esac
	echo "== the surface jars and kc's, $order first"
	java -Xss8m -Dkc.lib="$libkc" -cp "$cp" StandaloneTestKt \
		"$here/test/src" "$java_home" "$test/lib/fixture-lib.jar" "$lib/kotlin-stdlib-${kotlin_version}.jar"
done
