# detekt on kc

[detekt's fork](https://github.com/barteo/detekt/tree/kc-tooling/kc)
(branch `kc-tooling` of `barteo/detekt`, on top of its `kc-analysis-engine`) runs detekt-cli on
[kc's Analysis API](analysis-api.md) instead of FIR. kc answers detekt's
questions from its [analysis facts](psi.md). The fork's
[`kc/detekt.md`](https://github.com/barteo/detekt/blob/kc-tooling/kc/detekt.md)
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
  fixtures with stock detekt's, less the differences its `known-*.txt`
  list as kc's. CI runs it on every pull request.
- `DETEKT_SRC=<a clone of the fork>` builds the clone as it is instead.
- A change to detekt goes in the fork, and then `DETEKT_COMMIT` is set to
  it. The fork's
  [`kc/README.md`](https://github.com/barteo/detekt/blob/kc-tooling/kc/README.md)
  describes the build and how to run it.

## Depending on kc-aa from Gradle

detekt's own Gradle build can depend on kc-aa by its Maven coordinates:
`io.github.barteo.kc:kc-aa`, plus the platform's
`io.github.barteo.kc:libkc:<version>:natives-<os>-<arch>`
([jvm/README.md](../jvm/README.md#maven-artifacts)).
- kc-aa finds libkc in the natives jar on its class path, so nothing sets
  `-Dkc.lib`, and it runs in the Gradle daemon without `LD_PRELOAD` of
  libjsig ([analysis-api.md](analysis-api.md#published-artifacts), "Signals").
- kc-aa implements JetBrains' `kotlin-analysis-api-surface` and
  `kotlin-analysis-api-platform-interface`, and depends on them; the build
  drops JetBrains' implementation jars and keeps those two.

The fork's Gradle build still depends on kc's artifacts 2.4.21-2, and
moves to 2.5 once there is a 2.5.0-1 release of them. Its `kc/build.sh`,
which kc's CI runs, builds kc from source, so CI checks detekt against
the kc it builds.
