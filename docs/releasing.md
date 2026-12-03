# Releasing kc

A release is named `<kotlin>-<n>`: the Kotlin release whose `kotlinc` kc is
checked against (`KOTLIN_VERSION` in
[pr-checks.yml](../.github/workflows/pr-checks.yml)), and kc's n-th release
for it, starting at 1 for each Kotlin release (`2.4.21-1`, `2.4.21-2`,
`2.4.21-3`, then `2.5.0-1`). A suffix after `<n>`, such as `2.5.0-2-rc.1`,
makes a prerelease. A Kotlin pre-release can't be released against:
`<kotlin>` must be `X.Y.Z`, so a tag such as `2.5.0-RC2-1` is rejected.

A pushed tag runs [release.yml](../.github/workflows/release.yml):

1. **Build** the six archives (Linux, macOS, Windows; amd64, arm64) and check
   the tag: its form, and that its `<kotlin>` equals `KOTLIN_VERSION`.
2. **Smoke test** each binary on its own platform (`kc -version` and
   `testdata/run/fizzBuzz.kt`).
3. **libkc** for each platform, its JNI stress test and its natives jar.
4. **Maven artifacts**: `kc-aa`, `kc-aa-api` and `libkc` with its six natives
   jars, built, signed with the `release` environment's key and staged
   (`maven-staging` artifact); then a Gradle build on each platform that
   uses them by their coordinates (`jvm/publish/smoke`).
5. **Upload to Maven Central** (`jvm/publish/central.sh USER_MANAGED`): the
   deployment waits on central.sonatype.com for a person to release it.
6. **Publish the release** on GitHub: the archives, `SHA256SUMS` and notes
   generated from the merged pull requests, with `--prerelease` only for a
   tag with a suffix.

## Checklist for 2.5.0-1

### 1. Merge first

All on `main`, with green checks:

- [ ] **Compiler and conformance**: `KOTLIN_VERSION: 2.5.0` in
      `pr-checks.yml` (and its SHA-256), the conformance baselines in
      `bench/results/` regenerated against v2.5.0, and the goldens
      (`tools/psidump`, `testdata/`) rechecked. Without it the tag fails
      in *Build*: `tag 2.5.0-1 is for Kotlin 2.5.0, but kc is checked
      against 2.5.0-RC2`.
