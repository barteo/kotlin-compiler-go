# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.5.0 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/, foreignAnnotationsTests/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors before code generation (`FRONTEND`, `FIR2IR`, `LOWERINGS`) or goes on to the backend (`CODEGEN`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 11608 test files, 1598 are skipped and 10010 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 5226 | 52.2% |
| accepts valid | 4775 | 47.7% |
| accepts invalid | 4 | 0.0% |
| rejects valid | 5 | 0.0% |
| parse/unsupported | 0 | 0.0% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 5226 tests both reject, kc reports an error on the line of an expected one in 5202.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`CODEGEN`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 260 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, or have a `RUN_PIPELINE_TILL` the test infrastructure doesn't check (`LANGUAGE_FEATURE_TOGGLED`), and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 123 run to the backend and mark one. 5 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (1354), `DEBUG_INFO_CSR_MIGHT_BE_USED` (54), `DEBUG_INFO_CALL` (31), `DEBUG_INFO_CSR_MIGHT_BE_USED_INSTEAD_OF_IMPORT` (16), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 661 | `foreignAnnotationsTests/java8Tests/jspecify/warnMode/DnnOverridesFlexibleDisabled.kt`, `foreignAnnotationsTests/java8Tests/jspecify/warnMode/forkPointCausedByWarnAnnotationDisableConsiderForkPointsWhenCheckingContradictions.kt` |
| `LANGUAGE +MultiPlatformProjects (directory)` | 370 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `LANGUAGE +CollectionLiterals (directory)` | 231 | `tests/collectionLiterals/cfg/clArgumentInfluencesOverload.kt`, `tests/collectionLiterals/cfg/collectionLiteralsAndSmartcasts.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 102 | `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictA.kt`, `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictB.kt` |
| `LANGUAGE +StrictEquals (directory)` | 59 | `tests/strictEquals/enabled/aliasedEqualityBound.kt`, `tests/strictEquals/enabled/attributeThroughMultipleFiles.kt` |
| `API_VERSION` | 49 | `tests/deprecated/deprecatedSinceKotlin/error.kt`, `tests/deprecated/deprecatedSinceKotlin/hidden.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 33 | `tests/annotations/positionedValueArgumentForJava.kt`, `tests/callableReference/generic/innerConstructorsThroughInheritedCompanion.kt` |
| `JDK_KIND` | 27 | `tests/annotations/DeprecatedWithArguments.kt`, `tests/j+k/javaModuleImportDeclarations.kt` |
| `-Xjava-direct` | 16 | `tests/jvm/javaDirect/ambiguousInheritedInnerClassAcrossSourceAndKotlinSupertypes.kt`, `tests/jvm/javaDirect/inheritedInnerShadowsOuterDeclared.kt` |
| `IGNORE_FIR_DIAGNOSTICS` | 16 | `tests/jvm/contextParameters/kt59590WithContextParameters.kt`, `tests/jvm/duplicateJvmSignature/accidentalOverrides/overridesNothing.kt` |
| `LANGUAGE +RichErrors (directory)` | 15 | `tests/richErrors/diagnostics/classExtendsRichError.kt`, `tests/richErrors/diagnostics/errorClassSuperTypesAndTypeParameters.kt` |
| `other sources (.xml)` | 8 | `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull.kt`, `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull2.kt` |
| `DONT_TARGET_EXACT_BACKEND: JVM_IR` | 3 | `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInMemberScope_klib.kt`, `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInPackage_klib.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR, WASM` | 2 | `testsWithAnyBackend/inlineOverrideDefaultWarning.kt`, `testsWithAnyBackend/inlineOverrideDefaultWarningWithInlinedFunInKlib.kt` |
| `modules with dependsOn` | 2 | `tests/noLibraryProvidersDuplication.kt`, `tests/smartCasts/variables/propertyFromDependsOnModule.kt` |
| `@UnderMigration` | 1 | `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/customMigration.kt` |
| `IDE_MODE error` | 1 | `tests/resolve/implicitPropertyTypeThatMakesBehaviorOrderDependantIdeMode.kt` |
| `LANGUAGE_VERSION` | 1 | `tests/testsWithJava21/newListMethodsImmutable22.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR` | 1 | `testsWithAnyBackend/crossFileInlineCycle.kt` |

## Accepts invalid

Tests kotlinc rejects that kc compiles, by the errors their markup expects. A test counts for each; *Only error* counts the tests it is the only expected error of, which implementing it alone would fix.

