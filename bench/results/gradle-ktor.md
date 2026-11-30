# Ktor in Gradle: kotlinc and kc

Ktor 3.6.0's ktor-io, ktor-utils and ktor-http, a Kotlin Multiplatform build of their JVM
target (`bench/ktor-gradle.sh`), rebuilt with `--rerun-tasks` in one warm Gradle daemon:
kotlinc in the warm Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`,
as a process per task and on `kc -serve`. Medians of 20 rounds, after 2 left out.

- Machine: Linux x86_64, 4 CPUs
- Revision: 941736c0

| Compiler | The 3 compile tasks | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 4,922 ms | 1.0x | 5,635 ms |
| kc, a process per task | 680 ms | 7.2x | 1,491 ms |
| kc -serve | 376 ms | 13.1x | 1,188 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
