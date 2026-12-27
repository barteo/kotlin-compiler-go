# kc vs kotlinc on kotlinx-coroutines-core

Kotlin/kotlinx.coroutines 1.11.0's kotlinx-coroutines-core for the JVM: 169 files, 34248 lines (common, concurrent and jvm).
Both compilers build a copy without the one `@BuilderInference` annotation (`channels/Deprecated.kt`) that Kotlin 2.5 rejects.

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.5 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 573 ± 31 ms | — | 937 ms | 153 MB |
| `kc -j 4` | 371 ± 10 ms | 1.5x faster | 1,009 ms | 167 MB |
| `kotlinc (cold JVM)` | 18,846 ± 739 ms | 32.9x slower | 60,316 ms | 1,080 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 4450 ms
- Class files: kc 884, kotlinc 850

## In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 4,739 ms | 1.0x | 5,340 ms |
| kc -j 1 | 475 ms | 10.0x | 1,094 ms |
| kc -j 4 | 362 ms | 13.1x | 985 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
