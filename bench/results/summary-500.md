# kc vs kotlinc

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.5 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

## 500 files (202004 lines)

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 5,057 ± 295 ms | — | 8,026 ms | 940 MB |
| `kc -j 4` | 3,115 ± 63 ms | 1.6x faster | 9,637 ms | 1,072 MB |
| `kotlinc (cold JVM)` | 83,681 ms | 16.5x slower | 219,217 ms | 3,665 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 53394 ms
- Same program output: yes (checksum: 2194537)

### In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 44,910 ms | 1.0x | 45,545 ms |
| kc -j 1 | 4,938 ms | 9.1x | 5,532 ms |
| kc -j 4 | 3,381 ms | 13.3x | 3,987 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

