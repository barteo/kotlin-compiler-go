# References to Kotlin 2.4.21

`kc` tracks one `kotlinc` release, 2.4.21. This file lists every place in the
tree that names that release, encodes it in another form (`2.4`, `{2, 4}`,
`KOTLIN_2_4`, `kotlin24Features`, "Kotlin 2.4"), reads it indirectly
(`KOTLIN_VERSION` from `pr-checks.yml`, `$KOTLIN_HOME/build.txt`), or pins
something built for it (Kotlin Gradle plugin, psidump jars, the KSP fork, the
detekt fork, the Analysis API commit, compiler-plugin jars). It was made
for the move to Kotlin 2.5.0, so that bump misses nothing.

**Status:** the baseline has since moved to 2.5.0 (pins at 2.5.0-RC2). This
list describes the tree before that move. What's left over is in
[kotlin-2.5-gaps.md](kotlin-2.5-gaps.md).

Searched: the whole tree except `.git/`. Line numbers are at commit `d7ab92a`.

**Kind** is one of:
- **pin**: the version, or an artifact or commit tied to it, written down
  as a value something reads.
- **derived**: a value computed from a pin, or one that encodes the version
  in another form (`"2.4"`, `{2, 4}`), or a file generated with that `kotlinc`.
- **comment**: a code comment that names the version.
- **doc**: Markdown or prose for readers.
- **recorded result**: output a run recorded.

**2.5 bump** is one of:
- **must**: wrong, or a build or check breaks, if it stays 2.4.21.
- **may**: change it if 2.5 changes the thing it describes, or to keep the
  text accurate. Check it, but nothing breaks if it is missed.
- **stay**: leave it as it is. It records history, names another project's
  version, or doesn't depend on the Kotlin version.

## CI and release (`.github/`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `.github/workflows/pr-checks.yml:25` | `KOTLIN_VERSION: 2.4.21` | pin (**source of truth**) | must |
| `.github/workflows/pr-checks.yml:26` | `KOTLIN_SHA256: 7cc140e7…75cd` (SHA-256 of `kotlin-compiler-2.4.21.zip`) | pin | must |
| `.github/workflows/pr-checks.yml:24` | "The kotlinc that testdata/**/*.out were generated with" | comment | stay |
| `.github/workflows/pr-checks.yml:125-133` | Install kotlinc `${{ env.KOTLIN_VERSION }}`: `releases/download/v$KOTLIN_VERSION/$zip`, `sha256sum -c`, sets `KOTLIN_HOME` | derived (reads `KOTLIN_VERSION`, `KOTLIN_SHA256`) | stay (follows the pin) |
| `.github/workflows/pr-checks.yml:186-193` | the same install, in the conformance job | derived | stay (follows the pin) |
| `.github/workflows/pr-checks.yml:164-170` | "sparse checkout of JetBrains/kotlin at KOTLIN_VERSION's tag" | comment | stay |
| `.github/workflows/pr-checks.yml:197-208` | `bench/kotlin-tests.sh box\|diagnostics -baseline bench/results/*.tsv` | derived (the tag comes from `$KOTLIN_HOME/build.txt`; the baselines are per-release) | stay (the baselines must be regenerated; see Tests) |
| `.github/workflows/release.yml:9` | "(KOTLIN_VERSION in pr-checks.yml, which the tag must match)" | comment | stay |
| `.github/workflows/release.yml:10-11` | "such as 2.4.21-1", "2.4.21-2-rc.1" | comment (example) | may |
| `.github/workflows/release.yml:78` | `::error::tag … such as 2.4.21-1` | derived (example in an error message) | may |
| `.github/workflows/release.yml:81-83` | `kotlin=$(sed -n 's/^  KOTLIN_VERSION: *//p' .github/workflows/pr-checks.yml)` | derived (reads the pin; tag must match it) | stay (follows the pin) |
| `.github/workflows/analysis-api.yml:64-68`, `:104-107` | cache key `kc-ksp-${{ hashFiles('jvm/aa-api/build.sh', 'jvm/ksp/build.sh') }}` | derived (keyed on the scripts that pin 2.4.21) | stay (changes on its own when the scripts do) |
| `.github/workflows/analysis-api.yml:75` | cache key `kc-aa-m2-${{ hashFiles('jvm/kc-aa/build.sh') }}` | derived | stay |
| `.github/workflows/analysis-api.yml:6-7` | "detekt's fork at the commit jvm/detekt/build.sh pins" | comment | stay |

