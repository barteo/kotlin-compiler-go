# kc vs kotlinc on kotlinpoet

square/kotlinpoet 2.4.0's JVM library: 39 files, 8696 lines (commonMain and jvmMain).

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0-RC2 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 370 ± 32 ms | — | 596 ms | 104 MB |
| `kc -j 4` | 249 ± 27 ms | 1.5x faster | 650 ms | 109 MB |
| `kotlinc (cold JVM)` | 17,039 ± 447 ms | 46.0x slower | 52,091 ms | 982 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 3325 ms
- Class files: kc 108, kotlinc 120

## In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 3,784 ms | 1.0x | 4,664 ms |
| kc -j 1 | 328 ms | 11.5x | 1,210 ms |
| kc -j 4 | 188 ms | 20.1x | 1,064 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
