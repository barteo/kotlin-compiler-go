# Kotlin Analysis API on kc

This is the work toward an implementation of the Kotlin Analysis API (AA),
version 2.5.0, backed by `kc`. Its first client is KSP2, which runs on the
AA's standalone mode today.

## Why

KSP2 was profiled on a Dagger project (octi-server: 60 files, 7.7k lines).

- A warm `kspKotlin` takes about 0.91 s, and about 86% of that is AA work: FIR
  lazy resolve 38%, library classes 27%, raw FIR 15%, IntelliJ core 10%.
- A cold run takes 10–15 s.
- `kc` parses the same sources in 29 ms and indexes the class path in 44 ms.

The aim is to run processors such as Dagger, Moshi and Room, unchanged, on a
KSP fork whose AA is answered by `kc`. The targets on octi-server are a warm
`process` under 0.3 s and a cold run under 2 s.

## Design

```
KSP fork (jvm/ksp)                JVM: jvm/kc-aa (Kotlin)                Go: libkc.so
  KotlinSymbolProcessing  ──►  KaKcSession : KaSession            JNI   cmd/libkc  (C ABI, panic-safe)
  ResolverAAImpl, KS*Impl      components, KaKc*Symbol, KaKc*Type ◄──►    └─ analysis/ka  (Session, Model)
  (FIR internals → KcExtras)   handle cache, lifetime token              └─ internal/check, classpath, kmeta…
                               real KtFile PSI (kotlin-compiler 2.5.0)
                               ↔ psi node IDs (preorder index)
```

**Rounds and snapshots.**
- Each KSP round updates a Go `Session` with the sources plus the files
  generated so far, which yields an immutable `Model`.
- The class-path library is cached in the daemon, keyed by class path and
  mtimes.
- A signatures-only mode skips checking bodies, except where an omitted
  return type has to be inferred.

