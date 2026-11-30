# kc vs kotlinc

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

## 500 files (202004 lines)

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 5,489 ± 363 ms | — | 12,324 ms | 906 MB |
| `kc -j 4` | 3,424 ± 183 ms | 1.6x faster | 10,864 ms | 980 MB |
| `kotlinc (cold JVM)` | 80,015 ms | 14.6x slower | 201,499 ms | 3,600 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 59997 ms
- Same program output: yes (checksum: 2194537)

### In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 51,060 ms | 1.0x | 51,748 ms |
| kc -j 1 | 5,000 ms | 10.2x | 5,639 ms |
| kc -j 4 | 3,233 ms | 15.8x | 3,961 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

