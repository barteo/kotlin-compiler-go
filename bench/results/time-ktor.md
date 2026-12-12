# kc vs kotlinc on Ktor

Ktor 3.6.0's ktor-io, ktor-utils and ktor-http JVM libraries: 236 files, 23774 lines.
Modules compile sequentially against the same compiler's preceding outputs.
Cold kotlinc starts one JVM per module; warm kotlinc runs all three in one JVM.
These are compiler timings, excluding Gradle, tests and AtomicFU bytecode transformation.

- Machine: Linux x86_64, 4 CPUs
- Revision: 5f63941
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Runs: 10 kc builds (plus one warm-up per command), 3 cold kotlinc builds, 10 builds in one JVM
- Cooldown before each complete build (outside timing): 0 s
- Options: -jvm-default=enable, kotlinx.serialization; kotlinc language 2.3, API 2.2, explicit API mode, JVM target 1.8 and multiplatform fragments
- Dependencies: atomicfu 0.33.0, coroutines 1.11.0, kotlinx-io 0.9.1, serialization 1.11.0, SLF4J 2.0.19

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 677 ± 26 ms | — | 1,324 ms | 104 MB |
| `kc -j 4` | 471 ± 19 ms | 1.4x faster | 1,351 ms | 113 MB |
| `kotlinc (cold JVM)` | 36,551 ± 733 ms | 54.0x slower | 107,586 ms | 952 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 complete builds): 5062 ms
- Class files: kc 671, kotlinc 668

## In Gradle

Gradle 8.14.3, rebuilding the 3 compile tasks (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The 3 compile tasks | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 6,151 ms | 1.0x | 6,925 ms |
| kc -j 1 | 494 ms | 12.4x | 1,413 ms |
| kc -j 4 | 378 ms | 16.3x | 1,200 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
