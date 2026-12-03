# Kotlin 2.5 gaps

kc follows kotlinc 2.5.0, checked against 2.5.0-RC2 until 2.5.0 is
published. This file lists the 2.5 features kc doesn't implement yet and
the steps that need a release.

## Not implemented yet

2.5.0-RC2's conformance tests (`docs/conformance.md`, "Results") show
these. The baselines record their tests as failures:

- Version overloads (`@IntroducedAt`) are done; one diagnostics test,
  `testsWithStdLib/versionOverloads/valueClassSecondaryConstructor.kt`,
  stays "accepts invalid" because it stops at FRONTEND but marks no error
  (KT-87505). kotlinc 2.5.0-RC2 accepts it as kc does, and the harness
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
`sinceVersion` in kotlinc's `LanguageFeature`), which kotlinc 2.5.0-RC2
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

## Needs a release

- **detekt fork's Gradle build** depends on kc's Maven artifacts
  2.4.21-2. Only its `kc/build.sh`, which kc's CI runs, uses 2.5.0-RC2.
  Moving it needs kc artifacts built for 2.5, then a change in the fork.
- **Release tags**: `release.yml` accepts tags of the form
  `<kotlin>-<n>[-<prerelease>]`, such as `2.5.0-1` or `2.5.0-2-rc.1`, and
  publishes a tag with a prerelease suffix with `--prerelease`. But
  `<kotlin>` must be `X.Y.Z` and equal `KOTLIN_VERSION` in
  `pr-checks.yml`, which is `2.5.0-RC2`. So no tag passes while kc is
  checked against the RC: `2.5.0-RC2-1` doesn't match the pattern, and
  `2.5.0-1-rc.1` is for Kotlin 2.5.0. Tags work again once
  `KOTLIN_VERSION` is `2.5.0`.
- **2.5.0 final**: when it is published, change `2.5.0-RC2` and its
  SHA-256s to `2.5.0` (`git grep 2.5.0-RC2` finds every place), and
  re-check the goldens.
