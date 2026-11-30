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
| `bench/serve.py RUNNER [JOBS]` | a library script's `kc` commands, on `kc -serve` | stdout ([Warm kc](#warm-kc)) |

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
with the commands above, on 30 November 2026, with `kc` at `50a2202`.

Wall time:

| Input | Files | Lines | `kc -j 1` | `kc -j 4` | `kotlinc` cold | `kotlinc` warm | Warm `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 5.42 s | 3.76 s | 86.3 s | 56.0 s | 10.3x |
| kotlinpoet | 39 | 8.7k | 279 ms | 207 ms | 14.1 s | 2.79 s | 10.0x |
| kotlinx-coroutines-core | 169 | 34k | 555 ms | 451 ms | 24.0 s | 5.01 s | 9.0x |
| Ktor, 3 modules | 236 | 24k | 638 ms | 491 ms | 38.2 s | 4.64 s | 7.3x |

Peak memory (resident set size):

| Input | Files | Lines | `kc -j 1` | `kc -j 4` | `kotlinc` cold | Cold `kotlinc` / `kc -j 1` |
|---|---:|---:|---:|---:|---:|---:|
| Generated | 500 | 202k | 890 MB | 970 MB | 3.28 GB | 3.7x |
| kotlinpoet | 39 | 8.7k | 101 MB | 108 MB | 947 MB | 9.4x |
| kotlinx-coroutines-core | 169 | 34k | 141 MB | 156 MB | 1.06 GB | 7.5x |
| Ktor, 3 modules | 236 | 24k | 98 MB | 107 MB | 974 MB | 9.9x |

- `kotlinc` runs with an 8 GB heap limit (`HEAP`). Warm `kotlinc`'s
  memory isn't measured.
- Against the run at `c81677a` (19 November), `kc -j 1` took 10% less
  time on Ktor, 7% less on the generated project, 4% less on kotlinpoet
  and 2% less on coroutines; `kc -j 4` took 18% less on Ktor and 16% less
  on the generated project. The Ktor changes since (#246, #251) walk the
  files for opt-in errors in parallel, skip the warning-only passes under
  `-nowarn`, and read class files and the standard library's metadata
  with fewer copies.
- Warm `kotlinc` was faster in this session than in the last: 20% on
  Ktor, 15% on coroutines and 8% on kotlinpoet, while cold `kotlinc`
  moved by under 10%. So the ratios fell although `kc` got faster: at the
  last run's warm times Ktor would be 9.1x, coroutines 10.6x and
  kotlinpoet 10.9x. Ktor is still the furthest from 10x: there it would
  take `kc -j 1` at 464 ms, 27% less than now. Warm itself, on
  `kc -serve`, it takes 387 ms, 12.0x ([Warm kc](#warm-kc)).
- Peak memory grew by 7–13% on the libraries since `c81677a`, and 11% on
  the generated project; which change grew it isn't measured yet.
- Warm `kotlinc` doesn't settle at 500 files on this machine: its four
  runs took 85, 68, 56 and 52 s. The generated row is the least certain.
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
```

Ktor's three modules, on the machine above, 20 rounds each, writing to
`/dev/shm`, with `kc` before (`f85d26a`) and after the server read the
module directories as a layer over the kept jars:

| `kc` | `-j 1` | `-j 4` | Warm `kotlinc` / `kc -j 1` |
|:---|---:|---:|---:|
| A process per module | 637 ms | 455 ms | 7.3x |
| `-serve`, before | 494 ms | 271 ms | 9.4x |
| `-serve`, with layers | 387 ms | 175 ms | 12.0x |

- Before, the server kept only class paths of jars, so `ktor-utils`
  and `ktor-http`, whose class paths end with `ktor-io`'s (and
  `ktor-utils`') output, indexed and read the jars again, as a new
  process does. Now each reads the jars from the first module's class
  path, and only the directories on its own: 76 and 119 classes, in
  under 1 ms of indexing each. What checking learned about the jars'
  classes (members, supertypes, Kotlin metadata) is shared too.
- The output is the same as a process per module's, byte for byte (674
  class files), at `-j 1` and `-j 4`.
- Warm `kotlinc`'s 4.64 s is from the table above. Against `kc`'s first
  round, before anything is warm (523 ms at `-j 1`), it is 8.9x.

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
