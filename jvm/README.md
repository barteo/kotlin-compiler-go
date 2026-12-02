# JVM side of kc's Analysis API

This directory holds the JVM half of kc's implementation of the Kotlin
Analysis API (AA) 2.5.0-RC2. Its first client is KSP2. See
[docs/analysis-api.md](../docs/analysis-api.md) for the design and progress.

## Kotlin version

The JVM side has a Kotlin version of its own, in
[`kotlin-version.txt`](kotlin-version.txt) (now 2.5.0-RC2), apart from the
`kotlinc` kc itself follows (`KOTLIN_VERSION` in
`.github/workflows/pr-checks.yml`): the forks of KSP and detekt and
`kc-aa` are ported to a new Analysis API after kc moves. `aa-api/build.sh`,
`ksp/build.sh`, `kc-aa/build.sh`, `kc-aa/package.sh`, `kc-aa/gradle.sh` and
`publish/build.gradle.kts` read it; the CI caches of their downloads are
keyed on it. Moving it also takes, by hand: `KOTLIN_COMMIT` in
`aa-api/build.sh` (the commit of tag `v<version>`), the forks' commits
(`KSP_COMMIT` in `ksp/build.sh`, the detekt fork's in `detekt/build.sh`),
and the Kotlin Gradle plugin of `publish/smoke/build.gradle.kts`, which CI
checks out alone.

The release workflow builds and uploads the Maven artifacts below only when
this version is `KOTLIN_VERSION`: they are built against the JVM side's
Kotlin, so until it catches up, a kc release has only its archives.

| Directory | What |
|---|---|
| `aa-api/` | `build.sh` builds the AA public API jar of `kotlin-version.txt`'s version from the Kotlin sources at its tag (`v2.5.0-RC2`), compiled against `org.jetbrains.kotlin:kotlin-compiler` of that version from Maven Central |
| `libkc/` | the Java side of the JNI bridge to `cmd/libkc`, its stress test and its test in several class loaders; `build.sh` builds the library for the host, `natives.sh` packs it into a natives jar |
| `ksp/` | `build.sh` checks out kc's fork of KSP2 (google/ksp's main, past release 2.3.13, and kc's commits, on branch [`kc-backend` of barteo/ksp](https://github.com/barteo/ksp/tree/kc-backend)) and compiles the `kotlin-analysis-api` module against the `aa-api` jar |
| `detekt/` | detekt 2.0.0-alpha.6 on kc, which lives in detekt's fork ([`barteo/detekt`, branch `kc-analysis-api`](https://github.com/barteo/detekt/tree/kc-analysis-api/kc)): `build.sh` checks out the fork at the commit it pins and runs its `kc/build.sh` against this checkout of kc; `build.sh test` checks the findings on the fork's fixture, in CI ([docs/detekt.md](../docs/detekt.md)) |
| `kc-aa/` | the `kc` KSP backend: the Analysis API answered by kc through `libkc`; `build.sh test` runs KSP's processing loop on it over the slice, Moshi and Dagger projects; `build.sh stock` also runs them on stock KSP; both run in CI (`.github/workflows/analysis-api.yml`); `loader/` is the class KSP's Gradle plugin calls, which keeps kc's class path apart from the processors'; `gradle.sh` runs the KSP tasks of Gradle builds on kc in one daemon and compares their output with stock KSP's |
| `publish/` | kc's Maven artifacts: `kc-aa/package.sh` lays out their files, `gradle -p publish` gives them coordinates, POMs and signatures (`publishToMavenLocal`, or `publishAllPublicationsToStagingRepository` for `central.sh`); `publish/smoke` is a Gradle build that depends on them by their coordinates (see below) |

## Maven artifacts

kc's Analysis API is published as Maven artifacts, group `io.github.barteo.kc`,
version the kc release's (`2.5.0-1`):

| Artifact | What |
|---|---|
| `kc-aa` | the Analysis API answered by kc: `KcStandalone`, `KcModuleConfig`, the KSP backend, and the JNI bridge's Java side |
| `kc-aa-api` | the Analysis API 2.5.0-RC2 that `kc-aa` implements, built by `aa-api/` |
| `libkc:<version>:natives-<os>-<arch>` | libkc for one platform: `linux`, `macos` or `windows`, `x86_64` or `aarch64` |

```kotlin
dependencies {
    implementation("io.github.barteo.kc:kc-aa:2.5.0-1")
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
```
