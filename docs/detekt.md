# detekt on kc

[detekt's fork](https://github.com/barteo/detekt/tree/kc-analysis-api/kc)
(branch `kc-analysis-api` of `barteo/detekt`) runs detekt-cli on
[kc's Analysis API](analysis-api.md) instead of FIR. kc answers detekt's
questions from its [analysis facts](psi.md). The fork's
[`kc/detekt.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/detekt.md)
describes how, and the timings and findings compared with stock detekt.

kc's side:
- `jvm/kc-aa`: `KcStandalone`, a linter's session over one module, and
  `KcLint*`, which answer from the facts.
- `analysis/ka` and `internal/kaops`: the check that builds the facts
  (`OpenFacts`) and their encoding for kc-aa (`OpKaFacts`).

## Checking kc against detekt

```bash
jvm/detekt/build.sh test
```

- It checks out the fork at the commit it pins (`DETEKT_COMMIT`), builds it
  against this checkout of kc and compares its findings on the fork's
  fixture with stock detekt's. CI runs it on every pull request.
- `DETEKT_SRC=<a clone of the fork>` builds the clone as it is instead.
- A change to detekt goes in the fork, and then `DETEKT_COMMIT` is set to
  it. The fork's
  [`kc/README.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/README.md)
  describes the build and how to run it.

## detekt under kc run

```bash
jvm/detekt/kcrun.sh test        # the fixture, with and without a JDK, compared with kc/test/want.txt
jvm/detekt/kcrun.sh bench [N]   # kc run against java, N runs each
jvm/detekt/kcrun.sh -- ARGS     # detekt-cli with ARGS
```

`kcrun.sh` runs the detekt that `build.sh` built under
[`kc run`](vm.md), kc's own JVM interpreter, with no java running.
- The fork and kc-aa run unchanged. kc-aa's calls into libkc
  (`KcBridge.call`) are answered inside kc run's process, by a native that
  `cmd/kc` registers.
- With `--jdk-home`, the JDK's files are only data for the analysis.
- **With no JDK at all**, detekt passes the compiler the running VM's
  `java.home` as its JDK, as it does on a JVM. Under kc run that is
  `/kc-runtime` (`classpath.RuntimeHome`), which names kc's runtime
  library. kc's analysis then takes the JDK's classes from that library,
  as `kc -runtime` compiles against it. The findings are the JVM's, on the
  fixture and on detekt-rules-style.
- CI runs `kcrun.sh test` after `build.sh test`, in the same job.

`kcrun.sh bench 3`, on 4 CPUs in December 2026: the median wall time and
peak RSS of each, with JDK 21. Every row's findings are the same.

| Input | `--parallel` | kc run | `java -Xint` | `java` |
|---|---|---|---|---|
| fixture (3 files, 55 findings) | no | 1.87 s, 359 MB | 2.97 s, 218 MB | 1.87 s, 283 MB |
| | yes | 1.58 s, 375 MB | 2.60 s, 217 MB | 1.79 s, 270 MB |
| detekt-rules-style (83 files, 400 findings) | no | 56.8 s, 787 MB | 43.3 s, 321 MB | 7.0 s, 435 MB |
| | yes | 24.5 s, 833 MB | 17.0 s, 331 MB | 6.4 s, 441 MB |

- **On the fixture**, kc run is as fast as the JIT. Most of the work is
  kc's analysis, which runs as Go in both cases, and kc run starts no JVM.
- **On detekt-rules-style**, detekt's rules (PSI visitors) dominate, and
  kc run is 1.3–1.4× `java -Xint`.
- **Memory:** kc run's peak RSS is 1.3–2.5× the JVM's
  ([vm.md](vm.md#performance)).
- The `java` rows use no class-data sharing archive, unlike the fork's
  `kc/run.sh`.

## Depending on kc-aa from Gradle

detekt's own Gradle build can depend on kc-aa by its Maven coordinates:
`io.github.barteo.kc:kc-aa`, plus the platform's
`io.github.barteo.kc:libkc:<version>:natives-<os>-<arch>`
([jvm/README.md](../jvm/README.md#maven-artifacts)).
- kc-aa finds libkc in the natives jar on its class path, so nothing sets
  `-Dkc.lib`, and it runs in the Gradle daemon without `LD_PRELOAD` of
  libjsig ([analysis-api.md](analysis-api.md#published-artifacts), "Signals").
- `kc-aa-api` declares the capabilities of JetBrains' `analysis-api-for-ide`
  artifacts, so the build must drop those.
