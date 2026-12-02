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
- Name-based and positional destructuring (NameBasedDestructuring): the
  full form `(val a, var b = p) = e` and the square-bracket forms
  `val [a, b] = e` and `[val a, var b] = e`, in statements, for loops and
  lambda parameters. The short form's renaming, `val (a = p) = e`, stays
  experimental in 2.5 and unsupported in kc.
- `@BuilderInference` is deprecated at level ERROR in the 2.5 standard
  library.
- `testdata/**/*.out` regenerated with kotlinc 2.5.0-RC2.
- Constant evaluation (IntrinsicConstEvaluation,
  NormalizeNaNValuesInConstContext): const vals and annotation arguments
  may call the standard library functions kotlinc's table of intrinsics
  has (`"a".uppercase()`, `1.inc()`, unsigned arithmetic, `trimIndent()`),
  and read `E.A.name` and `x::m.name`; kc computes them as the JVM does
  (Java's `Locale.ROOT` case mapping), and writes a NaN they compute as
  the canonical one. Covered by `testdata/constintrinsic`, compared with
  RC2's class files.
- `external` on enum entries and constructor properties is a
  `WRONG_MODIFIER_TARGET` error (ForbidExternalEnumEntriesAndPrimaryConstructorProperties).
  Covered by `testdata/errors/externalEnumEntriesAndProperties.kt`.
- Inline value classes (ExplicitInlineValueClassesSyntax, KT-90233):
  `inline value class V(val x: Int)` and `value inline class` need no
  `@JvmInline`, aren't deprecated, and are compiled as `@JvmInline value
  class`, whose annotation the class file keeps and the metadata, as
  kotlinc's, doesn't list. A plain `value class` still needs
  `@JvmInline`. Covered by `testdata/lib/inlineValueClasses` (RC2's box
  test `inlineValueClassSyntax.kt`, with kotlinc reading kc's library),
  `testdata/errors/inlineValueClasses.kt` and `TestInlineValueClass`.
- Chromium's nullability annotations (KT-88415):
  `org.chromium.build.annotations`' `@Nullable`, `@NonNull`,
  `@NullMarked` and `@NullUnmarked` are read as jSpecify's, at report
  level WARN (STRICT only from Kotlin 2.7): they give warnings, not
  enhanced types. kc reads them on the top of a method's result and
  parameters' types and a field's, and the defaults of null-marked
  classes, outer classes and methods, but not inside types (an array's
  elements, type arguments) nor on a use of a type parameter, which
  null-marked code makes as its argument is. Covered by
  `testdata/javawarnings/chromium`.
- Callable references used as receivers are no longer suspend-converted
  (`testdata/errors/stdlibSuspendConversionReceiver.kt`), and the box
  harness uses the `JVM` backend name.
- Callable references' left sides (ProperSupportOfInnerClassesInCallableReferenceLHS,
  ForbidAnnotationsTypeArgumentsAndParenthesesForPackageQualifier): misplaced
  type arguments of an inner class's classes are a `WRONG_NUMBER_OF_TYPE_ARGUMENTS`
  error, a local class wants arguments only for its own type parameters,
  an inner class in its outer class's code takes the outer class's as in
  scope (`Inner::f` too, of an inner class without type parameters of its
  own; in a nested class it's an `OUTER_CLASS_ARGUMENTS_REQUIRED` error),
  a nested class shadows a type parameter of its name there, as names
  left of `::` are expressions, and a package with type arguments is an
  `UNRESOLVED_REFERENCE`. Covered by `lhsargs.kt`, `lhspackage.kt`,
  `stdlibInnerRefOuterScope.kt` and `testdata/errors`'
  `innerCallableRefLHS.kt`, `localClassRefLHS.kt`, `localClassCapturedArgs.kt`,
  `stdlibCallableRefInnerOuterArgs.kt` and `stdlibCallableRefNestedShadows.kt`.
  Other misplaced arguments in chains (`misplacedArgumentsInChainWithNested`),
  nullable left sides and projections still give other errors' names.
- Callable references adapted to a generic vararg parameter (KT-90169,
  no language feature): a whole array of a reference's type variable,
  unsigned arrays included, is passed to the vararg, which references of
  overloaded and library functions, `::arrayOf` among them, find too.
  Covered by `stdlibVarargReferenceArrays.kt`.
- Version overloads (`@IntroducedAt`) are stable: the opt-in follows the
  stdlib (2.5's `IntroducedAt` is `@WasExperimental`), not a language
  feature. A function with such parameters must be in a final class,
  whatever its own modality, and a final override may take its defaults
  from the function it overrides. kc writes kotlinc's overload of each
  older version, deprecated at level `ERROR` and left out of the metadata,
  with its own `$default` (a constructor's with its own default
  constructor, a data class's `copy` too), instead of the `@JvmOverloads`
  overloads they cover, and checks them for JVM signature clashes.
  Covered by `stdlibVersionOverloadWrappers.kt` and `testdata/errors`'
  `stdlibVersionOverloadRules.kt` and `stdlibVersionOverloadClash.kt`.
  Not yet: the overloads of an inner, enum or local class's constructors,
  `INAPPLICABLE_OPERATOR_MODIFIER` for an operator with them, and the clash
  of a `@JvmOverloads` constructor's overloads with them.
- Bound violations (ForbidUpperBoundsViolationOnTypeOperatorAndParameterBounds,
  DontIgnoreUpperBoundViolatedOnImplicitArguments): in a typealias's
  expansion and in the type arguments a call infers they are
  `UPPER_BOUND_VIOLATED[_IN_TYPEALIAS_EXPANSION]` errors, not deprecation
  warnings. A type argument inferred out of a bound over the call's other
  type parameters is an error only if the bound's class isn't a subtype
  of the inferred type's, as K2 2.5 takes the argument with the bound.
  The class literal warning stays. Covered by `aliasbounds.kt` and
  `inferredbounds.kt`.
- An exhaustive `when` without `else` that no branch matches, as one
  compiled against an older sealed class or enum can, calls the standard
  library's `throwNoWhenBranchMatchedException` with its subject, boxed,
  whose `NoWhenBranchMatchedException` names it
  (NoWhenBranchMatchedExceptionWithMessage, KT-86518): every form with a
  subject, statement or expression, guards and `val` subjects included.
  Covered by `TestNoWhenBranchMessage`.
- `typeOf` of a type parameter with a recursive bound, `T : Comparable<T>`
  (JvmSupportRecursiveTypeOf): no
  `TYPEOF_NON_REIFIED_TYPE_PARAMETER_WITH_RECURSIVE_BOUND`. As kotlinc's
  `generateTypeOf`, the type parameters met more than once in the type and
  their bounds are built first into locals, then given their bounds.
  Covered by `testdata/run/stdlibTypeOfRecursiveBounds.kt`.
- Among several candidates, one whose variable's upper constraints have
  an empty intersection is inapplicable only if another one is
  applicable; otherwise it is inferred with
  `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` (`emptyinter.kt`).
- A captured type K2 keeps as an argument's type is within the bounds
  of the parameter it is passed to (KT-79864):
  `Enum.valueOf(d::class.myJava, s)` compiles (`stdlibCapturedBounds`).
- Nested builders: a relation V = T? between their variables stays
  nullable in the shared system, and there kc fixes variables by
  readiness rather than a `V & Any` lower bound first, so 2.5 accepts
  `tests/inference/pcla/stubTypes/commonSuperTypeInvariant.kt` (2.4
  reported errors there) and so does kc
  (`testdata/run/stdlibBuilderNestedNullable.kt`).
- A return through an inline lambda of a function with an expression
  body and no return type is an error (`exprret.kt`), and explicit
  return types mode wants every function's return type.
- Conformance baselines (`bench/results/*.tsv`) regenerated with
  2.5.0-RC2's tests. No test that ran under 2.4.21 got worse; 6 box and
  22 diagnostics tests that pin an older `LANGUAGE` version or toggle a
  feature are skipped now.
- 51 checker test files whose diagnostics are the same under 2.4.21 and
  RC2 now name 2.5.0 in their headers.
- Coroutines: suspend functions in tail form pass their tail calls a
  continuation wrapped by `TailCallAsyncStackTraceEntryKt.wrapContinuation`
  (WrapContinuationForTailCallFunctions, KT-74051), with the class,
  method, file, line and the locals in scope. Suspend lambdas without a
  suspension point in a try check the result once, before their dispatch.
  `internal/driver/wrapcontinuation_test.go` compares both with kotlinc's;
  `testdata/wrapcontinuation/differences.golden` lists what still differs
  (lines of inlined code, which kotlinc maps with an SMAP, an extension
  receiver's `$this$` name, and classes kc names or copies otherwise).

## kc still follows 2.4.21 here

The 15 checker test files below report different diagnostics under
kotlinc 2.5.0-RC2 (with `-Wextra`) than under 2.4.21. Their expectations
and headers still describe 2.4.21. kc's tests pass against them, so kc
behaves as 2.4.21 in these cases.

| Change in 2.5 | Diagnostics | Test files |
|---|---|---|
| Return value checker on by default (ReturnValueCheckerIsStable). kc has no such checker. | new `RETURN_VALUE_NOT_USED`, `RETURN_VALUE_NOT_USED_COERCION` warnings | atomic, casts, conversions, inferredvis/b, lateinit, reflect, unreachable, unused, varargnothing |
| `DIVISION_BY_ZERO` with intrinsic constant evaluation (kc evaluates the constants as 2.5 does, but warns as 2.4 did) | fewer `DIVISION_BY_ZERO` (floating-point and unary-minus zeros), one new | divide |
| Control flow of elvis with an always-jumping left side | fewer `UNREACHABLE_CODE` | unreachable |
| Tail calls | `NO_TAIL_CALLS_FOUND` and `NON_TAIL_RECURSIVE_CALL` move | tailrec |
| `@JvmExposeBoxed` | `USELESS_JVM_EXPOSE_BOXED` → `JVM_EXPOSE_BOXED_CAN_BE_REPLACED_WITH_JVM_NAME` | exposeboxed |
| Deprecation | `DEPRECATION_ERROR` of `@BuilderInference`, which kc reports | deprecation |
| Error positions and constants | `INITIALIZER_TYPE_MISMATCH` one line later; an `ANNOTATION_ARGUMENT_MUST_BE_CONST` gone | testdata/errors: mismatchPositions, stdlibAnnotationConstNames |

Files without a prefix are under `internal/check/testdata/`. kotlinc prints
no warnings when there are errors, so in the files that gain errors
(deprecation) the unchanged warnings vanish from its output too; those
aren't changes.

To re-check a file, run kotlinc with `-Wextra -Xrender-internal-diagnostic-names`
under both releases and compare `line:severity:NAME`.

K2 2.5 also infers type arguments against bounds over the type
parameter alone differently: `val l: L<Any> = enumFun()` of
`fun <E : Enum<E>> enumFun(): L<E>` compiles, where kc (and 2.4) report
a type mismatch, and the errors it does report there are
`UPPER_BOUND_VIOLATED` rather than `TYPE_MISMATCH`
(`testdata/errors/selfBoundsInference.kt`).

2.5.0-RC2's conformance tests (`docs/conformance.md`, "Results") show
the features kc doesn't implement yet, which the baselines record as
failures:

- Collection literals and context-sensitive resolution by the expected
  type: 42 diagnostics tests rejected, and most of the 2,125 errors on
  lines that expect none.
- Unnamed local variables (UnnamedLocalVariables): kc reports repeated
  `val _ = e` as REDECLARATION, so 1 diagnostics test is rejected.

- KSP fork (`KSP_COMMIT`) and kc-aa built against the 2.5.0-RC2 Analysis
  API: renamed and removed members (`compilerVisibility`, the enum entry
  initializer, `primaryConstructorProperty`, `primaryConstructorParameter`,
  `isNotDefault`, `isSuppressed`, `possibleSmartCasts`), defaults 2.4
  implemented and 2.5 made abstract (in `gen/GenStubs.kt`), the Java PSI
  registry keys the newer IntelliJ core reads, and PSI parsing on a pool
  of kc's own (IntelliJ's thread context otherwise keeps a dropped class
  loader). `jvm/kc-aa/build.sh stock` and `ksp` (171 of KSP's tests) pass.
- detekt fork (`DETEKT_COMMIT`) built with kotlin-compiler 2.5.0-RC2 against
  the 2.5.0-RC2 Analysis API. kc answers the internals 2.5 renamed
  (`resolveSuccessfulSymbol(s)`, `resolveSuccessfulCall`) and added
  (`KaType.classId`). `jvm/detekt/build.sh test` finds what stock does on
  the fork's fixtures.

Other new 2.5 language features may change behaviour that no test covers
yet, for example UnnamedLocalVariables. `bench/conformance/testfile.go`'s
`kotlin25Features` lists them all.

## Not moved here

- **detekt fork's Gradle build** depends on kc's Maven artifacts 2.4.21-2;
  only its `kc/build.sh`, which kc's CI runs, moved to 2.5.0-RC2.
- **Kotlin Gradle plugin getters** in `tools/gradle/use-kc.init.gradle.kts`
  are still marked as checked with 2.4.21.
- **Release tags**: `release.yml`'s tag pattern accepts no release built
  against an RC.
- **2.5.0 final**: when it is published, change `2.5.0-RC2` and its
  SHA-256s to `2.5.0` (`git grep 2.5.0-RC2` finds every place), and
  re-check the goldens.
