# Kotlin 2.5 gaps

kc follows kotlinc 2.5.0. This file lists what kc still gets wrong
against 2.5.0's conformance tests, the 2.5 features it doesn't support,
and the work outside this repository that the 2.5.0 release leaves.

The counts below are those of the committed baselines in
`bench/results/` (`docs/conformance.md`, "Results"), as of #371. A
regenerated baseline replaces them; `bench/results/diagnostics.md` has
the current ones.

## Accepts invalid

No test is *rejects valid*, and every box test passes. Seven diagnostics
tests that kotlinc rejects still compile with kc
(`bench/results/diagnostics.tsv`, category `accepts invalid`):

- **EagerLambdaAnalysis off** (two tests):
  `tests/callResolution/eagerLambdaAnalysis/kt73197FeatureDisabled.kt`
  (`UNRESOLVED_REFERENCE`, `OVERLOAD_RESOLUTION_AMBIGUITY`) and
  `typeVariableInvariantReturnTypeFeatureDisabled.kt`
  (`INITIALIZER_TYPE_MISMATCH`, `ARGUMENT_TYPE_MISMATCH`). kc always
  analyses lambdas eagerly, so it resolves what kotlinc without the
  feature can't.
- **`tests/regressions/kt334.kt`** (`ARGUMENT_TYPE_MISMATCH`): it
  expects `java.lang.Comparable` to be a type of its own, which kc takes
  as `kotlin.Comparable` ([unsupported.md](unsupported.md)).
- **No error marked** (four tests): the markup expects no frontend
  error, but the test stops before the backend. These are out of kc's
  reach (`docs/conformance.md`, "Results"):
  - `testsWithStdLib/versionOverloads/valueClassSecondaryConstructor.kt`
    (KT-87505). kotlinc 2.5 accepts it as kc does, and the harness puts
    kotlinc's result in the same category: a value class's secondary
    constructor gets no version overload, only `constructor-impl` and
    its `$default`.
  - `tests/nullableTypes/nullAssertOnTypeWithNullableUpperBound.kt` and
    `safeCallOnTypeWithNullableUpperBound.kt` are valid to the frontend;
    kotlinc's JVM backend crashes on them, so they stop at `FIR2IR`.
  - `tests/j+k/missingTypeOfParameterInFakeOverride_1.kt`: kotlinc's
    backend can't generate a fake override whose parameter type is
    missing from the class path.

One test is *parse/unsupported*: a companion block in
`tests/companionBlocks/implicitInvokeLfDisabled.kt`, which turns
`CompanionBlocks` off.

## The long tail

In tests both compilers reject, the backlogs record kc's errors that
differ from kotlinc's line by line:

| Backlog | Rows |
|:---|---:|
| `diagnostics-missed.tsv`: expected errors with no kc error on their line | 73 |
| `diagnostics-misnamed.tsv`: expected errors kc reports under another name, or not at all | 952 |
| `diagnostics-stray.tsv`: kc errors on lines that expect none | 270 |
| `diagnostics-missed-warnings.tsv`: expected warnings kc doesn't report | 70 |

By area:

- **Builder inference (PCLA)**, `tests/inference/pcla/`: the largest
  cluster, with 9 missed, 52 misnamed and 20 stray rows, led by
  `ARGUMENT_TYPE_MISMATCH`, `UNRESOLVED_REFERENCE`,
  `CANNOT_INFER_PARAMETER_TYPE` and `BUILDER_INFERENCE_STUB_RECEIVER`:
  kc fixes a builder's type variables at other points than kotlinc
  (`fixationOnDemand/` alone has 17 rows).
- **Errors hidden behind syntax errors**: `tests/incompleteCode/`
  (`diagnosticWithSyntaxError/` most of all), `fakeExpression.kt`,
  `problems/invalidCode.kt`, `expectedSomeTypesCrash.kt` and
  `kt54775.kt`, with 14 missed and 76 misnamed rows. Where kotlinc
  reports a resolution or type error inside code that also has a syntax
  error, kc often reports only the syntax error on that line, or
  recovers with a tree whose error lands under another name (such as
  `RETURN_TYPE_MISMATCH` for `ARGUMENT_TYPE_MISMATCH`). Six missed rows
  have the cause `syntax-error`: recovery left their range out.
- **Core resolution and inference**, spread over the rest: the misnamed
  backlog is led by `UNRESOLVED_REFERENCE` (128), `ARGUMENT_TYPE_MISMATCH`
  (85), `CANNOT_INFER_PARAMETER_TYPE` (58),
  `NONE_APPLICABLE` (26) and `RETURN_TYPE_MISMATCH` (24), and 73 of its
  rows have no kc error on the line at all. Smaller clusters:
  - Java interop and nullability (`j+k/`, `platformTypes/`,
    `foreignAnnotationsTests/`): 46 misnamed and 22 stray rows.
  - Context parameters (`contextParameters/`): 24 misnamed, 9 stray.
  - Contracts (`testsWithStdLib/contracts/`): 13 misnamed, 15 stray. The
    contracts of Kotlin 2.3 are read, written to metadata and checked;
    what's left are extra errors in tests rejected anyway, such as smart
    casts of augmented assignments to operators' receivers and
    `holdsIn` conditions that kc judges the other way round.
  - Explicit backing fields (`testsWithStdLib/properties/backingField/`):
    1 missed, 10 misnamed, 5 stray.
- **Missed errors by cause** (`diagnostics-missed.tsv`): 43
  `missing-check` (a check kc doesn't have), 13 `nearby` (reported on
  another line), 6 `accepted` (the accepts-invalid tests above), 6
  `syntax-error` and 5 `environment` (the test gives kotlinc less of a
  library than the harness gives kc).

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

## Outside this repository

- **detekt fork** (`barteo/detekt`, branch `kc-analysis-api`): its
  Gradle build depends on kc's Maven artifacts 2.4.21-2. Only its
  `kc/build.sh`, which kc's CI runs through `jvm/detekt/build.sh`,
  builds against this checkout. Moving the Gradle build to 2.5 needs
  kc's `2.5.0-1` artifacts on Maven Central, then a change in the fork
  and a new `DETEKT_COMMIT` in `jvm/detekt/build.sh`
  ([releasing.md](releasing.md), "After the release").
