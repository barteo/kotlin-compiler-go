"""Times a Gradle build's Kotlin/JVM compile tasks with kotlinc and kc, and
prints a markdown section for a benchmark script's results.

    python3 bench/gradle.py DIR ROUNDS KC TASK...

DIR is a Gradle build that the calling script wrote (settings.gradle.kts
and build files). This adds its gradle.properties and an init script that
times the compile tasks, and then rebuilds the TASKs (--rerun-tasks) in one
warm Gradle daemon: with kotlinc, in the warm Kotlin daemon, and with KC
through tools/gradle/use-kc.init.gradle.kts, on the kc -serve processes the
daemon keeps, at -j 1 and at -j with one goroutine per CPU (KC_JOBS). Each
of the ROUNDS rounds rebuilds them once in each way, in turn; the first two
are left out.

GRADLE is the gradle command (default gradle), HEAP the Kotlin daemon's
heap (default 8g).
"""
import os
import statistics
import subprocess
import sys
import time

d, rounds, kc, tasks = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4:]
if rounds < 3:
    sys.exit('gradle.py: ROUNDS must be 3 or more: the first two are left out')
root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
gradle = os.environ.get('GRADLE', 'gradle')
init = os.path.join(root, 'tools/gradle/use-kc.init.gradle.kts')
with open(os.path.join(d, 'gradle.properties'), 'w') as f:
    f.write(f'''org.gradle.jvmargs=-Xmx3g
kotlin.daemon.jvmargs=-Xmx{os.environ.get('HEAP', '8g')}
org.gradle.parallel=true
kotlin.mpp.applyDefaultHierarchyTemplate=false
kotlin.suppressGradlePluginWarnings=DeprecatedGradleVersionWarning
''')
timing = os.path.join(d, 'timing.init.gradle.kts')
with open(timing, 'w') as f:
    f.write('''val started = java.util.concurrent.ConcurrentHashMap<String, Long>()
gradle.taskGraph.beforeTask { started[path] = System.nanoTime() }
gradle.taskGraph.afterTask {
    if (name == "compileKotlin" || name == "compileKotlinJvm") {
        println("TASK $path ${(System.nanoTime() - started[path]!!) / 1_000_000}")
    }
}
''')
cpus = os.cpu_count()
modes = {
    'kotlinc': ([], {}),
    'kc -j 1': (['--init-script', init], {'KC_JOBS': '1'}),
    f'kc -j {cpus}': (['--init-script', init], {'KC_JOBS': str(cpus)}),
}
times = {m: {'build': [], 'tasks': []} for m in modes}
compiles = None
for k in range(rounds):
    for mode, (args, env) in modes.items():
        e = dict(os.environ, KC=kc, KC_STRICT='1', **env)
        e.pop('KC_SERVE', None)
        start = time.perf_counter()
        r = subprocess.run([gradle, *tasks, '--rerun-tasks', '--console=plain', '--init-script', timing, *args],
                           cwd=d, env=e, capture_output=True, text=True)
        wall = (time.perf_counter() - start) * 1000
        took = [int(line.split()[2]) for line in r.stdout.splitlines() if line.startswith('TASK ')]
        if r.returncode or not took or compiles not in (None, len(took)):
            sys.exit(f'gradle.py: {mode}: the build failed\n{r.stdout[-3000:]}\n{r.stderr[-3000:]}')
        compiles = len(took)
        if k >= 2:
            times[mode]['build'].append(wall)
            times[mode]['tasks'].append(sum(took))
    print(f'gradle round {k + 1} of {rounds}', file=sys.stderr)
version = subprocess.run([gradle, '--version'], cwd=d, capture_output=True, text=True).stdout
version = next((line for line in version.splitlines() if line.startswith('Gradle ')), 'Gradle')
subprocess.run([gradle, '--stop'], cwd=d, capture_output=True)

kotlinc = statistics.median(times['kotlinc']['tasks'])
what = 'the compile task' if compiles == 1 else f'the {compiles} compile tasks'
print('## In Gradle\n')
print(f'{version}, rebuilding {what} (`--rerun-tasks`) in one warm daemon: kotlinc in the warm')
print('Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`')
print(f'processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of {rounds - 2} rounds, after 2 left out.\n')
print(f'| Compiler | {what[0].upper() + what[1:]} | vs kotlinc | Whole build |')
print('|:---|---:|---:|---:|')
for mode in modes:
    t = statistics.median(times[mode]['tasks'])
    b = statistics.median(times[mode]['build'])
    print(f'| {mode} | {t:,.0f} ms | {kotlinc / t:.1f}x | {b:,.0f} ms |')
print('\nThe compile tasks are timed in the daemon, from the start of each task to its end; the')
print('whole build is the gradle command, with its configuration and the jar tasks.')
