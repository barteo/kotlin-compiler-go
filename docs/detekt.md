# detekt on kc

detekt 2.0 resolves types through the Kotlin Analysis API (AA) in standalone
mode. [detekt's fork](https://github.com/barteo/detekt/commits/kc-analysis-api)
builds detekt-cli from its sources, with a few changes, on
[kc's Analysis API](analysis-api.md) (`jvm/kc-aa`, the same
implementation the KSP backend uses) instead of FIR. kc answers detekt's
questions from its [analysis facts](psi.md).

## Results

detekt-cli 2.0.0-alpha.6 was run with `--analysis-mode full --all-rules` on a
4-core machine. Stock is the released `detekt-cli-2.0.0-alpha.6-all.jar` with
`--parallel`. "On kc" is the fork's `kc/run.sh`, which runs the rules with
`--parallel`. Both used the same inputs, class path and `-opt-in`s.

| Target | Files | Stock, `--parallel` | On kc | Speedup | Findings that match stock | Multiplatform stock |
|:---|---:|---:|---:|---:|---:|---:|
| kotlinpoet 2.4.0 (`commonMain`, `jvmMain`) | 39 | 22.2 s | 3.7 s | 5.9× | 1597 of 1597 (100%) | 1601 of 1601 (100%) |
| kotlinx-coroutines-core 1.11.0 (`common`, `concurrent`, `jvm`) | 169 | 35.8 s | 6.4 s | 5.6× | 2748 of 2778 (98.9%) | 2760 of 2763 (99.9%) |

- Each time is the median of 5 runs, stock's and kc's round robin
  (the fork's
  [`kc/bench/vs-stock.sh`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/bench/vs-stock.sh)),
  after a first run of each that writes kc's
  class-data sharing archive.
- kc's findings are the same in every run, and the same serially and with
  `--parallel`. Stock's are the same in every run too.
- The ratio depends on the machine's load. On the same cloud machine under
  less load, stock took 16.1 s and 24.8 s, and kc 2.7 s and 4.7 s (6.0× and
  5.2×); under more, 32.9 s and 53.5 s, and 5.8 s and 10.5 s (5.7× and 5.1×).

A finding matches when its file, line, column and rule are the same.

detekt-cli analyzes all the source roots as one module. There, an `expect`
declaration and its `actual` one are redeclarations of each other:
- much of the bodies of `actual` classes doesn't resolve;
- calls of an `expect` function with an `actual` one are ambiguous.

So stock reports `DefaultExecutor`'s private constants, which are used, as
unused, and misses findings in code it leaves unresolved. "Multiplatform
stock" is stock with a source module per fragment, each depending on the
fragments it refines, as Gradle's multiplatform compilations have them
(`STOCK_FRAGMENTS` in the fork's `kc/bench/vs-stock.sh`, which runs its
`kc/bench/stock-mpp`). Against it:
- On kotlinpoet, the findings are the same.
- On kotlinx-coroutines-core, kc reports no finding that it doesn't, and
  lacks 3 of its findings, for the reasons under [Differences](#differences):
  2 `UnnamedParameterUse` in common code, and an `UnreachableCode` that
  kotlinc doesn't report.

Against plain stock, kc has 4 findings more on kotlinpoet, all in `actual`
classes. On kotlinx-coroutines-core, it lacks 30 of stock's and has 12 that
stock lacks.

Most of the time stock saves goes into detekt's `ValidateClasspath` step.
Stock collects diagnostics on every file there, which is full FIR resolution.
kc reports its errors when it analyzes the sources.

## How it works

```
detekt-cli (kc's fork)        jvm/kc-aa                              Go: libkc.so
  EnvironmentAware ──► KcStandalone.open: PSI, project
  rules: analyze(e){} ──► KcSessionProvider ─► KaSession proxy   JNI   internal/kaops
                          KcAnalysis + KcLint: symbols,       ◄──►      └─ analysis/ka
                          types, calls, facts                             (check + facts)
                          real KtFile PSI ↔ kc psi node index
```

**Build.**
- detekt on kc lives in detekt's fork, branch
  [`kc-analysis-api`](https://github.com/barteo/detekt/commits/kc-analysis-api)
  of `barteo/detekt`: tag `v2.0.0-alpha.6`, one commit per change, and `kc/`,
  which holds the build, `run.sh`, the fixture with its expected findings,
  the comparison with stock and a workflow that checks the fork against a
  pinned kc commit. Its [`kc/README.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/README.md) describes the build, the
  running and each of the changes.
- `kc/build.sh` compiles the modules detekt-cli runs with kotlinc 2.4.21,
  against `jvm/aa-api`'s AA 2.4.21 jar and `kc-aa.jar`, without Gradle.
- `jvm/detekt/build.sh` here pins the fork's commit (`DETEKT_COMMIT`),
  checks it out into `jvm/detekt/build/detekt`, and runs its `kc/build.sh`
  against this checkout of kc, writing into `jvm/detekt/build`.

**The changes** to detekt are the fork's commits on the tag. The ones that
meet kc:
- `0001` replaces detekt's `buildStandaloneAnalysisAPISession` with
  `KcStandalone.open`, passing the module's source roots, class path,
  friend paths, JDK home, JVM target, `-opt-in`s and language settings.
- `0002` makes the rules that read a compiler warning match it by factory
  name, not by FIR's `KaFirDiagnostic` classes, so they read kc's
  `directDiagnostics`.
- `0005` starts kc's check as soon as detekt-cli has parsed its arguments
  (`KcStandalone.prestart`), while detekt reads its configuration and the
  session builds its IntelliJ environment.

The others are detekt's own speedups and a fix for kotlin-compiler 2.4.21.

**Analysis.**
- When detekt opens the session, kc's ka operations open the module with
  facts on, on a background thread. One check of all the sources, read from
  disk, builds both the model KSP uses and package analysis's facts per
  file. Meanwhile a small pool parses the PSI, and then decodes each file's
  facts. The first `analyze` waits for the check and the round.
  - If the sources don't compile, kc prints the errors and the session has
    no facts, so detekt's type-resolution rules see no types.
  - Otherwise, each file's facts are joined with its PSI when a rule first
    asks about the file. The facts are keyed by `psi` node: types, symbols, resolved calls
    with argument mappings, smart casts, and whether an expression is used
    as one.
- Symbols and types are kc-aa's own, the ones KSP sees. Source declarations
  come from the round's PSI index. Library classes and callables come from the
  class path.
- `directDiagnostics` reports the warnings the facts tell:
  - `DEPRECATION`
  - `UNNECESSARY_SAFE_CALL`, `UNNECESSARY_NOT_NULL_ASSERTION` and
    `USELESS_ELVIS`, on values that can't be null
  - `CAST_NEVER_SUCCEEDS`
  - `UNREACHABLE_CODE`
- Names, calls and other elements get the references FIR gives them. So
  `mainReference.resolveToSymbol()` resolves through the session.

**PSI.**
- detekt's `KtFile`s are kotlin-compiler 2.4.21's PSI.
- They map to kc's nodes by preorder index. The trees have the same shape,
  and a per-file hash of the kind sequence guards the mapping, as in
  [the KSP backend](analysis-api.md).

**The Analysis API.**
- `KaSession` is kc-aa's dynamic proxy. Its members dispatch by name and
  parameter types to `KcAnalysis`.
- For a linter's session (`KcStandalone`), a member kc doesn't answer returns
  an empty value: null, false, 0 or an empty collection. Unanswered members
  of symbols and types do the same. KSP's session still fails on them.
- Under `-Dkc.trace=true`, the unanswered members are counted. Under
  `-Dkc.strict=true`, they fail.

## Running

```
jvm/detekt/build.sh
KC_DETEKT_OUT=jvm/detekt/build jvm/detekt/build/detekt/kc/run.sh -i src --analysis-mode full -cp ... --jdk-home ... [-opt-in=...]
jvm/detekt/build.sh test
```

- The fork's `kc/run.sh` runs that build, which `KC_DETEKT_OUT` locates.
  It takes detekt-cli's arguments, with compiler options such as `-opt-in`
  last. It runs detekt with `--parallel`, a class-data sharing archive and
  the parallel collector, and preloads the JDK's `libjsig.so` so that Go's
  signal handlers chain with the JVM's. The fork's
  [`kc/README.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/README.md) has the details.
- `build.sh test` runs detekt with `--all-rules` on the fork's fixture,
  `kc/test/src`, and compares the findings with `kc/test/want.txt`, which is
  also what stock detekt finds there. CI runs it here, against the PR's kc,
  and in the fork, against its pinned kc.
- `DETEKT_SRC=<a clone of the fork> jvm/detekt/build.sh test` builds the
  clone as it is against this checkout of kc. A change to detekt is
  committed and pushed in the fork, and then `DETEKT_COMMIT` here is set to
  it ([Changing detekt on kc](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/README.md#changing-detekt-on-kc)).

## Differences

These are the known causes of the differences that remain:

- **Common code.** kc checks every body against the `actual` declarations,
  as one platform compilation. K2 resolves common code in its own fragment,
  against the `expect` ones. They differ where an `actual typealias` names
  a class with other members: `_state.compareAndSet(a, b)` in common code,
  where `_state` is an `expect class WorkaroundAtomicReference` whose
  actual is `java.util.concurrent.atomic.AtomicReference`, calls a Kotlin
  member under K2 and a Java method on kc. `UnnamedParameterUse` skips
  Java methods, so it misses 2 calls in `StateFlow.kt`.
- **Warnings.** kc reports no warnings of its own. `directDiagnostics` reports
  only what the facts tell. The Analysis API reports the right side of
  `cause?.let { throw it } ?: …` in `MainDispatchers.kt` as unreachable,
  which kotlinc 2.4.21 doesn't, so neither does kc.
- **Substitution overrides.** kc gives a call of an inherited library member
  the origin of FIR's substitution override where the supertype's type
  arguments change the member's signature, as `cache.get(key)` on an
  `object : ClassValue<Ctor>()`. A source member called that way stays the
  declaration.
- **Unanswered members.** On kotlinpoet, `-Dkc.trace` counts only these:
  - a library property's `isVal`
  - a library parameter's `hasDefaultValue`

  On kotlinx-coroutines-core, also `expectedType`, a typealias's
  `defaultType`, a collection literal's reference and one class's
  `superTypes`, 33 calls in all.
- **Subtyping.** `isSubtypeOf` uses kc's supertype lists. It compares type
  arguments only between types of the same class, by the declared variance
  of the stdlib's collections and of the sources' classes.
- **Scopes.** `scopeContext` is built from PSI. It holds the enclosing local
  declarations and class members, the file's explicit imports, and its
  package's top-level declarations. Default imports are left out.
