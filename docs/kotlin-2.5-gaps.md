# Kotlin 2.5 gaps

kc follows kotlinc 2.5.0, which CI checks it against. This file lists
the 2.5 features kc doesn't implement yet and what is still to move from
2.5.0-RC2 to 2.5.0.

## Not implemented yet

2.5.0's conformance tests (`docs/conformance.md`, "Results") show
these. The baselines record their tests as failures:

- Version overloads (`@IntroducedAt`) are done; one diagnostics test,
  `testsWithStdLib/versionOverloads/valueClassSecondaryConstructor.kt`,
  stays "accepts invalid" because it stops at FRONTEND but marks no error
  (KT-87505). kotlinc 2.5.0 accepts it as kc does, and the harness
  puts kotlinc's result in the same category: a value class's secondary
  constructor gets no version overload, only `constructor-impl` and its
  `$default`.

Features on by default since earlier versions that kc misses too, which
the conformance tests check since the harness reads the default
features from kotlinc's `LanguageVersionSettings.kt`:

- The contracts of Kotlin 2.3 (AllowContractsOnPropertyAccessors,
  HoldsInContracts, ConditionImpliesReturnsContracts,
  AllowCheckForErasedTypesInContracts, AllowContractsOnSomeOperators) are
  read, written to metadata and checked; what's left are a few extra
  errors in tests rejected anyway: smart casts of `a !is Nothing?` and of
  augmented assignments to operators' receivers, and `a!! holdsIn` and
  `(c and c2) holdsIn` conditions, which kc judges the other way round.
- Default checks kc doesn't report, each in a few tests: the errors that
  follow from EagerLambdaAnalysis being off (overload resolution and
  inference of lambdas in `callResolution/eagerLambdaAnalysis/*FeatureDisabled`).
  MISSING_DEPENDENCY_CLASS for Java classes in files named otherwise,
  which kotlinc only reports when it finds Java sources by directory, kc
  reports with `-Xjava-source-roots`, as the harness passes the tests'
  Java sources.

Other new 2.5 language features may change behaviour that no test covers
yet. `bench/conformance/features.go` reads them all, with every other
feature on by default, from the tag's `LanguageVersionSettings.kt`.

## Experimental in 2.5

kc doesn't support the features still experimental in 2.5 (no
`sinceVersion` in kotlinc's `LanguageFeature`), which kotlinc 2.5.0
rejects without their `-XXLanguage` flag. The conformance harness skips
their tests, both those whose `LANGUAGE` directive turns one on and
those of the directories the test infrastructure turns one on for
(`pathLanguage` in `bench/conformance/features.go`):

- Collection literals (CollectionLiterals, `tests/collectionLiterals/`:
  211 diagnostics tests).
- Context-sensitive resolution by the expected type
  (ContextSensitiveResolutionUsingExpectedType,
  `tests/contextSensitiveResolutionUsingExpectedType/`: 139).
- Strict equality (StrictEquals, `tests/strictEquals/enabled/`: 59),
  rich errors (RichErrors, `tests/richErrors/`: 15) and multiplatform
  projects (`tests/multiplatform/`: 370).
- Companion blocks and companion extensions (CompanionBlocks,
  CompanionExtensions, which were CompanionBlocksAndExtensions).
- The renaming short form of name-based destructuring,
  `val (a = p) = e`.

The `-Xjava-direct` tests (`tests/jvm/javaDirect/`,
`codegen/box/javaDirect/`) are skipped too: kc has no such option.

## Still on 2.5.0-RC2

kc itself, its CI (`KOTLIN_VERSION` in `pr-checks.yml`), the conformance
baselines and the goldens are on 2.5.0, so release tags of the form
`2.5.0-<n>[-<prerelease>]` pass `release.yml` again. The JVM side isn't
moved yet:

- **Analysis API**: `jvm/aa-api/build.sh` builds the Analysis API jar
  from the v2.5.0-RC2 sources, and `jvm/kc-aa/build.sh` compiles and
  tests against kotlin-compiler, kotlin-stdlib and kotlin-reflect
  2.5.0-RC2 (`docs/analysis-api.md`). Moving them means changing the tag,
  the versions and their SHA-256s (`git grep 2.5.0-RC2 jvm`), then
  re-running the KSP and detekt checks of `analysis-api.yml`.
- **detekt fork's Gradle build** depends on kc's Maven artifacts
  2.4.21-2. Moving it needs kc artifacts built for 2.5, then a change in
  the fork; its `kc/build.sh`, which kc's CI runs, builds kc from source.
