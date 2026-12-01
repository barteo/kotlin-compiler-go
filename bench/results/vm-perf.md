# Performance of kc run, kc's bytecode interpreter

This measures `kc run`: kc compiles the program in memory against its
runtime library (krt) and runs `main` in its own JVM bytecode interpreter
(`internal/vm`), with no JVM. It covers startup, throughput, memory and
CPU profiles, and compares with OpenJDK 21: `java -Xint` (HotSpot's
interpreter) and the default tiered JIT.

To reproduce, see `bench/vm/README.md`. In short:
`KOTLIN_HOME=…/kotlinc bench/vm/run.sh`. Raw numbers are in
`bench/results/vm/`.

## Machine

| | |
|---|---|
| CPU | Intel Xeon @ 2.10 GHz, 4 vCPUs (cloud VM) |
| Memory | 15 GB |
| OS | Linux 6.18 |
| Go | go1.27.2 linux/amd64 |
| Java | OpenJDK 21.0.13 (Ubuntu build), with `JAVA_TOOL_OPTIONS`/`_JAVA_OPTIONS` unset |
| Kotlin | kotlin-stdlib 2.4.21 |
| kc | `work/wonderful-thompson-qekqjc` at 23efcf9, plus the `vmstats` counters added here |

This is a shared VM, so times vary by about ±10% between runs. Startup
times are medians of 10 runs. Benchmark times are the best of 3
processes for kc and the best of 10 in-process repetitions for the JIT.

## Summary

- **Hello world takes 120–133 ms end to end, against the 50 ms target.**
  About 90 ms of that is building krt's class files from their embedded
  Java sources (`krt.Classes`, a `sync.OnceValues`), which every `kc run`
  pays before it compiles. The rest is small: the compile takes 3 ms
  without the stdlib on the class path and 15 ms with it, and VM creation
  plus `main` take under 1 ms. If krt's class files were prebuilt, hello
  world would take about 30–45 ms. `java` alone takes 37 ms on
  precompiled classes, and `kotlinc` plus `java` take 3.4 s.
- **Throughput is 330–370 M bytecodes/s on tight loops and array code**
  (`loop`, `sieve`), which beats the plan's 100–300 M estimate. Code that
  makes many calls runs at 130–200 M/s, and code dominated by natives or
  allocation at 40–90 M/s.
- **Against `java -Xint`, kc is 2.5–5.4× slower on pure bytecode.** It is
  1.3× slower on collections and lambdas, and faster on strings (3.7×)
  and exceptions (2.3×), because that work happens in Go natives.
  **Against the JIT, kc is 11–250× slower**, with a median of about 40×.
- **Memory:** a process's peak RSS is 35–55 MB for most programs, against
  41–220 MB for `java` with its default heap sizing. Each Java object
  costs 64 bytes plus 16 bytes per field, in two allocations. A
  two-field object takes 96 B, against 24 B on HotSpot. GC takes 12–30%
  of the CPU in programs that allocate heavily.
- **Top hotspots:** instruction fetch and dispatch in `Thread.run` (about
  45% of a tight loop); the call path (`invoke`: frame push, value-stack
  alloc, typed copy and clear); the inline-cache miss path of
  megamorphic calls (string concatenation, a `sync.Map` lookup and an
  allocation on every miss, about 40% of `virtual`); and boxing through
  native calls.
- **Larger programs run at 66–81 M bytecodes/s** (section 5). These are
  a 770-line, five-file Kotlin interpreter of a scripting language, and
  the jsoup and kotlinx-serialization-json libraries from their jars.
  - Their rate is lower than the microbenchmarks' because real code makes
    one call every 7–9 bytecodes.
  - On both libraries kc beats `java -Xint`: 0.84× its time on jsoup and
    0.68× on JSON. It takes 1.5× as long on the interpreter.
  - It is 18–39× slower than the JIT.
  - End to end, `kc run` takes 0.8–3.6 s, against 0.26–0.54 s for `java`
    on precompiled classes: 3–7× longer.
  - Compiling 770 lines takes 47 ms. Loading 170–250 classes takes
    12–22 ms, and decoding 300–700 methods takes 4–9 ms.

## 1. Startup and phases

### End to end (median of 10 processes, `bench/vm/rtime`)

