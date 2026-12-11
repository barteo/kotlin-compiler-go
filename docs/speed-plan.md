# Plan: `kc -j 1` at 10x warm `kotlinc` on kotlinx-coroutines-core

[Benchmark](benchmark.md) has warm `kotlinc` / `kc -j 1` at 8.5x on
kotlinx-coroutines-core (6,202 ms against 732 ms). 10x needs the compile
task at 620 ms or less, 15% off. Ratios move 10–20% between sessions, so
the plan aims at 35–40% off, about 13x.

One change gets past 10x on its own. It is implemented
([Writing](design.md#writing)) and measures 10.3–10.4x in the Gradle
benchmark's build. Changes 3 and 5 are implemented as far as they pay,
for 18 ms and 9 ms of a compile: see their status. The figures of
changes 2 and 4 are estimates from a profile.

| Step | Compile task here | vs `kotlinc` |
|:---|---:|---:|
| Before | 580–630 ms | 7.9–9.0x |
| 1. Class-file creation off the critical path (implemented, measured) | 464–477 ms | 10.3–10.4x |
| 2–5. Less CPU in checking and code generation (estimated) | 370–400 ms | 13–14x |

None of the five raises memory. Four lower it.

## Where the time goes

Measured on 11 December 2026 with `kc` at `e4bf3c9`, on a machine like
the benchmark's (Linux x86_64, 4 CPUs, 15 GB, JDK 21, Gradle 8.14.3,
Kotlin Gradle plugin 2.5.0). `bench/gradle.py` gave `kotlinc` 5,679 ms,
`kc -j 1` 630 ms (9.0x) and `kc -j 4` 551 ms.

The compile task, medians under Gradle:

| Part | Time | Share |
|:---|---:|---:|
| Gradle's own work for the task | 70–90 ms | 13% |
| Parse | 28 ms | 5% |
| Check | 250 ms | 40% |
| Code generation, CPU | 147 ms | 24% |
| Code generation, waiting for class files to be created | 110–130 ms | 19% |

The last row doesn't show in a profile or in a run that overwrites
existing files. The output directory is empty when a compile starts, so
every compile creates 903 class files (in 941 writes), and on this disk a create takes
134–155 µs.

A CPU profile of 240 compiles on `kc -serve` (15,171 samples) has 632 ms
of CPU per compile, of which 416 ms is on the goroutine that compiles:

| Cost on the compiling goroutine | Per compile | Share |
|:---|---:|---:|
| The compiler's own code | 216 ms | 52.0% |
| Hash maps: lookup, insert, hashing | 87 ms | 20.9% |
| Allocation: malloc, slice growth, zeroing | 76 ms | 18.2% |
| Locks and scheduling | 11 ms | 2.6% |
| String comparison and formatting | 10 ms | 2.4% |
| GC assists and write barriers | 9 ms | 2.0% |

The rest of the CPU is garbage collection on other cores (177 ms) and
the class-file writers (28 ms). No function has more than 3% of the
compiling goroutine's time to itself, so the gains below come from
changing representations, not from fixing a hotspot.

## The five changes

### 1. Take class-file creation off the critical path

**Evidence.**

- Real Gradle benchmark, one daemon, 12 measured rounds, modes in turn:

  | Mode | Compile task | `kc -serve` round trip | vs `kotlinc` (5,338 ms) |
  |:---|---:|---:|---:|
  | `kc -j 1`, as today | 619 ms | 549 ms | 8.6x |
  | `kc -j 1`, class files created while checking | 512 ms | 444 ms | 10.4x |

- The same compile outside Gradle, 40 rounds per variant, interleaved:

  | Output | Wall | Code generation |
  |:---|---:|---:|
  | New directory on disk, 4 writers (today) | 559–564 ms | 268–273 ms |
  | New directory on disk, 1 writer | 492–536 ms | 235–254 ms |
  | New directory on disk, files created while checking | 427 ms | 147 ms |
  | Existing files overwritten | 429 ms | 152 ms |
  | tmpfs | 423–430 ms | 147–148 ms |

- Under Gradle a compile spends 368–524 ms of kernel time, against
  47–75 ms when the files exist.
- Writing the 904 class files (3.3 MB) alone: 121–127 ms with one
  writer, 145–301 ms with four, 3–4 ms on tmpfs. Four writers contend
  for the directory's lock. Reading and comparing the files without
  writing takes 6 ms.

**Change.** Give the driver an output stage that starts with the
compile:

- One goroutine creates the directories and the empty class files while
  the sources are parsed and checked, when three cores are idle at
  `-j 1`. The writers then only write bytes.
- The names come from the declarations once they are declared, and for
  lambda and continuation classes from the names of the module's last
  compile, which the server keeps.
- At the end it removes files it created and nothing wrote, and on a
  failed compile all of them.
- Later, for rebuilds: leave a class file alone if its bytes are
  unchanged. Nothing may empty the directory before the compile then,
  and `kc` prunes stale files. This doesn't help the benchmark's
  `kc -j 1`, which runs after `kotlinc` has rewritten the directory.

**Memory.** About 60 KB of names per module on a server, for 64 output
directories at most.

**Status.** Implemented, without the last point (`internal/driver/ahead.go`,
[Writing](design.md#writing)). The class files of kotlinx-coroutines-core
are byte for byte what they were, at `-j 1` and `-j 4`. Measured with
the Gradle benchmark's build and rotation, one daemon, 12 rounds, the
same binary with the stage off and on in turn:

| Mode | Compile task, before | After | vs `kotlinc` (4,914 ms), before | After |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 580 ms | 477 ms | 8.5x | 10.3x |
| `kc -j 4` | 518 ms | 357 ms | 9.5x | 13.8x |

A second session with `-j 1` alone gave 606 ms and 464 ms against
`kotlinc`'s 4,800 ms: 7.9x and 10.4x.

**Limits.**

- The cost is that of creating files in a directory that was just
  deleted and made again, as Gradle's task does. A process compiling
  into a directory that never existed gains nothing (516 ms before,
  522 ms after), and into one deleted and made again, 27 ms (578 ms to
  551 ms).
- A process's first compile knows only the declared classes, 426 of
  kotlinx-coroutines-core's 903. The rest, lambdas and continuations,
  come from the server's last compile of the module.
- A compile that fails removes the files it created: on a server, a
  failing compile of the library took 280 ms where it took 268 ms.

### 2. Intern names, and index tables by them

**Evidence.**

- Hash maps take 87 ms per compile, 20.9% of the compiling goroutine.
  40 ms of that is string-keyed lookups and inserts.
- The scope lookups (`findClassifier`, `topVar1`, `extLevels`,
  `extCalleesFor`, `funsOf`, `classTable.pkg*`) take 38 ms cumulative.
- The shared memo maps (`cmap`) take 15 ms, about 3.6 ms of it in
  their lock. Some of their keys are structs that hold a name string.
- `internal/check` has 492 uses of `map[string]`.

**Change.** A `Name` is a 32-bit id that the lexer interns, with one
hash per identifier token. Identifiers, symbols, class member tables and
package tables hold names, not strings. The per-file lookup caches
become small tables keyed by id, and the memo maps keyed by a symbol and
a name become slots on the symbol.

**Estimate.** 30–40 ms per compile.

**Memory.** Lower: a name is 4 bytes where a string header is 16, and
each spelling is stored once.

### 3. Emit class files from handles, not strings

**Evidence.**

- The constant pool takes 22.5 ms per compile. `Pool.Utf8` is the
  hottest function in code generation (12.3 ms, 8.8% of it): each class
  builds a `map[string]uint16`, 903 maps per compile.
- `appendInnerClasses` takes 8.9 ms. It walks every string constant of
  every class and parses it as a descriptor to find nested classes.
- Building descriptors and JVM names by concatenation (`types.Desc`,
  `MethodDesc`, `GetterName`, `FunSym.JVM`) takes 11.9 ms.
- Together about 43 ms, 30% of code generation.

**Change.** A class, member or descriptor reference is a handle made
once per symbol and kept on it. It carries the encoded bytes, the
parameter kinds the assembler needs for its stack, and whether the class
is nested. The pool maps handle ids through one table it reuses across
classes, and the `InnerClasses` attribute is collected as classes are
referenced.

**Estimate.** 25–30 ms per compile.

**Memory.** Lower in garbage per compile. The handles add a few hundred
kilobytes that last as long as their symbols.

**Status.** Implemented in `internal/classfile` without a handle type
([The constant pool](design.md#the-constant-pool)), for 18 ms of code
generation per compile, where the estimate was 25–30 ms. The class files
of kotlinx-coroutines-core are byte for byte what they were, at `-j 1`
and `-j 4`.

What is in:

- One set of tables finds a pool's constants, and each class gets it
  from the last, emptied: no map is made per class.
- A string the pool was asked for before is found by its address,
  without hashing it: 113,620 of the 222,781 lookups of a compile. A
  class's descriptor is made once and kept on its symbol (`ClassSym`),
  so it is one of them.
- A constant is marked, when it is added, if it can name a nested class
  at all (it has a `$`, or `>.`). `InnerClasses` reads only those.
- A written pool keeps no tables, only its bytes in the class file.

What is not, and why:

- Code generation still names classes, members and descriptors by
  strings, all through it. The string serves as the handle
  where it is one string. A handle type would also spare the hash of
  the lookups that aren't (38,534 per compile, about 2 ms), but not the
  rest of the pool's time: 70,627 new constants per compile, each
  hashed once, copied and entered in a table.
- Method descriptors and accessor names are still concatenated for each
  use (`MethodDesc` 1.8 ms per compile, `GetterName` 1.8 ms, most of it
  while checking), and the assembler still reads a descriptor for a
  call's effect on the stack (2 ms).
- `InnerClasses` is still collected when the class is written, in the
  1.8 ms it takes now.

Measured on a server at `-j 1`, 150 compiles by each binary in turn:

| Per compile | Before | After |
|:---|---:|---:|
| Code generation | 152.0 ms | 134.5 ms |
| Check | 246.6 ms | 244.9 ms |
| Wall | 426 ms | 407 ms |
| CPU | 642.9 ms | 606.1 ms |

A second run of 100 compiles gave 149.1 ms and 130.7 ms of code
generation, 415 ms and 395 ms of wall time. The CPU falls by more than
the wall time because the collector, on other cores, has less to do. By
the profile, per compile: `Pool.Utf8` 16.1 ms to 12.1 ms,
`appendInnerClasses` 8.2 ms to 1.8 ms, `Pool.ref` 7.9 ms to 5.3 ms,
`Pool.Class` 4.8 ms to 1.8 ms, `types.Desc` 5.9 ms to 2.9 ms.

The Gradle benchmark shows it within its spread. Two sessions of 10
timed rounds for each binary gave a compile task of 470 ms and 480 ms
before, 468 ms and 464 ms after, of which the round trip to `kc -serve`
was 402 ms and 404 ms before, 389 ms and 381 ms after, against
`kotlinc`'s 5,000 ms: 10.5x before and 10.7x after.

Peak memory is lower: the medians of 40 one-shot compiles were
164.7 MB before and 153.5 MB after in one run, 161.0 MB and 155.0 MB in
another. The tables that are kept between classes take about 12 KB, and
a quarter of a megabyte at most with their buffers, for each class that
is being generated at a time. A process that compiles again and again
keeps no more than it did: over 200 compiles of `TestRetained`'s
sources its heap, after three collections, grew by 100 KB before and
after.

### 4. Check each file in one traversal

**Evidence.**

- The passes around the body check take 48 ms per compile: opt-in and
  deprecation 16.2 ms, JVM signature clashes 8.9 ms, class path checks
  4.4 ms and about 14 ms in a dozen smaller ones. Code generation's
  `LambdaNames` walks the files once more, for 2.8 ms.
- The generic walker `syntax.Inspect` takes 32 ms cumulative over 176
  call sites, 11 ms of it for the opt-in pass alone.
- These passes run one file after another at any `-j`
  (`check.CheckOptions`), which is part of why `-j 4` is only 1.14–1.31x
  faster than `-j 1`.

**Change.** The body check records what the later passes need where it
resolves it: each use of a declaration that needs opt-in or is
deprecated, each class path dependency, each lambda's number. What still
needs a walk runs as one fused traversal per file, in the worker, with a
typed visitor in place of `Inspect`'s closures.

**Estimate.** 25–35 ms per compile.

**Memory.** The same or lower: the passes' own side maps go.

### 5. Allocate less: substitutions as slices, scratch state reused

**Evidence.**

- Allocation takes 76 ms per compile on the compiling goroutine: slice
  growth 34 ms, objects 15 ms, string concatenation 13 ms.
- A compile allocates 160 MB for 34k lines, 4.7 KB a line, and runs 3
  collections that take 177 ms of CPU on other cores.
- `classSubst` is the largest allocation site (9.5 MB, 6.2%):
  `types.Subst` is a Go map, built for each member access. `system.clone`
  is second (6.7 MB).
- Substitution takes 16 ms cumulative, the constraint systems 20 ms and
  the assembler's `Code` 36 ms, much of it growing slices from empty.

**Change.** A substitution is a short slice indexed by the type
parameter's position, and a class type's is computed once. Each worker
keeps one constraint system and one `Code` that it resets between
functions. Slices that are appended to get their capacity up front.

**Estimate.** 30–40 ms per compile.

**Memory.** Lower: less garbage between collections, so a lower peak
than today's 162 MB.

**Status.** Implemented as far as it pays, for 9 ms of a compile's wall
time and 19 ms of its CPU, where the estimate was 30–40 ms. The class
files of kotlinx-coroutines-core are byte for byte what they were, at
`-j 1` and `-j 4`.

What is in:

- A checker keeps the substitutions of the class types it has seen
  while it checks its file's bodies
  ([Checking](design.md#checking)): 9,409 of a compile's 16,333 are
  found, and making them falls from 4.2 ms to 2.8 ms with the lookups.
- The liveness analysis of a suspend function's locals keeps its sets
  in one array, where it allocated a set for each instruction in each
  round: 3.2 ms to 1.3 ms.
- A method's frames are written as they are made, without a list of
  them: 3.2 ms to 1.9 ms.
- A class that a file's outputs list twice, as that of an object in an
  inline function, is serialized once.
- A method descriptor is put together on the stack and allocated once
  (`codegen.methodDesc` 2.8 ms to 1.2 ms, `types.ParamsDesc` 1.6 ms to
  0.3 ms). A method's locals and operand stack start in one block
  (`Code.push` 1.5 ms to 0.3 ms). The arrays of the `@Metadata`
  annotation are made at their size (3.3 ms to 2.3 ms).

What is not, and why:

- A substitution is still a map. The map is not what substitution
  costs: of the 11.5 ms under `Subst.applyA`, 5.1 ms is interning the
  new argument list, 2.1 ms erasure and 1.8 ms `Type.Has`.
  `types.Subst` has 151 uses, and 90 writes in 30 files of
  `internal/check`.
- A worker keeps no constraint system. A copy of one (`system.clone`,
  4.7 ms, at some 50 places) is a trial that lives next to the system it
  was copied from, and it is already allocated as one block.
- A worker keeps no `Code`. All of a file's methods are alive until its
  classes are written, since a class gets accessors when its nested
  classes use them, and a multifile facade reads a part's parameter
  names after that. Handing a method's buffers back when its class is
  written was tried: allocation in `Code` fell from 9.3 ms to 5.3 ms,
  but emptying the buffers cost 2.7 ms and taking them 1.9 ms, and
  code generation went from 130.0 ms to 129.0 ms. A small allocation
  in Go costs about what a pool does.
- The evidence counted what allocation costs, not what one change can
  reach. The 80 ms is in hundreds of places: the largest are
  `system.clone` (2.6 ms), `classSubst` (2.3 ms) and `resolve1`
  (2.2 ms), and the largest by bytes, `classSubst`, had 6% of them. By
  phase, code generation allocates more than checking bodies does
  (59 MB against 49 MB of a compile's 150 MB).
- The collector's 177 ms is on other cores. With `GOGC=200`, which
  halves its work, a compile took 370 ms against 380 ms, so the garbage
  this change no longer makes is worth a millisecond or two of wall
  time.

Measured on a server at `-j 1`, 150 compiles by each binary in turn:

| Per compile | Before | After |
|:---|---:|---:|
| Code generation | 124.8 ms | 119.3 ms |
| Check | 227.0 ms | 226.4 ms |
| Wall | 377 ms | 368 ms |
| CPU | 561.9 ms | 542.8 ms |

A run of 100 compiles in the other order gave 377 ms and 370 ms of wall
time. By the profile, the CPU spent allocating on the compiling goroutine
fell from 79.8 ms to 70.9 ms.

Peak memory is lower: the medians of 40 one-shot compiles were
155.9 MB before and 146.0 MB after.

## Order of work

1. Change 1, with the names taken from declarations: done. It is the
   step that passes 10x. `bench/coroutines-time.sh` has yet to be run
   with it, for [Benchmark](benchmark.md)'s table.
2. Changes 3 and 5, which stay inside `classfile`, `codegen` and
   `types`. Both are done as far as they pay: see their status.
3. Changes 2 and 4, which touch most of `internal/check`.

Each step is done when:

- The class files of the three libraries and the generated project are
  byte for byte what they were. None of the five changes what `kc`
  writes.
- The box and diagnostics tests pass as before.
- Peak memory in `bench/results` hasn't risen.
- Both builds are timed in one session, as [Benchmark](benchmark.md)
  asks.

`-time` reports how long code generation waited for the writers, since
change 1, in its `write` line.

## Not proposed

- **Tuning the garbage collector.** It takes 28% of the CPU, but on
  cores that are idle at `-j 1`. With `GOGC=off` a compile was slower
  (432 ms against 377 ms), since new memory costs page faults, and a
  higher `GOGC` raises memory.
- **More goroutines at `-j 1`**, such as generating code for a file
  while the next is checked. It changes what `-j 1` means.
- **Overwriting the class files without deleting them.** In Gradle it
  was faster in one run (626 ms against 672 ms) and slower in the next
  (697 ms against 630 ms).
- **Keeping parsed files on the server.** It raises memory.
- **Parsing.** It is 28 ms, 5% of the task.

## How this was measured

- The sources are kotlinx-coroutines-core 1.11.0's (169 files, 34,248
  lines) without the one `@BuilderInference`, as
  `bench/coroutines-time.sh` builds them.
- The Gradle figures are from `bench/gradle.py`'s build and rotation
  (`kotlinc`, then `kc`), with the compile task timed in the daemon.
- The profile is `-cpuprofile` on each of 240 compiles on one
  `kc -serve`, merged. Each sample is classified by the goroutine it is
  on and by the runtime frames below the first frame of `kc`'s own.
- The evidence for change 1 is from a prototype, a patch to the driver
  that created the files the server's last compile of the directory
  wrote. Its status is from the implementation, on the same kind of
  machine after a restart, where `kotlinc` and `kc` were both faster.
  The Gradle init script replaces a task's `kc -serve` when the `kc`
  binary changes, so the two were compared as one binary with the stage
  switched by a file, not as two binaries, which would start a server
  each round.
- The estimates for changes 2–5 take half to two thirds of the cost the
  profile attributes to each, and they overlap a little (string hashing
  in the constant pool is in both 2 and 3's evidence, and counted in 3).
