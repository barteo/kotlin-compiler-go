# Ktor in Gradle: kotlinc and kc

Ktor 3.6.0's ktor-io, ktor-utils and ktor-http, a Kotlin Multiplatform build of their JVM
target (`bench/ktor-gradle.sh`), rebuilt with `--rerun-tasks` in one warm Gradle daemon:
kotlinc in the warm Kotlin daemon, and kc through `tools/gradle/use-kc.init.gradle.kts`,
as a process per task and on `kc -serve`. Medians of 20 rounds, after 2 left out.

- Machine: Linux x86_64, 4 CPUs
- Revision: 743eadf0

| Compiler | The 3 compile tasks | vs kotlinc | Whole build |
|:---|---:|---:|---:|
| kotlinc | 6,352 ms | 1.0x | 7,329 ms |
| kc, a process per task | 804 ms | 7.9x | 1,750 ms |
| kc -serve | 424 ms | 15.0x | 1,376 ms |

The compile tasks are timed in the daemon, from the start of each task to its end; the
whole build is the gradle command, with its configuration and the jar tasks.
