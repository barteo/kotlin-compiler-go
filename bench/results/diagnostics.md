# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.4.21 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/, foreignAnnotationsTests/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors in the frontend (`FRONTEND`, `FIR2IR`) or goes on to the backend (`BACKEND`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 11157 test files, 2422 are skipped and 8735 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 4491 | 51.4% |
| accepts valid | 4210 | 48.2% |
| accepts invalid | 31 | 0.4% |
| rejects valid | 3 | 0.0% |
| parse/unsupported | 0 | 0.0% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 4491 tests both reject, kc reports an error on the line of an expected one in 4468.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`BACKEND`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 222 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 115 run to the backend and mark one. 5 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (781), `DEBUG_INFO_CSR_MIGHT_BE_USED` (44), `DEBUG_INFO_CALL` (28), `DEBUG_INFO_CSR_MIGHT_BE_USED_INSTEAD_OF_IMPORT` (16), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 1556 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/AnnotatedBoundsOfWildcard.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/Captured.kt` |
| `modules with dependsOn` | 358 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 97 | `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictA.kt`, `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictB.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 93 | `tests/annotatedPackageQualifiers.kt`, `tests/annotationUsedAsAnnotationArgument.kt` |
| `return value checker (crv/, crvFull/)` | 83 | `tests/crv/assignments.kt`, `tests/crv/basicJInterop.kt` |
| `JSPECIFY_STATE: warn` | 56 | `foreignAnnotationsTests/java8Tests/jspecify/WhenWarn.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/nullUnmarkedOverrides.kt` |
| `API_VERSION` | 53 | `tests/deprecated/deprecatedSinceKotlin/error.kt`, `tests/deprecated/deprecatedSinceKotlin/hidden.kt` |
| `JDK_KIND` | 27 | `tests/errorProneAtomicArrayPrimitivesAllJavaMethods.kt`, `tests/identityComparisonOnJavaValueBasedClassesWarning.kt` |
| `JSR305_GLOBAL_REPORT: strict` | 25 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/kt48261.kt`, `foreignAnnotationsTests/java8Tests/jspecifyOld/strictMode/kt48261.kt` |
| `NULLABILITY_ANNOTATIONS` | 19 | `foreignAnnotationsTests/java8Tests/misc/mutabilityAndNullabilityForWarning.kt`, `foreignAnnotationsTests/java8Tests/misc/mutableForWarning.kt` |
| `IGNORE_FIR_DIAGNOSTICS` | 18 | `tests/jvm/contextParameters/kt59590WithContextParameters.kt`, `tests/jvm/duplicateJvmSignature/accidentalOverrides/overridesNothing.kt` |
| `header mode` | 9 | `tests/headerMode/anonymousObjects.kt`, `tests/headerMode/classDeclaration.kt` |
| `other sources (.xml)` | 8 | `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull.kt`, `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull2.kt` |
| `JSR305_GLOBAL_REPORT: ignore` | 5 | `foreignAnnotationsTests/tests/jsr305/ignore/parametersAreNonnullByDefault.kt`, `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/customMigration.kt` |
| `JSR305_MIGRATION_REPORT` | 3 | `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/globalWarningMigrationIgnore.kt`, `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/migrationError.kt` |
| `multiplatform` | 3 | `tests/multiplatform/errorProneAtomicArrayArgumentsInKMP.kt`, `tests/multiplatform/errorProneAtomicReferenceArgumentsInKMP.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR, WASM` | 2 | `testsWithAnyBackend/inlineOverrideDefaultWarning.kt`, `testsWithAnyBackend/inlineOverrideDefaultWarningWithInlinedFunInKlib.kt` |
| `strict equality` | 2 | `tests/strictEquals/enabled/simple.kt`, `tests/strictEquals/enabled/wrongElementsAnnotated.kt` |
| `@UnderMigration` | 1 | `foreignAnnotationsTests/tests/typeQualifierDefault/defaultAndNicknameMigrationPolicy.kt` |
| `IDE_MODE error` | 1 | `tests/resolve/implicitPropertyTypeThatMakesBehaviorOrderDependantIdeMode.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR` | 1 | `testsWithAnyBackend/crossFileInlineCycle.kt` |
| `io.vertx.codegen.annotations not in the checkout` | 1 | `foreignAnnotationsTests/tests/vertx/default.kt` |
| `jakarta.annotation not in the checkout` | 1 | `foreignAnnotationsTests/tests/jakarta/default.kt` |

## Accepts invalid

Tests kotlinc rejects that kc compiles, by the errors their markup expects. A test counts for each; *Only error* counts the tests it is the only expected error of, which implementing it alone would fix.

| Expected error | Tests | Only error | Examples |
|:---|---:|---:|:---|
| `NULL_FOR_NONNULL_TYPE` | 12 | 8 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/CovariantReturn.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/NullUnmarkedJavaRawTypeInNonNullContext.kt` |
| `ARGUMENT_TYPE_MISMATCH` | 6 | 5 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/NullUnmarkedTypeVariableInNullableContext.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/WildcardWithNullableUpperBoundInOutPosition.kt` |
| `UPPER_BOUND_VIOLATED` | 5 | 1 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/TypeParameterBounds.kt`, `foreignAnnotationsTests/java8Tests/jspecifyOld/default.kt` |
| `(no error marked)` | 3 | 3 | `tests/j+k/missingTypeOfParameterInFakeOverride_1.kt`, `tests/nullableTypes/nullAssertOnTypeWithNullableUpperBound.kt` |
| `UNRESOLVED_REFERENCE` | 3 | 2 | `tests/j+k/differentFilename.kt`, `tests/jvm/classpath/classFromJdkInLibrary.kt` |
| `NOTHING_TO_OVERRIDE` | 2 | 1 | `foreignAnnotationsTests/java8Tests/misc/notNullVarargsOverrides.kt`, `foreignAnnotationsTests/java8Tests/misc/nullableVarargsOverrides.kt` |
| `OTHER_ERROR_WITH_REASON` | 2 | 2 | `testsWithStdLib/typealias/upperBoundViolated.kt`, `testsWithStdLib/typealias/upperBoundViolated2.kt` |
| `DATA_CLASS_INVISIBLE_COPY_USAGE_ERROR` | 1 | 1 | `tests/jvm/dataClassNonPublicConstructor/dataClassInternalConstructorUsageWillBecomeInaccessible.kt` |
| `MISSING_DEPENDENCY_CLASS` | 1 | 0 | `tests/j+k/differentFilename.kt` |
| `RETURN_TYPE_MISMATCH` | 1 | 1 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/nullableArray.kt` |
| `RETURN_TYPE_MISMATCH_ON_OVERRIDE` | 1 | 1 | `foreignAnnotationsTests/java8Tests/misc/returnTypeOverrideInKotlin.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `'_' overrides nothing` | 1 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/overrideWithConflictingTopLevelType.kt` |
| `cannot infer type for type parameter '_'. Specify it explicitly.` | 1 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/NullMarkedWithStarType.kt` |
| `return type of '_' is not a subtype of the return type of the overridden member '_' defined in '_'` | 1 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/NullUnmarkedAndNullMarkedConflictB.kt` |

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 22140 of 22316 expected errors (99.2%) on their lines. Of the 599 diagnostics expected, kc reports every one of 575 on its line; the table lists the other 24.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `ARGUMENT_TYPE_MISMATCH` | 1547 | 1504 | 43 |
| `NULL_FOR_NONNULL_TYPE` | 255 | 213 | 42 |
| `CANNOT_INFER_PARAMETER_TYPE` | 656 | 635 | 21 |
| `UPPER_BOUND_VIOLATED` | 147 | 128 | 19 |
| `UNRESOLVED_REFERENCE` | 2553 | 2537 | 16 |
| `UNSAFE_CALL` | 594 | 588 | 6 |
| `RETURN_TYPE_MISMATCH` | 419 | 415 | 4 |
| `NOTHING_TO_OVERRIDE` | 98 | 95 | 3 |
| `UNRESOLVED_IMPORT` | 57 | 54 | 3 |
| `INITIALIZER_TYPE_MISMATCH` | 428 | 426 | 2 |
| `INVISIBLE_REFERENCE` | 525 | 523 | 2 |
| `MISSING_DEPENDENCY_CLASS` | 75 | 73 | 2 |
| `OTHER_ERROR_WITH_REASON` | 2 | 0 | 2 |
| `ARGUMENT_PASSED_TWICE` | 16 | 15 | 1 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 113 | 1 |
| `CANNOT_CHECK_FOR_ERASED` | 27 | 26 | 1 |
| `DATA_CLASS_INVISIBLE_COPY_USAGE_ERROR` | 1 | 0 | 1 |
| `NO_ELSE_IN_WHEN` | 220 | 219 | 1 |
| `NO_VALUE_FOR_PARAMETER` | 175 | 174 | 1 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 159 | 158 | 1 |
| `REPEATED_ANNOTATION` | 69 | 68 | 1 |
| `RETURN_NOT_ALLOWED` | 63 | 62 | 1 |
| `RETURN_TYPE_MISMATCH_ON_OVERRIDE` | 47 | 46 | 1 |
| `UNSUPPORTED` | 235 | 234 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package that only the real one has (`java.util.function`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 78 | 44.3% | `NULL_FOR_NONNULL_TYPE` 37, `UPPER_BOUND_VIOLATED` 15, `ARGUMENT_TYPE_MISMATCH` 12, `UNRESOLVED_REFERENCE` 5, `MISSING_DEPENDENCY_CLASS` 2 |
| environment | 5 | 2.8% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 2 |
| syntax-error | 4 | 2.3% | `UNRESOLVED_REFERENCE` 2, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 0 | 0.0% |  |
| nearby | 15 | 8.5% | `UNRESOLVED_REFERENCE` 4, `INVISIBLE_REFERENCE` 2, `ARGUMENT_PASSED_TWICE` 1, `ARGUMENT_TYPE_MISMATCH` 1, `ASSIGNMENT_TYPE_MISMATCH` 1 |
| missing-check | 74 | 42.0% | `ARGUMENT_TYPE_MISMATCH` 30, `CANNOT_INFER_PARAMETER_TYPE` 21, `NULL_FOR_NONNULL_TYPE` 5, `UNSAFE_CALL` 5, `UPPER_BOUND_VIOLATED` 4 |

### Errors by name

kc reports 21326 of the 22316 expected errors (95.6%) on their lines under kotlinc's names, and 814 (3.7% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 401 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 355 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 58 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 401 | `UNRESOLVED_REFERENCE` 69, `ARGUMENT_TYPE_MISMATCH` 45, `CANNOT_INFER_PARAMETER_TYPE` 30, `RETURN_TYPE_MISMATCH` 11, `CANNOT_INFER_VALUE_PARAMETER_TYPE` 8 |
| other name | 355 | `UNRESOLVED_REFERENCE` 30, `NONE_APPLICABLE` 28, `ARGUMENT_TYPE_MISMATCH` 24, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 14, `INVISIBLE_REFERENCE` 11 |
| mixed | 58 | `CANNOT_INFER_PARAMETER_TYPE` 7, `INAPPLICABLE_CANDIDATE` 4, `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` 4, `UNRESOLVED_REFERENCE` 4, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 4 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2553 | 2537 | 2434 | 103 |
| `ARGUMENT_TYPE_MISMATCH` | 1547 | 1504 | 1433 | 71 |
| `CANNOT_INFER_PARAMETER_TYPE` | 656 | 635 | 588 | 47 |
| `NONE_APPLICABLE` | 150 | 150 | 114 | 36 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 251 | 251 | 227 | 24 |
| `INAPPLICABLE_CANDIDATE` | 127 | 127 | 107 | 20 |
| `RETURN_TYPE_MISMATCH` | 419 | 415 | 397 | 18 |
| `INVISIBLE_REFERENCE` | 525 | 523 | 508 | 15 |
| `NO_VALUE_FOR_PARAMETER` | 175 | 174 | 159 | 15 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 87 | 87 | 74 | 13 |
| `INITIALIZER_TYPE_MISMATCH` | 428 | 426 | 415 | 11 |
| `SMARTCAST_IMPOSSIBLE` | 183 | 183 | 172 | 11 |
| `TOO_MANY_ARGUMENTS` | 118 | 118 | 107 | 11 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 91 | 91 | 82 | 9 |
| `MEMBER_PROJECTED_OUT` | 50 | 50 | 41 | 9 |
| `SYNTAX` | 886 | 886 | 877 | 9 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 224 | 224 | 216 | 8 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 113 | 105 | 8 |
| `UNSUPPORTED` | 235 | 234 | 226 | 8 |
| `WRONG_MODIFIER_TARGET` | 375 | 375 | 367 | 8 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 7 | 7 | 0 | 7 |
| `NULL_FOR_NONNULL_TYPE` | 255 | 213 | 206 | 7 |
| `UNSAFE_CALL` | 594 | 588 | 581 | 7 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 163 | 163 | 156 | 7 |
| `FUNCTION_CALL_EXPECTED` | 29 | 29 | 23 | 6 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 159 | 158 | 152 | 6 |
| `VAL_REASSIGNMENT` | 231 | 231 | 225 | 6 |
| `INFIX_MODIFIER_REQUIRED` | 52 | 52 | 47 | 5 |
| `ITERATOR_MISSING` | 10 | 10 | 5 | 5 |
| `NO_TYPE_ARGUMENTS_ON_RHS` | 26 | 26 | 21 | 5 |
| `TYPE_MISMATCH` | 33 | 33 | 28 | 5 |
| `UNSAFE_OPERATOR_CALL` | 19 | 19 | 14 | 5 |
| `ABSTRACT_PROPERTY_WITH_SETTER` | 9 | 9 | 5 | 4 |
| `AMBIGUOUS_ANNOTATION_ARGUMENT` | 4 | 4 | 0 | 4 |
| `ANNOTATION_ON_SUPERCLASS_ERROR` | 4 | 4 | 0 | 4 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | 11 | 11 | 7 | 4 |
| `CANNOT_INFER_RECEIVER_PARAMETER_TYPE` | 5 | 5 | 1 | 4 |
| `CYCLIC_GENERIC_UPPER_BOUND` | 37 | 37 | 33 | 4 |
| `EXPOSED_PROPERTY_TYPE` | 17 | 17 | 13 | 4 |
| `INCOMPATIBLE_MODIFIERS` | 74 | 74 | 70 | 4 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 33 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 13 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 12 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 9 |
| `MEMBER_PROJECTED_OUT` | `ARGUMENT_TYPE_MISMATCH` | 8 |
| `UNRESOLVED_REFERENCE` | `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 8 |
| `INVISIBLE_REFERENCE` | `UNRESOLVED_REFERENCE` | 7 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 6 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 6 |
| `NONE_APPLICABLE` | `UNSAFE_CALL` | 6 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `UNRESOLVED_REFERENCE` | 6 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 5 |
| `INITIALIZER_TYPE_MISMATCH` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 5 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 5 |
| `UNRESOLVED_REFERENCE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | `UNRESOLVED_REFERENCE` | 4 |
| `ANNOTATION_ON_SUPERCLASS_ERROR` | `WRONG_ANNOTATION_TARGET_WITH_USE_SITE_TARGET` | 4 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | `SYNTAX` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `INVALID_TYPE_OF_ANNOTATION_MEMBER,RETURN_TYPE_MISMATCH` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NO_VALUE_FOR_PARAMETER` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `RETURN_TYPE_MISMATCH` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `INAPPLICABLE_CANDIDATE,UPPER_BOUND_VIOLATED` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `NONE_APPLICABLE` | 4 |
| `CYCLIC_GENERIC_UPPER_BOUND` | `BOUNDS_NOT_ALLOWED_IF_BOUNDED_BY_TYPE_PARAMETER` | 4 |
| `EXPOSED_PROPERTY_TYPE` | `INVISIBLE_REFERENCE` | 4 |
| `FUNCTION_CALL_EXPECTED` | `UNRESOLVED_REFERENCE` | 4 |
| `INAPPLICABLE_CANDIDATE` | `CANNOT_INFER_PARAMETER_TYPE` | 4 |
| `INCOMPATIBLE_MODIFIERS` | `WRONG_MODIFIER_TARGET` | 4 |
| `INFERENCE_ERROR` | `ERROR_IN_CONTRACT_DESCRIPTION` | 4 |
| `NONE_APPLICABLE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 4 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | `UNRESOLVED_REFERENCE` | 4 |
| `RETURN_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 4 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_PARAMETER_TYPE` | 4 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 4 |
| `UNRESOLVED_REFERENCE` | `NO_COMPANION_OBJECT` | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 4 |
| `UNSAFE_CALL` | `UNRESOLVED_REFERENCE` | 4 |
| `ABSTRACT_PROPERTY_WITH_GETTER` | `ABSTRACT_PROPERTY_WITH_INITIALIZER` | 3 |
| `ABSTRACT_PROPERTY_WITH_SETTER` | `ABSTRACT_PROPERTY_WITH_INITIALIZER,UNRESOLVED_REFERENCE` | 3 |
| *412 more* | | |

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 54 |
| `ARGUMENT_TYPE_MISMATCH` | 38 |
| `CANNOT_INFER_PARAMETER_TYPE` | 30 |
| `INITIALIZER_TYPE_MISMATCH` | 15 |
| `UNSAFE_CALL` | 9 |
| `SMARTCAST_IMPOSSIBLE` | 8 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 7 |
| `CONDITION_TYPE_MISMATCH` | 6 |
| `NOTHING_TO_OVERRIDE` | 6 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 6 |
| `NULL_FOR_NONNULL_TYPE` | 5 |
| `VAL_REASSIGNMENT` | 5 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 4 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| `CALLABLE_REFERENCE_LHS_NOT_A_CLASS` | 4 |
| `CAPTURED_VAL_INITIALIZATION` | 4 |
| `EXTENDING_AN_ANNOTATION_CLASS_ERROR` | 4 |
| `NO_ELSE_IN_WHEN` | 4 |
| `UNRESOLVED_IMPORT` | 4 |
| `USAGE_IS_NOT_INLINABLE` | 4 |
| `ASSIGNMENT_TYPE_MISMATCH` | 3 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 3 |
| `NONE_APPLICABLE` | 3 |
| `RETURN_TYPE_MISMATCH` | 3 |
| `RETURN_TYPE_MISMATCH_ON_OVERRIDE` | 3 |
| `SYNTAX` | 3 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 3 |
| `UNDERSCORE_USAGE_WITHOUT_BACKTICKS` | 3 |
| `there'_'B.Bn'` | 3 |
| `CONFLICTING_JVM_DECLARATIONS` | 2 |
| *40 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 3747 of the 3822 warnings the tests expect (98.0%) on their lines, and 24 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 129 warnings kc reports, 94 are on every line the tests expect them and nowhere else; the table lists the other 35.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `DEPRECATION` | 203 | 202 | 3 |
| `UNREACHABLE_CODE` | 158 | 157 | 0 |
| `USELESS_IS_CHECK` | 127 | 125 | 0 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 121 | 120 | 1 |
| `UNNECESSARY_SAFE_CALL` | 105 | 102 | 1 |
| `SENSELESS_COMPARISON` | 93 | 91 | 1 |
| `CAST_NEVER_SUCCEEDS` | 92 | 91 | 0 |
| `USELESS_CAST` | 92 | 90 | 1 |
| `UNCHECKED_CAST` | 88 | 87 | 1 |
| `OPT_IN_USAGE` | 83 | 80 | 0 |
| `FINAL_UPPER_BOUND` | 69 | 68 | 0 |
| `EXTENSION_SHADOWED_BY_MEMBER` | 67 | 65 | 0 |
| `PLATFORM_CLASS_MAPPED_TO_KOTLIN` | 62 | 60 | 0 |
| `TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 51 | 49 | 0 |
| `USELESS_ELVIS` | 46 | 45 | 0 |
| `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 42 | 36 | 0 |
| `NO_REFLECTION_IN_CLASS_PATH` | 36 | 36 | 1 |
| `UNUSED_VARIABLE` | 35 | 35 | 9 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 32 | 30 | 0 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS_WARNING` | 31 | 30 | 0 |
| `REDUNDANT_ELSE_IN_WHEN` | 30 | 28 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 23 | 22 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 22 | 20 | 0 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 15 | 8 | 0 |
| `ARRAY_EQUALITY_OPERATOR_CAN_BE_REPLACED_WITH_CONTENT_EQUALS` | 13 | 12 | 0 |
| `WRONG_INVOCATION_KIND` | 12 | 10 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_FUNCTION` | 11 | 11 | 3 |
| `SENSELESS_NULL_IN_WHEN` | 10 | 10 | 1 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `REDUNDANT_EXPLICIT_BACKING_FIELD` | 7 | 6 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_ANNOTATION` | 7 | 6 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 5 | 0 |
| `TYPE_ARGUMENTS_REDUNDANT_IN_SUPER_QUALIFIER` | 3 | 2 | 0 |
| `USELESS_JVM_EXPOSE_BOXED` | 3 | 2 | 0 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `WRONG_TYPE_FOR_JAVA_OVERRIDE` | 7 |
| `MISSING_DEPENDENCY_SUPERCLASS_WARNING` | 3 |
| `REDUNDANT_RETURN` | 2 |
| `CANNOT_CHANGE_ACCESS_PRIVILEGE_WARNING` | 1 |
| `CANNOT_INFER_VISIBILITY_WARNING` | 1 |
| `EXPANSIVE_INHERITANCE_IN_JAVA` | 1 |
| `FINITE_BOUNDS_VIOLATION_IN_JAVA` | 1 |
| `K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY` | 1 |
| `MUTABLE_PROPERTY_WITH_CAPTURED_TYPE` | 1 |

