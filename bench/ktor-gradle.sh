#!/bin/sh
# Times Ktor's ktor-io, ktor-utils and ktor-http built by Gradle, in one warm
# daemon, with kotlinc (in the warm Kotlin daemon) and with kc through
# tools/gradle/use-kc.init.gradle.kts: as a process per task (KC_SERVE=0)
# and on the kc -serve processes the daemon keeps. Each round rebuilds the
# three modules once in each way, in turn (--rerun-tasks); the first two
# rounds are left out. It writes bench/results/gradle-ktor.md.
#
#	bench/ktor-gradle.sh [ROUNDS]
#
# It needs the Ktor clone of bench/survey.sh and Gradle (GRADLE, default
# gradle). MAVEN_REPO is the Maven repository to resolve from (default
# Maven Central).
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
: "${TMPDIR:=/tmp}"
rounds=${1:-12}
tag=${TAG:-3.6.0}
src="$TMPDIR/kc-survey/ktor-$tag"
work="$TMPDIR/kc-ktor-gradle"
repo=${MAVEN_REPO:-https://repo1.maven.org/maven2/}
gradle=${GRADLE:-gradle}
[ -d "$src" ] || { echo "no Ktor clone at $src: run bench/survey.sh first"; exit 1; }

mkdir -p "$work" "$root/bench/results"
(cd "$root" && go build -o "$work/kc" ./cmd/kc)
cat > "$work/settings.gradle.kts" <<EOF
pluginManagement { repositories { maven("$repo"); gradlePluginPortal() } }
dependencyResolutionManagement { repositories { maven("$repo") } }
rootProject.name = "ktor-kc"
include(":ktor-io", ":ktor-utils", ":ktor-http")
EOF
# Ktor's settings for these modules: multiplatform source sets, explicit
# API mode, language 2.3 and API 2.2, JVM target 1.8, no warnings.
cat > "$work/build.gradle.kts" <<EOF
import org.jetbrains.kotlin.gradle.dsl.*
plugins {
    kotlin("multiplatform") version "2.4.21" apply false
    kotlin("plugin.serialization") version "2.4.21" apply false
}
subprojects {
    apply(plugin = "org.jetbrains.kotlin.multiplatform")
    apply(plugin = "org.jetbrains.kotlin.plugin.serialization")
    val src = "$src/\${project.name}"
    extensions.configure<KotlinMultiplatformExtension> {
        explicitApi()
        jvm { compilerOptions { jvmTarget.set(JvmTarget.JVM_1_8) } }
        compilerOptions {
            languageVersion.set(KotlinVersion.KOTLIN_2_3)
            apiVersion.set(KotlinVersion.KOTLIN_2_2)
            suppressWarnings.set(true)
            freeCompilerArgs.add("-Xexpect-actual-classes")
        }
        sourceSets.getByName("commonMain").kotlin.setSrcDirs(listOf("\$src/common/src"))
        sourceSets.getByName("jvmMain").kotlin.setSrcDirs(listOf("\$src/jvm/src"))
        sourceSets.getByName("commonTest").kotlin.setSrcDirs(listOf<String>())
        sourceSets.getByName("jvmTest").kotlin.setSrcDirs(listOf<String>())
        if (file("\$src/jvmAndPosix/src").exists()) {
            val jvmAndPosix = sourceSets.create("jvmAndPosixMain") {
                dependsOn(sourceSets.getByName("commonMain"))
                kotlin.setSrcDirs(listOf("\$src/jvmAndPosix/src"))
            }
            sourceSets.getByName("jvmMain").dependsOn(jvmAndPosix)
        }
    }
}
EOF
mkdir -p "$work/ktor-io" "$work/ktor-utils" "$work/ktor-http"
cat > "$work/ktor-io/build.gradle.kts" <<'EOF'
kotlin { sourceSets.commonMain.dependencies {
    api("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.11.0")
    api("org.jetbrains.kotlinx:kotlinx-io-core:0.9.1")
    api("org.jetbrains.kotlinx:atomicfu:0.33.0")
} }
EOF
cat > "$work/ktor-utils/build.gradle.kts" <<'EOF'
kotlin {
    sourceSets.commonMain.dependencies {
        api(project(":ktor-io"))
        api("org.jetbrains.kotlinx:kotlinx-serialization-core:1.11.0")
    }
    sourceSets.jvmMain.dependencies { api("org.slf4j:slf4j-api:2.0.19") }
}
EOF
cat > "$work/ktor-http/build.gradle.kts" <<'EOF'
kotlin { sourceSets.commonMain.dependencies { api(project(":ktor-utils")) } }
EOF
cat > "$work/gradle.properties" <<'EOF'
org.gradle.jvmargs=-Xmx3g
kotlin.daemon.jvmargs=-Xmx4g
org.gradle.parallel=true
kotlin.mpp.applyDefaultHierarchyTemplate=false
kotlin.suppressGradlePluginWarnings=DeprecatedGradleVersionWarning
EOF
# The compile tasks' times, as the daemon measures them.
cat > "$work/timing.init.gradle.kts" <<'EOF'
val started = java.util.concurrent.ConcurrentHashMap<String, Long>()
gradle.taskGraph.beforeTask { started[path] = System.nanoTime() }
gradle.taskGraph.afterTask {
    if (name == "compileKotlinJvm") println("TASK $path ${(System.nanoTime() - started[path]!!) / 1_000_000}")
}
EOF

python3 - "$work" "$rounds" "$root" "$gradle" <<'PY'
import os, statistics, subprocess, sys, time
work, rounds, root, gradle = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4]
init = os.path.join(root, 'tools/gradle/use-kc.init.gradle.kts')
modes = {
    'kotlinc': ([], {}),
    'kc, a process per task': (['--init-script', init], {'KC_SERVE': '0'}),
    'kc -serve': (['--init-script', init], {}),
}
base = ['--console=plain', '--init-script', os.path.join(work, 'timing.init.gradle.kts')]
times = {m: {'build': [], 'tasks': []} for m in modes}
def build(mode, record):
    args, env = modes[mode]
    e = dict(os.environ, KC=os.path.join(work, 'kc'), KC_STRICT='1', **env)
    start = time.perf_counter()
    r = subprocess.run([gradle, ':ktor-http:compileKotlinJvm', '--rerun-tasks', *base, *args],
                       cwd=work, env=e, capture_output=True, text=True)
    wall = (time.perf_counter() - start) * 1000
    if r.returncode:
        sys.exit(f'{mode}: gradle failed\n{r.stdout[-3000:]}\n{r.stderr[-3000:]}')
    tasks = [int(l.split()[2]) for l in r.stdout.splitlines() if l.startswith('TASK ')]
    if len(tasks) != 3:
        sys.exit(f'{mode}: {len(tasks)} compile tasks\n{r.stdout[-3000:]}')
    if record:
        times[mode]['build'].append(wall)
        times[mode]['tasks'].append(sum(tasks))
