# kc vs kotlinc

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- openjdk version "21.0.13.1" 2026-11-17
- info: kotlinc-jvm 2.5.0-RC2 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

## 200 files (80804 lines)

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 2,786 ± 91 ms | — | 5,810 ms | 420 MB |
| `kc -j 4` | 1,890 ± 35 ms | 1.5x faster | 5,908 ms | 454 MB |
| `kotlinc (cold JVM)` | 58,462 ± 1,193 ms | 21.0x slower | 169,424 ms | 2,182 MB |

- kotlinc in a warm JVM (median of the last 3 of 5 runs in one JVM): 29638 ms
- Same program output: yes (checksum: 717440)

### In Gradle

Gradle 8.14.3, rebuilding the compile task (`--rerun-tasks`) in one warm daemon: kotlinc in the warm
Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`). Medians of 3 rounds, after 2 left out.

| Compiler | The compile task | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 30,473 ms | 1.0x | 31,351 ms |
| kc -j 1 | 3,175 ms | 9.6x | 4,030 ms |
| kc -j 4 | 2,298 ms | 13.3x | 3,205 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.

