# Plan: `kc -j 1` at 10x warm `kotlinc` on kotlinx-coroutines-core

[Benchmark](benchmark.md) has warm `kotlinc` / `kc -j 1` at 8.5x on
kotlinx-coroutines-core (6,202 ms against 732 ms). 10x needs the compile
task at 620 ms or less, 15% off. Ratios move 10–20% between sessions, so
the plan aims at 35–40% off, about 13x.

One change gets past 10x on its own. It is implemented
([Writing](design.md#writing)) and measures 10.3–10.4x in the Gradle
benchmark's build. Change 2 is implemented too, and gave a third of its
estimate: 10 ms of checking per compile, which the Gradle benchmark
can't tell from its noise. The other three are estimates from a
profile.

| Step | Compile task here | vs `kotlinc` |
|:---|---:|---:|
| Before | 580–630 ms | 7.9–9.0x |
| 1. Class-file creation off the critical path (implemented, measured) | 464–477 ms | 10.3–10.4x |
| 2. Interned names (implemented, measured on a server) | 9 ms less | the same within noise |
| 3–5. Less CPU in checking and code generation (estimated) | 385–415 ms | 12–13x |

The last row is the plan's first estimate for changes 2–5, 370–400 ms,
less what change 2 was to give and didn't.

None of the five raises memory. Four were to lower it; change 2, as
implemented, leaves it where it was.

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

**Status.** Implemented in part (`internal/names`,
`internal/check/names.go`, [Checking](design.md#checking)), for about a
third of the estimate: 10 ms per compile, not 30–40. The class files of
kotlinx-coroutines-core are byte for byte what they were, at `-j 1` and
`-j 4`.

What is in:

- The lexer interns each identifier, with its one hash. The syntax tree
  holds the interned strings, so a name is one string at one address.
- Each file has one table of what the lookups of a name found, in place
  of its cache of classifiers: the classifier, the top-level property,
  the package's functions, and which default imports declare the name.
  A lookup finds a name's entry by the string's address. The per-file
  caches of functions are keyed by `Name`.
- Two answers for a name spare whole searches. `x.name()` asked every
  scope for an extension function `name` and for a typealias `name` of
  an inner class. Now the names of the program's typealiases and the
  names each class path package declares answer no at once, which is the
  answer for most member names.

What is not, and why:

- Identifiers, symbols, class member tables and package tables still
  hold strings. A map keyed by a `Name` takes 6.0 ns for a lookup, one
  keyed by a short string 8.0 ns, and interning a string that isn't the
  tree's 11.5 ns. The string-keyed maps of `internal/check` take 22 ms
  per compile (the evidence's 40 ms is the whole process's), at some 50
  places, none over 2.5 ms. Converting all 492 uses would gain about
  5 ms. The gain above comes from asking less, not from cheaper keys.
- The memo maps keyed by a symbol and a name are as they were
  (`javaMethods`: 2.8 ms per compile in its map).
- The psi front end doesn't intern. It gets the same answers by text.

Measured on a server at `-j 1`, 200 compiles by each binary in turn:

| Per compile | Before | After |
|:---|---:|---:|
| Check | 236.6 ms | 226.2 ms |
| Parse | 24.0 ms | 24.9 ms |
| Wall | 411 ms | 402 ms |
| CPU | 619.5 ms | 611.0 ms |

Earlier runs of 100 and 200 compiles gave 5 to 11 ms less check time.
Parsing is slower because interning an identifier costs more than the
keyword lookup it replaces. By the profile, per compile: `lookupAlias`
11.5 ms to 5.2 ms, `topVar` 4.3 ms to 2.3 ms, `extLevels` 4.3 ms to
2.2 ms, the lexer 4.6 ms to 5.8 ms, and 2.0 ms in the new table.

The Gradle benchmark doesn't show a gain this small. Two sessions of 18
rounds for each binary gave a compile task of 448 ms and 466 ms before,
462 ms and 449 ms after, against `kotlinc`'s 4,585 ms: 10.0x both.

Peak memory is the same within what the measurement can tell: medians
of 40 one-shot compiles were 159.9 MB before and 161.1 MB after in one
session, 164.2 MB and 164.4 MB in another, where single runs range from
147 MB to 174 MB. A compile allocates less in all (138 MB to 132 MB in
the allocation profile). The per-file tables take 0.9 MB where the cache
they replace took 0.5 MB.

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

## Order of work

1. Change 1, with the names taken from declarations: done. It is the
   step that passes 10x. `bench/coroutines-time.sh` has yet to be run
   with it, for [Benchmark](benchmark.md)'s table.
2. Changes 3 and 5, which stay inside `classfile`, `codegen` and
   `types`.
3. Changes 2 and 4, which touch most of `internal/check`. Change 2 is
   done as far as it pays: see its status.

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
