# Kotlin 2.5 gaps

kc follows kotlinc 2.5.0, which CI checks it against. This file lists
the 2.5 features kc doesn't implement yet and what still depends on an
earlier Kotlin.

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
  read, written to metadata and checked, with the conditions kotlinc's
  `ConeEffectExtractor` reads (`a and b`, `a or b`, `a.not()`, and
  `a as T` as `a is T`), and the effects of the operators whose
  contracts kotlinc reports (CONTRACT_NOT_ALLOWED, KT-77175) but applies
  all the same at `a + b`, `a < b`, `a[i]` and `a[i] = v`. A disjunction
  a contract implies, `returns() implies (b1 || b2)`, smart-casts to
  what its conditions have in common, their types' common supertype, as
  kotlinc's does, and is written to and read from metadata as
  `or_argument`s. Its alternatives may be conjunctions, whose parts
  hold together, and these may hold disjunctions in turn, `(a && (b ||
  c)) || d`: they are written as kotlinc's serializer writes them, which
  never mixes `and_argument`s and `or_argument`s in one expression. A
  call whose `returnsNotNull()` implies conditions that hold, or a local
  `val` it initializes, is not null for a `cond implies
  returnsNotNull()`, as `impliesReturn(returnNotNullImplies(x))` is to
  kotlinc.
- MISSING_DEPENDENCY_CLASS for Java classes in files named otherwise,
  which kotlinc only reports when it finds Java sources by directory, kc
  reports with `-Xjava-source-roots`, as the harness passes the tests'
  Java sources.

Features of 2.4 and 2.5 whose tests the harness runs since it runs a
test's toggled variant (`LANGUAGE_FEATURE_TOGGLED`) and its
`JDK_KIND: FULL_JDK_21` tests, and that kc misses in part:

- SkipHiddenObjectsInResolution (2.4, KT-82555): a companion object or
  object deprecated with level HIDDEN still resolves, so kc rejects the
  three `tests/deprecated/kt82555/` tests.
- ForbidExposingLessVisibleTypesInInline (2.4, KTLC-283), in part:
  LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR,
  LESS_VISIBLE_TYPE_IN_INLINE_ACCESSED_SIGNATURE_ERROR and
  CALLABLE_REFERENCE_TO_LESS_VISIBLE_DECLARATION_IN_INLINE_ERROR are
  missed of some private, internal and package-private types, objects
  and callable references in a more visible inline function (the
  `tests/inline/exposing*.kt` tests).
- ProhibitNotNullSmartCastsBasedOnFlexibleComponentsInEqualities (2.5,
  KTLC-410): a comparison with a flexible value still smart-casts to
  not null (the `tests/smartCasts/kt87278/` tests).
- SPREAD_ON_SIGNATURE_POLYMORPHIC_CALL_ERROR, of a spread argument of a
  `MethodHandle` or `VarHandle` call, isn't reported.

The warnings of 2.5 that kc doesn't report, and those kotlinc 2.5 itself
reports only with other language settings, are listed under "Warnings"
in [unsupported.md](unsupported.md#the-language).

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
  CompanionExtensions, which were CompanionBlocksAndExtensions). kc
  reports them as kotlinc 2.5 does without the flags:
  `UNSUPPORTED_FEATURE` on the `companion` modifier, plus
  `COMPANION_BLOCK_MEMBER_EXTENSION` and
  `WRONG_MODIFIER_CONTAINING_DECLARATION` where kotlinc reports them. A
  companion extension is left out of resolution.
- Explicit context arguments (ExplicitContextArguments, since 2.6),
  `needsA(a = A())` for a context parameter `a`, which kc reports as
  kotlinc 2.5 does: `UNSUPPORTED_FEATURE` on the argument, and
  `NO_CONTEXT_ARGUMENT` where no context value is in scope.
- The renaming short form of name-based destructuring,
  `val (a = p) = e`.

The `-Xjava-direct` tests (`tests/jvm/javaDirect/`,
`codegen/box/javaDirect/`) are skipped too: kc has no such option.

## Still on 2.4

kc, its CI (`KOTLIN_VERSION` in `pr-checks.yml`), the conformance
baselines, the goldens and the Analysis API builds under `jvm/` are on
2.5.0, so release tags of the form `2.5.0-<n>[-<prerelease>]` pass
`release.yml` again. `jvm/aa-api/build.sh`'s `VERSION` is the one place
`jvm/` and detekt's fork read the Kotlin version of the Analysis API jar
and its libraries from.

- **detekt fork's Gradle build** depends on kc's Maven artifacts
  2.4.21-2. Moving it needs kc artifacts built for 2.5, then a change in
  the fork; its `kc/build.sh`, which kc's CI runs, builds kc from source.
