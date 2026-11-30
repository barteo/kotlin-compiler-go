# kc vs kotlinc on kotlinpoet

square/kotlinpoet 2.4.0's JVM library: 39 files, 8696 lines (commonMain and jvmMain).

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 331 ± 28 ms | — | 548 ms | 99 MB |
| `kc -j 4` | 228 ± 16 ms | 1.4x faster | 600 ms | 104 MB |
| `kotlinc (cold JVM)` | 17,043 ± 673 ms | 51.5x slower | 51,643 ms | 954 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 3552 ms
- Class files: kc 108, kotlinc 120

## In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, as a process per task
(`KC_SERVE=0`) and on `kc -serve`. Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 4,046 ms | 1.0x | 4,895 ms |
| kc, a process per task | 318 ms | 12.7x | 1,199 ms |
| kc -serve | 188 ms | 21.6x | 1,051 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