| command | wall ms | CPU ms | peak RSS MB |
|---|---:|---:|---:|
| `kc run hello.kt` (stdlib on the class path) | 133 | 223 | 39.7 |
| `kc run -no-stdlib hello.kt` | 120 | 178 | 35.5 |
| `kc run -j 1 hello.kt` | 125 | 213 | 39.9 |
| `kc run stdlib_hello.kt` (listOf, associateWith, joinToString) | 138 | 227 | 45.5 |
| `kc -d out hello.kt` (compile for the JVM, against the JDK) | 44 | 102 | 43.0 |
| `java HelloKt` (precompiled by kc) | 37 | 43 | 38.3 |
| `java -XX:TieredStopAtLevel=1 HelloKt` | 32 | 34 | 36.9 |
| `java Stdlib_helloKt` (precompiled by kc) | 63 | 89 | 47.3 |
| `java HelloKt` (precompiled by kotlinc) | 34 | 40 | 38.6 |
| `kotlinc hello.kt` (compile only, median of 3) | 3348 | 6827 | 504 |

So `kc run` takes about 3.5× as long as `java` on precompiled classes,
and 25× less time than `kotlinc` followed by `java`.

### By phase (`bench/vm/harness`, in-process, median of 5)

| phase | hello (stdlib on cp) | hello `-no-stdlib` | stdlib_hello |
|---|---:|---:|---:|
| krt class build (`krt.Classes`) | 89–97 ms | 88–118 ms | 86–105 ms |
| compile (`driver.CompileMem`, after krt) | 15.8 ms | 3.5 ms | 20.2 ms |
| VM creation (`vm.New`) | 0.18 ms | 0.17 ms | 0.14 ms |
| `RunMain`, the first run | 0.3 ms | 0.2 ms | 6.2 ms |
| … of which class loading | 0.3 ms (21 classes) | 0.3 ms (21) | 5.8 ms (89 classes) |
| … of which code decoding | <0.1 ms (3 methods) | <0.1 ms | 0.2 ms (28 methods) |
| `RunMain` in a second, fresh VM | 0.1 ms | 0.1 ms | 5.1 ms |
| Go heap allocated by 5 runs | 2.5 MB | 2.6 MB | 29.9 MB |

- The krt build parses krt's 272 Java source files (1.2 MB, declaring
  the roughly 290 classes in `classes.txt` and their nested classes) and
  writes their class files. It accounts for about 75% of hello world's wall time and
  for most of the 100 ms of CPU that `kc run` spends beyond `java`.
- kc compiles `println` to `System.out.println`, so plain hello world
  loads no stdlib classes. Having the stdlib jar on the class path still
  costs about 12 ms of compile time, to index the jar and read its
  metadata.
- Once a program uses the stdlib, class loading dominates `RunMain`.
  `stdlib_hello` defines 89 classes, at about 65 µs each, parsing them
  from the jar.
- `-j 1` makes no difference: the compile is too small to parallelize,
  and the krt build is serial.

## 2. Throughput

Each program in `bench/vm/programs` times its own work with
`System.nanoTime`, so startup is excluded and the same class files
compare kc with the JVM. Bytecodes are counted by the harness built with
`-tags vmstats`, over the plain build's `RunMain` time. The counting
build itself is about 6% slower.

| bench | op | kc ms | kc Mops/s | **kc M bytecodes/s** | bytecodes/op | calls | native calls | `-Xint` ms | JIT ms (best) | JIT ms (1st) | kc ÷ Xint | kc ÷ JIT |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| loop | iteration | 850 | 23.5 | **329** | 14 | 34 | 31 | 220 | 6.6 | 10.8 | 3.9 | 129 |
| fib(32) | call | 344 | 20.5 | **197** | 20 | 14.1M | 31 | 119 | 9.2 | 10.5 | 2.9 | 37 |
| sieve | cell | 1212 | 8.3 | **368** | 45 | 47 | 42 | 490 | 38.7 | 51.1 | 2.5 | 31 |
| sort | element | 363 | 0.8 | **273** | 331 | 534k | 31 | 144 | 31.8 | 67.1 | 2.5 | 11 |
| alloc | object | 852 | 3.5 | **133** | 38 | 8.3M | 3.4M | 208 | 15.1 | 38.1 | 4.1 | 57 |
| virtual | call | 949 | 5.3 | **130** | 25 | 5.0M | 34 | 177 | 14.8 | 21.7 | 5.4 | 64 |
| iface | call | 609 | 8.2 | **148** | 18 | 5.0M | 35 | 126 | 7.9 | 28.3 | 4.8 | 77 |
| strings | iteration | 230 | 1.3 | **49** | 38 | 3.3M | 3.3M | 863 | 7.7 | 62.6 | 0.3 | 30 |
| collections | add/get/put/get | 427 | 2.8 | **41** | 15 | 3.9M | 3.9M | 333 | 12.6 | 66.9 | 1.3 | 34 |
| lambdas | call/element | 3039 | 1.3 | **87** | 66 | 50M | 38M | 2334 | 100 | 314 | 1.3 | 30 |
| exceptions | throw | 138 | 1.5 | **56** | 39 | 1.2M | 200k | 323 | 84.1 | 152 | 0.4 | 2 |
| nbody | step | 2964 | 0.07 | **159** | 2357 | 59M | 2.4M | 972 | 11.7 | 53.4 | 3.0 | 254 |

