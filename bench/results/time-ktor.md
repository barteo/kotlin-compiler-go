# kc vs kotlinc on Ktor

Ktor 3.6.0's ktor-io, ktor-utils and ktor-http JVM libraries: 236 files, 23774 lines.
Modules compile sequentially against the same compiler's preceding outputs.
Cold kotlinc starts one JVM per module; warm kotlinc runs all three in one JVM.
These are compiler timings, excluding Gradle, tests and AtomicFU bytecode transformation.

- Machine: Linux x86_64, 4 CPUs
- Revision: c96561c5
- go version go1.27.2 linux/amd64
- Picked up _JAVA_OPTIONS: -XX:+UnlockDiagnosticVMOptions -XX:DisableIntrinsic=_base64_encodeBlock,_base64_decodeBlock
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Runs: 10 kc builds (plus one warm-up per command), 3 cold kotlinc builds, 10 builds in one JVM
- Cooldown before each complete build (outside timing): 0 s
- Options: -jvm-default=enable, kotlinx.serialization; kotlinc language 2.3, API 2.2, explicit API mode, JVM target 1.8 and multiplatform fragments
- Dependencies: atomicfu 0.33.0, coroutines 1.11.0, kotlinx-io 0.9.1, serialization 1.11.0, SLF4J 2.0.19

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 800 ± 58 ms | — | 1,465 ms | 98 MB |
| `kc -j 4` | 686 ± 58 ms | 1.2x faster | 1,854 ms | 104 MB |
| `kotlinc (cold JVM)` | 46,721 ± 2,783 ms | 58.4x slower | 136,765 ms | 954 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 complete builds): 6369 ms
- Class files: kc 671, kotlinc 668

## In Gradle

Gradle 8.14.3, rebuilding the three modules (`--rerun-tasks`) in one warm daemon: kotlinc in
the warm Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`, as a process
per task (`KC_SERVE=0`) and on `kc -serve`. Medians of 20 rounds, after 2 left out.

| Compiler | The 3 compile tasks | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 6,402 ms | 1.0x | 7,330 ms |
| kc, a process per task | 818 ms | 7.8x | 1,808 ms |
| kc -serve | 410 ms | 15.6x | 1,403 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
