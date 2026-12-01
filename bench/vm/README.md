# kc run benchmarks

Benchmarks of `kc run`, kc's JVM bytecode interpreter (`internal/vm`):
startup, throughput and memory, compared with the JVM. Results are in
`bench/results/vm-perf.md`, raw numbers in `bench/results/vm/`.

## Run

```sh
KOTLIN_HOME=/path/to/kotlinc bench/vm/run.sh            # all, into bench/results/vm
ONLY="loop fib" NOJAVA=1 bench/vm/run.sh /tmp/out       # a subset, without the JVM
KOTLIN_HOME=/path/to/kotlinc bench/vm/run-large.sh      # the larger programs: interp, jsoup, json
```

`run-large.sh` fetches the jsoup and kotlinx-serialization jars from
Maven Central into `bench/vm/jars` (or uses `JARS=dir`), and writes
`large.tsv`, `raw-large-*.txt` and `prof/{interp,jsoup,json}.*`: phases,
classes loaded, bytecodes, cold and warm times against `java -Xint` and
the JIT, end-to-end `kc run` and `java`, memory and profiles.

`KOTLIN_HOME` is an unzipped `kotlin-compiler-2.4.21.zip`: the benchmarks
use `lib/kotlin-stdlib.jar`, and the startup section times `bin/kotlinc`.
The script unsets `JAVA_TOOL_OPTIONS` and `_JAVA_OPTIONS`, and uses
`java` from `PATH` if there is one.

It writes:

| file | what |
|---|---|
| `machine.txt` | CPU, Go and Java versions |
| `startup.tsv` | median wall time, CPU time and peak RSS of hello world: `kc run`, `kc -d`, `java`, `kotlinc` |
| `phases.txt` | the harness's phase split of hello world (vmstats build) |
| `throughput.tsv` | per benchmark: kc's time, ops/s, bytecodes/s, calls, memory and GC; `java -Xint` and JIT times |
| `raw-*.txt` | every run's output |
| `prof/*.txt` | CPU (flat and cumulative) and allocation profiles of the slowest benchmarks |

## Tools

- `bench/vm/harness`: compiles a program in memory and runs it in the
  VM, in-process, as `kc run` does, and prints one `key=value` line:
  phase times (`krt_ms`, `compile_ms`, `vmnew_ms`, `run_ms`), the Go
  heap's allocation, GC cycles and GC CPU share, peak heap, peak RSS,
  and with `-cpuprofile`/`-memprofile` pprof profiles of the runs.
  Built with `-tags vmstats`, the VM also counts bytecodes executed
  (`ops`), calls, native calls, classes defined and their time; that
  build is slower, so throughput is timed with the plain build and
  bytecodes/s is the counting build's count over the plain build's time.
- `bench/vm/rtime`: `/usr/bin/time -v` in one line: wall, user, sys,
  peak RSS of a command.

## Programs

`bench/vm/programs/*.kt` take `[n] [reps]` and print, for each rep,
`bench=<name> n=<n> ops=<logical ops> ns=<time of the work> result=<checksum>`.
The time excludes startup, so the same program compares the VM with
`java -Xint` and the JIT (the best of `reps` runs in one JVM).

| program | what it stresses | op |
|---|---|---|
| `loop` | an int loop: arithmetic, locals, branches | iteration |
| `fib` | recursive static calls | call |
| `sieve` | BooleanArray loads and stores, long arithmetic | cell, 5 passes |
| `sort` | quicksort of an IntArray | element |
| `alloc` | small objects, constructor calls | object |
| `virtual` | megamorphic virtual calls on an abstract class | call |
| `iface` | interface calls, megamorphic and monomorphic | call |
| `strings` | StringBuilder appends and string templates | iteration |
| `collections` | ArrayList and HashMap with boxed Ints | add/get/put/get |
| `lambdas` | function values through a non-inline call; stdlib map/filter | call or element |
| `exceptions` | throw and catch three frames deep | throw |
| `nbody` | double arithmetic, property accessors | step |
| `hello`, `stdlib_hello` | startup without and with stdlib classes | |

Larger programs, for `run-large.sh`:

| program | what | op |
|---|---|---|
| `interp/` | a 770-line, five-file tree-walking interpreter of a small dynamic language running a mixed script (main class `kal.MainKt`) | interpreter step |
| `libs/jsoup.kt` | jsoup 1.15.3 (Java): parse a 2,000-row HTML page, CSS selectors, text | row |
| `libs/json.kt` | kotlinx-serialization-json 1.6.2 (Kotlin): parse, walk, build and print a 5,000-record document | record |