Notes:

- The bytecodes and calls columns count the whole `main`, including
  setup. For `fib`, `main` also runs `calls(n)` to compute the op count,
  so bytecodes/op is twice the real figure.
- **Simple bytecodes run at 330–370 M/s**: locals, int and long
  arithmetic, branches, and primitive array loads and stores. That is
  about 3 ns per instruction, against 0.8–1.3 ns for HotSpot's template
  interpreter.
- **Calls cost about 15–20 bytecodes' worth of time.** `fib` and `nbody`
  fall to 160–200 M/s. In `nbody`, almost all of the 59 M calls are
  Kotlin property getters and setters (`Body.getX`/`setX`), which the
  JIT inlines; that is where the 254× gap comes from.
- **Megamorphic calls are slower than they need to be.** `virtual`, a
  site that cycles through three classes, runs at 130 M/s and is 5.4×
  slower than `-Xint`, the worst ratio. Its 5 M calls allocate 115 MB of
  Go heap: each inline-cache miss builds the `name+desc` key string and
  stores a new `icEntry`. `iface` is half monomorphic and does better.
- **When natives do the work, kc beats HotSpot's interpreter.**
  `StringBuilder`, string templates and exception creation run as Go
  code in kc. On `-Xint` they are interpreted Java: JDK string concat
  through `StringConcatFactory`, and stack walking. `collections` and
  `lambdas` are close to parity: their boxing (`Integer.valueOf`,
  `intValue`) and `HashMap` calls are natives in kc, at 10–20 native
  calls per op.

## 3. Memory

### Peak RSS and the Go heap, per benchmark

The kc rows come from the in-process harness, so they include the krt
build and the compile, which use about 35–40 MB. For `java`, peak RSS is
for one run of 10 repetitions on the JIT, with the default heap
(1/4 of RAM, here up to 3.9 GB).

| bench | kc peak RSS MB | Go heap allocated MB | GC cycles | GC CPU % | peak live heap MB | java peak RSS MB |
|---|---:|---:|---:|---:|---:|---:|
| hello | 35–40 | 0.5 | 0 | 0 | 11–17 | 38 |
| loop | 42 | 0.6 | 0 | 0 | 15.7 | 41 |
| fib | 40 | 0.6 | 0 | 0 | 15.4 | 41 |
| sieve | 50 | 10.9 | 1 | 0.7 | 25.4 | 132 |
| sort | 41 | 1.9 | 0 | 0 | 16.5 | 56 |
| alloc | 55 | 310 | 22 | 11.6 | 30.4 | 222 |
| virtual | 54 | 115 | 9 | 4.4 | 29.9 | 41 |
| iface | 54 | 77 | 6 | 5.3 | 29.7 | 41 |
| strings | 55 | 111 | 8 | 14.5 | 30.8 | 174 |
| collections | 180 | 168 | 4 | 30.0 | 161 | 479 |
| lambdas | 406 | 898 | 35 | 18.7 | 402 | 1215 |
| exceptions | 53 | 103 | 8 | 19.0 | 29.6 | 214 |
| nbody | 52 | 76 | 6 | 1.3 | 27.3 | 44 |

"GC CPU %" is the GC's share of the process's CPU while `main` runs
(`runtime/metrics` `/cpu/classes/gc/total`). Most of it runs on the
other 3 cores, at the same time as the interpreter, so the wall-time
cost is smaller. With `GOGC=400`:

