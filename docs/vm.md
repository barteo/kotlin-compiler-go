# kc run and kc's interpreter

`kc run file.kt [-- args]` compiles a program in memory and runs it in kc's own JVM bytecode interpreter, inside the kc process, with no JVM and no JDK. Jars on `-cp` are interpreted too.

## Pieces

- `internal/vm`: the interpreter. Natives, the Go implementations of the runtime library's methods, live in `natives_*.go` and are registered with `reg(class, "name+desc", ...)`.
- `internal/krt`: kc's runtime library, which stands in for the JDK both to compile against (`kc -runtime`, `kc run`) and to run.
  - `classes.txt` lists its classes.
  - `go run ./tools/krtgen` writes their API, without bodies, as Java declarations under `java/` and `javax/`. It needs a local JDK 21.
  - `go run ./tools/krtarchive` builds class files of those declarations into `classes.bin`, which kc embeds. It needs no JDK, and `TestArchive` fails if `classes.bin` is out of date.
  - `go generate ./internal/krt` runs both.
- `cmd/kc/run.go`: the `kc run` command.
  - `-time` prints each phase's time: the compile's phases, then `vm` (starting the VM) and `run` (the program).
  - `-cpuprofile file` writes a CPU profile of the compile and the run.
  - `-vm-trace-missing` lists the classes and natives the program used that the runtime library lacks.

## Finding what's missing

- `go run ./tools/krtscan jars...` reads every class in the jars and lists the JDK classes, members and natives they refer to that the runtime library lacks, ranked by how many classes refer to each. `kc run -vm-trace-missing` finds only what one run reached before its first failure.
- `bench/interp-jars.sh` fetches the jars `TestInterpJars` uses from Maven Central, pinned and checked, and prints the directory to set `KC_TEST_JARS` to. `bench/interp-jars.sh scan` writes `bench/results/krt-gaps.md` from them.
- `KC_NATIVES=1 go test -run TestNativeCoverage ./internal/vm` lists the declared natives the VM doesn't implement.

## What the runtime library covers

About 640 JDK classes and interfaces, listed in `internal/krt/classes.txt`. Every corpus program in `testdata/interp_jars` runs: gson, jackson, snakeyaml, commons-codec, commons-lang3, commons-io, guava, jsoup, tomlj with antlr4, and kotlinx.serialization. Every `testdata/run` program runs too; `testdata/interp_skip.txt` is empty.

| Area | What's there |
|---|---|
| `java.lang`, `java.lang.reflect`, `java.lang.ref` | The core classes, boxing, strings and builders, `Math`/`StrictMath`, threads with monitors, `ThreadGroup`, `ThreadLocal`, `ClassValue`, reflection including records and annotations, soft/weak/phantom references with queues |
| `java.util` | The collections, `Arrays`/`Collections`, `Optional`, `Scanner`, `Formatter`, `Properties`, `UUID`, `Base64`, `Random`, `BitSet`, `Locale` and `Currency` (a few locales; see below), `Date`/`Calendar`/`TimeZone`, `regex` |
| `java.util.function`, `java.util.stream` | All the functional interfaces; sequential streams of the four kinds, `Collectors`, `Spliterator(s)`, `StreamSupport` |
| `java.util.concurrent` | Executors, futures, `CompletableFuture`, locks, atomics, `LongAdder`, the concurrent maps, queues, deques and sets, `CountDownLatch` and `Semaphore` |
| `java.io`, `java.nio`, `java.nio.file` | Streams, readers and writers with their filters, files, heap buffers, charsets with their coders, `Path`/`Files`, attributes, `FileChannel` |
| `java.text` | `NumberFormat`, `DecimalFormat`, `ChoiceFormat`, `MessageFormat`, `SimpleDateFormat`, following the JDK's algorithms |
| `java.time` | The value classes, zones with embedded tzdata, `DateTimeFormatter`, and the bridges to the legacy date classes |
| Others | `java.math`, `java.net.URI`/`URL`, `java.security.MessageDigest`/`SecureRandom`, `javax.crypto.Mac`, `java.util.zip` and `java.util.jar`, `java.util.logging` basics |

## Adding an API

