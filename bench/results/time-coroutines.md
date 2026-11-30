# kc vs kotlinc on kotlinx-coroutines-core

Kotlin/kotlinx.coroutines 1.11.0's kotlinx-coroutines-core for the JVM: 169 files, 34248 lines (common, concurrent and jvm).

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 633 ± 42 ms | — | 1,128 ms | 140 MB |
| `kc -j 4` | 572 ± 54 ms | 1.1x faster | 1,691 ms | 156 MB |
| `kotlinc (cold JVM)` | 27,713 ± 849 ms | 43.8x slower | 86,060 ms | 1,066 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 6413 ms
- Class files: kc 790, kotlinc 850

## In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, as a process per task
(`KC_SERVE=0`) and on `kc -serve`. Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 6,518 ms | 1.0x | 7,284 ms |
| kc, a process per task | 679 ms | 9.6x | 1,582 ms |
| kc -serve | 558 ms | 11.7x | 1,374 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
