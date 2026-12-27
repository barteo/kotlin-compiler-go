# kc vs kotlinc on kotlinpoet

square/kotlinpoet 2.4.0's JVM library: 39 files, 8696 lines (commonMain and jvmMain).

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.5 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 287 ± 15 ms | — | 497 ms | 112 MB |
| `kc -j 4` | 209 ± 13 ms | 1.4x faster | 565 ms | 119 MB |
| `kotlinc (cold JVM)` | 13,509 ± 261 ms | 47.1x slower | 41,394 ms | 970 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 2683 ms
- Class files: kc 120, kotlinc 120

## In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 2,776 ms | 1.0x | 3,497 ms |
| kc -j 1 | 238 ms | 11.6x | 963 ms |
| kc -j 4 | 164 ms | 16.9x | 863 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