- `alloc` went from 862 to 791 ms (−8%), and RSS from 56 to 102 MB.
- `collections` went from 447 to 380 ms (−15%).
- `lambdas` and `strings` did not change.

### Bytes per Java object

From `go test -bench BenchmarkObjectAlloc ./internal/vm`, which was
added for this report:

| object | kc bytes | kc allocations | HotSpot (compressed oops) |
|---|---:|---:|---:|
| `Object` struct: class, `fields []Value`, `native any`, hash, monitor | 64 | 1 | 12-byte header |
| object with no fields | 64 | 1 | 16 |
| 1 field (e.g. `java.lang.Integer`) | 80 | 2 | 16 |
| 2 fields (`Point(x, y)`) | 96 | 2 | 24 |
| 4 fields | 128 | 2 | 32 |
| 7 fields (`Body`, 6 doubles + 1) | 176 | 2 | 72 |
| 5-char `String` | 104 | 3 | 24 + 32 (byte[] or char[]) |
| `int[4]` | 104 | 3 | 32 |

`Value` is `{N uint64; R *Object}`, 16 bytes, so each field takes 16
bytes whatever its type, and the field array is a second allocation. An
array's or a String's elements go through the `native any` interface,
which adds a slice header allocation. Altogether a small object costs
3–5× its HotSpot size and two to three times as many allocations. In
`alloc`, 3 M objects allocated 310 MB, about 100 B each.

## 4. CPU profiles

`bench/results/vm/prof/*.txt` has the flat and cumulative profiles, and
the allocation profiles, of `nbody`, `lambdas`, `sieve`, `virtual` and
`alloc`.

1. **Instruction fetch and dispatch in `Thread.run`** (`interp.go`). In
   `loop`, about 45% of the samples fall on four lines:
   - `in := &code[pc]`: 17%
   - `fr.pc = pc`: 6%
   - `pc++`: 6%
   - the `switch in.op` jump table: 17%

   Another 17% is `iload` (`stack[sp] = locals[in.a]`), which copies a
   16-byte `Value`. `sieve` spends 98% of its time in `run` itself.
2. **The call path**: `Thread.invoke`, `push`, `alloc`, `release`,
   `pop`, and `resolveMethod`'s atomic load. In `nbody` this is about
   25% of the time:
   - `invoke`: 7% flat
   - `alloc` and `release` with `clear`: 7%
   - `typedslicecopy`, `bulkBarrierPreWrite` and `memclrHasPointers`:
     8%. These come from copying arguments into, and clearing, frames
     whose `Value`s contain pointers.
   - `resolveMethod`: 3%
3. **The megamorphic inline-cache miss**, in the `INVOKEVIRTUAL` case of
   `interp.go`. In `virtual` it costs about 40% of the time:
   - `concatstrings` for `m.Name + m.Desc`: 15%
   - `findVirtual`'s `sync.Map` (`HashTrieMap.Load`): 11%
   - `atomic.StorePointer` of a freshly allocated `icEntry`: 7%
   - `mallocgcTiny`: 7%
4. **Boxing and natives.** In `lambdas`, `VM.box` takes 15% of the time
   and allocates 387 MB, 52% of the bytes. `Thread.Invoke`, which
   natives and lambda objects use to call Java code, allocates 122 MB:
   it runs `make` and `paramTypes(desc)` on every call. Lambda calls
   (`linkLambda.func1`) re-parse `impl.Desc` on every call.
   Background GC work (`gcBgMarkWorker`, `scanObject`) takes 14%.
5. **Allocation** (`alloc`): `mallocgc` with the size classes for the
   64 B object and its field array takes about 20%, and the write barrier
   about 2%.

## 5. Larger programs

These programs are larger than the microbenchmarks: whole applications,
and real third-party bytecode from jars. `bench/vm/run-large.sh` runs
them; raw numbers are in `bench/results/vm/large.tsv` and
`raw-large-*.txt`.

