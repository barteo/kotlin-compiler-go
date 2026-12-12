# kc vs kotlinc on kotlinx-coroutines-core

Kotlin/kotlinx.coroutines 1.11.0's kotlinx-coroutines-core for the JVM: 169 files, 34248 lines (common, concurrent and jvm).
Both compilers build a copy without the one `@BuilderInference` annotation (`channels/Deprecated.kt`) that Kotlin 2.5 rejects.

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 491 ± 35 ms | — | 869 ms | 148 MB |
| `kc -j 4` | 371 ± 29 ms | 1.3x faster | 1,039 ms | 155 MB |
| `kotlinc (cold JVM)` | 22,243 ± 607 ms | 45.3x slower | 69,171 ms | 1,047 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 4719 ms
- Class files: kc 903, kotlinc 850

## In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 5,347 ms | 1.0x | 5,985 ms |
| kc -j 1 | 462 ms | 11.6x | 1,156 ms |
| kc -j 4 | 431 ms | 12.4x | 1,104 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