**The bridge.**
- `libkc.so` is loaded into the Gradle daemon's JVM and exposes a single JNI method, which `KcNative.call(op, request) → byte[]` calls.
- A JVM lets one class loader load a native library, and a Go library can't be unloaded, while a daemon makes a class loader per KSP class path and drops it when a build ends. So the JNI method is `KcBridge`'s, a class the first `KcNative` defines in a class loader of its own that sees the JDK only. A daemon thread keeps it for the life of the JVM, and each later `KcNative`, in whichever class loader, finds it through that thread and calls it with a method handle. The class loaders share the Go side's state: its library cache, and one table of handles.
- When a class loader is collected, the thread closes the sessions and models it left open (`KcNative.atUnload`).
- KSP's Gradle plugin loads KSP's class path in one class loader, the processors in a child of it, and calls `KSPLoader` in the first. Stock KSP's class path can be a processor's parent because its Analysis API jar renames every package it bundles. kc's can't: a processor that brings its own Guava or kotlinx.serialization would get half of kotlin-compiler's or the KSP fork's (Dagger fails with `IllegalAccessError` in `com.google.common.graph`, Room's schema export with `AbstractMethodError` in a serializer). So `jvm/kc-aa/loader` is a `KSPLoader` in a jar of its own, which goes on KSP's class path with what a processor shares with KSP (KSP's API and configuration classes, the Kotlin standard library, kotlinx.coroutines), and it loads the KSP fork, kc-aa and their libraries in a class loader below its own, which no processor sees. Renaming the packages instead would need a relocating build of some 30,000 classes, with the IntelliJ core's names in strings and XML, and would run a different jar than the tests do. The loader runs KSP in a thread that ends with the run, so the thread local kotlin-compiler leaves behind (below) does not depend on what the build tool does with its threads (Gradle 9.9.1 ends its worker threads with the build), loads `libkc.so` from its own directory, and runs stock KSP in place of a failed run when the build gives it stock KSP's class path. It then runs KSP through kc-aa's `KcRun`, whose logger hands the loader the errors of the run in place of printing them, so that the errors the processors report on both are in the build log once, as stock KSP's. `tools/gradle/use-kc.init.gradle.kts` puts it on the KSP tasks' class path (`KC_KSP`), and `jvm/kc-aa/gradle.sh` tests it in a daemon.
- Go objects are opaque `int64` handles into a per-`Model` table, and Go holds
  no JVM references.
- A panic surfaces as a `KcPanicException`, not a crash: the JNI method returns a status and a message, and `KcNative` throws its own class loader's exception.
- A call costs about 0.5 µs, so a call returns a whole record (flags, names,
  supertypes, annotation headers) and the JVM caches it per handle.

**Sources with errors.** A linter's session (`KcStandalone`, detekt) has
facts despite errors in the sources, as FIR resolves despite them: a file
without errors has all its facts, and one with errors those of what kc
resolved, with what the checker reported unresolved as error types and
`KaErrorCallInfo`s. Only a file with a syntax error or an unsupported
feature has none. `KcStandalone.Session.fileStatus` and `diagnostics` tell
which, so that a linter ([detekt's fork](detekt.md)) can skip its rules
that need types in a file without any. KSP's sessions read the model, which has
the declarations of sources with errors too.

**PSI.** KSP needs real `KtFile` and `KtElement` objects. The JVM side parses
the files KSP touches with kotlin-compiler 2.5.0's PSI and maps them to
`kc`'s `psi` nodes by preorder index. The two trees have the same shape
([psi.md](psi.md)), and a per-file check of the kind sequence guards the
mapping.

**KSP fork.**
- KSP2 uses a shaded AA and reaches into FIR internals, so it is forked:
  branch [`kc-backend` of barteo/ksp](https://github.com/barteo/ksp/tree/kc-backend),
  google/ksp's main (past release 2.3.13) with one commit
  per change.
- Session creation sits behind a `KspBackend` (chosen with
  `-Dksp.backend=aa|kc`).
- FIR-internal queries sit behind `KcExtras`.
- The stock AA backend stays as `aa` and serves as the whole-run fallback.

## kotlin-inject and kotlin-inject-anvil

kotlin-inject 0.9.0 and kotlin-inject-anvil 0.1.7 use parts of KSP that Moshi, Dagger, Room and Hilt leave alone: typealiases as qualifiers and as function types, `asMemberOf` on inherited members, `getFunctionDeclarationsByName`, `hasDefault`, KClass and array annotation arguments, `getDeclarationsFromPackage`, and components generated in one round whose supertypes later rounds read. Their output on kc matches stock KSP's because kc does the following, as FIR does:

- Source roots: Java files are read from every source root, Kotlin files from the Java roots too, and each module lists its files in the order its directories list them.
- Function classes (`Function1<A, R>` written out) are function types.
- A data object has no `copy`.
- A library Kotlin class lists its functions before its properties.
- Built-in classes get `java.io.Serializable` last. Arrays are `Cloneable` and `Serializable` and have `clone()`.
- A scope's callables come grouped by name, functions first.
- Data classes, data objects and value classes have the generated `equals`, `hashCode` and `toString`.
- A member Kotlin generates in a source class (an implicit constructor, a data class's `componentN` and `copy`) is in its class's file.
- A library property that overrides another is an override.
- A data class's `copy` parameters carry its constructor parameters' annotations.
- A library annotation's vararg parameter defaults to an empty array.
- A class that implements an interface by delegation has the delegated members.
- An annotation written through a typealias has that typealias as its type's abbreviation.

`build.sh test` and `stock` run both processors over `test/inject/src` (jars in `inject-jars.sh`) and compare with `test/inject/want`, recorded from stock KSP. `build.sh stock` also runs `test/dump/Dump.kt`, a processor that writes what KSP says about each declaration in `test/dump/src` and the order of the files, on both backends, and diffs the two outputs. Files are listed in directory order, which depends on the file system, so there is no recorded want.

## Hilt on Android

Hilt's Android processors (`@AndroidEntryPoint`, `@HiltAndroidApp`, `@HiltViewModel`) read class literals from class files and from the Java sources Hilt generates, and a build lists paths that don't exist. Their output on kc matches stock KSP's because kc does the following, as stock KSP does:

- A library path or source root that doesn't exist is left out.
- A class literal in a class file is read as its loader reads it. For a Java declaration's annotation and for any annotation parameter's default, `Void.class` is `java.lang.Void` (only `void.class` is `kotlin.Unit`), a collection is its mutable Kotlin class, an array's element is a platform type, and a generic class's type is a raw type: it prints with arguments and KSP lists none. For a Kotlin declaration's annotation, a collection is its read-only class and a generic class's type has no arguments.
- Java PSI finds the module's Kotlin source classes, so a class literal in a Java source (`@ClassKey(Screen.class)`) names the Kotlin class, also one that an earlier round generated. The classes Java PSI finds have names and nested classes only.
- Java PSI finds the classes of the Java sources a processor generated, and the packages that only generated sources are in, so a generated Java source's imports and class literals name the classes earlier rounds generated (Hilt's `@ComponentTreeDeps` lists the classes of `hilt_aggregated_deps`).
- The check of Java sources that KSP runs after a processor's error has the IntelliJ extension point and registry key that Java's type inference reads.

`build.sh test` and `stock` run Hilt's processors over `test/hilt-android/src` against hilt-android's class files and stand-ins for the Android classes (`test/hilt-android/stubs`), a three-round processor over `test/rounds/src`, a failing processor over `test/errors/src` (on kc only: stock KSP 2.3.13 fails in that check), and a processor that lists the members of a library class whose class file names a class missing from the class path, as an Android library's implementation dependency is missing from its consumers' (`test/missing`).

## Published artifacts

kc's Analysis API is published to Maven, so that a Gradle build, such as detekt's, depends on it
with ordinary coordinates (`jvm/README.md`, "Maven artifacts"). Group `io.github.barteo.kc`, version
the kc release's (`<kotlin>-<n>`, such as `2.5.0-1`):

- `kc-aa`: `jvm/kc-aa/build.sh`'s `kc-aa.jar`. Its dependencies are `kc-aa-api` and
  `org.jetbrains.kotlin:kotlin-compiler:2.5.0` (compile), plus `kotlin-stdlib` and `kotlin-reflect`
  2.5.0, `kotlinx-coroutines-core-jvm` 1.8.0, `org.jetbrains:annotations` 23.0.0 and `caffeine`
  2.9.3 (runtime). KSP's jars aren't among them: only the KSP backend uses them, and it runs on a
  class path of its own (`kc-ksp`).
- `kc-aa-api`: the Analysis API 2.5.0 that `jvm/aa-api` builds from the Kotlin sources, unshaded,
  against the unshaded `kotlin-compiler`, with a NOTICE that says so. It is published, rather than
  sending clients to JetBrains' `analysis-api-*-for-ide` artifacts, for three reasons. Those live
  on JetBrains' own repository, not Maven Central. kc-aa's stubs extend the classes of this jar.
  And the for-ide jars bring other modules' classes with them (impl-base, low-level-api-fir) that
  would sit next to kc's. Its Gradle module metadata declares the capabilities
  `org.jetbrains.kotlin:analysis-api-for-ide` and `analysis-api-platform-interface-for-ide`. So a
  build that gets JetBrains' jars too, such as detekt's before it drops them, fails with a
  capability conflict, instead of running with two copies of the Analysis API.
- `kc-aa-standalone`: `jvm/kc-aa-standalone/build.sh`'s jar, JetBrains' standalone session builder
  on kc-aa ("The standalone session builder" below). Its dependencies are `kc-aa`,
  `kotlin-compiler` and `org.jetbrains.kotlin:kotlin-analysis-api-standalone-surface` 2.5.0
  (compile), and `it.unimi.dsi:fastutil` (runtime), so that a tool swaps JetBrains' implementation
  jars for it and libkc's natives jar.
- `libkc`, classifier `natives-<os>-<arch>`: a jar per platform (`linux`, `macos`, `windows` ×
  `x86_64`, `aarch64`). Each holds `io/github/barteo/kc/natives/<platform>/<libkc.so|libkc.dylib|kc.dll>`
  and its SHA-256 (`jvm/libkc/natives.sh`). Some 8 MB each, which is why there is a jar per platform
  rather than one jar with all six. The release workflow builds each on its own platform's runner
  (`jvm/libkc/build.sh`: cgo, the runner JDK's JNI headers, llvm-mingw on Windows on Arm).

**Finding the library.** `KcNative` loads libkc from `-Dkc.lib` if it is set. Otherwise it loads
it from its own class loader's class path, where the natives jar has it, and failing that as
`kc` from `java.library.path`. A JVM can't load a library out of a jar, so `KcLibrary` copies it
to `<cache>/libkc/<sha256>/` and loads it from there. `<cache>` is `-Dkc.cache.dir`, or else
`$XDG_CACHE_HOME/kc` or `~/.cache/kc`, `~/Library/Caches/kc`, or `%LOCALAPPDATA%\kc`. The copy is
written to a temporary file and moved into place, and a copy that is there already is used as it
is, never written again: another JVM may have it loaded, and on Windows that locks it. The class
loaders of a JVM match the library by its hash, so Gradle's workers, and the daemon's later builds,
share the one the first loaded.

**Building them.** `jvm/kc-aa/package.sh` builds the jars, reproducibly (sorted entries, the last
commit's time), into `jvm/kc-aa/build/publish`. `jvm/publish` is a Gradle build that compiles
nothing. It gives those files coordinates, POMs, module metadata and, given `SIGNING_KEY`, PGP
signatures, and writes them to `mavenLocal` or to its `build/staging` repository. `jvm/publish/central.sh`
uploads that repository to Maven Central through the Central Portal. `jvm/publish/smoke` is a
Gradle build that depends on the artifacts by their coordinates and runs `KcStandalone` over
its fixture, in a JVM of its own and in the Gradle daemon. The release workflow
(`.github/workflows/release.yml`) runs all of it on the six platforms, and the upload for a
pushed tag. The Analysis API checks run it on linux-x86_64 for every pull request.

**Signals.** libkc puts Go's runtime into the JVM's process. In a library (`-buildmode=c-shared`),
Go installs handlers only for the synchronous signals (SIGSEGV, SIGBUS, SIGFPE), SIGPIPE and
the preemption signal (SIGURG). It keeps the handlers it replaces, the JVM's, since the JVM
installs its own before `System.load`. A signal that comes from code that isn't Go's, as the
JVM's implicit null checks and safepoint polls do, goes on to them. So the library works in a JVM
nobody preloaded libjsig into: `jvm/libkc/test.sh` runs its stress test (implicit null checks,
stack overflows, panics on 32 threads) with and without libjsig, in a JVM and in a Gradle daemon,
and the smoke test and KSP on kc run in daemons without it. What libjsig adds is that a handler
the JVM installs later, for a signal Go handles, is chained to Go's rather than replacing it.
Without libjsig, such a handler would take Go's signals: a profiler agent attached later, or code
calling `sun.misc.Signal.handle` for SIGSEGV. Two things keep that small:

- `jvm/libkc/build.sh` builds libkc with asynchronous preemption off (`asyncpreemptoff=1`, as
  the binary's GODEBUG default, set through the linker's `runtime.godebugDefault`, since
  `//go:debug` doesn't take runtime settings). Go then never signals SIGURG, and kc's
  goroutines yield at function calls. detekt on kc over detekt-rules-style's 98 files, 9 runs
  each, finds no difference beyond noise: medians of 4.39 s and 4.50 s, minimums of 4.13 s
  and 4.07 s, with preemption on and off.
- The JVM's own handlers for SIGINT, SIGTERM and SIGQUIT aren't Go's in a library, so Ctrl-C and
  thread dumps work as before.

macOS works the same way (its libjsig is `libjsig.dylib`, preloaded with `DYLD_INSERT_LIBRARIES`,
which nothing can set for a daemon either). Windows has no POSIX signals. Go installs a vectored
exception handler that passes on the exceptions of code that isn't Go's to the JVM's structured
exception handling. Where a build starts the JVM itself, preloading libjsig is still the safer setting. If a platform turns out to need it, the fallback is to run
kc-aa in a forked worker that sets `LD_PRELOAD` (Gradle's process isolation, a `Test` task's
`environment`).

## The standalone session builder

A tool built on JetBrains' standalone Analysis API, such as detekt, opens its session with
`buildStandaloneAnalysisAPISession { buildKtModuleProvider { ... } }` from
`kotlin-analysis-api-standalone-surface` and calls `analyze {}` from `kotlin-analysis-api-surface`.
`kc-aa-standalone` (`jvm/kc-aa-standalone`) runs such a tool on kc with no change to it: its class
path keeps JetBrains' three surface jars and swaps JetBrains' implementation jars for
`io.github.barteo.kc:kc-aa-standalone` and libkc's natives jar.

**What the builder needs.** The builder doesn't find its implementation through a service loader.
It names 38 classes of the jars a tool drops (`jdeps` on the standalone surface jar against the
surface jars and kotlin-compiler 2.5.0): 14 of the platform interface, which `kc-aa-api` has, 18 of
`kotlin-analysis-api-standalone-implementation` and 6 of `kotlin-analysis-api-implementation`.
`kc-aa-standalone` has those 24, by the same names and with the signatures the builder calls:

- JetBrains' own sources where they need no FIR, compiled unchanged from the Kotlin commit
  `jvm/aa-api` builds from: the service registrars and `ApplicationServiceRegistration`,
  `KotlinStaticProjectStructureProvider`, the library scopes and `LibraryScopeConstructionMode`,
  the package provider, the annotations resolver, the platform settings, the permission options,
  the modification tracker factory, the Java module services, the JVM index, and `LibraryUtils`
  with `JdkClassFinder`.
- `StandaloneProjectFactory`: JetBrains', without the FIR implementation's application services
  (its declaration index cache, the decompiler's class file cache and built-ins file provider). It
  builds the IntelliJ project, its Java file manager over the modules' class path and JDK, and
  Java PSI, as JetBrains' does.
- `FirStandaloneServiceRegistrar`: kc's. Once the builder has registered the module structure,
  it opens kc's session over it (`KcStandaloneSessions`, `KcStandalone.attach`): the source
  modules' Kotlin and Java files, their libraries and friend libraries, the SDK module's JDK, the
  JVM target of their platform and their language version settings. kc starts checking right
  away, in the background, and registers `KcSessionProvider` in the builder's project, which
  answers every `analyze` call, and its reference providers. The session's PSI is the builder's,
  so `modulesWithFiles` and `analyze(ktFile)` see the same files.
- Stand-ins where kc has no counterpart: the declaration provider factory reads the sources'
  declarations and no library's (kc's session doesn't ask the platform for declarations); the
  compiler plugins provider has none; `LLFirBuiltinsSessionFactory` gives a built-ins module with
  no files (the builder asks for it only to place a `.kotlin_builtins` file); and
  `KaFirCacheCleaner`, `LLFirElementByPsiElementChooser` and its standalone implementation are
  names the builder registers or unregisters, which nothing asks for.

kc analyzes one module: a project with several source modules is checked as one, of all their
files and libraries. kc's own parse of the PSI (`KcPsiBuilder`) isn't used, since the builder has
parsed the files before kc sees them.

**The class path.** `kc-aa-standalone` depends on `kc-aa` (and through it `kc-aa-api` and
`kotlin-compiler` 2.5.0, which has `KotlinCompilerVersion.VERSION` "2.5.0" and the compiler classes
a tool such as detekt uses), on `kotlin-analysis-api-standalone-surface` 2.5.0, and at run time on
`it.unimi.dsi:fastutil`. A tool's class path then has three copies of classes that differ:

- `kc-aa-api` and `kotlin-analysis-api-surface` share 906 classes of the Analysis API. Their
  public members are the same: they differ only in synthetic members (`$annotations` holders in
  JetBrains' jar, `DefaultImpls` and their `access$...$jd` bridges in kc's, which nothing in kc-aa
  calls). Either can come first.
- `kotlin-analysis-api-intellij-api-surface-components` and `kotlin-compiler` share 3,003 IntelliJ
  classes, and `kotlin-analysis-api-surface` and `kotlin-compiler` 518 PSI and compiler classes:
  every one of them differs. kotlin-compiler's copy of IntelliJ is cut down. Its fastutil lacks
  classes that JetBrains' IntelliJ API jar uses (`Disposer` fails with `NoClassDefFoundError:
  ObjectLinkedOpenCustomHashSet` when that jar comes first), which JetBrains' implementation jars
  bundle, and which `kc-aa-standalone`'s fastutil dependency brings back. Their APIs differ too:
  `PomModel` has listener methods in JetBrains' jar and not in kotlin-compiler's, so code compiled
  against one may not compile against the other (detekt compiles against JetBrains' jars only).
  `jvm/kc-aa-standalone/build.sh test` runs with JetBrains' surface jars first and with kc's first.

**Not in kc-aa-standalone.** `kc-aa-api` re-ships the Analysis API's classes that
`kotlin-analysis-api-surface` has (above), and its module metadata names JetBrains' old
`analysis-api-for-ide` coordinates as its capabilities, not `kotlin-analysis-api-surface`, so Gradle
puts both on the class path. `KaFirDiagnostic` (`org.jetbrains.kotlin.analysis.api.fir.diagnostics`,
in `kotlin-analysis-api-fir-diagnostics`, which a tool drops) isn't there: kc's diagnostics are
`KaDiagnosticWithPsi`s of their own (factory name `KC_ERROR`), so a tool that casts to or names a
`KaFirDiagnostic` class fails to load it.

**Tests.** `jvm/kc-aa-standalone/build.sh test` compiles `test/StandaloneTest.kt` against
JetBrains' surface jars, as detekt is, and runs it on those jars, kc's and libkc, with none of
JetBrains' implementation jars. It builds a session as detekt-core does: a JDK module from the
JDK home, a library module and a friend module of a Kotlin library it compiles, and a source module
of `test/src`. It checks expression types, calls resolved to a JDK method, a library's constructor
and member and a friend module's internal function, and the diagnostics of a file with errors.
`jvm/publish/standalone-smoke` runs the same test from a Gradle build that declares only
`kc-aa-standalone` and libkc's natives jar.

## Gaps and open questions

- **Slice simplifications.** These go when the symbol model and the
  queryable session bring the facts in:
  - Accessors read their flags from PSI modifiers, not from `kc`.
  - `dropCaches` does nothing. Dropping PsiManager's caches needs IntelliJ
    extension points that the core environment doesn't register, and sources
    don't change between rounds.

- **Stock backend not built here.** The jar leaves out `backend/fir/`,
  `standalone/` and the Java stubs in `src/main/java`, because they need the
  AA implementation (FIR, low-level API, standalone), whose artifacts are not
  reachable from this build host.
  - The stock `aa` backend therefore has not been compiled or run against
    2.5.0.
  - Upstream's Gradle build still pins `aaKotlinBaseVersion=2.4.20-dev-2407`.
    Building the patched tree with Gradle needs the 2.5.0 AA artifacts.
- **No serialization plugin.** The fork is compiled without the
  kotlinx-serialization compiler plugin. Nothing needs it: the
  incremental caches (`PersistentMap`) use hand-written `KSerializer`s
  for their keys and values (`FileSerializer`, `SymbolSerializer`), and
  they run on kc.
- **Java file manager.** `ResolverAAImpl.javaFileManager` casts the project's
  `JavaFileManager` service to `KotlinCliJavaFileManagerImpl`. The `kc`
  backend gets one from `KotlinCoreEnvironment`, whose setup is part of the
  cold-start cost measured in `bench/ksp`.
- **KSP member coverage.** The fork's bytecode uses 324 AA members; kc
  answers 218, answers 28 for some of its classes, leaves 2 to stubs, 71
  are the API's own and 5 are of types kc never makes
  (`jvm/kc-aa/members.txt`, `build.sh members`).
- **Aliases inside a class path typealias's expansion** are expanded, not
  kept as abbreviations: its right side isn't read. A source typealias's
  are kept.
- **One libkc per daemon.** The class loaders of a JVM share one libkc (above), so they must name the same library: with `-Dkc.lib`, the same file, by path, size and modification time; from a natives jar, the same content, by SHA-256 ("Published artifacts" below). Another one, as after an upgrade of kc, fails with `UnsatisfiedLinkError` until the daemon restarts. Loading it next to the first would put a second Go runtime into the process. The bridge between them is not versioned either: a change to `KcBridge`'s methods needs a new JVM.
- **What keeps a dropped class loader.** libkc closes a class loader's sessions and models once the JVM has collected it, which the JVM does not do while something holds it. The IntelliJ core leaves a thread local on the thread that ran KSP (`KotlinBinaryClassCache`), AWT keeps the context class loader of the first thread that used it, and the JDK's method handle caches hold classes by soft references until memory runs short. `jvm/kc-aa/test/Loaders.java` runs KSP on threads that end, uses AWT first, and has the collector clear soft references.
- **Incremental lookups.** KSP finds the files a change dirties in the lookups its tracker recorded: FIR records a file's when it resolves one of its declarations, for a processor or for another declaration that depends on it. kc checks every file up front, so it replays a file's lookups (`KcFile.lookups`) into the tracker when a client is given a fact of the file that kc resolved: a type, an annotation, a visibility or modality, a constant (`KcFileSymbol.reach`). A file whose declarations are only listed and named has none, as on stock KSP. The files that declare a name a replayed file looks up are replayed too, and so on, which covers what FIR resolves on its own: a supertype's class, a typealias, the callee of a body it resolves. That is more than FIR resolves, so kc still dirties some files stock KSP leaves clean: `test/ic/src/n/Route.kt`, which no processor reads but a processed class's function names in its signature (`test/ic/stock.diff`). Following only supertypes, typealiases, annotations and the names expressions look up would be closer, but kc checks no body whose declaration has a written type, and FIR resolves some of those for a client (a property's accessors), so that misses files stock KSP records lookups for.
- **Incremental checking.** An edit that changes only bodies checks
  only the edited files: 25 ms for a one-file edit on
  octi-server, down from 45. Every file is still lowered and has its
  written signatures resolved. An edit that changes declarations checks
  the whole module.
- **Class literals of Kotlin library annotations.** kotlinc also writes a declaration's annotations into its metadata, and stock KSP reads them there: `Nothing::class` is `kotlin.Nothing` and `MutableList::class` is `MutableList`. kc reads the class file's annotations, where both are Java's (`java.lang.Void`, `java.util.List`). Stock KSP drops an array literal's dimension (`Array<String>::class` is `kotlin.String`); kc keeps it.
- **Kotlin members in Java PSI.** Java PSI resolves a Kotlin source class but none of its members, so the check of Java sources that KSP runs after a processor's error reports each call of a Kotlin member from Java as an unresolved reference. Stock KSP's light classes have the members.
- **JDK classes that Kotlin maps.** `java.util.Map` as a class has no declarations on kc and `java.util.Map.Entry` isn't found, so `Map.Entry.class` in a Java source's annotation is an error type.
- **`expect` declarations.** An `expect` declaration is a declaration of its file, with its members expect, without an implicit constructor and without backing fields, as on stock KSP. One without an actual declaration in the sources is the only declaration of its name: a processor that generates the actual one finds it, as Room does for the object a database's `@ConstructedBy` names (`test/room/src`). One whose actual declaration is in the sources is a declaration next to it (`test/dump/src/d/Expects.kt` and `Actuals.kt`): the files, the package and `getSymbolsWithAnnotation` list both, an expect function or property is matched to the actual one of its signature, and a class's name is the first of the two in the files' order, or the expect class where the actual declaration is a typealias. The checker can't have both under one name, so `analysis/ka` checks the sources a second time for the declarations the first check leaves out, which costs a module with such declarations a second check of its signatures. `findActuals` and `findExpects` find none, as on stock KSP, whose Analysis API looks for them in other modules. Still different: where an actual typealias is written before its expect class in one file, stock KSP resolves the name to the typealias and kc to the class.
- **Enum entries.** An entry's `getAllFunctions` and `getAllProperties` are those of its initializer, as on stock KSP: its body's declarations and a constructor, for an entry with arguments, annotations or a body, and for any entry of an enum class that can't be constructed without arguments (`test/slice/src/b/Levels.kt`). Their owner JVM class is the file's facade class on kc, also where the file has no top-level function or property and stock KSP gives none.
- **Built-in members.** Members the JDK maps onto Kotlin's built-ins (`spliterator`, `stream`) are among a built-in class's declarations on kc, and only in its member scope on stock KSP. Built-in members lack some annotations (`IntrinsicConstEvaluation`, `SinceKotlin`), an enum's `getAllFunctions` lacks `java.lang.Enum`'s (`getDeclaringClass`, `describeConstable`, `finalize`), and `Array.size`'s `hasBackingField` differs.