for k in range(rounds):
    for mode in modes:
        build(mode, k >= 2)
    print(f'round {k + 1} of {rounds}', file=sys.stderr)
subprocess.run([gradle, '--stop'], cwd=work, capture_output=True)
n = rounds - 2
kotlinc = statistics.median(times['kotlinc']['tasks'])
out = [
    '# Ktor in Gradle: kotlinc and kc',
    '',
    "Ktor 3.6.0's ktor-io, ktor-utils and ktor-http, a Kotlin Multiplatform build of their JVM",
    'target (`bench/ktor-gradle.sh`), rebuilt with `--rerun-tasks` in one warm Gradle daemon:',
    'kotlinc in the warm Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`,',
    f'as a process per task and on `kc -serve`. Medians of {n} rounds, after 2 left out.',
    '',
    f'- Machine: {os.uname().sysname} {os.uname().machine}, {os.cpu_count()} CPUs',
    f'- Revision: {subprocess.run(["git", "rev-parse", "--short", "HEAD"], cwd=root, capture_output=True, text=True).stdout.strip()}',
    '',
    '| Compiler | The 3 compile tasks | vs kotlinc | Whole build |',
    '|:---|---:|---:|---:|',
]
for mode in modes:
    t = statistics.median(times[mode]['tasks'])
    b = statistics.median(times[mode]['build'])
    out.append(f'| {mode} | {t:,.0f} ms | {kotlinc / t:.1f}x | {b:,.0f} ms |')
out += ['', 'The compile tasks are timed in the daemon, from the start of each task to its end; the',
        'whole build is the gradle command, with its configuration and the jar tasks.', '']
open(os.path.join(root, 'bench/results/gradle-ktor.md'), 'w').write('\n'.join(out))
print('\n'.join(out))
PY
