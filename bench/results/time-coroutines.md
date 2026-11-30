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
| `kc -j 1` | 550 ± 33 ms | — | 1,045 ms | 143 MB |
| `kc -j 4` | 476 ± 41 ms | 1.2x faster | 1,402 ms | 157 MB |
| `kotlinc (cold JVM)` | 22,768 ± 232 ms | 41.4x slower | 71,332 ms | 1,104 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 5060 ms
- Class files: kc 790, kotlinc 850

## In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 5,531 ms | 1.0x | 6,219 ms |
| kc -j 1 | 576 ms | 9.6x | 1,301 ms |
| kc -j 4 | 394 ms | 14.0x | 1,085 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