## Go compiler code (`cmd/`, `internal/`, `analysis/`, `psi/`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `internal/classfile/read.go:297` | `const KotlinVersion = "2.4.21"` | pin (duplicates `KOTLIN_VERSION`; printed by `kc -kotlin-version`) | must |
| `internal/classfile/read.go:301` | `const APIVersion = "2.4"` | pin (default API version) | must (`"2.5"`) |
| `internal/classfile/read.go:295-306` | comments: "the kotlinc release whose language…", "API version kotlinc 2.4 compiles against by default", "as 2.4.1 is" | comment | must (text names 2.4) |
| `internal/classfile/read.go:224-229` | "kc takes the API version as kotlinc does: APIVersion" | derived (uses `APIVersion`) | stay |
| `internal/check/optin.go:2394-2395` | `// apiVersion is the API version kotlinc 2.4 …` / `const apiVersion = classfile.APIVersion` | derived + comment | stay (code); may (comment) |
| `internal/check/optin.go:980-982` | `ILLEGAL_KOTLIN_VERSION_STRING_VALUE`, `NEWER_VERSION_IN_SINCE_KOTLIN … %s", apiVersion` | derived (uses `apiVersion`) | stay |
| `cmd/kc/main.go:44-45` | `-kotlin-version` prints `classfile.KotlinVersion` | derived | stay |
| `cmd/kc/main.go:156` | usage text `kc -kotlin-version` | derived | stay |
| `internal/kmeta/proto.go:169-172` | `ComposeMetadata = PluginData{…, Data: []byte{2, 4}}` ("the language version, 2.4") | pin (Compose plugin metadata = language version) | must (`{2, 5}`, after checking what 2.5's Compose plugin writes) |
| `internal/kmeta/encode.go:23-25` | `var Version = []int{1, 9, 0}` (metadata version) | derived | stay (not 2.4; check 2.5 still reads 1.9.0 metadata without complaint) |
| `internal/kmeta/write.go:24` | `[]uint32{3, 1, 9, 0, 0}` (`.kotlin_module` version 1.9.0) | derived | stay (as above) |
| `internal/kmeta/encode.go:254` | "XIInlineLambda are the extra flags kotlinc 2.4 writes" | comment | may |
| `internal/check/suppressnames.go:7` | "its FIR_NON_SUPPRESSIBLE_ERROR_NAMES, as Kotlin 2.4.21 lists them" (and the list below it, e.g. line 224) | derived (data copied from 2.4.21's sources) | must (re-sync the list from 2.5.0) |
| `psi/lexer.go:9` | "(Kotlin 2.4.21; see THIRD_PARTY_NOTICES.md)" | comment (port provenance) | must (if the lexer is re-ported), else may |
| `psi/parsing_kotlin.go:3` | "Port of KotlinParsing from Kotlin 2.4.21" | comment (port provenance) | must, as above |
| `psi/doc.go:4` | "a port of the Kotlin 2.4.21 parser" | comment | must, as above |
| `psi/parsing_base.go:4` | "Kotlin 2.4.21 (see THIRD_PARTY_NOTICES.md)" | comment | must, as above |
| `psi/parsing_expr.go:3` | "Port of KotlinExpressionParsing from Kotlin 2.4.21" | comment | must, as above |
| `psi/doc.go:20`, `psi/builder.go:252`, `psi/parsing_kotlin.go:77`, `psi/tokens.go:122` | "in Kotlin 2.4", "moved … in 2.4", "Kotlin 2.4 dropped" | comment (what changed in 2.4) | stay (history) |
| `psi/kinds_gen.go:6` | `KindsHash` = SHA-256 of `psi/kinds.txt` | derived (element kinds of 2.4.21's PSI) | may (changes if 2.5 adds element types) |
| 22 lines in `internal/check/{check.go ×3, class.go, expr.go, exprret.go, inlinevisible.go, java.go, jvmclash.go, kotlin.go, lambda.go, missingdep.go ×2, value.go, warn_lhsargs.go}`, `internal/lower/expr.go:1420`, `internal/syntax/parser.go:446`, `analysis/ka/decls.go:430` | "As in Kotlin 2.4 (…)", "kotlinc 2.4 reports/writes …", "on by default in Kotlin 2.4" | comment (behaviour matched to 2.4) | may (re-check each against 2.5's behaviour; edit where 2.5 differs) |
| `internal/classpath/classpath.go:779-807`, `analysis/find.go:11` | `KOTLIN_HOME/lib/kotlin-stdlib.jar` lookup | derived (whatever `KOTLIN_HOME` is) | stay |

## Tests and goldens (`*_test.go`, `testdata/`, `psi/testdata/`, `tools/psidump/`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `internal/classfile/version_test.go:45-46` | `LaterThanAPI` table: `"2.4": false, … "2.4.0": false, … "2.4.1": true, "2.5": true` | derived (cases built around API 2.4) | must |
| `internal/classfile/version_test.go:53-57` | `TestKotlinVersion`: `KotlinVersion` has prefix `APIVersion+"."` | derived (guards the two pins agree) | stay |
| `internal/check/testdata/smallwarn.kt:10` | `@SinceKotlin("2.4")` (expected *no* `NEWER_VERSION_IN_SINCE_KOTLIN`) | derived | may (still passes with API 2.5; add a `"2.6"` case if wanted) |
| `internal/driver/driver_test.go:37` | "stock Kotlin 2.4.21's grammar, which psi follows" | comment | may |
| `internal/driver/classpath_test.go:59` | `// only a warning in Kotlin 2.4` | comment (expectation) | may (re-check under 2.5) |
| `internal/check/warn_test.go:719`, `:741` | "as kotlinc 2.4.21 reports them" | comment (expectation) | may |
| `internal/types/value_test.go:5`, `:47` | "the names kotlinc 2.4 gives …", "suffixes … kotlinc 2.4 gives" | comment (expected mangled names) | may (re-check under 2.5) |
| `analysis/analysis_test.go:1358-1360`, `:1383` | `TestKotlin24Syntax`, "Kotlin 2.4 syntax kc can't compile" | derived (test name) / comment | stay (history) |
| 63 files `internal/check/testdata/*.kt` (line 1–5 each, e.g. `unused.kt:1`, `casts.kt:1`, `deprecation.kt:3`, `inferredvis/b.kt:1`) | "The warnings kotlinc 2.4.21 reports of …" | comment (expected output recorded from 2.4.21) | must (re-run each against `kotlinc` 2.5.0; update header and expectations) |
| `internal/check/testdata/smallwarn.kt:1` | "each checked against kotlinc 2.4." | comment | must, as above |
| 7 files `testdata/errors/*.kt:1` (`smartCastAliases`, `stdlibCapturedParams/main`, `stdlibAnnotationConstNames`, `namedArgsNoValue`, `mismatchPositions`, `kotlincErrorNames`, `kotlincErrorNames2`) | "as kotlinc 2.4.21 does/reports" | comment (expected errors from 2.4.21) | must (re-check against 2.5.0) |
| 12 files `testdata/errors/*` (`localClassRefLHS`, `initBeforeDeclaration:3`, `stdlibMissedChecks`, `javaJsr305Nullability/jsr305:2`, `javaKjkVarClash/k`, `aliasImportBounds/b:3`, `valueClasses:66`, `explicitBackingFields:64`, `stdlibPlatformConstraints/flexible`, `annotationSupertypes:3`, `stdlibEnumEntryOptIn:3`, `stdlibDiagnosticGaps`) and `testdata/run/stdlibAllTarget.kt:1` | "kotlinc 2.4 …", "Kotlin 2.4's <Feature>", "K2 2.4" | comment (expectation) | may |
| 607 files `testdata/**/*.out` (+ `compose.out`, `javasrc.out`, `metro.out`, `parcelize.out`, `serialization.out`) | output of programs compiled by `kotlinc` 2.4.21 (`pr-checks.yml:24`) | derived (golden) | must (regenerate with `testdata/gen_expected.sh` under 2.5.0, review diffs) |
| `testdata/gen_expected.sh:201`, `:233`, `:293` | `-Xplugin=$klib/parcelize-compiler.jar`, `kotlinx-serialization-compiler-plugin.jar`, `compose-compiler-plugin.jar` | derived (compiler-plugin jars from `$KOTLIN_HOME/lib`, i.e. 2.4.21's) | stay (follows `KOTLIN_HOME`; outputs must be regenerated) |
| `psi/testdata/trees/*.kt.tree` (13 files) | tree dumps from stock 2.4.21 PSI (via `tools/psidump`) | derived (golden) | must (regenerate with psidump on 2.5.0) |
| `psi/testdata/corpus.sum` (1362 lines) | SHA-256 of the PSI dump of every `testdata/**/*.kt` | derived (golden) | must (regenerate; changes if 2.5's PSI differs) |
| `psi/testdata/src/{syntax24,contexts,companion,destructuring}.kt:1` and the matching `.tree:5` | "(Kotlin 2.4 PSI)", "Other Kotlin 2.4 lexer and parser changes" | comment (fixture text, also inside the goldens) | stay (history; editing them changes the goldens) |
| `tools/psidump/README.md:3` | "stock Kotlin 2.4.21 builds" | doc | must |
| `tools/psidump/README.md:15` | `kotlin-compiler-embeddable-2.4.21.jar` `ef19419c…1d02` | pin (jar + SHA-256) | must |
| `tools/psidump/README.md:17` | `kotlin-script-runtime-2.4.21.jar` `a658cf59…a013` | pin (jar + SHA-256) | must |
| `tools/psidump/README.md:18` | `kotlin-stdlib-2.4.21.jar` `bd825021…88a3` | pin (jar + SHA-256) | must |
| `tools/psidump/README.md:14,16,19,20` | `annotations-13.0`, `kotlin-reflect-1.6.10`, `kotlinx-coroutines-core-jvm-1.8.0`, `trove4j-1.0.20200330` + SHA-256s | pin (deps of the embeddable compiler) | may (check 2.5.0's POM for new versions) |
| `tools/psidump/PsiDump.java:1` | "stock Kotlin 2.4.21 builds" | comment | must |
| `KOTLIN_HOME` skips in 39 test lines (`internal/driver/*_test.go`, `internal/classfile/optin_test.go`, `analysis/**/*_test.go`, `internal/kaops/*_test.go`) | `t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")` | derived (reads whatever `KOTLIN_HOME` is) | stay |
| `analysis/ka/library_test.go:115`, `:393` | `@kotlin/SinceKotlin(version = "1.3")`, `kotlin/KotlinVersion.Companion` | derived (stdlib content) | may (stdlib 2.5's listing may differ) |

## Conformance harness (`bench/conformance/`, `bench/kotlin-tests.sh`, baselines)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `bench/kotlin-tests.sh:4` | "the tag of the Kotlin that KOTLIN_HOME is" | comment | stay |
| `bench/kotlin-tests.sh:26` | `tag=v$(cat "$kotlin_home/build.txt")` | derived (reads `build.txt` from `KOTLIN_HOME`) | stay (follows the install) |
| `bench/kotlin-tests.sh:31-33` | `git clone … --branch "$tag" https://github.com/JetBrains/kotlin.git` | derived | stay |
| `bench/conformance/main.go:4` | `-tag v2.4.21` (usage example) | comment | may |
| `bench/conformance/main.go:48` | `-tag` flag ("the checkout's tag, for the report") | derived | stay |
| `bench/conformance/testfile.go:221` | `!defaultFeatures[f] && !kotlin24Features[f]` | derived | must (add a 2.5 set) |
| `bench/conformance/testfile.go:256` | `var defaultFeatures = map[string]bool{…}` | derived (features on by default before 2.4) | must (2.4's features become "default"; merge `kotlin24Features` in) |
| `bench/conformance/testfile.go:275-279+` | `kotlin24Features` — "features new in Kotlin 2.4 (sinceVersion KOTLIN_2_4 in kotlinc's LanguageVersionSettings.kt)" | derived (from 2.4's `LanguageVersionSettings.kt`) | must (add `kotlin25Features` from `sinceVersion KOTLIN_2_5`) |
| `bench/results/box.tsv`, `diagnostics.tsv`, `diagnostics-missed.tsv`, `diagnostics-missed-warnings.tsv`, `diagnostics-misnamed.tsv`, `diagnostics-stray.tsv` | per-test baselines of JetBrains/kotlin v2.4.21's tests | derived (recorded result, read by CI as the baseline) | must (regenerate with `bench/kotlin-tests.sh box\|diagnostics` on 2.5.0) |

## Gradle init script (`tools/gradle/use-kc.init.gradle.kts`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `tools/gradle/use-kc.init.gradle.kts:17-18` | "such as 2.5.0 for kc's 2.4.21, is left to kotlinc" | comment (example) | must (would read "2.6.0 for kc's 2.5.0") |
| `tools/gradle/use-kc.init.gradle.kts:20-22` | "Another patch version, such as 2.4.10, only warns once … as 2.4.10 writes no parameterless constructor …" | comment (example and a 2.4.10-vs-2.4.21 difference) | must (pick a 2.5.x example, or drop) |
| `tools/gradle/use-kc.init.gradle.kts:72-74` | "depends on the Kotlin Gradle plugin's getters (checked with 2.4.21)" | comment (KGP compatibility pin) | must (re-check the reflective getters against KGP 2.5.0) |
| `tools/gradle/use-kc.init.gradle.kts:182-192` | `KcKotlin.of(kc)` runs `kc -kotlin-version` | derived (from `classfile.KotlinVersion`) | stay |
| `tools/gradle/use-kc.init.gradle.kts:239-249` | `minor(projectKotlin) != minor(kcKotlin)` | derived | stay |

## JVM side (`jvm/*`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `jvm/aa-api/build.sh:19` | `KOTLIN_TAG=v2.4.21` | pin | must |
| `jvm/aa-api/build.sh:20` | `KOTLIN_COMMIT=9180ce6a7a7d3627f88b424717583f28ddca052d` (the Kotlin sources commit build.sh fetches for `KOTLIN_TAG`) | pin | must (the v2.5.0 tag's commit) |
| `jvm/aa-api/build.sh:21` | `VERSION=2.4.21` (→ `kotlin-compiler:2.4.21`, `kc-aa-api-2.4.21.jar`) | pin | must |
| `jvm/aa-api/build.sh:2`, `:8`, `:15` | "version 2.4.21", "kc-aa-api-2.4.21.jar", "kotlin-compiler:2.4.21" | comment | must |
| `jvm/ksp/build.sh:32` | `VERSION=2.4.21` | pin | must |
| `jvm/ksp/build.sh:27` | `KSP_COMMIT=cb2f0a9c33d094982ad73c03ff61c9f21e3fb4a3` (KSP fork, branch `kc-backend`) | pin (built against AA 2.4.21) | must (rebase the fork onto a google/ksp main that targets 2.5, set the new tip) |
| `jvm/ksp/build.sh:31` | `KSP_DEPS_VERSION=2.3.13` | pin (KSP release matching the fork's main) | may (bump if the fork moves past it) |
| `jvm/ksp/build.sh:3` | "the unshaded Analysis API 2.4.21 jar" | comment | must |
| `jvm/detekt/build.sh:22-24` | `DETEKT_REPO=…barteo/detekt.git`, `DETEKT_BRANCH=kc-analysis-api`, `DETEKT_COMMIT=8a03f7b1d75e6443f4c5a344a5c4edaf70f7c3b4` | pin (detekt fork on kc-aa 2.4.21) | must (fork commit built on AA/KGP 2.5) |
| `jvm/kc-aa/build.sh:71` | `aa=$kspwork/aa/kc-aa-api-2.4.21.jar` | pin (hard-coded jar name) | must |
| `jvm/kc-aa/build.sh:72` | `runtime=$lib/kotlin-compiler-2.4.21.jar:$lib/kotlin-stdlib-2.4.21.jar:$lib/kotlin-reflect-2.4.21.jar:…coroutines-core-jvm-1.8.0…:annotations-23.0.0` | pin | must (and check coroutines/annotations versions bundled with 2.5.0) |
| `jvm/kc-aa/build.sh:136` | `cp … "$lib/kotlin-compiler-2.4.21.jar" "$lib/kotlin-reflect-2.4.21.jar"` | pin | must |
| `jvm/kc-aa/build.sh:200` | `org.jetbrains.kotlin:kotlin-test:2.4.21 …kotlin-test-junit:2.4.21` | pin (Maven coords) | must |
| `jvm/kc-aa/build.sh:202` | `symbol-processing-common-deps:2.3.13 org.jetbrains.kotlin:kotlin-stdlib:2.4.21` | pin | must |
| `jvm/kc-aa/build.sh:282` | `org/jetbrains/kotlin/kotlin-stdlib/2.4.21/kotlin-stdlib-2.4.21.jar` | pin (Maven path) | must |
| `jvm/kc-aa/build.sh` — 28 more lines (212, 217, 235, 237, 269, 297, 331, 344, 377, 402, 408, 419, 424, 439, 460, 507, 525, 531, 537, 550, 556, 567, 569, 575, 581, 592, 598, 600) | `$lib/kotlin-stdlib-2.4.21.jar` (and `kotlin-compiler-2.4.21.jar` at 237) | pin (repeated jar path) | must (replace all; a `KOTLIN=` variable would collapse them) |
| `jvm/kc-aa/build.sh:119-120` | `version=${KC_VERSION:-$(sed -n 's/^  KOTLIN_VERSION: *//p' …/pr-checks.yml)-SNAPSHOT}`, "(2.4.21-1)" | derived (reads the pin) + comment | stay (code); may (comment) |
| `jvm/kc-aa/build.sh:28` | "stock KSP 2.3.13 (its embeddable Analysis API, Kotlin 2.4)" | comment | may |
| `jvm/kc-aa/build.sh:191`, `:201`, `:279-281`, `:291`, `:546`, `:74`, `:131` | stock KSP `2.3.13` artifacts (`symbol-processing-aa-embeddable`, `-api`, `-common-deps`) | pin (reference KSP on Kotlin 2.4) | may (bump to a KSP release on 2.5 when one exists; `test/slice/stock.diff` then changes too) |
| `jvm/kc-aa/build.sh:193` | `tag=${KOTLINPOET_TAG:-2.4.0}` | pin (kotlinpoet's own release, **not** Kotlin) | stay |
| `jvm/kc-aa/package.sh:23` | `KC_VERSION … $(sed -n 's/^  KOTLIN_VERSION: *//p' …/pr-checks.yml)-SNAPSHOT` | derived (reads the pin) | stay |
| `jvm/kc-aa/package.sh:105` | `jar xf "$aa/kc-aa-api-2.4.21.jar"` | pin | must |
| `jvm/kc-aa/package.sh:6` | "the Analysis API 2.4.21 jar" | comment | must |
| `jvm/kc-aa/gradle.sh:65` | `kotlin("jvm") version "2.4.21" apply false` | pin (Kotlin Gradle plugin) | must |
| `jvm/kc-aa/gradle.sh:15`, `:109-110` | KSP Gradle plugin `2.3.13` / `2.3.12` | pin (KSP for Kotlin 2.4) | may |
| `jvm/kc-aa/test/kotlinpoet/Compilation.kt:6` | "kotlin-compiler 2.4.21 the fork runs on" | comment | must |
| `jvm/kc-aa/test/kotlinpoet/Compilation.kt:74-75` | `languageVersion = "2.4"`, `apiVersion = "2.4"` | pin (KSP config) | must |
| `jvm/kc-aa/test/RunKsp.kt:8`, `:71-72` | `ksp.languageVersion` default `"2.4"` | pin | must |
| `jvm/kc-aa/test/PrintAnnotated.kt:288-289` | `System.getProperty("ksp.languageVersion", "2.4")` | pin | must |
| `jvm/kc-aa/ksptest/KspSuite.kt:264-265` | `System.getProperty("ksp.languageVersion", "2.4")` | pin | must |
| `jvm/kc-aa/src/io/github/barteo/kc/aa/KcRound.kt:1025` | "as in Kotlin 2.4" | comment | may |
| `jvm/kc-aa/src/…/KcBackend.kt:392`, `KcModuleConfig.kt:30` | `MetadataVersion.INSTANCE`, `LanguageVersionSettingsImpl.DEFAULT` | derived (whatever the bundled compiler's defaults are) | stay (recompile; follows `kotlin-compiler`) |
| `jvm/kc-aa/members.txt`, `jvm/kc-aa/test/slice/stock.diff` | AA members the KSP fork uses; diff vs stock KSP 2.3.13 | derived (generated) | may (regenerate with `build.sh members` / test after the fork and AA move) |
| `jvm/publish/build.gradle.kts:35` | `val kotlinVersion = "2.4.21"` | pin (POM deps `kotlin-compiler`, `-stdlib`, `-reflect`, lines 106-120) | must |
| `jvm/publish/build.gradle.kts:111-113` | `kotlinx-coroutines-core-jvm:1.8.0`, `annotations:23.0.0`, `caffeine:2.9.3` | pin (what `kotlin-compiler` 2.4.21 bundles/needs) | may (match 2.5.0's) |
| `jvm/publish/build.gradle.kts:4` | "the Analysis API 2.4.21 it implements" | comment | must |
| `jvm/publish/smoke/build.gradle.kts:19` | `kotlin("jvm") version "2.4.21"` | pin (Kotlin Gradle plugin) | must |
| `jvm/README.md:4`, `:9`, `:24` | "Analysis API (AA) 2.4.21", "tag `v2.4.21`", "`kotlin-compiler:2.4.21`" | doc | must |
| `jvm/README.md:19`, `:29-30` | "(`2.4.21-1`)", `kc-aa:2.4.21-1`, `libkc:2.4.21-1:natives-linux-x86_64` | doc (example coordinates) | must |
| `jvm/README.md:11-12` | KSP fork "past release 2.3.13", "detekt 2.0.0-alpha.6 … `barteo/detekt`, branch `kc-analysis-api`" | doc | may |

## Bench scripts (`bench/`, excluding `bench/conformance/` and `bench/results/`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `bench/run.sh:107` | `plugins { kotlin("jvm") version "2.4.21" }` | pin (KGP for the generated project) | must |
| `bench/ktor-time.sh:150-151` | `kotlin("multiplatform") version "2.4.21"`, `kotlin("plugin.serialization") version "2.4.21"` | pin (KGP) | must |
| `bench/ktor-time.sh:97` | `'-Xplugin=' + kotlin_home + '/lib/kotlin-serialization-compiler-plugin.jar'` | derived (plugin jar of `KOTLIN_HOME`) | stay |
| `bench/ktor-time.sh:161-162` | `languageVersion.set(KotlinVersion.KOTLIN_2_3)`, `apiVersion.set(KotlinVersion.KOTLIN_2_2)` | pin (ktor's own settings) | stay |
| `bench/kotlinpoet-time.sh:94` | `plugins { kotlin("multiplatform") version "2.4.21" }` | pin (KGP) | must |
| `bench/kotlinpoet-time.sh:113` | `org.jetbrains.kotlin:kotlin-reflect:2.4.21` | pin (Maven coord) | must |
| `bench/coroutines-time.sh:110` | `plugins { kotlin("multiplatform") version "2.4.21" }` | pin (KGP) | must |
| `bench/ksp/run.sh:32` | `runtime=$lib/kotlin-compiler-2.4.21.jar:$lib/kotlin-stdlib-2.4.21.jar:$lib/kotlin-reflect-2.4.21.jar:…` | pin | must |
| `bench/ksp/run.sh:33` | `deps=$kspwork/aa/kc-aa-api-2.4.21.jar:…` | pin | must |
| `bench/ksp/run.sh:55` | `-Dksp.languageVersion=2.3` (stock KSP) | pin | may |
| `bench/ksp/KspBench.kt:12`, `:144-145` | `ksp.languageVersion` default `"2.4"` ("stock KSP 2.3.x's needs 2.3") | pin | must |
| `bench/{run,ktor-time,kotlinpoet-time,coroutines-time,profile,survey}.sh` (`kotlin_home=${KOTLIN_HOME:-…}`), `bench/warm/WarmKotlinc.java:16` | `KOTLIN_HOME` | derived | stay |
| `bench/kotlinpoet-time.sh:29`, `bench/kotlinpoet.sh:25`, `bench/survey/repos.txt:12` | kotlinpoet `2.4.0` | pin (kotlinpoet's release, **not** Kotlin) | stay |
| `bench/results/*` — 8 lines in 8 files (`time-coroutines.md:8`, `time-ktor.md:12`, `time-kotlinpoet.md:8`, `summary-200.md:6`, `summary-500.md:6`, `phases-500.md:3`, `box.md:3`, `diagnostics.md:3`) | `kotlinc-jvm 2.4.21 (JRE …)`, "JetBrains/kotlin v2.4.21" | recorded result | stay (they are replaced when the benchmarks and conformance runs are redone on 2.5.0) |

## Docs (`README.md`, `THIRD_PARTY_NOTICES.md`, `docs/`)

| file:line | matched text (shortened) | kind | 2.5 bump |
|---|---|---|---|
| `README.md:15` | "`kc` against `kotlinc` 2.4.21 on a Linux x86_64 cloud machine" | doc (describes recorded benchmark) | may (when the benchmark is re-run) |
| `README.md:212` | "`kc -kotlin-version` prints (2.4.21) … another minor version, such as 2.5.0 … such as 2.4.10" | doc | must |
| `README.md:346`, `:359` | "`KOTLIN_VERSION` in pr-checks.yml" | doc | stay |
| `README.md:267`, `:328` | `KOTLIN_HOME` | doc | stay |
| `README.md:22` | "kotlinpoet 2.4.0" | doc (not Kotlin) | stay |
| `THIRD_PARTY_NOTICES.md:6` | "compiler 2.4.21 (https://github.com/JetBrains/kotlin)" | doc (licence provenance of ported code) | must (if code is re-ported from 2.5.0) |
| `docs/conformance.md:20` | "installed Kotlin (`v2.4.21`)" | doc | must |
| `docs/conformance.md:334`, `:372` | "`kotlinc` 2.4.21's command line …", "Kotlin 2.4.21's tests on `kc`:" | doc (and results table below `:372`) | must |
| `docs/conformance.md:163`, `:177`, `:262` | "as Kotlin 2.4 has them by default", "features new in Kotlin 2.4, which `kotlin24Features` …", "on by default in Kotlin 2.4" | doc | must |
| `docs/psi.md:16` | "ports of Kotlin 2.4.21's" | doc | must |
| `docs/psi.md:29` | "in Kotlin 2.4" | doc (history) | stay |
| `docs/benchmark.md:3`, `:68` | "against `kotlinc` 2.4.21", "Kotlin Gradle plugin 2.4.21" | doc (describes recorded results) | may (when re-run) |
| `docs/analysis-api.md:4`, `:27`, `:61` | "version 2.4.21", "kotlin-compiler 2.4.21" | doc | must |
| `docs/analysis-api.md:112`, `:115-116`, `:119` | "such as `2.4.21-1`", `kotlin-compiler:2.4.21`, stdlib/reflect `2.4.21`, coroutines 1.8.0, annotations 23.0.0, "Analysis API 2.4.21" | doc (published POM description) | must |
| `docs/analysis-api.md:195-198` | "against 2.4.21", "`aaKotlinBaseVersion=2.4.20-dev-2407`", "needs the 2.4.21 AA artifacts" | doc | must |
| `docs/analysis-api.md:223` | "kotlinc 2.4 also writes a declaration's annotations into its metadata" | doc | may |
| `docs/unsupported.md:17` | "These warnings of `kotlinc` 2.4.21 aren't reported:" | doc | must |
| `docs/unsupported.md:315`, `:881` | "API version 2.4, `kotlinc` 2.4's default", "as `kotlinc` 2.4" | doc | must (315); may (881) |
| `docs/design.md:327` | "what `kotlinc` 2.4 saves" | doc | may |
| `docs/survey.md:132` | "`-language-version 2.3`: `kotlinc` 2.4 writes …" | doc (describes recorded survey) | may |
| `docs/detekt.md:22-27` | "the commit it pins (`DETEKT_COMMIT`)" | doc | stay |

Not Kotlin versions, though they match the patterns: kotlinpoet `2.4.0`
(above), `docs/psi.md:71` ("about 2.4×"), `docs/benchmark.md:137` ("112.4 s"),
`docs/survey.md:56`, list output such as `[2, 4, 6]` in `testdata/run/*.out`
and `wide.kt:144`. Not searched past: `go.sum`, JDK and Gradle versions.

## Single sources of truth, and what duplicates them

1. **`KOTLIN_VERSION` in `.github/workflows/pr-checks.yml:25`** (with
   `KOTLIN_SHA256` at `:26`). Read directly by `release.yml:81`,
   `jvm/kc-aa/build.sh:120` and `jvm/kc-aa/package.sh:23`.
   Duplicated by hand in:
   - `internal/classfile/read.go:297` (`KotlinVersion`, which also feeds
     `kc -kotlin-version` and the Gradle init script) and `:301` (`APIVersion`);
   - `jvm/aa-api/build.sh:19-21` (`KOTLIN_TAG`, `KOTLIN_COMMIT`, `VERSION`),
     `jvm/ksp/build.sh:32`, `jvm/publish/build.gradle.kts:35`;
   - the 42 hard-coded `*-2.4.21.jar` paths in `jvm/kc-aa/build.sh`,
     `jvm/kc-aa/package.sh:105`, `bench/ksp/run.sh:32-33`;
   - Kotlin Gradle plugin versions: `jvm/kc-aa/gradle.sh:65`,
     `jvm/publish/smoke/build.gradle.kts:19`, `bench/run.sh:107`,
     `bench/ktor-time.sh:150-151`, `bench/kotlinpoet-time.sh:94,113`,
     `bench/coroutines-time.sh:110`;
   - `languageVersion`/`apiVersion` `"2.4"` in the KSP harnesses
     (`RunKsp.kt`, `PrintAnnotated.kt`, `KspSuite.kt`, `Compilation.kt`,
     `bench/ksp/KspBench.kt`) and `internal/kmeta/proto.go:172` (`{2, 4}`);
   - `tools/psidump/README.md:15-18` (jars and SHA-256s).
2. **`$KOTLIN_HOME`** (set by CI from the pin): `build.txt` gives the
   conformance tag (`bench/kotlin-tests.sh:26`); `lib/` gives the stdlib for
   tests and the compiler-plugin jars for `testdata/gen_expected.sh` and
   `bench/ktor-time.sh`. Everything generated from it must be regenerated:
   `testdata/**/*.out`, `bench/results/{box,diagnostics*}.tsv`.
3. **Stock 2.4.21 PSI via `tools/psidump`**: `psi/testdata/trees/*.tree`,
   `psi/testdata/corpus.sum`, `psi/kinds.txt` → `psi/kinds_gen.go:6`.
4. **Kotlin's `LanguageVersionSettings.kt` at the tag**:
   `bench/conformance/testfile.go` (`defaultFeatures`, `kotlin24Features`).
   **Kotlin's `FIR_NON_SUPPRESSIBLE_ERROR_NAMES`**:
   `internal/check/suppressnames.go`.
5. **Forks and commits built on AA 2.4.21**: `KOTLIN_COMMIT`
   (`jvm/aa-api/build.sh:20`), `KSP_COMMIT` (`jvm/ksp/build.sh:27`),
   `DETEKT_COMMIT` (`jvm/detekt/build.sh:24`). CI caches key on the first two
   scripts (`analysis-api.yml:68`).
6. **Behaviour recorded from `kotlinc` 2.4.21** in test headers: 63
   `internal/check/testdata/*.kt` and 7 `testdata/errors/*.kt` files.
