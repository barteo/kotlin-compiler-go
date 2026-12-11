# Benchmark

`kc` against `kotlinc` 2.5.0, on a generated project and three real
libraries. Earlier runs, including those against `kotlinc` 2.5.0-RC2 and
2.4.21, are in this file's git history.

## Running

| Script | Input | Writes to `bench/results/` |
|---|---|---|
| `bench/run.sh` | generated project | `summary-<sizes>.md` |
| `bench/kotlinpoet-time.sh` | kotlinpoet 2.4.0, JVM | `time-kotlinpoet.md` |
| `bench/coroutines-time.sh` | kotlinx-coroutines-core 1.11.0, JVM | `time-coroutines.md` |
| `bench/ktor-time.sh` | Ktor 3.6.0: `ktor-io`, `ktor-utils`, `ktor-http` | `time-ktor.md` |
| `bench/profile.sh [N]` | generated project, profiling `kotlinc` | `phases-N.md` |
| `bench/coroutines-serve.sh [label=kc...]` | kotlinx-coroutines-core on `kc -serve`, `kc` alone | nothing: prints a table |

```sh
bench/run.sh                                                  # 200 files, about 1 minute
COOLDOWN=0 SIZES=500 RUNS=1 WARM_RUNS=4 bench/run.sh          # 500 files, about 9 minutes
COOLDOWN=0 RUNS=3 WARM_RUNS=10 bench/kotlinpoet-time.sh       # also coroutines-time.sh, ktor-time.sh
ITERS=10 BACKEND_THREADS=1 bench/profile.sh 500               # about 12 minutes
```

Each script times four commands with hyperfine:

- `kc -j 1` and `kc -j <all CPUs>`;
- cold `kotlinc`, a new JVM per run (per module for Ktor);
- warm `kotlinc`: `bench/warm/WarmKotlinc.java` compiles repeatedly in
  one JVM, as the Gradle daemon would, and reports the median of the
  later runs.

`bench/coroutines-serve.sh` measures a change to `kc`: it compiles
kotlinx-coroutines-core again and again on a `kc -serve` per binary, as
the Gradle init script does, deleting the output before each compile,
with the binaries taking turns (`bench/serve.py`). It prints each one's
median time, CPU time and server peak memory, and whether its output is
the first one's byte for byte. `ROUNDS` sets the compiles, `OUT` where
they write (a tmpfs, such as `/dev/shm`, leaves out the file system),
and `PROFILE` a directory for CPU profiles, which `bench/kcprofile.py`
then sums up by phase and kind of work. It needs only the clone and the
standard library (`STDLIB`), not `kotlinc`, hyperfine or Gradle:

```sh
go build -o /tmp/kc-old ./cmd/kc   # before the change, then after it:
go build -o /tmp/kc-new ./cmd/kc
ROUNDS=30 bench/coroutines-serve.sh old=/tmp/kc-old new=/tmp/kc-new
```

The settings are `SIZES` (files per generated project), `RUNS` (cold
`kotlinc` runs), `WARM_RUNS` (runs in the warm JVM), `HEAP` (`kotlinc`'s
heap, 8 GB by default; 4 GB is too small at 1,000 files) and `COOLDOWN`
(seconds idle before every compilation, outside the measured time, for
laptops that throttle).