- [ ] **JVM side**: `jvm/` and `tools/gradle` on 2.5.0, in particular
      `kotlinVersion` in `jvm/publish/build.gradle.kts` (the version of
      `kotlin-compiler`, `kotlin-stdlib` and `kotlin-reflect` in
      `kc-aa`'s POM), the `kc-aa-api` jar `jvm/kc-aa/package.sh` reads,
      the Kotlin plugin of `jvm/publish/smoke`, and
      `.github/workflows/analysis-api.yml`. Without it, `2.5.0-1`'s POMs
      would depend on Kotlin 2.5.0-RC2.
- [ ] **Docs and release**: this file, `README.md` and `docs/` on 2.5.0.
      The conformance numbers in `README.md` and `docs/conformance.md`
      come from the compiler PR's baselines.
- [ ] Optional: the real-world regression check (`docs/survey.md`,
      `docs/benchmark.md`), which still describes runs with 2.5.0-RC2.
- [ ] Draft PR #345 (releases against a Kotlin Beta or RC) isn't needed
      for 2.5.0-1 and conflicts with `release.yml`'s dry-run input:
      close it, or rebase it after the release.

Then check that nothing still names the RC where it shouldn't:

```sh
git checkout main && git pull
grep KOTLIN_VERSION: .github/workflows/pr-checks.yml   # 2.5.0
git grep -n 2.5.0-RC2 -- ':!bench/results' ':!docs/benchmark.md' ':!docs/survey.md'
```

What's left should only be records of measurements taken with RC2, and
the example of a pre-release Gradle plugin in `README.md`.

### 2. Dry run

Run the workflow by hand on `main` with the tag's name as its `tag` input:

```sh
gh workflow run release.yml --ref main -f tag=2.5.0-1
```

(or *Actions → Release → Run workflow*, branch `main`, tag `2.5.0-1`).

It checks the name as a pushed tag would and builds everything as
`2.5.0-1`, but signs nothing with the release key (the run has no
environment), uploads nothing to Maven Central and creates no GitHub
release. Check that:

- [ ] *Build*'s Version step prints `2.5.0-1: kc for Kotlin 2.5.0,
      prerelease: false`.
- [ ] Every smoke test, libkc and Maven smoke test job passes.
- [ ] The `maven-staging` artifact holds `io/github/barteo/kc/kc-aa/2.5.0-1/`,
      `kc-aa-api/2.5.0-1/` and `libkc/2.5.0-1/` with six
      `natives-<os>-<arch>` jars, and `kc-aa-2.5.0-1.pom` depends on
      `org.jetbrains.kotlin:kotlin-compiler:2.5.0`.
- [ ] The `kc_linux_amd64` archive's `kc -version` prints `kc 2.5.0-1 …`
      and `kc -kotlin-version` prints `2.5.0`.

### 3. Tag

On the commit the dry run built, an annotated tag:

```sh
git tag -a 2.5.0-1 -m "kc 2.5.0-1" <commit> && git push origin 2.5.0-1
```

The *Maven artifacts* and *Upload to Maven Central* jobs run in the
`release` environment: approve them if it asks for a reviewer. A tag
without the environment's `SIGNING_KEY` fails in *Maven artifacts*,
before anything is uploaded.

### 4. Check the GitHub release

- [ ] <https://github.com/barteo/kotlin-compiler-go/releases/tag/2.5.0-1>
      exists, titled `kc 2.5.0-1`, **not** marked as a prerelease, and is
      the latest release.
- [ ] It has six archives (`kc_2.5.0-1_<os>_<arch>.tar.gz`, `.zip` for
      Windows) and `SHA256SUMS`, and the README's install commands work
      with `V=2.5.0-1`:

  ```sh
  V=2.5.0-1 P=linux_amd64
  curl -fLO https://github.com/barteo/kotlin-compiler-go/releases/download/$V/kc_${V}_$P.tar.gz
  curl -fLO https://github.com/barteo/kotlin-compiler-go/releases/download/$V/SHA256SUMS
  sha256sum --ignore-missing -c SHA256SUMS
  tar -xzf kc_${V}_$P.tar.gz && kc_${V}_$P/kc -version
  ```

### 5. Release and check the Maven artifacts

- [ ] On central.sonatype.com, *Deployments*: the `io.github.barteo.kc`
      deployment of `2.5.0-1` validated. Look it over and **Publish** it.
- [ ] Once Central has synced (up to an hour or so), the artifacts are
      there:

  ```sh
  base=https://repo1.maven.org/maven2/io/github/barteo/kc
  for a in kc-aa/2.5.0-1/kc-aa-2.5.0-1.pom \
           kc-aa-api/2.5.0-1/kc-aa-api-2.5.0-1.pom \
           libkc/2.5.0-1/libkc-2.5.0-1-natives-linux-x86_64.jar; do
    curl -fsSI "$base/$a" | head -1
  done
  curl -fsS "$base/kc-aa/2.5.0-1/kc-aa-2.5.0-1.pom" | grep -A1 kotlin-compiler
  ```

- [ ] `jvm/publish/smoke` resolves them from Maven Central:
      `gradle -p jvm/publish/smoke run -Pkc.version=2.5.0-1` with no
      `-Pkc.repo`.

### 6. After the release

- [ ] **detekt fork** (`barteo/detekt`, branch `kc-analysis-api`): move its
      Gradle build from kc's `2.4.21-2` artifacts to `2.5.0-1`
      (`git grep 2.4.21-2` in the fork finds the version), and its Kotlin
      to 2.5.0 where it pins kc's Kotlin. Build and test it as
      [its `kc/README.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/README.md)
      says, and push the branch.
- [ ] **kc**, in a follow-up PR on the JVM side: set `DETEKT_COMMIT` in
      `jvm/detekt/build.sh` to the fork's new commit, check
      `jvm/detekt/build.sh test` passes, and drop the detekt item from
      [kotlin-2.5-gaps.md](kotlin-2.5-gaps.md).
