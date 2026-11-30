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
| `kc -j 1` | 6,419 ± 213 ms | — | 13,250 ms | 895 MB |
| `kc -j 4` | 4,554 ± 220 ms | 1.4x faster | 14,204 ms | 961 MB |
| `kotlinc (cold JVM)` | 112,958 ms | 17.6x slower | 268,158 ms | 4,074 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 70282 ms
- Same program output: yes (checksum: 2194537)

### In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, as a process per task
(`KC_SERVE=0`) and on `kc -serve`. Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 56,739 ms | 1.0x | 57,703 ms |
| kc, a process per task | 4,599 ms | 12.3x | 5,460 ms |
| kc -serve | 4,133 ms | 13.7x | 5,047 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