| program | what | size |
|---|---|---|
| `interp` | `bench/vm/programs/interp`: a tree-walking interpreter of a small dynamic language. It has a lexer, a recursive-descent parser, a sealed-class AST, an evaluator with closures, and lists, maps and string natives. It returns from functions by throwing an exception. It runs a script of recursion, quicksort, a sieve, closures, word counts, a matrix product, map-based "objects" and string joins (scale 6). | 773 lines in 5 files |
| `jsoup` | `bench/vm/programs/libs/jsoup.kt`: jsoup 1.15.3, pure Java. It parses a generated 2,000-row HTML table (342 KB, with entities and unclosed tags), runs 5 CSS selectors, and extracts text and absolute URLs. | 51 lines, plus a jar of 266 classes |
| `json` | `bench/vm/programs/libs/json.kt`: kotlinx-serialization-json 1.6.2, Kotlin. It parses a generated document of 5,000 records (662 KB) into a `JsonElement` tree, walks it, builds a summary with the builder DSL, and prints both trees back to text. | 60 lines, plus jars of 393 classes |

All three give the same checksum on kc and on the JVM. "Cold" is the
first repetition of the work in a process, which includes loading
classes and decoding code. "Warm" is the best of the next 4 repetitions
for kc, the second repetition for `-Xint`, and the best of the next 9 for
the JIT.

### Time

| | interp | jsoup | json |
|---|---:|---:|---:|
| krt class build | 105 ms | 120 ms | 112 ms |
| compile (`driver.CompileMem`) | 47 ms | 33 ms | 31 ms |
| classes loaded (time) | 167 (11.5 ms) | 253 (12.4 ms) | 230 (22.2 ms) |
| methods decoded (time) | 293 (4.7 ms) | 682 (9.4 ms) | 342 (4.0 ms) |
| bytecodes executed, cold rep | 230 M | 99 M | 63 M |
| calls (of which native) | 34.8 M (12.5 M) | 11.4 M (3.9 M) | 8.2 M (3.2 M) |
| bytecodes per call | 6.6 | 8.7 | 7.6 |
| **kc M bytecodes/s** | **66** | **78** | **81** |
| kc cold | 3156 ms | 1270 ms | 639 ms |
| kc warm | 3038 ms | 1167 ms | 562 ms |
| `java -Xint` cold / warm | 2188 / 2071 ms | 1533 / 1396 ms | 937 / 823 ms |
| JIT cold / warm | 460 / 142 ms | 287 / 29.9 ms | 182 / 31.2 ms |
| **kc ÷ `-Xint`, warm** | **1.47** | **0.84** | **0.68** |
| **kc ÷ JIT, warm** | **21** | **39** | **18** |
| `kc run` end to end, one rep: wall / CPU | 3587 / 4134 ms | 1439 / 1638 ms | 824 / 1003 ms |
| `java` end to end, one rep, precompiled: wall / CPU | 544 / 1295 ms | 316 / 923 ms | 258 / 626 ms |

- **Real code is call-dense.** These programs make a call every 7–9
  bytecodes, against 14–45 in the loop benchmarks. That puts them at
  66–81 M bytecodes/s, below `fib` (197) or `virtual` (130). Many calls
  are getters, small helpers, `Intrinsics` checks and natives:
  `String.charAt`, `StringBuilder.append` and `HashMap.get`.
- **kc beats HotSpot's interpreter on both libraries.** jsoup's
  tokenizer runs through `String`, `StringBuilder`, `ArrayList` and
  `HashMap`, and kotlinx-serialization's lexer and printer through
  `String` and `StringBuilder`. Those are Go natives in kc and
  interpreted Java on `-Xint`. On `interp`, whose own Kotlin code does
  most of the work, kc takes 1.5× as long as `-Xint`.
- **Warm-up is cheap for kc and expensive for the JVM.** kc's first
  repetition costs only 70–120 ms more than later ones: class loading,
  decoding, first-time resolution and class initialization. The JIT's
  first repetition is 3–10× slower than its steady state. Even so, the
  JIT's cold repetition is 3.5–7× faster than kc's.
- **Fixed costs before `main`, about 150–170 ms:** the krt build, and a
  compile that grows with the program but is small (47 ms for 770
  lines). In a 1-second run this is 10–15% of the time.

### Memory

| | interp | jsoup | json |
|---|---:|---:|---:|
| `kc run` peak RSS | 86 MB | 89 MB | 107 MB |
| `java` peak RSS (default heap) | 183 MB | 74 MB | 83 MB |
| Go heap allocated per repetition | 665 MB | 94 MB | 75 MB |
| GC cycles per repetition | 31 | 3–4 | 2 |
| GC share of CPU | 9.7% | 6.1% | 8.1% |
| peak live Go heap | 48 MB | 66 MB | 91 MB |

