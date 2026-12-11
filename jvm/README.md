# JVM side of kc's Analysis API

This directory holds the JVM half of kc's implementation of the Kotlin
Analysis API (AA) 2.5.0. Its first client is KSP2. See
[docs/analysis-api.md](../docs/analysis-api.md) for the design and progress.

| Directory | What |
|---|---|
| `libkc/` | the Java side of the JNI bridge to `cmd/libkc`, its stress test and its test in several class loaders; `build.sh` builds the library for the host, `natives.sh` packs it into a natives jar |
| `ksp/` | `build.sh` checks out kc's fork of KSP2 (google/ksp's main, past release 2.3.13, and kc's commits, on branch [`kc-backend` of barteo/ksp](https://github.com/barteo/ksp/tree/kc-backend)) and compiles the `kotlin-analysis-api` module against JetBrains' Analysis API jars and kc-aa's extras. It also gets what kc-aa is built with, from Maven Central: `org.jetbrains.kotlin:kotlin-compiler` and JetBrains' Analysis API jars (`kotlin-analysis-api-surface` and `kotlin-analysis-api-platform-interface`, which kc-aa implements), and kc-aa's extras, the few classes of JetBrains' implementation jars that kc-aa and its clients use (light-classes-base, the references, a few impl-base classes: `extras.txt`), which `copy-jetbrains.sh` copies from those jars as JetBrains compiled them and kc-aa.jar bundles. Its `VERSION` is the one place this directory and detekt's fork read the Kotlin version from |
| `detekt/` | detekt (its main) on kc, which lives in detekt's fork ([`barteo/detekt`, branch `kc-tooling`](https://github.com/barteo/detekt/tree/kc-tooling/kc)): `build.sh` checks out the fork at the commit it pins and runs its `kc/build.sh` against this checkout of kc; `build.sh test` checks the findings on the fork's fixtures, in CI ([docs/detekt.md](../docs/detekt.md)) |
| `kc-aa/` | kc-aa, the Analysis API answered by kc through `libkc` (`src/`), and the `kc` KSP backend on it (`ksp/`, built into `kc-aa-ksp.jar`, which only KSP on kc's class path has, so that kc-aa has nothing of KSP's); `build.sh test` runs KSP's processing loop on it over the slice, Moshi and Dagger projects; `build.sh stock` also runs them on stock KSP; both run in CI (`.github/workflows/analysis-api.yml`); `loader/` is the class KSP's Gradle plugin calls, which keeps kc's class path apart from the processors'; `gradle.sh` runs the KSP tasks of Gradle builds on kc in one daemon and compares their output with stock KSP's |
| `kc-aa-standalone/` | JetBrains' standalone session builder (`buildStandaloneAnalysisAPISession`, `kotlin-analysis-api-standalone-surface` 2.5.0) on kc: the classes of JetBrains' implementation jars that the builder calls by name, implemented on kc-aa, so that a tool built on the builder runs on kc by its class path alone; `build.sh test` runs such a tool on JetBrains' surface jars and kc's ([docs/analysis-api.md](../docs/analysis-api.md#the-standalone-session-builder)) |
| `publish/` | kc's Maven artifacts: `kc-aa/package.sh` lays out their files, `gradle -p publish` gives them coordinates, POMs and signatures (`publishToMavenLocal`, or `publishAllPublicationsToStagingRepository` for `central.sh`); `publish/smoke` and `publish/standalone-smoke` are Gradle builds that depend on them by their coordinates (see below) |

## Maven artifacts

kc's Analysis API is published as Maven artifacts, group `io.github.barteo.kc`,
version the kc release's (`2.5.0-1`):

| Artifact | What |
|---|---|
| `kc-aa` | the Analysis API answered by kc: `KcStandalone`, `KcModuleConfig` and the JNI bridge's Java side; nothing of KSP's. It implements JetBrains' `org.jetbrains.kotlin:kotlin-analysis-api-surface` and `-platform-interface` 2.5.0, which it depends on |
| `kc-aa-standalone` | JetBrains' standalone session builder on `kc-aa`, in place of JetBrains' implementation jars |
| `libkc:<version>:natives-<os>-<arch>` | libkc for one platform: `linux`, `macos` or `windows`, `x86_64` or `aarch64` |

```kotlin
dependencies {
    implementation("io.github.barteo.kc:kc-aa:2.5.0-1")
    runtimeOnly("io.github.barteo.kc:libkc:2.5.0-1:natives-linux-x86_64")
}
```

A tool built on JetBrains' standalone session builder, such as detekt, keeps its
`kotlin-analysis-api-standalone-surface`, `kotlin-analysis-api-surface` and
`kotlin-analysis-api-intellij-api-surface-components` 2.5.0, drops JetBrains' implementation jars
(`kotlin-analysis-api-implementation`, `-standalone-implementation`,
`-intellij-implementation-components`, `-platform-interface`, `-fir-diagnostics`) and adds:

```kotlin
dependencies {
    runtimeOnly("io.github.barteo.kc:kc-aa-standalone:2.5.0-1")
    runtimeOnly("io.github.barteo.kc:libkc:2.5.0-1:natives-linux-x86_64")
}
```

`kc-aa` finds libkc in the natives jar on its class path, so nothing needs
`-Dkc.lib` or `LD_PRELOAD`. [docs/analysis-api.md](../docs/analysis-api.md#published-artifacts)
has the details. To try them locally:

```
jvm/kc-aa/package.sh                    # build/publish: the jars, the host's natives
gradle -p jvm/publish publishToMavenLocal
gradle -p jvm/publish/smoke run         # KcStandalone over jvm/publish/smoke/fixture
gradle -p jvm/publish/smoke daemon      # the same, three times in the Gradle daemon
gradle -p jvm/publish/standalone-smoke run   # jvm/kc-aa-standalone's test on kc-aa-standalone's coordinates
```