1. Add the class to `internal/krt/classes.txt` and run `go generate ./internal/krt`. krtgen keeps only the members whose types the library declares. A new class can therefore unlock members of existing classes, such as `File.toPath` once `Path` exists. Check `git diff internal/krt/java`: it should only add, and each member it adds needs a native.
2. Implement its methods in a `internal/vm/natives_<area>.go` file with `reg(class, "name(desc)ret", native, ...)`.
   - A constructor registered as a native replaces the declaration's empty body, superclass call included.
   - Keep the object's state in `Object.native`. A payload that implements `clone() any` is deep-copied by `Object.clone`.
   - Classes the JDK keeps private, such as stream pipelines or `HeapByteBuffer`, are Go classes (`defGoClass`), so `getClass().getName()` matches the JDK.
   - Throw exceptions with `t.throwNew(class, msg)`, which runs the class's `(String)` constructor. `t.throwMessage` sets the message without running one.
   - Go runs `init` functions in file-name order. A file that copies natives (`copyNatives`, `syncAll`) must sort after the files that register them.
3. Cover it with a test:
   - A `testdata/run` program, with its `.out` from the JVM (kotlinc, then `java`, with `JAVA_TOOL_OPTIONS` unset and `LC_ALL=C.UTF-8`) and its `psi/testdata/corpus.sum` line. Programs run with and without the Kotlin standard library; name a program `stdlib*` if it needs the library.
   - Or a `testdata/interp_jars` program.
4. Run `KC_NATIVES=1 go test -run TestNativeCoverage ./internal/vm` to see the declared natives that are still missing.

## Performance

`go run ./bench/vmperf` runs the programs of `bench/vm` on kc run, `java -Xint` and the JIT, and writes `bench/results/vm-perf.md`.
- **The programs:** calls, double arithmetic, array loops, strings, collections, allocation, coroutines and a jackson round trip.
- **What it compares:** each program times its own work, so the numbers leave out compiling and JVM startup. kc's peak RSS includes its in-memory compile.
- **`-check`:** runs each program once under kc only and compares outputs.
- **`-update`:** rewrites the `.out` files from the JVM.

The baseline (4 CPUs, December 2026):
- **Overall:** kc run's geometric mean is 1.39× `java -Xint`.
- **Library-heavy programs:** collections, strings, jackson and coroutines run faster than `-Xint`, because their hot paths are Go natives.
- **Interpreter-bound programs:** calls, `double` fields, array loops and allocation run 2.6–3.3× slower than `-Xint`. They're what interpreter work should target. Peak RSS is 1.5–2.9× the JVM's.
- **Startup:** `hello.kt` takes 21 ms without the standard library and 37 ms with it.

## Running with no JDK

CI's "kc run without a JDK" job deletes the runner's JDKs and checks that none is left. Then it runs:
- the VM's and the runtime library's tests;
- `TestInterp` and `TestInterpJars`, failing if anything skips;
- `kc run` itself, and `go run ./bench/vmperf -check`.

The Kotlin libraries come from the kotlinc distribution's `lib/` through `KOTLIN_HOME`; kc never runs the kotlinc launcher.

## Known gaps

Left out on purpose. Each needs a large subsystem, and no corpus program reaches it:

- `java.lang.invoke`: `MethodHandles`, `MethodHandle`, `VarHandle`, `MethodType`. kc compiles lambdas and string concatenation without `invokedynamic`, and the corpus libraries only reach these on optional paths.
- Networking beyond `URI`/`URL` parsing: `HttpURLConnection`, `CookieManager`, `Proxy`, sockets. `InetAddress` resolves only literal addresses, with no DNS.
- `javax.xml` (parsers, transformers, `datatype`), which jackson and jsoup only use for optional DOM support.
- `java.text.Normalizer`, which needs Unicode normalization tables that kc doesn't depend on.
- `Process`/`ProcessBuilder`, `URLClassLoader`, `FileChannel.map`, file locks, zip filesystems, `WatchService`, ACL attributes, `java.lang.Character.UnicodeBlock`.

Partial:

- **Locales.** The text formats know en_US's names and patterns. `DecimalFormatSymbols` knows the separators of a few languages; other locales get en_US's. `NumberFormat.getCompactNumberInstance` isn't supported.
- **`String.format` and `Formatter`.** They ignore the locale, and the date/time conversions (`%t`) throw `UnknownFormatConversionException`.
- **Parallel streams** run sequentially, which the spec allows.
- **Iteration order.** Directory listings come back sorted by name; the JDK leaves their order unspecified.

`bench/results/krt-gaps.md` lists every class, member and native the corpus jars refer to and the library lacks.
