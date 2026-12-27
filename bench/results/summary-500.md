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
| `kc -j 1` | 4,981 ± 118 ms | — | 8,074 ms | 947 MB |
| `kc -j 4` | 3,065 ± 197 ms | 1.6x faster | 9,598 ms | 1,043 MB |
| `kotlinc (cold JVM)` | 78,001 ms | 15.7x slower | 207,843 ms | 3,494 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 57945 ms
- Same program output: yes (checksum: 2194537)

### In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 47,236 ms | 1.0x | 47,926 ms |
| kc -j 1 | 5,335 ms | 8.9x | 6,029 ms |
| kc -j 4 | 3,736 ms | 12.6x | 4,447 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

