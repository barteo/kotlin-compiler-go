# kc vs kotlinc

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

## 500 files (202004 lines)

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 7,151 ± 206 ms | — | 13,421 ms | 1,052 MB |
| `kc -j 4` | 4,543 ± 212 ms | 1.6x faster | 13,876 ms | 1,147 MB |
| `kotlinc (cold JVM)` | 100,560 ms | 14.1x slower | 256,221 ms | 3,599 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 68375 ms
- Same program output: yes (checksum: 2194537)

### In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 68,790 ms | 1.0x | 69,670 ms |
| kc -j 1 | 7,918 ms | 8.7x | 8,755 ms |
| kc -j 4 | 4,657 ms | 14.8x | 5,637 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