`interp` allocates heavily, about 665 MB per run. The sources are
`Env` hash maps per call and per block, `ArrayList`s for arguments,
boxed `Double`s, exceptions for `return`, and quadratic string
concatenation in the script. Even so, GC costs under 10% of the CPU.

### Profiles

The profiles are in `bench/results/vm/prof/{interp,jsoup,json}.*`.

- **`jsoup`** looks like the microbenchmarks:
  - `Thread.run` 50% flat and `invoke` 7%;
  - frame clearing and argument copying (`release`, `typedslicecopy`,
    `bulkBarrierPreWrite`) about 8%;
  - virtual-call misses (`findVirtual`, `sync.Map`, `concatstrings`)
    about 5%;
  - `resolveField` and `resolveMethod` 4%;
  - class initialization and code decoding (`prepare`) 2%.
- **`interp`**:
  - **17% is `java.util.Objects.equals`**, which kc's Kotlin `==` on
    `Any?` reaches. Its native calls `Thread.equals`, which for anything
    but a String calls `InvokeVirtual(a, "equals", …)`. That path
    concatenates the method key, looks it up in `findVirtual`'s
    `sync.Map`, and allocates in `Thread.Invoke`'s `paramTypes`, on every
    call. Of the 0.56 s spent there, about 0.34 s is this overhead rather
    than `Double.equals` itself. `hashCode` and `toString` from natives
    take the same path.
  - `instanceof` and `checkcast` (`SubclassOf`, `implements`,
    `IsInterface`) take about 5%, from `when` over the sealed `Expr` and
    `Stmt` hierarchies.
  - The `return` exceptions (`fillInStackTrace`) take 2%.
- **`json`**: 26% is under `toStringObj`. That is `StringBuilder.append`
  and `String.valueOf` natives calling `toString()` through
  `InvokeVirtual`, mostly for the real work of `JsonObject.toString`,
  and partly for the same lookup overhead (`findVirtual` 3%).

### Gaps found

- jsoup's `Document.outerHtml()`, `Element.html()` and any other HTML
  serialization fail with `NoSuchMethodError` for
  `java.nio.charset.Charset.newEncoder()`. krt has no `CharsetEncoder`.
  The benchmark skips serialization because of this.

## 6. End to end

| what | time |
|---|---|
| `go test ./internal/driver -run TestInterp`: 655 programs compiled against krt and run in the VM, with and without the stdlib (others are skipped) | 10.8 s wall, 39.9 s CPU on 4 cores (about 16 ms of wall time per program) |
| `bench/conformance -vm` over the box tests | not run: it needs a JetBrains/kotlin checkout for `compiler/testData/codegen/box` |

## 7. Most promising optimizations, ranked

Ranked by expected gain for typical `kc run` use, against the effort
involved. The larger programs (section 5) change the order of items 2
and 3: real code makes a call every 7–9 bytecodes, so the cost of a call
matters more than the cost of a simple bytecode.

1. **Prebuild krt's class files.** Generate them at `go generate` time
   and embed them, for example as a zip or a gob, or build each class
   lazily on first use, instead of parsing 272 Java files (1.2 MB) on
   every start. *Expected:* hello world goes from about 125 ms to 30–45
   ms, which meets the 50 ms target. Every `kc run` and `kc -runtime`
   compile saves about 90 ms of wall time and CPU. *Effort:* small to
   medium.
2. **Inline trivial accessors and make calls cheaper.**
   - At decode time, recognize getters and setters (`aload_0; getfield;
     xreturn` and `aload_0; xload_1; putfield; return`) and run them in
     place, at the call site, without a frame.
   - In `invoke`, drop the `clear` on `release`: a frame's slots are
     overwritten before they are read. Clearing is only needed for
     reference slots, so the GC doesn't retain objects, and could be done
     lazily.
   - Avoid copying arguments: the caller's operand stack slots can be the
     callee's locals, as on HotSpot.

   *Expected:* `nbody` about 2×. `fib` and other call-heavy code
   1.3–1.5×. The larger programs, which make a call every 7–9
   bytecodes, likely 1.2–1.4×. *Effort:* medium.
