# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.4.21 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors in the frontend (`FRONTEND`, `FIR2IR`) or goes on to the backend (`BACKEND`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 10827 test files, 2214 are skipped and 8613 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 4453 | 51.7% |
| accepts valid | 4150 | 48.2% |
| accepts invalid | 10 | 0.1% |
| rejects valid | 0 | 0.0% |
| parse/unsupported | 0 | 0.0% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 4453 tests both reject, kc reports an error on the line of an expected one in 4431.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`BACKEND`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 222 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 115 run to the backend and mark one. 5 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (746), `DEBUG_INFO_CSR_MIGHT_BE_USED` (44), `DEBUG_INFO_CALL` (28), `DEBUG_INFO_CSR_MIGHT_BE_USED_INSTEAD_OF_IMPORT` (16), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 1517 | `tests/BacktickNames.kt`, `tests/BacktickNamesOld.kt` |
| `modules with dependsOn` | 358 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 93 | `tests/annotatedPackageQualifiers.kt`, `tests/annotationUsedAsAnnotationArgument.kt` |
| `return value checker (crv/, crvFull/)` | 83 | `tests/crv/assignments.kt`, `tests/crv/basicJInterop.kt` |
| `API_VERSION` | 53 | `tests/deprecated/deprecatedSinceKotlin/error.kt`, `tests/deprecated/deprecatedSinceKotlin/hidden.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 47 | `tests/annotations/requireKotlin.kt`, `tests/crvDisabled/oldMustUse.kt` |
| `JDK_KIND` | 27 | `tests/errorProneAtomicArrayPrimitivesAllJavaMethods.kt`, `tests/identityComparisonOnJavaValueBasedClassesWarning.kt` |
| `IGNORE_FIR_DIAGNOSTICS` | 18 | `tests/jvm/contextParameters/kt59590WithContextParameters.kt`, `tests/jvm/duplicateJvmSignature/accidentalOverrides/overridesNothing.kt` |
| `header mode` | 9 | `tests/headerMode/anonymousObjects.kt`, `tests/headerMode/classDeclaration.kt` |
| `multiplatform` | 3 | `tests/multiplatform/errorProneAtomicArrayArgumentsInKMP.kt`, `tests/multiplatform/errorProneAtomicReferenceArgumentsInKMP.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR, WASM` | 2 | `testsWithAnyBackend/inlineOverrideDefaultWarning.kt`, `testsWithAnyBackend/inlineOverrideDefaultWarningWithInlinedFunInKlib.kt` |
| `strict equality` | 2 | `tests/strictEquals/enabled/simple.kt`, `tests/strictEquals/enabled/wrongElementsAnnotated.kt` |
| `IDE_MODE error` | 1 | `tests/resolve/implicitPropertyTypeThatMakesBehaviorOrderDependantIdeMode.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR` | 1 | `testsWithAnyBackend/crossFileInlineCycle.kt` |

## Accepts invalid

Tests kotlinc rejects that kc compiles, by the errors their markup expects. A test counts for each; *Only error* counts the tests it is the only expected error of, which implementing it alone would fix.

| Expected error | Tests | Only error | Examples |
|:---|---:|---:|:---|
| `(no error marked)` | 3 | 3 | `tests/j+k/missingTypeOfParameterInFakeOverride_1.kt`, `tests/nullableTypes/nullAssertOnTypeWithNullableUpperBound.kt` |
| `UNRESOLVED_REFERENCE` | 3 | 2 | `tests/j+k/differentFilename.kt`, `tests/jvm/classpath/classFromJdkInLibrary.kt` |
| `OTHER_ERROR_WITH_REASON` | 2 | 2 | `testsWithStdLib/typealias/upperBoundViolated.kt`, `testsWithStdLib/typealias/upperBoundViolated2.kt` |
| `ARGUMENT_TYPE_MISMATCH` | 1 | 1 | `tests/regressions/kt334.kt` |
| `DATA_CLASS_INVISIBLE_COPY_USAGE_ERROR` | 1 | 1 | `tests/jvm/dataClassNonPublicConstructor/dataClassInternalConstructorUsageWillBecomeInaccessible.kt` |
| `MISSING_DEPENDENCY_CLASS` | 1 | 0 | `tests/j+k/differentFilename.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 21973 of 22025 expected errors (99.8%) on their lines. Of the 599 diagnostics expected, kc reports every one of 576 on its line; the table lists the other 23.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2553 | 2537 | 16 |
| `ARGUMENT_TYPE_MISMATCH` | 1491 | 1484 | 7 |
| `RETURN_TYPE_MISMATCH` | 418 | 415 | 3 |
| `UNRESOLVED_IMPORT` | 57 | 54 | 3 |
| `INITIALIZER_TYPE_MISMATCH` | 428 | 426 | 2 |
| `INVISIBLE_REFERENCE` | 525 | 523 | 2 |
| `MISSING_DEPENDENCY_CLASS` | 75 | 73 | 2 |
| `OTHER_ERROR_WITH_REASON` | 2 | 0 | 2 |
| `ARGUMENT_PASSED_TWICE` | 16 | 15 | 1 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 113 | 1 |
| `CANNOT_CHECK_FOR_ERASED` | 27 | 26 | 1 |
| `CANNOT_INFER_PARAMETER_TYPE` | 635 | 634 | 1 |
| `DATA_CLASS_INVISIBLE_COPY_USAGE_ERROR` | 1 | 0 | 1 |
| `NOTHING_TO_OVERRIDE` | 93 | 92 | 1 |
| `NO_ELSE_IN_WHEN` | 217 | 216 | 1 |
| `NO_VALUE_FOR_PARAMETER` | 175 | 174 | 1 |
| `NULL_FOR_NONNULL_TYPE` | 155 | 154 | 1 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 159 | 158 | 1 |
| `REPEATED_ANNOTATION` | 69 | 68 | 1 |
| `RETURN_NOT_ALLOWED` | 63 | 62 | 1 |
| `TYPEALIAS_EXPANSION_CAPTURES_OUTER_TYPE_PARAMETERS` | 6 | 5 | 1 |
| `UNSAFE_CALL` | 525 | 524 | 1 |
| `UNSUPPORTED` | 233 | 232 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package that only the real one has (`java.util.function`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 11 | 21.2% | `UNRESOLVED_REFERENCE` 5, `MISSING_DEPENDENCY_CLASS` 2, `OTHER_ERROR_WITH_REASON` 2, `ARGUMENT_TYPE_MISMATCH` 1, `DATA_CLASS_INVISIBLE_COPY_USAGE_ERROR` 1 |
| environment | 5 | 9.6% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 2 |
| syntax-error | 4 | 7.7% | `UNRESOLVED_REFERENCE` 2, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 0 | 0.0% |  |
| nearby | 16 | 30.8% | `UNRESOLVED_REFERENCE` 4, `INVISIBLE_REFERENCE` 2, `ARGUMENT_PASSED_TWICE` 1, `ARGUMENT_TYPE_MISMATCH` 1, `ASSIGNMENT_TYPE_MISMATCH` 1 |
| missing-check | 16 | 30.8% | `ARGUMENT_TYPE_MISMATCH` 5, `UNRESOLVED_REFERENCE` 3, `RETURN_TYPE_MISMATCH` 2, `CANNOT_INFER_PARAMETER_TYPE` 1, `INITIALIZER_TYPE_MISMATCH` 1 |

### Errors by name

kc reports 20997 of the 22025 expected errors (95.3%) on their lines under kotlinc's names, and 976 (4.4% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 460 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 443 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 73 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 460 | `UNRESOLVED_REFERENCE` 73, `ARGUMENT_TYPE_MISMATCH` 46, `CANNOT_INFER_PARAMETER_TYPE` 30, `RETURN_TYPE_MISMATCH` 11, `INITIALIZER_TYPE_MISMATCH` 9 |
| other name | 443 | `UNRESOLVED_REFERENCE` 36, `NONE_APPLICABLE` 34, `ARGUMENT_TYPE_MISMATCH` 29, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 14, `INVISIBLE_REFERENCE` 11 |
| mixed | 73 | `CANNOT_INFER_PARAMETER_TYPE` 7, `INACCESSIBLE_OUTER_CLASS_RECEIVER` 7, `INAPPLICABLE_CANDIDATE` 4, `NONE_APPLICABLE` 4, `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` 4 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2553 | 2537 | 2424 | 113 |
| `ARGUMENT_TYPE_MISMATCH` | 1491 | 1484 | 1407 | 77 |
| `CANNOT_INFER_PARAMETER_TYPE` | 635 | 634 | 587 | 47 |
| `NONE_APPLICABLE` | 150 | 150 | 103 | 47 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 251 | 251 | 227 | 24 |
| `INAPPLICABLE_CANDIDATE` | 127 | 127 | 107 | 20 |
| `RETURN_TYPE_MISMATCH` | 418 | 415 | 397 | 18 |
| `INVISIBLE_REFERENCE` | 525 | 523 | 508 | 15 |
| `NO_VALUE_FOR_PARAMETER` | 175 | 174 | 159 | 15 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 163 | 163 | 148 | 15 |
| `INITIALIZER_TYPE_MISMATCH` | 428 | 426 | 413 | 13 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 87 | 87 | 74 | 13 |
| `NULL_FOR_NONNULL_TYPE` | 155 | 154 | 142 | 12 |
| `TOO_MANY_ARGUMENTS` | 118 | 118 | 106 | 12 |
| `SMARTCAST_IMPOSSIBLE` | 183 | 183 | 172 | 11 |
| `EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS` | 37 | 37 | 27 | 10 |
| `INSTANCE_ACCESS_BEFORE_SUPER_CALL` | 116 | 116 | 106 | 10 |
| `MEMBER_PROJECTED_OUT` | 50 | 50 | 40 | 10 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 91 | 91 | 82 | 9 |
| `CONSTRUCTOR_OR_SUPERTYPE_ON_TYPEALIAS_WITH_TYPE_PROJECTION_ERROR` | 17 | 17 | 8 | 9 |
| `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 13 | 13 | 4 | 9 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | 96 | 96 | 87 | 9 |
| `SYNTAX` | 886 | 886 | 877 | 9 |
| `WRONG_ANNOTATION_TARGET` | 403 | 403 | 394 | 9 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 224 | 224 | 216 | 8 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 113 | 105 | 8 |
| `INACCESSIBLE_OUTER_CLASS_RECEIVER` | 40 | 40 | 32 | 8 |
| `UNSUPPORTED` | 233 | 232 | 224 | 8 |
| `WRONG_MODIFIER_TARGET` | 375 | 375 | 367 | 8 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 7 | 7 | 0 | 7 |
| `CONFLICTING_INHERITED_MEMBERS` | 15 | 15 | 8 | 7 |
| `CYCLIC_GENERIC_UPPER_BOUND` | 37 | 37 | 30 | 7 |
| `UNSAFE_CALL` | 525 | 524 | 517 | 7 |
| `FUNCTION_CALL_EXPECTED` | 29 | 29 | 23 | 6 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 159 | 158 | 152 | 6 |
| `UPPER_BOUND_VIOLATED` | 125 | 125 | 119 | 6 |
| `VAL_REASSIGNMENT` | 231 | 231 | 225 | 6 |
| `ANNOTATION_PARAMETER_DEFAULT_VALUE_MUST_BE_CONSTANT` | 39 | 39 | 34 | 5 |
| `CONFLICTING_OVERLOADS` | 734 | 734 | 729 | 5 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 251 | 251 | 246 | 5 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 33 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 13 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 12 |
| `ARGUMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 9 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 9 |
| `MEMBER_PROJECTED_OUT` | `ARGUMENT_TYPE_MISMATCH` | 9 |
| `UNRESOLVED_REFERENCE` | `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 8 |
| `INVISIBLE_REFERENCE` | `UNRESOLVED_REFERENCE` | 7 |
| `NONE_APPLICABLE` | `ARGUMENT_TYPE_MISMATCH,UNRESOLVED_REFERENCE` | 7 |
| `UNRESOLVED_REFERENCE` | `INVISIBLE_REFERENCE` | 7 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 6 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 6 |
| `INACCESSIBLE_OUTER_CLASS_RECEIVER` | `ANNOTATION_ARGUMENT_MUST_BE_CONST,INSTANCE_ACCESS_BEFORE_SUPER_CALL,NESTED_CLASS_NOT_ALLOWED,NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION,UNRESOLVED_REFERENCE` | 6 |
| `NONE_APPLICABLE` | `UNSAFE_CALL` | 6 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 6 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `UNRESOLVED_REFERENCE` | 6 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 5 |
| `CONFLICTING_OVERLOADS` | `INCORRECT_TYPE_PARAMETER_OF_PROPERTY` | 5 |
| `INITIALIZER_TYPE_MISMATCH` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 5 |
| `NULL_FOR_NONNULL_TYPE` | `RETURN_TYPE_MISMATCH` | 5 |
| `TYPEALIAS_EXPANSION_CAPTURES_OUTER_TYPE_PARAMETERS` | `OUTER_CLASS_ARGUMENTS_REQUIRED` | 5 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 5 |
| `UNINITIALIZED_VARIABLE` | `INSTANCE_ACCESS_BEFORE_SUPER_CALL` | 5 |
| `UNRESOLVED_REFERENCE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `WRONG_ANNOTATION_TARGET` | `LOCAL_VARIABLE_WITH_TYPE_PARAMETERS` | 5 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | `TYPE_ARGUMENTS_FOR_OUTER_CLASS_WHEN_NESTED_REFERENCED` | 5 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | `UNRESOLVED_REFERENCE` | 5 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | `UNRESOLVED_REFERENCE` | 4 |
| `ANNOTATION_ON_SUPERCLASS_ERROR` | `WRONG_ANNOTATION_TARGET_WITH_USE_SITE_TARGET` | 4 |
| `ANNOTATION_PARAMETER_DEFAULT_VALUE_MUST_BE_CONSTANT` | `INITIALIZER_TYPE_MISMATCH` | 4 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | `SYNTAX` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `INVALID_TYPE_OF_ANNOTATION_MEMBER,RETURN_TYPE_MISMATCH` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NO_VALUE_FOR_PARAMETER` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `RETURN_TYPE_MISMATCH` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `INAPPLICABLE_CANDIDATE,UPPER_BOUND_VIOLATED` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `NONE_APPLICABLE` | 4 |
| `CANNOT_INFER_VISIBILITY` | `MANY_IMPL_MEMBER_NOT_IMPLEMENTED` | 4 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | `VARIABLE_EXPECTED` | 4 |
| `CYCLIC_GENERIC_UPPER_BOUND` | `BOUNDS_NOT_ALLOWED_IF_BOUNDED_BY_TYPE_PARAMETER` | 4 |
| `EXPOSED_PROPERTY_TYPE` | `INVISIBLE_REFERENCE` | 4 |
| *465 more* | | |

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 54 |
| `ARGUMENT_TYPE_MISMATCH` | 35 |
| `CANNOT_INFER_PARAMETER_TYPE` | 28 |
| `INITIALIZER_TYPE_MISMATCH` | 15 |
| `UNSAFE_CALL` | 9 |
| `SMARTCAST_IMPOSSIBLE` | 8 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 7 |
| `CONDITION_TYPE_MISMATCH` | 6 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 6 |
| `VAL_REASSIGNMENT` | 5 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 4 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| `CALLABLE_REFERENCE_LHS_NOT_A_CLASS` | 4 |
| `CAPTURED_VAL_INITIALIZATION` | 4 |
| `EXTENDING_AN_ANNOTATION_CLASS_ERROR` | 4 |
| `NONE_APPLICABLE` | 4 |
| `NOTHING_TO_OVERRIDE` | 4 |
| `NO_ELSE_IN_WHEN` | 4 |
| `UNRESOLVED_IMPORT` | 4 |
| `USAGE_IS_NOT_INLINABLE` | 4 |
| `ASSIGNMENT_TYPE_MISMATCH` | 3 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 3 |
| `RETURN_TYPE_MISMATCH` | 3 |
| `SYNTAX` | 3 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 3 |
| `UNDERSCORE_USAGE_WITHOUT_BACKTICKS` | 3 |
| `there'_'B.Bn'` | 3 |
| `CONFLICTING_JVM_DECLARATIONS` | 2 |
| `CONFLICTING_OVERLOADS` | 2 |
| `INCOMPATIBLE_TYPES` | 2 |
| *39 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 3609 of the 3667 warnings the tests expect (98.4%) on their lines, and 24 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 127 warnings kc reports, 94 are on every line the tests expect them and nowhere else; the table lists the other 33.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `DEPRECATION` | 203 | 202 | 3 |
| `UNREACHABLE_CODE` | 158 | 157 | 0 |
| `USELESS_IS_CHECK` | 127 | 125 | 0 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 95 | 94 | 1 |
| `CAST_NEVER_SUCCEEDS` | 92 | 91 | 0 |
| `SENSELESS_COMPARISON` | 91 | 89 | 1 |
| `USELESS_CAST` | 91 | 89 | 1 |
| `UNNECESSARY_SAFE_CALL` | 90 | 89 | 1 |
| `UNCHECKED_CAST` | 88 | 87 | 1 |
| `OPT_IN_USAGE` | 83 | 80 | 0 |
| `FINAL_UPPER_BOUND` | 69 | 68 | 0 |
| `EXTENSION_SHADOWED_BY_MEMBER` | 67 | 65 | 0 |
| `PLATFORM_CLASS_MAPPED_TO_KOTLIN` | 62 | 60 | 0 |
| `USELESS_ELVIS` | 44 | 43 | 0 |
| `NO_REFLECTION_IN_CLASS_PATH` | 36 | 36 | 1 |
| `UNUSED_VARIABLE` | 35 | 35 | 9 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 32 | 30 | 0 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS_WARNING` | 31 | 30 | 0 |
| `REDUNDANT_ELSE_IN_WHEN` | 26 | 24 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 23 | 22 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 22 | 20 | 0 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 15 | 8 | 0 |
| `ARRAY_EQUALITY_OPERATOR_CAN_BE_REPLACED_WITH_CONTENT_EQUALS` | 13 | 12 | 0 |
| `WRONG_INVOCATION_KIND` | 12 | 10 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_FUNCTION` | 11 | 11 | 3 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `SENSELESS_NULL_IN_WHEN` | 8 | 8 | 1 |
| `REDUNDANT_EXPLICIT_BACKING_FIELD` | 7 | 6 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_ANNOTATION` | 7 | 6 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 5 | 0 |
| `TYPE_ARGUMENTS_REDUNDANT_IN_SUPER_QUALIFIER` | 3 | 2 | 0 |
| `USELESS_JVM_EXPOSE_BOXED` | 3 | 2 | 0 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `MISSING_DEPENDENCY_SUPERCLASS_WARNING` | 3 |
| `REDUNDANT_RETURN` | 2 |
| `CANNOT_CHANGE_ACCESS_PRIVILEGE_WARNING` | 1 |
| `CANNOT_INFER_VISIBILITY_WARNING` | 1 |
| `EXPANSIVE_INHERITANCE_IN_JAVA` | 1 |
| `FINITE_BOUNDS_VIOLATION_IN_JAVA` | 1 |
| `K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY` | 1 |
| `MUTABLE_PROPERTY_WITH_CAPTURED_TYPE` | 1 |

