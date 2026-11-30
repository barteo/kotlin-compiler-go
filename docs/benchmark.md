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
| `bench/serve.py RUNNER [JOBS]` | the `kc` commands of a script above, on `kc -serve` | stdout |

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

Each script then builds the same input with Gradle, if it is installed
(`bench/gradle.py`): the generated project as a Kotlin/JVM module, the
libraries as Kotlin Multiplatform builds of their JVM target with their
own settings. It rebuilds them (`--rerun-tasks`) in one warm daemon with
`kotlinc`, in the warm Kotlin daemon, and with `kc` through
[the init script](../README.md#use-it-in-a-gradle-build), as a process
per task (`KC_SERVE=0`) and on the `kc -serve` processes the daemon
keeps, and times the compile tasks in the daemon, and the whole build,
for a table in its results file.
`GRADLE` is the command (default `gradle`), `GRADLE_ROUNDS` the rounds
(default 12, 5 for the generated project; `0` leaves Gradle out) and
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

## Results

A Linux x86_64 cloud machine (4 CPUs, 15 GB), JDK 21, hyperfine 2.0.0,
with the commands above, on 30 November 2026, with `kc` at `3ba9f97`.

Wall time, both compilers warm: `kc` on one `kc -serve` that compiles
the same input again and again (`bench/serve.py`), as warm `kotlinc`
does in one JVM:

| Input | Files | Lines | `kc -j 1` warm | `kc -j 4` warm | `kotlinc` cold | `kotlinc` warm | Warm `kotlinc` / warm `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 5.33 s | 2.94 s | 113.0 s | 70.3 s | 13.2x |
| kotlinpoet | 39 | 8.7k | 226 ms | 142 ms | 17.0 s | 3.55 s | 15.7x |
| kotlinx-coroutines-core | 169 | 34k | 641 ms | 477 ms | 27.7 s | 6.41 s | 10.0x |
| Ktor, 3 modules | 236 | 24k | 495 ms | 407 ms | 46.7 s | 6.37 s | 12.9x |

`kc` as a process per run (per module for Ktor), as the scripts time it
with hyperfine:

| Input | `kc -j 1` | `kc -j 4` | Warm `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|
| Generated | 6.42 s | 4.55 s | 10.9x |
| kotlinpoet | 331 ms | 228 ms | 10.7x |
| kotlinx-coroutines-core | 633 ms | 572 ms | 10.1x |
| Ktor, 3 modules | 800 ms | 686 ms | 8.0x |

Peak memory (resident set size), `kc` as a process:

| Input | Files | Lines | `kc -j 1` | `kc -j 4` | `kotlinc` cold | Cold `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 895 MB | 961 MB | 4.07 GB | 4.6x |
| kotlinpoet | 39 | 8.7k | 99 MB | 104 MB | 954 MB | 9.6x |
| kotlinx-coroutines-core | 169 | 34k | 140 MB | 156 MB | 1.07 GB | 7.6x |
| Ktor, 3 modules | 236 | 24k | 98 MB | 104 MB | 954 MB | 9.7x |

- Warm `kc` is the median of 20 rounds (10 for the generated project),
  after 2 left out, each a process and then the server compiling the
  input, writing to the same disk as warm `kotlinc`. The ratios are of
  the medians. `bench/serve.py` replays the `run-kc.sh` that each
  library script writes in its work directory, or the `run-kc-N.sh` of
  `bench/run.sh`; its output goes to `/dev/shm` unless `OUT` names
  another directory:

  ```sh
  OUT=$TMPDIR python3 bench/serve.py $TMPDIR/kc-ktor-time/run-kc.sh 1        # after bench/ktor-time.sh
  OUT=$TMPDIR python3 bench/serve.py $TMPDIR/kc-bench/run-kc-500.sh 1 12     # after bench/run.sh
  ```
- Warm, `kc` saves what a process does before it compiles: indexing the
  JDK and reading the jars' classes it uses. On one module that is
  100–400 ms. Ktor saves the most, as each of its three modules does
  it in a process; on the server the later two read their jars from
  the first's class path and only the earlier modules' outputs anew,
  with the same output, byte for byte.
- `kc -j 4` can write its class files faster than this machine's disk
  takes them: in an earlier run, warm Ktor at `-j 4` took 451 ms writing
  to disk and 210 ms writing to `/dev/shm`, and a process per module
  794 ms against 511 ms. At `-j 1` the disk cost little (436 ms against
  433 ms warm).
- `kotlinc` runs with an 8 GB heap limit (`HEAP`). Warm `kotlinc`'s
  memory and the server's aren't measured; a server compiling Ktor's
  three modules holds about 200 MB.
- The last run, at `209c907`, was an hour earlier on the same instance
  of the machine, and `kc` hasn't changed since. Warm `kotlinc` took 26%
  more time in this one on Ktor, 11% more on kotlinpoet, 7% more on
  coroutines and 2% less on the generated project; a process of
  `kc -j 1` from 3% less (coroutines) to 17% more (kotlinpoet).
- Warm `kotlinc` doesn't settle at 500 files on this machine: its four
  runs took 110, 90, 70 and 68 s. The generated row is the least certain.
- Times vary by 10–20% between sessions, for both compilers, and more
  on a busy cloud machine. To measure a change to `kc`, time both builds
  in one session.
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