3. **A megamorphic-safe inline cache, and fast virtual calls from
   natives.**
   - Precompute each `Method`'s `name+desc` key once.
   - Give each class a vtable (for virtual calls) or an itable (for
     interface calls) indexed by a method slot resolved once per call
     site, or failing that, use a 2–4 entry polymorphic cache that
     doesn't allocate on a miss.

   - Give `Thread.equals`, `hashCode` and `toStringObj`, which natives
     use to call `equals`, `hashCode` and `toString` (`Objects.equals`,
     `HashMap`, `StringBuilder.append(Object)`), a per-class cache of the
     selected `*Method`. Call it without `InvokeVirtual`'s key
     concatenation, `sync.Map` lookup and `paramTypes` allocation.

   *Expected:* `virtual` 1.5–1.7×, `iface` about 1.3×, `interp` about
   1.15×: 0.34 s of overhead under `Objects.equals` alone. Kotlin code
   with polymorphic `toString`, `equals`, `hashCode`, `compareTo` or
   visitors also gains, and 100+ MB of garbage per 5 M calls goes away.
   *Effort:* small for the key, the caches and the native fast path;
   medium for vtables.
4. **Quicken resolved instructions.** After its first execution,
   rewrite `GETFIELD`, `PUTFIELD`, `INVOKE*`, `NEW` and `LDC` into
   "quick" forms that carry the field slot and width, or the target
   `*Method`, in the `instr`. This skips the `s.res` atomic load, the
   pointer chase and the descriptor check. *Expected:* 5–15% on field-
   and call-heavy code. *Effort:* small to medium. Also cache
   `instanceof` and `checkcast` results per (class, target) pair, for
   example in the `resolved` entry: they are about 5% of `interp`, from
   `when` over sealed hierarchies.
5. **A cheaper dispatch loop.**
   - Store `fr.pc` only before calls and on paths that can throw, rather
     than on every instruction (about 6% of `loop`).
   - Add superinstructions for the commonest pairs: `iload;iload`,
     `iload;iconst;if_icmpXX`, `iinc;goto` and `aload;getfield`.

   *Expected:* 10–30% on loops. *Effort:* medium. The current 330–370 M
   bytecodes/s is already near what a `switch`-based Go interpreter
   reaches.
6. **Intrinsify boxing and other hot natives.**
   - Handle `Integer.valueOf`, `intValue` and the other box and unbox
     methods, `String.length` and `charAt`, and `StringBuilder.append`
     directly in the `INVOKE*` cases, without a native frame.
   - Replace `boxCache map[byte][]*Object` with an array.
   - In `Thread.Invoke` and lambda call sites, cache the parameter widths
     instead of re-parsing descriptors on every call. Tried here: it cut
     `lambdas`' allocation by 14%, with no measurable change in time.

   *Expected:* 10–20% on `collections` and `lambdas`. *Effort:* small.
7. **Smaller objects.**
   - Allocate the `Object` header and its fields together, for example
     with per-size struct types or an inline array for up to 4 fields.
   - Move the rarely used `hash` and `mon` into a side structure.
   - Store array elements without the extra slice-header allocation.
   - Cache primitive array classes in a `[256]*Class`: today
     `newPrimArray` runs `vm.Load("[" + kind)`, a string concatenation,
     a mutex and a map lookup, on every primitive array allocation.

   *Expected:* 40–50% less memory per small object, 1.2–1.4× on
   allocation-heavy code, and fewer GC cycles. *Effort:* medium; the
   array class cache is trivial.
8. **Tune the GC for `kc run`**, for example `debug.SetGCPercent(400)`
   or a memory-limit-based policy. *Expected:* 0–15% on
   allocation-heavy programs, at up to twice the RSS. *Effort:* trivial.
9. **Split primitive and reference slots** (the long term). `Value`
   carries a pointer, so every primitive store into the stack or the
   locals writes 16 bytes, and frames need typed copies and clears with
   write barriers. Separate `[]uint64` and `[]*Object` slot arrays, or a
   tagged 8-byte slot, would make simple bytecodes cheaper.
   *Expected:* 1.2–1.5× across the board. *Effort:* large; it touches
   every opcode and native.

Items 1, 3, 4, 6 and the array class cache in 7 are each a day or less
of work. Together they would likely bring hello world to about 40 ms and
most benchmarks within 2–3× of `java -Xint`.
