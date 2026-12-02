# kc vs kotlinc on kotlinx-coroutines-core

Kotlin/kotlinx.coroutines 1.11.0's kotlinx-coroutines-core for the JVM: 169 files, 34248 lines (common, concurrent and jvm).
Both compilers build a copy without the one `@BuilderInference` annotation (`channels/Deprecated.kt`) that Kotlin 2.5 rejects.

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0-RC2 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 694 ± 55 ms | — | 1,314 ms | 150 MB |
| `kc -j 4` | 656 ± 59 ms | 1.1x faster | 1,842 ms | 162 MB |
| `kotlinc (cold JVM)` | 27,289 ± 77 ms | 39.3x slower | 87,095 ms | 1,076 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 6452 ms
- Class files: kc 790, kotlinc 850

## In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 7,298 ms | 1.0x | 8,219 ms |
| kc -j 1 | 756 ms | 9.6x | 1,593 ms |
| kc -j 4 | 567 ms | 12.9x | 1,408 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
