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
| `kc -j 1` | 286 ± 15 ms | — | 493 ms | 108 MB |
| `kc -j 4` | 212 ± 14 ms | 1.3x faster | 570 ms | 117 MB |
| `kotlinc (cold JVM)` | 13,843 ± 762 ms | 48.4x slower | 42,668 ms | 969 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 2635 ms
- Class files: kc 120, kotlinc 120

## In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 10 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 3,024 ms | 1.0x | 3,766 ms |
| kc -j 1 | 244 ms | 12.4x | 1,043 ms |
| kc -j 4 | 164 ms | 18.5x | 926 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