| Expected error | Tests | Only error | Examples |
|:---|---:|---:|:---|
| `(no error marked)` | 1 | 1 | `tests/callResolution/eagerLambdaAnalysis/suspendAndSamWithAnonymFun.kt` |
| `CANNOT_INFER_PARAMETER_TYPE` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/propertyWithLambdaInExtensionReceiver.kt` |
| `NONE_APPLICABLE` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/propertyWithLambdaInExtensionReceiver.kt` |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/propertyWithLambdaInExtensionReceiver.kt` |
| `RETURN_TYPE_MISMATCH` | 1 | 1 | `tests/callResolution/eagerLambdaAnalysis/nestedLambda.kt` |
| `UNRESOLVED_REFERENCE` | 1 | 1 | `tests/contextSensitiveResolutionUsingExpectedType/callArgumentPosition/kt85842.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `type mismatch: inferred type is _ but _ was expected` | 4 | `tests/callResolution/eagerLambdaAnalysis/complexFixationOrderFeatureEnabled.kt`, `tests/callResolution/eagerLambdaAnalysis/complexFixationOrderNoReturnTypeInVariableFeatureEnabled.kt` |
| `unresolved reference: _` | 1 | `tests/callResolution/eagerLambdaAnalysis/kt7882.kt` |

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 26568 of 26618 expected errors (99.8%) on their lines. Of the 639 diagnostics expected, kc reports every one of 627 on its line; the table lists the other 12.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 3123 | 3111 | 12 |
| `ARGUMENT_TYPE_MISMATCH` | 1717 | 1708 | 9 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 289 | 282 | 7 |
| `CANNOT_INFER_PARAMETER_TYPE` | 759 | 755 | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 293 | 289 | 4 |
| `NONE_APPLICABLE` | 186 | 183 | 3 |
| `RETURN_TYPE_MISMATCH` | 461 | 458 | 3 |
| `UNRESOLVED_IMPORT` | 58 | 55 | 3 |
| `EXPECTED_PARAMETER_TYPE_MISMATCH` | 22 | 20 | 2 |
| `ARGUMENT_PASSED_TWICE` | 25 | 24 | 1 |
| `RETURN_NOT_ALLOWED` | 67 | 66 | 1 |
| `UNSAFE_CALL` | 908 | 907 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package or a member that only the real one has (`java.util.function`, `Method.parameters`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 8 | 16.0% | `CANNOT_INFER_PARAMETER_TYPE` 2, `NONE_APPLICABLE` 2, `OVERLOAD_RESOLUTION_AMBIGUITY` 2, `RETURN_TYPE_MISMATCH` 1, `UNRESOLVED_REFERENCE` 1 |
| environment | 6 | 12.0% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 3 |
| syntax-error | 4 | 8.0% | `UNRESOLVED_REFERENCE` 2, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 0 | 0.0% |  |
| nearby | 7 | 14.0% | `UNRESOLVED_REFERENCE` 3, `ARGUMENT_TYPE_MISMATCH` 2, `ARGUMENT_PASSED_TWICE` 1, `OVERLOAD_RESOLUTION_AMBIGUITY` 1 |
| missing-check | 25 | 50.0% | `ARGUMENT_TYPE_MISMATCH` 7, `OVERLOAD_RESOLUTION_AMBIGUITY` 4, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 4, `UNRESOLVED_REFERENCE` 3, `CANNOT_INFER_PARAMETER_TYPE` 2 |

### Errors by name

kc reports 25705 of the 26618 expected errors (96.6%) on their lines under kotlinc's names, and 863 (3.2% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 453 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 350 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 60 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 453 | `UNRESOLVED_REFERENCE` 85, `ARGUMENT_TYPE_MISMATCH` 47, `CANNOT_INFER_PARAMETER_TYPE` 39, `COMPONENT_FUNCTION_MISSING` 24, `TOO_MANY_ARGUMENTS` 13 |
| other name | 350 | `UNRESOLVED_REFERENCE` 38, `ARGUMENT_TYPE_MISMATCH` 26, `NONE_APPLICABLE` 24, `CANNOT_INFER_PARAMETER_TYPE` 15, `INAPPLICABLE_CANDIDATE` 13 |
| mixed | 60 | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 8, `CANNOT_INFER_PARAMETER_TYPE` 7, `UNRESOLVED_REFERENCE` 7, `INAPPLICABLE_CANDIDATE` 4, `ARGUMENT_TYPE_MISMATCH` 2 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 3123 | 3111 | 2981 | 130 |
| `ARGUMENT_TYPE_MISMATCH` | 1717 | 1708 | 1633 | 75 |
| `CANNOT_INFER_PARAMETER_TYPE` | 759 | 755 | 694 | 61 |
| `NONE_APPLICABLE` | 186 | 183 | 145 | 38 |
| `COMPONENT_FUNCTION_MISSING` | 88 | 88 | 56 | 32 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 293 | 289 | 263 | 26 |
| `INAPPLICABLE_CANDIDATE` | 152 | 152 | 129 | 23 |
| `TOO_MANY_ARGUMENTS` | 132 | 132 | 116 | 16 |
| `NO_VALUE_FOR_PARAMETER` | 195 | 195 | 180 | 15 |
| `RETURN_TYPE_MISMATCH` | 461 | 458 | 443 | 15 |
| `SMARTCAST_IMPOSSIBLE` | 187 | 187 | 176 | 11 |
| `ASSIGNMENT_TYPE_MISMATCH` | 119 | 119 | 110 | 9 |
| `INVISIBLE_REFERENCE` | 545 | 545 | 536 | 9 |
| `SYNTAX` | 1051 | 1051 | 1042 | 9 |
| `UNSUPPORTED_FEATURE` | 100 | 100 | 91 | 9 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 243 | 243 | 234 | 9 |
| `INITIALIZER_TYPE_MISMATCH` | 489 | 489 | 481 | 8 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 289 | 282 | 274 | 8 |
| `WRONG_MODIFIER_TARGET` | 419 | 419 | 411 | 8 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 206 | 206 | 199 | 7 |
| `NULL_FOR_NONNULL_TYPE` | 352 | 352 | 345 | 7 |
| `UNSAFE_CALL` | 908 | 907 | 900 | 7 |
| `WRONG_ANNOTATION_TARGET` | 419 | 419 | 412 | 7 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 106 | 106 | 100 | 6 |
| `TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR` | 67 | 67 | 61 | 6 |
| `TYPE_MISMATCH` | 34 | 34 | 28 | 6 |
| `UNSUPPORTED` | 226 | 226 | 220 | 6 |
| `VAL_REASSIGNMENT` | 241 | 241 | 235 | 6 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 201 | 201 | 196 | 5 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 8 | 8 | 3 | 5 |
| `COMPONENT_FUNCTION_AMBIGUITY` | 5 | 5 | 0 | 5 |
| `FUNCTION_CALL_EXPECTED` | 30 | 30 | 25 | 5 |
| `INFIX_MODIFIER_REQUIRED` | 52 | 52 | 47 | 5 |
| `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 53 | 53 | 48 | 5 |
| `NO_CONTEXT_ARGUMENT` | 155 | 155 | 150 | 5 |
| `NO_TYPE_ARGUMENTS_ON_RHS` | 27 | 27 | 22 | 5 |
| `UPPER_BOUND_VIOLATED` | 177 | 177 | 172 | 5 |
| `VARIABLE_EXPECTED` | 25 | 25 | 20 | 5 |
| `CANNOT_INFER_RECEIVER_PARAMETER_TYPE` | 8 | 8 | 4 | 4 |
| `COMPONENT_FUNCTION_RETURN_TYPE_MISMATCH` | 53 | 53 | 49 | 4 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 41 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 10 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 9 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 9 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 8 |
| `ARGUMENT_TYPE_MISMATCH` | `RETURN_TYPE_MISMATCH` | 8 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 8 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 8 |
| `COMPONENT_FUNCTION_MISSING` | `UNRESOLVED_REFERENCE` | 8 |
| `COMPONENT_FUNCTION_MISSING` | `VALUE_PARAMETER_WITHOUT_EXPLICIT_TYPE` | 8 |
| `UNRESOLVED_REFERENCE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 8 |
| `CANNOT_INFER_PARAMETER_TYPE` | `ARGUMENT_TYPE_MISMATCH` | 6 |
| `COMPONENT_FUNCTION_MISSING` | `CANNOT_INFER_PARAMETER_TYPE` | 6 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 5 |
| `NONE_APPLICABLE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 5 |
| `NONE_APPLICABLE` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 5 |
| `UNRESOLVED_REFERENCE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 5 |
| `UNRESOLVED_REFERENCE` | `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 5 |
| `UNRESOLVED_REFERENCE` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 5 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `UNRESOLVED_REFERENCE` | 5 |
| `ARGUMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NO_VALUE_FOR_PARAMETER` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `BUILDER_INFERENCE_STUB_RECEIVER` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `INAPPLICABLE_CANDIDATE,UPPER_BOUND_VIOLATED` | 4 |
| `COMPONENT_FUNCTION_MISSING` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 4 |
| `COMPONENT_FUNCTION_RETURN_TYPE_MISMATCH` | `SYNTAX` | 4 |
| `INAPPLICABLE_CANDIDATE` | `CANNOT_INFER_PARAMETER_TYPE` | 4 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | `UNRESOLVED_REFERENCE` | 4 |
| `RETURN_TYPE_MISMATCH` | `RETURN_NOT_ALLOWED` | 4 |
| `TOO_MANY_ARGUMENTS` | `SYNTAX` | 4 |
| `UNRESOLVED_REFERENCE` | `ASSIGNMENT_IN_EXPRESSION_CONTEXT` | 4 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_PARAMETER_TYPE` | 4 |
| `UNRESOLVED_REFERENCE` | `INITIALIZER_REQUIRED_FOR_DESTRUCTURING_DECLARATION` | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `CANNOT_INFER_PARAMETER_TYPE,UNRESOLVED_REFERENCE` | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `TYPE_ARGUMENTS_FOR_OUTER_CLASS_WHEN_NESTED_REFERENCED,WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 4 |
| `UNSAFE_CALL` | `UNRESOLVED_REFERENCE` | 4 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | `UNRESOLVED_REFERENCE` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `INNER_CLASS_CONSTRUCTOR_NO_RECEIVER` | 3 |
| *436 more* | | |

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 51 |
| `ARGUMENT_TYPE_MISMATCH` | 33 |
| `CANNOT_INFER_PARAMETER_TYPE` | 28 |
| `INITIALIZER_TYPE_MISMATCH` | 11 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 9 |
| `UNDERSCORE_USAGE_WITHOUT_BACKTICKS` | 9 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 9 |
| `CONFLICTING_OVERLOADS` | 5 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 4 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| `CONFLICTING_JVM_DECLARATIONS` | 4 |
| `EXTENDING_AN_ANNOTATION_CLASS_ERROR` | 4 |
| `SYNTAX` | 4 |
| `UNRESOLVED_IMPORT` | 4 |
| `USAGE_IS_NOT_INLINABLE` | 4 |
| `ASSIGNMENT_TYPE_MISMATCH` | 3 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 3 |
| `INAPPLICABLE_CANDIDATE` | 3 |
| `NO_CONTEXT_ARGUMENT` | 3 |
| `NO_ELSE_IN_WHEN` | 3 |
| `RETURN_TYPE_MISMATCH` | 3 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 3 |
| `UNSAFE_CALL` | 3 |
| `VAL_REASSIGNMENT` | 3 |
| `there'_'B.Bn'` | 3 |
| `CANNOT_CHECK_FOR_ERASED` | 2 |
| `INNER_CLASS_CONSTRUCTOR_NO_RECEIVER` | 2 |
| `INVISIBLE_REFERENCE` | 2 |
| `MULTIPLE_VARARG_PARAMETERS` | 2 |
| `NON_LOCAL_SUSPENSION_POINT` | 2 |
| *44 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 5331 of the 5382 warnings the tests expect (99.1%) on their lines, and 39 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 164 warnings kc reports, 134 are on every line the tests expect them and nowhere else; the table lists the other 30.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `RETURN_VALUE_NOT_USED` | 414 | 414 | 3 |
| `DEPRECATION` | 209 | 208 | 2 |
| `TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 186 | 176 | 6 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 167 | 162 | 0 |
| `UNREACHABLE_CODE` | 162 | 161 | 0 |
| `UNNECESSARY_SAFE_CALL` | 128 | 125 | 0 |
| `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 114 | 110 | 0 |
| `UNCHECKED_CAST` | 101 | 100 | 0 |
| `USELESS_CAST` | 92 | 91 | 0 |
| `FINAL_UPPER_BOUND` | 77 | 75 | 0 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 70 | 69 | 2 |
| `USELESS_ELVIS` | 65 | 64 | 0 |
| `REDUNDANT_PROJECTION` | 62 | 62 | 2 |
| `UNUSED_VARIABLE` | 57 | 57 | 10 |
| `REDUNDANT_ELSE_IN_WHEN` | 38 | 38 | 1 |
| `NO_REFLECTION_IN_CLASS_PATH` | 37 | 36 | 1 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 32 | 28 | 3 |
| `WRONG_TYPE_FOR_JAVA_OVERRIDE` | 27 | 26 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 25 | 25 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 23 | 22 | 0 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `EQUALITY_NOT_APPLICABLE_WARNING` | 16 | 15 | 0 |
| `CAN_BE_VAL` | 13 | 11 | 4 |
| `WRONG_INVOCATION_KIND` | 12 | 11 | 0 |
| `CLASS_LITERAL_LHS_NOT_A_CLASS_WARNING` | 10 | 9 | 0 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 6 | 0 |
| `RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 6 | 2 | 0 |
| `NEWER_VERSION_IN_SINCE_KOTLIN` | 3 | 3 | 3 |
| `OVERLOADS_WITHOUT_DEFAULT_ARGUMENTS` | 3 | 2 | 0 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `WRAPPED_LHS_IN_ASSIGNMENT_WARNING` | 1 |

