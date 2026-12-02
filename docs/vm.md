# kc run and kc's interpreter

`kc run file.kt [-- args]` compiles a program in memory and runs it in kc's own JVM bytecode interpreter, inside the kc process, with no JVM and no JDK. Jars on `-cp` are interpreted too.

`kc run app.jar [args]` runs a jar without compiling, as `java -jar` does:
- It runs the class the manifest's `Main-Class` names, or `-main`'s. With neither, it fails with java's `no main manifest attribute, in app.jar`.
- The class path is the jar, then the manifest's `Class-Path`, then `-cp`, then the Kotlin standard library. `Class-Path` holds URLs relative to the jar's directory, and entries that don't exist are skipped, as java skips them. The standard library is left out with `-no-stdlib`, or when the jar already holds it (a `kotlinc -include-runtime` fat jar) or the class path names a `kotlin-stdlib` jar.
- The arguments after the jar are the program's, flags among them.
- The jar can come from kotlinc, compiled against the real JDK, or from `kc -runtime -d app.jar`, which writes a jar as kotlinc's `-d` does, with a `Main-Class`. JDK APIs the jar uses that the runtime library lacks fail as below.

## The Kotlin standard library

kc run adds `kotlin-stdlib.jar` to the class path, unless `-no-stdlib` is given or `-cp` already names it. It looks in this order:
1. `KOTLIN_HOME/lib`;
2. beside `kotlinc` on `PATH`;
3. the copy embedded in kc itself, if kc was built with `-tags kc_embed_stdlib` (the release's `_standalone` archives are).

`kc run -time` names the one it used on its first line, as `stdlib   embedded 2.4.21` for the embedded copy. When it finds none and the compile fails, it says so after the errors.

- **How the embedding works.** `go generate ./internal/stdlib` fetches kotlin-stdlib of the Kotlin release kc follows from Maven Central (`tools/fetchstdlib`) and checks its pinned sha256. The jar isn't committed. `internal/stdlib` embeds it under the tag, and the class path reads it from memory as the entry `embedded:kotlin-stdlib.jar`.
- **Cost.** It adds 1.85 MB to the binary (22.9 MB to 24.7 MB, stripped, linux/amd64). It doesn't change startup: hello takes about 45 ms either way.
- **Only the standard library is embedded.** kotlin-reflect, kotlinx.coroutines and other libraries go on `-cp`.

## Pieces

- `internal/vm`: the interpreter. Natives, the Go implementations of the runtime library's methods, live in `natives_*.go` and are registered with `reg(class, "name+desc", ...)`.
- `internal/krt`: kc's runtime library, which stands in for the JDK both to compile against (`kc -runtime`, `kc run`) and to run.
  - `classes.txt` lists its classes.
  - `go run ./tools/krtgen` writes their API, without bodies, as Java declarations under `java/` and `javax/`. It needs a local JDK 21.
  - `go run ./tools/krtarchive` builds class files of those declarations into `classes.bin`, which kc embeds. It needs no JDK, and `TestArchive` fails if `classes.bin` is out of date.
  - `go generate ./internal/krt` runs both.
- `cmd/kc/run.go`: the `kc run` command, for source files and for jars.
  - `-time` prints each phase's time: the compile's phases, then `vm` (starting the VM) and `run` (the program).
  - `-cpuprofile file` writes a CPU profile of the compile and the run.
  - `-vm-trace-missing` lists the classes and natives the program used that the runtime library lacks.

## Finding what's missing

When a program dies of a `NoClassDefFoundError`, `NoSuchMethodError`, `NoSuchFieldError` or `UnsatisfiedLinkError` for a JDK class or member that the runtime library lacks, kc run ends the stack trace with a line naming it:

```
kc run: java.awt.Point is not in kc's runtime library yet (see docs/vm.md)
```

The line follows the exception's causes, so it also appears when the error surfaced inside an `ExceptionInInitializerError`. A program that catches the error, or a class of its own jars that's missing, gets no line. "Adding an API" below says how to fill a gap; the tools here find the rest of a program's gaps at once.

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

After the interpreter work of M7 (4 CPUs, December 2026; the baseline before it is in parentheses):
- **Overall:** kc run's geometric mean is 1.09× `java -Xint` (1.39×).
- **Library-heavy programs:** collections, strings, jackson and coroutines run faster than `-Xint`, because their hot paths are Go natives.
- **Interpreter-bound programs**, against `-Xint`:

  | Program | Now | Baseline |
  |---|---|---|
  | nbody | 1.26× | 3.25× |
  | objects | 2.09× | 2.73× |
  | fib | 2.14× | 2.61× |
  | sieve | 2.43× | 3.09× |

- **Startup:** `hello.kt` takes about 20 ms without the standard library and about 40 ms with it.

**A real program:** detekt-cli with every rule, which starts IntelliJ's core and runs detekt's PSI visitors, takes 1.3–1.4× `java -Xint` on 83 files, and as long as the JIT on a 3-file fixture ([detekt.md](detekt.md#detekt-under-kc-run)). Three things made it run at that speed:
- **Inline caches past one class.** A virtual call site caches up to 4 receiver classes, then moves to a 256-entry table indexed by a per-class number. A visitor's `accept` sees one class per rule.
- **Interfaces as a set.** `instanceof` and `checkcast` against an interface look in a set of the class's interfaces, built on first use.
- **Canonical paths.** On Linux, `File.getCanonicalPath` takes three system calls, whatever the path's depth.

Wall times on this machine vary by about ±15% between runs. For comparing interpreter changes, count instructions instead: `valgrind --tool=cachegrind` on `kc run` with `GOMAXPROCS=1 GOGC=off` is repeatable to within 0.1%.

### What makes the interpreter fast
- **Decode once.** `Method.decode` turns bytecode into `instr`s once per method. Since every thread shares decoded code, nothing rewrites it at run time. Everything learned at first resolution goes into the symbol's `resolved` record instead: a field's slot, width and volatility, and a call site's kind (static, direct or virtual), plus an inline cache for virtual calls.
- **One case per opcode.** Array loads and stores assert the Go slice type the opcode implies. Each `if_icmp` has its own case.
- **Accessors.** A method that only returns a field of `this`, or only stores its argument in one, is marked at decode. Calls to it read or write the field in place, without a frame.
- **Overlapping frames.** A callee's locals start at its arguments on the thread's stack, as on a JVM, so arguments aren't copied.
- **Superinstructions** (`internal/vm/fuse.go`). Common sequences run as one instruction:
  - loop conditions (`iload` with a constant or an `iload` and `if_icmp`, and `i2l; lcmp; if`);
  - back edges (`iinc; goto`, `store; goto`);
  - `iload` with a constant and `iadd`/`isub`, pairs of loads, and `i2l; ladd`.

  Build with `-tags kc_opstats` to print the most executed instruction sequences.
- **One allocation per object.** An object with up to 8 field slots is allocated together with its fields.

**What's left.**
- Dispatch is most of the remaining time. `run` is one large function, so Go spills `pc`, the instruction pointer and `sp` to the stack on every instruction, and won't inline calls into it.
- **Memory:** peak RSS is still 1.3–2.9× the JVM's. Each `Object` carries 64 bytes before its fields (class, fields slice, payload interface, identity hash and monitor), and every `Value` takes 16 bytes. Moving the hash and monitor into a lazily allocated side record, and making `Value` smaller, are the follow-ups.

## Running with no JDK

CI's "kc run without a JDK" job deletes the runner's JDKs and checks that none is left. Then it runs:
- the VM's and the runtime library's tests;
- `TestInterp`, `TestInterpJars` and cmd/kc's jar tests (`kc -runtime -d app.jar`, then `kc run app.jar`), failing if anything skips;
- `kc run` itself, and `go run ./bench/vmperf -check`;
- a kc built with `-tags kc_embed_stdlib`, its tests, and that kc running a program with no environment at all (`env -i`), and alone in a `FROM scratch` container.

The Kotlin libraries come from the kotlinc distribution's `lib/` through `KOTLIN_HOME`; kc never runs the kotlinc launcher.

## Known gaps

Left out on purpose. Each needs a large subsystem, and no corpus program reaches it:

- `VarHandle`, and the `MethodHandles` combinators past `insertArguments`, `constant` and `identity` (`dropArguments`, `filterReturnValue`, `asSpreader`, …).
- Networking beyond `URI`/`URL` parsing: `HttpURLConnection`, `CookieManager`, `Proxy`, sockets. `InetAddress` resolves only literal addresses, with no DNS.
- `javax.xml` (parsers, transformers, `datatype`), which jackson and jsoup only use for optional DOM support.
- `java.text.Normalizer`, which needs Unicode normalization tables that kc doesn't depend on.
- `Process`/`ProcessBuilder`, `FileChannel.map`, file locks, zip filesystems, `WatchService`, ACL attributes, `java.lang.Character.UnicodeBlock`.

Partial:

- **Locales.** The text formats know en_US's names and patterns. `DecimalFormatSymbols` knows the separators of a few languages; other locales get en_US's. `NumberFormat.getCompactNumberInstance` isn't supported.
- **`String.format` and `Formatter`.** They ignore the locale, and the date/time conversions (`%t`) throw `UnknownFormatConversionException`.
- **Parallel streams** run sequentially, which the spec allows.
- **Method handles.** `MethodType`, `MethodHandles.Lookup`'s `find*` and `unreflect*` methods, and `MethodHandle`'s `invokeExact`, `invoke`, `invokeWithArguments`, `bindTo` and `asType` work as on a JVM, with the JDK's access checks and messages. A lookup's private access extends to its class's nest, which the VM takes to be the classes of one outermost class. Each `invokeExact` or `invoke` call site in bytecode gets a method of its own descriptor, as signature polymorphism requires. kc's compiler doesn't emit such sites yet (it compiles a Kotlin `invokeExact(...)` call as a varargs call, which throws), so Kotlin code compiled by kc uses `invokeWithArguments`; jars compiled by javac or kotlinc run as they are.
- **`sun.misc.Unsafe`** works on objects' fields and arrays' elements: field offsets are field slots, a static field's base is its class, and array offsets are 16 plus the index times a 64-bit JVM's scale, so libraries' offset arithmetic works. There's no off-heap memory: the raw-address methods throw `UnsupportedOperationException`, and `allocateMemory`, `copyMemory` and the like aren't declared, so libraries that probe for them take their portable paths.
- **Class loaders.** The VM has one class namespace: a class of a name is the same class whichever loader asks for it, where a JVM can have one per loader. Subclasses of `ClassLoader` delegate and define as on a JVM, `URLClassLoader` finds classes and resources in its jars and directories, and `Class.getClassLoader` returns the loader that defined a class. But two loaders can't hold two different classes of one name: defining one the VM already has throws `LinkageError`, unless its bytes are the same. A loader's null parent finds the VM's classes, and a class in a `URLClassLoader`'s URLs can be found from anywhere. `getProtectionDomain` gives a domain with no `CodeSource`.
- **Iteration order.** Directory listings come back sorted by name; the JDK leaves their order unspecified.
- **System properties.** They hold the host's `os.*`, `user.*` (`user.dir` is the absolute working directory, as on a JVM), `java.io.tmpdir` and a Java 21 VM's `java.*` names; `java.home` is `/kc-runtime` (`classpath.RuntimeHome`), a path that names kc's runtime library, since there's no JDK; kc's analysis, handed it as a JDK home, uses that library. `System.getProperties()` returns a copy: changing it doesn't change what `getProperty` returns, where a JVM's is the live table.
- **`jrt:/`.** `FileSystems.newFileSystem(URI("jrt:/"), {"java.home": dir})`, which IntelliJ's core calls for `--jdk-home`, reads that JDK's `lib/modules` with kc's own jimage reader, running nothing of the JDK. Its paths, `Files`' attribute, read, list and stream methods, and `toUri` work as the JDK's do; it's read-only, and a `jrt:/` file system for the running VM, with no `java.home` or with kc run's own, still throws `ProviderNotFoundException`.
- **Charsets.** UTF-8, UTF-16 and UTF-32 in each byte order, ISO-8859-1, US-ASCII, windows-1251 and windows-1252.
- **`java.beans`.** `Introspector` and property descriptors, and `PropertyChangeSupport` with its events. `getPropertyChangeListeners()` returns only the listeners for all properties, where the JDK adds the per-property ones wrapped in proxies.
- **Shutdown hooks** run when the program's last non-daemon thread ends or at `System.exit`, and not at `Runtime.halt`, as on a JVM; there are no signals to run them on.

`bench/results/krt-gaps.md` lists every class, member and native the corpus jars refer to and the library lacks.
