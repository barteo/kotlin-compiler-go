# Kotlin 2.5 gaps

kc's baseline moved from Kotlin 2.4.21 to 2.5.0 (checked against
2.5.0-RC2, as 2.5.0 isn't published yet). This file lists what that move
left open: places where kc still behaves as 2.4.21 did, and pins that
couldn't move here.

## Done in the move

- Pins: CI's kotlinc, the Analysis API, kc-aa, KSP build, Kotlin Gradle
  plugin, psidump jars and bench scripts all use 2.5.0-RC2. kc reports
  `KotlinVersion` 2.5.0 and `APIVersion` 2.5.
- Parser and lexer: union types (`A | B`, `UNION_TYPE`), the `|` token,
  the `error` soft modifier, accessors no longer parsed after a
  destructuring declaration, the enum entry modifier stop set, and
  expression code fragments. Checked against stock RC2 PSI on the whole
  corpus and `psi/testdata/src/syntax25.kt`.
- Non-suppressible error names (962) from `FirNonSuppressibleErrorNames.kt`.
- Compose metadata language version `{2, 5}`.
- kotlinx.serialization: array defaults compared by content.
- Smart casts: equality with a platform-typed value no longer smart-casts
  safe-call receivers (ProhibitNotNullSmartCastsBasedOnFlexibleComponentsInEqualities).
  Covered by `testdata/run/platformSmartCasts.kt` and
  `testdata/errors/platformSmartCastReceivers.kt`.
- `@BuilderInference` is deprecated at level ERROR in the 2.5 standard
  library.
- `testdata/**/*.out` regenerated with kotlinc 2.5.0-RC2.
- `external` on enum entries and constructor properties is a
  `WRONG_MODIFIER_TARGET` error (ForbidExternalEnumEntriesAndPrimaryConstructorProperties).
  Covered by `testdata/errors/externalEnumEntriesAndProperties.kt`.
- Callable references used as receivers are no longer suspend-converted
  (`testdata/errors/stdlibSuspendConversionReceiver.kt`), and the box
  harness uses the `JVM` backend name.
- Callable references' left sides (ProperSupportOfInnerClassesInCallableReferenceLHS,
  ForbidAnnotationsTypeArgumentsAndParenthesesForPackageQualifier): misplaced
  type arguments of an inner class's classes are a `WRONG_NUMBER_OF_TYPE_ARGUMENTS`
  error, a local class wants arguments only for its own type parameters,
  an inner class in its outer class's code takes the outer class's as in
  scope, and a package with type arguments is an `UNRESOLVED_REFERENCE`.
  Covered by `lhsargs.kt`, `lhspackage.kt` and `testdata/errors`'
  `innerCallableRefLHS.kt`, `localClassRefLHS.kt` and `localClassCapturedArgs.kt`.
- 51 checker test files whose diagnostics are the same under 2.4.21 and
  RC2 now name 2.5.0 in their headers.

## kc still follows 2.4.21 here

The 17 checker test files below report different diagnostics under
kotlinc 2.5.0-RC2 (with `-Wextra`) than under 2.4.21. Their expectations
and headers still describe 2.4.21. kc's tests pass against them, so kc
behaves as 2.4.21 in these cases.

| Change in 2.5 | Diagnostics | Test files |
|---|---|---|
| Return value checker on by default (ReturnValueCheckerIsStable). kc has no such checker. | new `RETURN_VALUE_NOT_USED`, `RETURN_VALUE_NOT_USED_COERCION` warnings | atomic, casts, conversions, inferredvis/b, lateinit, reflect, unreachable, unused, varargnothing |
| Bound violations in type aliases, type operators and inferred arguments become errors (ForbidUpperBoundsViolationOnTypeOperatorAndParameterBounds, DontIgnoreUpperBoundViolatedOnImplicitArguments) | `UPPER_BOUND_VIOLATED[_IN_TYPEALIAS_EXPANSION]_DEPRECATION_WARNING` → `UPPER_BOUND_VIOLATED[_IN_TYPEALIAS_EXPANSION]` error | aliasbounds, inferredbounds |
| Bound violations in a class literal's alias LHS: the warning is gone | `UPPER_BOUND_VIOLATED_IN_LHS_OF_CLASS_LITERAL_WARNING` | aliasbounds |
| Constant evaluation (IntrinsicConstEvaluation, NormalizeNaNValuesInConstContext) | fewer `DIVISION_BY_ZERO` (floating-point and unary-minus zeros), one new | divide |
| Control flow of elvis with an always-jumping left side | fewer `UNREACHABLE_CODE` | unreachable |
| Tail calls | `NO_TAIL_CALLS_FOUND` and `NON_TAIL_RECURSIVE_CALL` move | tailrec |
| `@JvmExposeBoxed` | `USELESS_JVM_EXPOSE_BOXED` → `JVM_EXPOSE_BOXED_CAN_BE_REPLACED_WITH_JVM_NAME` | exposeboxed |
| Deprecation | `DEPRECATION_ERROR` of `@BuilderInference`, which kc reports | deprecation |
| Error positions and constants | `INITIALIZER_TYPE_MISMATCH` one line later; an `ANNOTATION_ARGUMENT_MUST_BE_CONST` gone | testdata/errors: mismatchPositions, stdlibAnnotationConstNames |

Files without a prefix are under `internal/check/testdata/`. kotlinc prints
no warnings when there are errors, so in the files that gain errors (aliasbounds,
deprecation, inferredbounds) the unchanged warnings
vanish from its output too; those aren't changes.

To re-check a file, run kotlinc with `-Wextra -Xrender-internal-diagnostic-names`
under both releases and compare `line:severity:NAME`.

Other new 2.5 language features may change behaviour that no test covers
yet, for example NameBasedDestructuring, UnnamedLocalVariables and
ExplicitInlineValueClassesSyntax. `bench/conformance/testfile.go`'s
`kotlin25Features` lists them all.

## Not moved here

- **KSP and detekt forks** (`KSP_COMMIT`, `DETEKT_COMMIT` in `jvm/`) are
  still the commits built for the 2.4.21 Analysis API. They live in other
  repositories and may not build against 2.5.0-RC2. The JVM build wasn't
  run here.
- **Kotlin Gradle plugin getters** in `tools/gradle/use-kc.init.gradle.kts`
  are still marked as checked with 2.4.21.
- **Conformance baselines** (`bench/results/*.tsv`) are 2.4.21's. Re-run
  `bench/conformance` with `-tag v2.5.0-RC2`.
- **Release tags**: `release.yml`'s tag pattern accepts no release built
  against an RC.
- **2.5.0 final**: when it is published, change `2.5.0-RC2` and its
  SHA-256s to `2.5.0` (`git grep 2.5.0-RC2` finds every place), and
  re-check the goldens.
