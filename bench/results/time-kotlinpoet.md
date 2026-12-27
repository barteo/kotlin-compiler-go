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
| `kc -j 1` | 281 ± 14 ms | — | 477 ms | 114 MB |
| `kc -j 4` | 208 ± 9 ms | 1.4x faster | 552 ms | 121 MB |
| `kotlinc (cold JVM)` | 11,955 ± 124 ms | 42.5x slower | 36,059 ms | 969 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 2266 ms
- Class files: kc 120, kotlinc 120

## In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 2,850 ms | 1.0x | 3,543 ms |
| kc -j 1 | 254 ms | 11.2x | 917 ms |
| kc -j 4 | 169 ms | 16.9x | 835 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