Each script then builds the same input with Gradle
(`bench/gradle.py`): the generated project as a Kotlin/JVM module, the
libraries as Kotlin Multiplatform builds of their JVM target with their
own settings. It rebuilds them (`--rerun-tasks`) in one warm daemon with
`kotlinc`, in the warm Kotlin daemon, and with `kc` through
[the init script](../README.md#use-it-in-a-gradle-build), on the
`kc -serve` processes the daemon keeps, at `-j 1` and with a goroutine
per CPU (`KC_JOBS`), and times the compile tasks in the daemon, and the
whole build, for a table in its results file.
`GRADLE` is the command (default `gradle`), `GRADLE_ROUNDS` the rounds
(default 12, 5 for the generated project; at least 3) and
`MAVEN_REPO` the repository to resolve from, for the scripts' own
downloads too (default Maven Central).

`bench/gen` writes N files of about 400 lines in 10 packages, using most
of the supported language: cross-file and JDK calls, lambdas, the
standard library and its inline functions, class hierarchies, sealed,
data and enum classes, arrays, extensions and operators, and
`sequence { }` coroutines. Both compilers' programs must print the same
checksum.

The library scripts use the clones that `bench/survey.sh` makes, and
pass the builds' options (module name, opt-ins, `-jvm-default`).
`kotlinc` compiles the source sets as multiplatform fragments, as Gradle
does. Incremental compilation and tests are left out.

kotlinx.coroutines 1.11.0, its latest release, marks one parameter
`@BuilderInference` (`common/src/channels/Deprecated.kt`), which Kotlin
2.5 deprecates with an error. `bench/coroutines-time.sh` compiles a copy
of its sources without that annotation, for both compilers and Gradle;
builder inference needs none since K2.

## Results

A Linux x86_64 cloud machine (4 CPUs, 15 GB), JDK 21, hyperfine 2.0.0,
with the commands above, on 10 December 2026, with `kc` at `2db7228`.

Wall time in Gradle 8.14.3, with the Kotlin Gradle plugin 2.5.0: the
compile tasks, rebuilt in one warm daemon, with `kc` on the `kc -serve`
processes the daemon keeps (`KC_JOBS` sets `-j`) and with warm `kotlinc`
in the Kotlin daemon. Cold `kotlinc` is a new JVM per build (per module
for Ktor), from the command line:

| Input | Files | Lines | `kc -j 1` | `kc -j 4` | `kotlinc` cold | `kotlinc` warm | Warm `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 6.32 s | 4.20 s | 93.7 s | 54.8 s | 8.7x |
| kotlinpoet | 39 | 8.7k | 277 ms | 184 ms | 15.8 s | 3.93 s | 14.2x |
| kotlinx-coroutines-core | 169 | 34k | 732 ms | 558 ms | 29.2 s | 6.20 s | 8.5x |
| Ktor, 3 modules | 236 | 24k | 664 ms | 482 ms | 39.5 s | 6.62 s | 10.0x |

Peak memory (resident set size), `kc` as a process:

| Input | Files | Lines | `kc -j 1` | `kc -j 4` | `kotlinc` cold | Cold `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 1.02 GB | 1.12 GB | 4.32 GB | 4.2x |
| kotlinpoet | 39 | 8.7k | 109 MB | 112 MB | 964 MB | 8.8x |
| kotlinx-coroutines-core | 169 | 34k | 162 MB | 165 MB | 1.06 GB | 6.5x |
| Ktor, 3 modules | 236 | 24k | 108 MB | 116 MB | 968 MB | 9.0x |

- The Gradle times are the compile tasks' own, from the start of each
  task to its end, as the daemon measures them: medians of 10 rounds (3
  for the generated project), after 2 left out, each rebuilding with
  `kotlinc`, `kc -j 1` and `kc -j 4` in turn. The ratios are of the
  medians. The whole builds, with configuration and the jar tasks, are
  in the results files. Cold `kotlinc` is the mean of 3 runs (1 for the
  generated project) with hyperfine.
- A task's time includes Gradle's own work for the task. On a single
  large module that can cancel out what the server saves: a `kc -j 1`
  process, timed alone with hyperfine, took 6.30 s on the generated
  project, and its task on `kc -serve` 6.32 s.
- On `kc -serve`, `kc` saves what a process does before it compiles:
  indexing the JDK and reading the jars' classes it uses. On one module
  that is 100–400 ms. Ktor saves the most, as each of its three modules
  does it in a process; on a server the later two read their jars from
  the first's class path and only the earlier modules' outputs anew,
  with the same output, byte for byte.
- `kc -j 4` can write its class files faster than this machine's disk
  takes them: in an earlier run, a process per module for Ktor took
  794 ms writing to disk and 511 ms writing to `/dev/shm`.
- `kotlinc` runs with an 8 GB heap limit (`HEAP`), and the Kotlin daemon
  with the same. Warm `kotlinc`'s memory and the servers' aren't
  measured; a server compiling Ktor's three modules holds about 200 MB.
- Times vary by 10–20% between sessions, for both compilers, and more
  on a busy cloud machine. The profile and all four inputs ran in one
  session. Warm `kotlinc` was slower in it than in the previous run
  (6.20 s against 4.91 s on coroutines, 3.93 s against 2.65 s on
  kotlinpoet), so the ratios moved more than `kc` did. To measure a
  change to `kc`, time both builds in one session: in this one,
  `kc -j 1` at `75eeda5`, before the latest speed-ups, took 7.50 s on
  the generated project and `2db7228` 6.85 s (hyperfine, 8 runs each);
  earlier the same day, the coroutines compile task took 946 ms with
  `75eeda5` and 752 ms with `2db7228`.
- `kc -j 1` checks and generates code on one goroutine. A few goroutines
  of its own write the class files, and the class path is indexed and
  the standard library's default imports read alongside parsing.
- Full tables, with CPU time, are in [bench/results](../bench/results/).
  Whether `kc`'s library builds are correct (API, `-Xverify:all`, the
  libraries' own tests) is checked in [Survey of real code](survey.md).

## Where kotlinc's time goes

A profile (`bench/profile.sh`, in
[phases-500.md](../bench/results/phases-500.md)): 500 generated
files of 202k lines, warm, on the 4-CPU machine above, both compilers
on one thread.

| Work | `kotlinc` | `kc -j 1` | Ratio |
|:---|---:|---:|---:|
| Parsing | 4.6 s | 0.43 s | ~11x |
| Resolution and type checking | 20.8 s | 3.91 s | ~5x |
| Checkers (warnings and errors) | 17.7 s | none | |
| Reading the class path | 1.3 s | 0.03 s | |
| Backend, with inlining and writing | 30.8 s | 2.07 s | ~15x |
| **Total** | **75.3 s** | **6.90 s** | **11x** |

- There is no hotspot: no single lowering or checker takes more than
  about 1%. The time is spread over 100 IR lowerings and 353 checkers,
  each walking the tree. `kc`'s is spread out too: each call it checks
  is resolved once, and each lambda checked once.
- `kotlinc`'s frontend runs on one core; only its backend can use more.
  With `-Xbackend-threads=0` (a backend thread per core) and without the
  profiler it took 49.1 s, against 76.1 s for the profiled runs.
  (2.5.0-RC2 crashed with it, in `JvmIrCodegenFactory.invokeCodegen`;
  2.5.0 doesn't.) `kc` also checks in parallel.
- `kc` writes the 10,001 class files on goroutines of their own, which
  spent 3.2 s doing so, alongside code generation. Its total is the sum
  of its other phases. Its profiled runs were slower than the timed ones
  of the same session (6.90 s against 6.30 s), so the ratios here are
  lower than the previous run's (14x in total) without `kc` having
  slowed down: see the comparison above.

## What the numbers don't show

They are an upper bound, not a forecast for a Go port of `kotlinc`:

- `kc` compiles a subset of Kotlin ([Unsupported Kotlin](unsupported.md))
  with simpler rules than K2's, and has no separate checkers
  ([Design](design.md)).
- Its inliner and backend are a single simple pass, without an SMAP.
- Real builds run `kotlinc` in the Gradle daemon, incrementally.
