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
| `kc -j 1` | 6,003 ± 297 ms | — | 9,351 ms | 979 MB |
| `kc -j 4` | 3,221 ± 89 ms | 1.9x faster | 10,016 ms | 1,050 MB |
| `kotlinc (cold JVM)` | 106,667 ms | 17.8x slower | 263,757 ms | 3,525 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 82660 ms
- Same program output: yes (checksum: 2194537)

### In Gradle

Gradle 8.14.9, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 61,097 ms | 1.0x | 61,960 ms |
| kc -j 1 | 6,120 ms | 10.0x | 6,972 ms |
| kc -j 4 | 4,023 ms | 15.2x | 4,844 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

