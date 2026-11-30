# Benchmark

`kc` against `kotlinc` 2.4.21, on a generated project and three real
libraries. Earlier runs are in this file's git history.

## Running

| Script | Input | Writes to `bench/results/` |
|---|---|---|
| `bench/run.sh` | generated project | `summary-<sizes>.md` |
| `bench/kotlinpoet-time.sh` | kotlinpoet 2.4.0, JVM | `time-kotlinpoet.md` |
| `bench/coroutines-time.sh` | kotlinx-coroutines-core 1.11.0, JVM | `time-coroutines.md` |
| `bench/ktor-time.sh` | Ktor 3.6.0: `ktor-io`, `ktor-utils`, `ktor-http` | `time-ktor.md` |
| `bench/profile.sh [N]` | generated project, profiling `kotlinc` | `phases-N.md` |
| `bench/serve.py RUNNER [JOBS]` | the `kc` commands of a script above, on `kc -serve` | stdout ([Warm kc](#warm-kc)) |
| `bench/ktor-gradle.sh [ROUNDS]` | Ktor's three modules, built by Gradle | `gradle-ktor.md` ([In Gradle](#in-gradle)) |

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

The settings are `SIZES` (files per generated project), `RUNS` (cold
`kotlinc` runs), `WARM_RUNS` (runs in the warm JVM), `HEAP` (`kotlinc`'s
heap, 8 GB by default; 4 GB is too small at 1,000 files) and `COOLDOWN`
(seconds idle before every compilation, outside the measured time, for
laptops that throttle).

`bench/gen` writes N files of about 400 lines in 10 packages, using most
of the supported language: cross-file and JDK calls, lambdas, the
standard library and its inline functions, class hierarchies, sealed,
data and enum classes, arrays, extensions and operators, and
`sequence { }` coroutines. Both compilers' programs must print the same
checksum.

The library scripts use the clones that `bench/survey.sh` makes, and
pass the builds' options (module name, opt-ins, `-jvm-default`).
`kotlinc` compiles the source sets as multiplatform fragments, as Gradle
does. Gradle itself, incremental compilation and tests are left out.

## Results

A Linux x86_64 cloud machine (4 CPUs, 15 GB), JDK 21, hyperfine 2.0.0,
with the commands above, on 30 November 2026, with `kc` at `209c907`.

Wall time, both compilers warm: `kc` on one `kc -serve` that compiles
the same input again and again (`bench/serve.py`, as in
[Warm kc](#warm-kc)), as warm `kotlinc` does in one JVM:

| Input | Files | Lines | `kc -j 1` warm | `kc -j 4` warm | `kotlinc` cold | `kotlinc` warm | Warm `kotlinc` / warm `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 5.27 s | 2.81 s | 95.7 s | 71.8 s | 13.6x |
| kotlinpoet | 39 | 8.7k | 216 ms | 166 ms | 17.0 s | 3.21 s | 14.8x |
| kotlinx-coroutines-core | 169 | 34k | 641 ms | 478 ms | 26.4 s | 6.01 s | 9.4x |
| Ktor, 3 modules | 236 | 24k | 436 ms | 451 ms | 43.6 s | 5.07 s | 11.6x |

`kc` as a process per run (per module for Ktor), as the scripts time it
with hyperfine:

| Input | `kc -j 1` | `kc -j 4` | Warm `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|
| Generated | 6.19 s | 4.02 s | 11.6x |
| kotlinpoet | 283 ms | 225 ms | 11.3x |
| kotlinx-coroutines-core | 649 ms | 542 ms | 9.3x |
| Ktor, 3 modules | 711 ms | 690 ms | 7.1x |

Peak memory (resident set size), `kc` as a process:

| Input | Files | Lines | `kc -j 1` | `kc -j 4` | `kotlinc` cold | Cold `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 889 MB | 977 MB | 4.14 GB | 4.7x |
| kotlinpoet | 39 | 8.7k | 100 MB | 105 MB | 950 MB | 9.5x |
| kotlinx-coroutines-core | 169 | 34k | 144 MB | 156 MB | 1.07 GB | 7.4x |
| Ktor, 3 modules | 236 | 24k | 98 MB | 104 MB | 961 MB | 9.8x |

- Warm `kc` is the median of 20 rounds (10 for the generated project),
  after 2 left out, each a process and then the server compiling the
  input, writing to the same disk as warm `kotlinc` (`OUT=$TMPDIR
  bench/serve.py`). The ratios are of
  the medians.
- Warm, `kc` saves what a process does before it compiles: indexing the
  JDK and reading the jars' classes it uses. On one module that is
  100–400 ms. Ktor saves the most, as each of its three modules does
  it in a process; on the server the later two also share the first's
  jars ([Warm kc](#warm-kc)).
- `kc -j 4` writes its class files faster than this machine's disk takes
  them: in this run, warm Ktor at `-j 4` took 451 ms writing to disk and
  210 ms writing to `/dev/shm`, and a process per module 794 ms against
  511 ms. At `-j 1` the disk costs little (436 ms against 433 ms warm).
- `kotlinc` runs with an 8 GB heap limit (`HEAP`). Warm `kotlinc`'s
  memory and the server's aren't measured; a server compiling Ktor's
  three modules holds about 200 MB ([In Gradle](#in-gradle)).
- This run is on another instance of the machine than the last one, at
  `941736c`, earlier on the same day; `kc` hasn't changed since. Both
  compilers were slower on it, `kotlinc` far more: warm `kotlinc` took
  28% more time on Ktor, 34% more on coroutines, 39% more on the
  generated project and 42% more on kotlinpoet, `kc` as a process
  6–13% more. So the ratios rose: at the last run's warm `kotlinc`
  times, a process of `kc -j 1` would be 5.6x on Ktor, 8.0x on
  kotlinpoet, 6.9x on coroutines and 8.3x on the generated project, and
  warm `kc` would be 9.1x, 10.4x, 7.0x and 9.8x.
- Warm `kotlinc` doesn't settle at 500 files on this machine: its four
  runs took 102, 75, 72 and 61 s. The generated row is the least certain.
- Times vary by 10–20% between sessions, for both compilers, and more
  on a busy cloud machine. To measure a change to `kc`, time both builds
  in one session.
- `kc -j 1` checks and generates code on one goroutine. A few goroutines
  of its own write the class files, and the class path is indexed and
  the standard library's default imports read alongside parsing.
- Full tables, with CPU time, are in [bench/results](../bench/results/).
  Whether `kc`'s library builds are correct (API, `-Xverify:all`, the
  libraries' own tests) is checked in [Survey of real code](survey.md).

## Warm kc

Warm `kotlinc` compiles in a JVM it keeps; `kc -serve` keeps the class
path and the classes it read from it in the same way
([README](../README.md)). `bench/serve.py` runs a library script's
`kc` commands on one server, the build's earlier modules' outputs on
each later module's class path, interleaved with a process per module:

```sh
python3 bench/serve.py $TMPDIR/kc-ktor-time/run-kc.sh 1     # after bench/ktor-time.sh
OUT=$TMPDIR python3 bench/serve.py $TMPDIR/kc-bench/run-kc-500.sh 4 12   # after bench/run.sh, writing to disk
```

The library scripts write `run-kc.sh` in their work directories
(`kc-kotlinpoet-time`, `kc-coroutines-time`, `kc-ktor-time`), and
`bench/run.sh` a `run-kc-N.sh` per size in `kc-bench`. The outputs go to
`/dev/shm` unless `OUT` names another directory; the warm table in
[Results](#results) wrote to `$TMPDIR`, on the disk where warm `kotlinc`
writes.

Ktor's three modules, in the last run, at `941736c`, on the previous
instance of the machine, whose warm `kotlinc` took 3.96 s; 20 rounds
each (after 2 left out), writing to `/dev/shm`, with `kc` before
(`f85d26a`) and after (`941736c`) the server read the module
directories as a layer over the kept jars:

| `kc` | `-j 1` | `-j 4` | Warm `kotlinc` / `kc -j 1` |
|:---|---:|---:|---:|
| A process per module | 572 ms | 412 ms | 6.9x |
| `-serve`, before | 423 ms | 258 ms | 9.4x |
| `-serve`, with layers | 333 ms | 162 ms | 11.9x |

- Before, the server kept only class paths of jars, so `ktor-utils`
  and `ktor-http`, whose class paths end with `ktor-io`'s (and
  `ktor-utils`') output, indexed and read the jars again, as a new
  process does. Now each reads the jars from the first module's class
  path, and only the directories on its own: 76 and 119 classes, in
  under 1 ms of indexing each. What checking learned about the jars'
  classes (members, supertypes, Kotlin metadata) is shared too.
- The output is the same as a process per module's, byte for byte (674
  files), at `-j 1` and `-j 4`.
- The ratios are of the medians, against that run's warm `kotlinc`;
  the first round, before the server is warm, isn't in them.

## In Gradle

`bench/ktor-gradle.sh` builds the same three Ktor modules with Gradle
8.14, as a Kotlin Multiplatform build of their JVM target with Ktor's
settings, and rebuilds them (`--rerun-tasks`) in one warm Gradle daemon:
with `kotlinc`, in the warm Kotlin daemon, and with `kc` through
[the init script](../README.md#use-it-in-a-gradle-build), as a process
per task (`KC_SERVE=0`) and on the `kc -serve` processes the daemon
keeps. In
[gradle-ktor.md](../bench/results/gradle-ktor.md), 20 rounds, at
`941736c`, in the same run as the table above, on the previous instance
of the machine:

| Compiler | The 3 compile tasks | vs `kotlinc` | Whole build |
|:---|---:|---:|---:|
| `kotlinc` | 4,922 ms | 1.0x | 5,635 ms |
| `kc`, a process per task | 680 ms | 7.2x | 1,491 ms |
| `kc -serve` | 376 ms | 13.1x | 1,188 ms |

- The compile tasks are timed in the daemon, from the start of each to
  its end, so they include Gradle's work for the task (fingerprinting
  its inputs) and the init script's. Warm `kotlinc` took 1.0 s more
  here than in `bench/warm` in that run (3.96 s), which runs it without
  Gradle.
- Gradle passes each module the earlier modules as jars, before the
  libraries, and rebuilds them every build. The init script names
  them in `-build-cp`, so a server keys each module's class path on
  its libraries alone and reads the jars of `ktor-io` and `ktor-utils`
  anew over them. The modules' libraries differ (`ktor-utils` adds
  kotlinx.serialization and SLF4J), so each module has a class path of
  its own on the server, which stays warm for its next build.
- The whole build is the `gradle` command, with about 0.8 s of
  configuration, jar tasks and client start-up that `kc` doesn't
  change.
- The output is the same as a process per task's, byte for byte.

## Where kotlinc's time goes

A profile (`bench/profile.sh`, in
[phases-500.md](../bench/results/phases-500.md)): 500 generated
files of 202k lines, warm, on the 4-CPU machine above, both compilers
on one thread.

| Work | `kotlinc` | `kc -j 1` | Ratio |
|:---|---:|---:|---:|
| Parsing | 9.2 s | 0.72 s | ~13x |
| Resolution and type checking | 28.0 s | 3.53 s | ~8x |
| Checkers (warnings and errors) | 22.8 s | none | |
| Reading the class path | 1.7 s | 0.02 s | |
| Backend, with inlining and writing | 50.8 s | 2.32 s | ~22x |
| **Total** | **112.4 s** | **6.87 s** | **16x** |

- There is no hotspot: no single lowering or checker takes more than
  about 2%. The time is spread over 93 IR lowerings and 347 checkers,
  each walking the tree. `kc`'s is spread out too: each call it checks
  is resolved once, and each lambda checked once.
- `kotlinc`'s frontend runs on one core; only its backend can use more.
  With `-Xbackend-threads=0` (a backend thread per core) and without the
  profiler it took 54.8 s, against 112.2 s for the profiled runs. `kc`
  also checks in parallel.
- `kc` writes the 10,001 class files on goroutines of their own, which
  spent 3.3 s doing so, alongside code generation.

## What the numbers don't show

They are an upper bound, not a forecast for a Go port of `kotlinc`:

- `kc` compiles a subset of Kotlin ([Unsupported Kotlin](unsupported.md))
  with simpler rules than K2's, and has no separate checkers
  ([Design](design.md)).
- Its inliner and backend are a single simple pass, without an SMAP.
- Real builds run `kotlinc` in the Gradle daemon, incrementally.
