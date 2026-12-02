# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.5.0-RC2 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/, foreignAnnotationsTests/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors in the frontend (`FRONTEND`, `FIR2IR`) or goes on to the backend (`BACKEND`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 11558 test files, 2290 are skipped and 9268 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 4805 | 51.8% |
| accepts valid | 4350 | 46.9% |
| accepts invalid | 23 | 0.2% |
| rejects valid | 52 | 0.6% |
| parse/unsupported | 38 | 0.4% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 4805 tests both reject, kc reports an error on the line of an expected one in 4766.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`BACKEND`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 232 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 0 run to the backend and mark one. 5 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (866), `DEBUG_INFO_CSR_MIGHT_BE_USED` (54), `DEBUG_INFO_CALL` (28), `DEBUG_INFO_CSR_MIGHT_BE_USED_INSTEAD_OF_IMPORT` (16), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 1388 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/AnnotatedBoundsOfWildcard.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/Captured.kt` |
| `modules with dependsOn` | 355 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 137 | `tests/annotatedPackageQualifiers.kt`, `tests/annotationUsedAsAnnotationArgument.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 112 | `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictA.kt`, `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictB.kt` |
| `strict equality` | 59 | `tests/strictEquals/enabled/aliasedEqualityBound.kt`, `tests/strictEquals/enabled/attributeThroughMultipleFiles.kt` |
| `JSPECIFY_STATE: warn` | 56 | `foreignAnnotationsTests/java8Tests/jspecify/WhenWarn.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/nullUnmarkedOverrides.kt` |
| `API_VERSION` | 52 | `tests/deprecated/deprecatedSinceKotlin/error.kt`, `tests/deprecated/deprecatedSinceKotlin/hidden.kt` |
| `JDK_KIND` | 35 | `tests/annotations/DeprecatedWithArguments.kt`, `tests/collectionLiterals/javaInterop/visibilities.kt` |
| `JSR305_GLOBAL_REPORT: strict` | 25 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/kt48261.kt`, `foreignAnnotationsTests/java8Tests/jspecifyOld/strictMode/kt48261.kt` |
| `NULLABILITY_ANNOTATIONS` | 23 | `foreignAnnotationsTests/java8Tests/chromium/errors.kt`, `foreignAnnotationsTests/java8Tests/chromium/ignore.kt` |
| `IGNORE_FIR_DIAGNOSTICS` | 18 | `tests/jvm/contextParameters/kt59590WithContextParameters.kt`, `tests/jvm/duplicateJvmSignature/accidentalOverrides/overridesNothing.kt` |
| `other sources (.xml)` | 8 | `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull.kt`, `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull2.kt` |
| `JSR305_GLOBAL_REPORT: ignore` | 5 | `foreignAnnotationsTests/tests/jsr305/ignore/parametersAreNonnullByDefault.kt`, `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/customMigration.kt` |
| `multiplatform` | 4 | `tests/multiplatform/errorProneAtomicArrayArgumentsInKMP.kt`, `tests/multiplatform/errorProneAtomicReferenceArgumentsInKMP.kt` |
| `DONT_TARGET_EXACT_BACKEND: JVM_IR` | 3 | `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInMemberScope_klib.kt`, `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInPackage_klib.kt` |
| `JSR305_MIGRATION_REPORT` | 3 | `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/globalWarningMigrationIgnore.kt`, `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/migrationError.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR, WASM` | 2 | `testsWithAnyBackend/inlineOverrideDefaultWarning.kt`, `testsWithAnyBackend/inlineOverrideDefaultWarningWithInlinedFunInKlib.kt` |
| `@UnderMigration` | 1 | `foreignAnnotationsTests/tests/typeQualifierDefault/defaultAndNicknameMigrationPolicy.kt` |
| `IDE_MODE error` | 1 | `tests/resolve/implicitPropertyTypeThatMakesBehaviorOrderDependantIdeMode.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR` | 1 | `testsWithAnyBackend/crossFileInlineCycle.kt` |
| `io.vertx.codegen.annotations not in the checkout` | 1 | `foreignAnnotationsTests/tests/vertx/default.kt` |
| `jakarta.annotation not in the checkout` | 1 | `foreignAnnotationsTests/tests/jakarta/default.kt` |

## Accepts invalid

Tests kotlinc rejects that kc compiles, by the errors their markup expects. A test counts for each; *Only error* counts the tests it is the only expected error of, which implementing it alone would fix.

| Expected error | Tests | Only error | Examples |
|:---|---:|---:|:---|
| `(no error marked)` | 8 | 8 | `tests/j+k/missingTypeOfParameterInFakeOverride_1.kt`, `tests/jvm/javaDirect/inheritedNestedClassThroughKotlinSupertype.kt` |
| `UNRESOLVED_REFERENCE` | 5 | 2 | `tests/annotations/compilerRequiredArguments/argumentOfSinceKotlinIsNotLiteral.kt`, `tests/annotations/sameNameAsCompilerRequiredButWithTypeArguments.kt` |
| `ARGUMENT_TYPE_MISMATCH` | 2 | 1 | `tests/regressions/kt334.kt`, `tests/testsWithJava17/sealedClasses/sealedJavaInterfaceSam.kt` |
| `MISSING_DEPENDENCY_SUPERCLASS` | 2 | 2 | `tests/inlineClasses/missingDependencyInSupertype.kt`, `tests/multimodule/SuperclassErrorFormatting.kt` |
| `CANNOT_INFER_PARAMETER_TYPE` | 1 | 0 | `tests/collectionLiterals/multipleOverloads/extensionVsDispatch.kt` |
| `COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR` | 1 | 0 | `tests/annotations/compilerRequiredArguments/argumentOfSinceKotlinIsNotLiteral.kt` |
| `CONFLICTING_JVM_DECLARATIONS` | 1 | 1 | `tests/jvm/duplicateJvmSignature/specialNames/versionOverloadsConstructor.kt` |
| `DEPRECATION_ERROR` | 1 | 1 | `tests/annotations/compilerRequiredAliased.kt` |
| `INAPPLICABLE_CANDIDATE` | 1 | 0 | `tests/annotations/sameNameAsCompilerRequiredButWithTypeArguments.kt` |
| `INAPPLICABLE_OPERATOR_MODIFIER` | 1 | 1 | `testsWithStdLib/versionOverloads/operatorSet.kt` |
| `INTERFACE_AS_FUNCTION` | 1 | 0 | `tests/testsWithJava17/sealedClasses/sealedJavaInterfaceSam.kt` |
| `JVM_EXPOSE_BOXED_CANNOT_EXPOSE_SEALED_CONSTRUCTOR` | 1 | 1 | `tests/inlineClasses/jvmExposeBoxed/sealedConstructor.kt` |
| `MISSING_DEPENDENCY_CLASS` | 1 | 0 | `tests/j+k/differentFilename.kt` |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 1 | 0 | `tests/collectionLiterals/multipleOverloads/extensionVsDispatch.kt` |
| `VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR` | 1 | 1 | `tests/inlineClasses/recursiveTypeParameters.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `'_' modifier is inapplicable on this function: illegal function name` | 13 | `tests/collectionLiterals/cfg/withAugmentedAssignment.kt`, `tests/collectionLiterals/cfg/withLambda.kt` |
| `unresolved reference: _` | 12 | `tests/collectionLiterals/cfg/contractFromInsideCollectionLiteral.kt`, `tests/collectionLiterals/withPcla/withVariableSemiFixation.kt` |
| `type mismatch: inferred type is _ but _ was expected` | 10 | `tests/collectionLiterals/cfg/withOuterCall.kt`, `tests/collectionLiterals/cfg/withSyntheticCall.kt` |
| `cannot infer type for type parameter '_'. Specify it explicitly.` | 6 | `tests/collectionLiterals/stdlibTypes/capturedCollection.kt`, `tests/collectionLiterals/stdlibTypes/kt85842.kt` |
| `'_' expression must be exhaustive, add necessary '_' branch` | 3 | `tests/contextSensitiveResolutionUsingExpectedType/otherExpectedTypePositions/basicExampleWithEnumAndWhens.kt`, `tests/contextSensitiveResolutionUsingExpectedType/typePosition/either.kt` |
| `unresolved or unsupported type: _` | 2 | `tests/contextSensitiveResolutionUsingExpectedType/nestedInheritors/negatedIs.kt`, `tests/contextSensitiveResolutionUsingExpectedType/typePosition/eitherInDifferentPositions.kt` |
| `'_' is deprecated with level ERROR` | 1 | `tests/annotations/compilerRequiredArguments/enumEntryAliasedToAnotherEntry.kt` |
| `conflicting declarations: _` | 1 | `tests/crvDisabled/underscore.kt` |
| `const '_' initializer should be a constant value` | 1 | `tests/constantEvaluator/constant/falsePositiveDivisionByZero.kt` |
| `none of the n candidates for '_' take (_)` | 1 | `tests/collectionLiterals/multipleOverloads/lambdaForNonFunctional.kt` |
| `type inference failed. The value of the type parameter '_' must be mentioned in input types (argument types, receiver type, or expected type). Try to specify it explicitly.` | 1 | `tests/collectionLiterals/stdlibTypes/contains.kt` |
| `unresolved reference: EXT_COLOR_TOP, which needs a receiver of type _` | 1 | `tests/contextSensitiveResolutionUsingExpectedType/falseNegativeWithExtraReceiver.kt` |

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 23854 of 24135 expected errors (98.8%) on their lines. Of the 613 diagnostics expected, kc reports every one of 563 on its line; the table lists the other 50.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2830 | 2758 | 72 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 242 | 216 | 26 |
| `ARGUMENT_TYPE_MISMATCH` | 1791 | 1775 | 16 |
| `CONTEXT_SENSITIVE_RESOLUTION_AMBIGUITY` | 29 | 13 | 16 |
| `CANNOT_INFER_PARAMETER_TYPE` | 966 | 951 | 15 |
| `CONFLICTING_JVM_DECLARATIONS` | 998 | 986 | 12 |
| `INCONSISTENT_PARAMETER_TYPES_IN_OF_OVERLOADS` | 26 | 14 | 12 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 220 | 213 | 7 |
| `DEPRECATION_ERROR` | 69 | 62 | 7 |
| `UNRESOLVED_COLLECTION_LITERAL` | 220 | 213 | 7 |
| `VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR` | 6 | 0 | 6 |
| `MISSING_DEPENDENCY_SUPERCLASS` | 13 | 8 | 5 |
| `WRONG_ANNOTATION_TARGET` | 407 | 402 | 5 |
| `FORBIDDEN_VARARG_PARAMETER_TYPE` | 13 | 9 | 4 |
| `MISSING_DEPENDENCY_IN_INFERRED_TYPE_ANNOTATION_ERROR` | 7 | 3 | 4 |
| `RETURN_TYPE_MISMATCH` | 428 | 424 | 4 |
| `ACCIDENTAL_OVERRIDE` | 56 | 53 | 3 |
| `INAPPLICABLE_CANDIDATE` | 135 | 132 | 3 |
| `INITIALIZER_TYPE_MISMATCH` | 438 | 435 | 3 |
| `INVISIBLE_REFERENCE` | 534 | 531 | 3 |
| `NOT_FUNCTION_AS_OPERATOR` | 34 | 31 | 3 |
| `NULL_FOR_NONNULL_TYPE` | 296 | 293 | 3 |
| `REPEATED_ANNOTATION` | 72 | 69 | 3 |
| `SMARTCAST_IMPOSSIBLE` | 205 | 202 | 3 |
| `TAILREC_ON_VIRTUAL_MEMBER_ERROR` | 18 | 15 | 3 |
| `UNRESOLVED_IMPORT` | 57 | 54 | 3 |
| `AMBIGUOUS_COLLECTION_LITERAL` | 35 | 33 | 2 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 161 | 159 | 2 |
| `CONTRACT_NOT_ALLOWED` | 21 | 19 | 2 |
| `JVM_EXPOSE_BOXED_CANNOT_EXPOSE_SEALED_CONSTRUCTOR` | 2 | 0 | 2 |
| `MISSING_DEPENDENCY_CLASS` | 80 | 78 | 2 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | 139 | 137 | 2 |
| `NO_ELSE_IN_WHEN` | 232 | 230 | 2 |
| `UNINITIALIZED_ENUM_COMPANION` | 71 | 69 | 2 |
| `UNSAFE_OPERATOR_CALL` | 25 | 23 | 2 |
| `ARGUMENT_PASSED_TWICE` | 16 | 15 | 1 |
| `ASSIGNMENT_TYPE_MISMATCH` | 117 | 116 | 1 |
| `CANNOT_CHECK_FOR_ERASED` | 30 | 29 | 1 |
| `COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR` | 1 | 0 | 1 |
| `CONDITION_TYPE_MISMATCH` | 34 | 33 | 1 |
| `INAPPLICABLE_OPERATOR_MODIFIER` | 160 | 159 | 1 |
| `INTERFACE_AS_FUNCTION` | 18 | 17 | 1 |
| `ITERATOR_MISSING` | 11 | 10 | 1 |
| `NAMED_PARAMETER_NOT_FOUND` | 30 | 29 | 1 |
| `NO_VALUE_FOR_PARAMETER` | 179 | 178 | 1 |
| `PARENTHESIZED_PACKAGE_QUALIFIER_ERROR` | 1 | 0 | 1 |
| `RECURSIVE_TYPEALIAS_EXPANSION` | 16 | 15 | 1 |
| `RETURN_NOT_ALLOWED` | 66 | 65 | 1 |
| `UNSAFE_CALL` | 599 | 598 | 1 |
| `UNSUPPORTED` | 164 | 163 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package that only the real one has (`java.util.function`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 33 | 11.7% | `UNRESOLVED_REFERENCE` 8, `VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR` 6, `DEPRECATION_ERROR` 3, `ARGUMENT_TYPE_MISMATCH` 2, `CONFLICTING_JVM_DECLARATIONS` 2 |
| environment | 6 | 2.1% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 3 |
| syntax-error | 4 | 1.4% | `UNRESOLVED_REFERENCE` 2, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 0 | 0.0% |  |
| nearby | 76 | 27.0% | `UNRESOLVED_REFERENCE` 16, `CONFLICTING_JVM_DECLARATIONS` 10, `CONTEXT_SENSITIVE_RESOLUTION_AMBIGUITY` 7, `INCONSISTENT_PARAMETER_TYPES_IN_OF_OVERLOADS` 6, `ARGUMENT_TYPE_MISMATCH` 5 |
| missing-check | 162 | 57.7% | `UNRESOLVED_REFERENCE` 43, `OVERLOAD_RESOLUTION_AMBIGUITY` 25, `CANNOT_INFER_PARAMETER_TYPE` 11, `ARGUMENT_TYPE_MISMATCH` 9, `CONTEXT_SENSITIVE_RESOLUTION_AMBIGUITY` 9 |

### Errors by name

kc reports 22060 of the 24135 expected errors (91.4%) on their lines under kotlinc's names, and 1794 (7.5% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 467 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 1156 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 171 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 467 | `UNRESOLVED_REFERENCE` 79, `ARGUMENT_TYPE_MISMATCH` 51, `CANNOT_INFER_PARAMETER_TYPE` 35, `AMBIGUOUS_ANNOTATION_ARGUMENT` 22, `CONTEXT_SENSITIVE_RESOLUTION_AMBIGUITY` 13 |
| other name | 1156 | `ARGUMENT_TYPE_MISMATCH` 170, `UNRESOLVED_COLLECTION_LITERAL` 163, `UNRESOLVED_REFERENCE` 64, `PLACEHOLDER_PROJECTION_IN_TYPEREF` 49, `OVERLOAD_RESOLUTION_AMBIGUITY` 47 |
| mixed | 171 | `UNRESOLVED_COLLECTION_LITERAL` 48, `CANNOT_INFER_PARAMETER_TYPE` 14, `LEADING_WHITESPACE_REQUIRED` 13, `UNRESOLVED_REFERENCE` 12, `NULL_FOR_NONNULL_TYPE` 10 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `ARGUMENT_TYPE_MISMATCH` | 1791 | 1775 | 1550 | 225 |
| `UNRESOLVED_COLLECTION_LITERAL` | 220 | 213 | 0 | 213 |
| `UNRESOLVED_REFERENCE` | 2830 | 2758 | 2603 | 155 |
| `CANNOT_INFER_PARAMETER_TYPE` | 966 | 951 | 874 | 77 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 242 | 216 | 165 | 51 |
| `PLACEHOLDER_PROJECTION_IN_TYPEREF` | 50 | 50 | 0 | 50 |
| `LEADING_WHITESPACE_REQUIRED` | 47 | 47 | 0 | 47 |
| `NONE_APPLICABLE` | 179 | 179 | 139 | 40 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | 139 | 137 | 97 | 40 |
| `NULL_FOR_NONNULL_TYPE` | 296 | 293 | 253 | 40 |
| `AMBIGUOUS_COLLECTION_LITERAL` | 35 | 33 | 0 | 33 |
| `RETURN_TYPE_MISMATCH` | 428 | 424 | 396 | 28 |
| `TRAILING_WHITESPACE_REQUIRED` | 28 | 28 | 0 | 28 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | 33 | 33 | 8 | 25 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 259 | 259 | 234 | 25 |
| `AMBIGUOUS_ANNOTATION_ARGUMENT` | 23 | 23 | 0 | 23 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 220 | 213 | 190 | 23 |
| `INAPPLICABLE_CANDIDATE` | 135 | 132 | 110 | 22 |
| `RETURN_TYPE_MISMATCH_OF_OPERATOR_OF` | 18 | 18 | 0 | 18 |
| `NO_VALUE_FOR_PARAMETER` | 179 | 178 | 161 | 17 |
| `INITIALIZER_TYPE_MISMATCH` | 438 | 435 | 419 | 16 |
| `INVISIBLE_REFERENCE` | 534 | 531 | 516 | 15 |
| `SMARTCAST_IMPOSSIBLE` | 205 | 202 | 187 | 15 |
| `INCONSISTENT_PARAMETER_TYPES_IN_OF_OVERLOADS` | 26 | 14 | 0 | 14 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 90 | 90 | 76 | 14 |
| `CONTEXT_SENSITIVE_RESOLUTION_AMBIGUITY` | 29 | 13 | 0 | 13 |
| `INCONSISTENT_RETURN_TYPES_IN_OF_OVERLOADS` | 13 | 13 | 0 | 13 |
| `NO_VARARG_OVERLOAD_OF_OPERATOR_OF` | 13 | 13 | 0 | 13 |
| `ASSIGNMENT_TYPE_MISMATCH` | 117 | 116 | 105 | 11 |
| `TOO_MANY_ARGUMENTS` | 119 | 119 | 108 | 11 |
| `MEMBER_PROJECTED_OUT` | 50 | 50 | 41 | 9 |
| `NOT_FUNCTION_AS_OPERATOR` | 34 | 31 | 22 | 9 |
| `SYNTAX` | 911 | 911 | 902 | 9 |
| `VAL_REASSIGNMENT` | 234 | 234 | 225 | 9 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 8 | 8 | 0 | 8 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 97 | 97 | 89 | 8 |
| `INCONSISTENT_TYPE_PARAMETERS_IN_OF_OVERLOADS` | 8 | 8 | 0 | 8 |
| `UNSAFE_CALL` | 599 | 598 | 590 | 8 |
| `UNSUPPORTED` | 164 | 163 | 155 | 8 |
| `WRONG_MODIFIER_TARGET` | 379 | 379 | 371 | 8 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_COLLECTION_LITERAL` | `ARGUMENT_TYPE_MISMATCH,CANNOT_INFER_PARAMETER_TYPE` | 79 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 65 |
| `UNRESOLVED_COLLECTION_LITERAL` | `ARGUMENT_TYPE_MISMATCH` | 60 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | `NONE_APPLICABLE` | 37 |
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 36 |
| `LEADING_WHITESPACE_REQUIRED` | `UNSUPPORTED` | 33 |
| `PLACEHOLDER_PROJECTION_IN_TYPEREF` | `UNRESOLVED_REFERENCE` | 33 |
| `ARGUMENT_TYPE_MISMATCH` | `INITIALIZER_TYPE_MISMATCH` | 32 |
| `ARGUMENT_TYPE_MISMATCH` | `RETURN_TYPE_MISMATCH` | 30 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | `SYNTAX` | 25 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 24 |
| `TRAILING_WHITESPACE_REQUIRED` | `UNSUPPORTED` | 22 |
| `ARGUMENT_TYPE_MISMATCH` | `ASSIGNMENT_TYPE_MISMATCH` | 19 |
| `AMBIGUOUS_ANNOTATION_ARGUMENT` | `ARGUMENT_TYPE_MISMATCH` | 18 |
| `CANNOT_INFER_PARAMETER_TYPE` | `NONE_APPLICABLE` | 18 |
| `RETURN_TYPE_MISMATCH_OF_OPERATOR_OF` | `INAPPLICABLE_OPERATOR_MODIFIER` | 18 |
| `PLACEHOLDER_PROJECTION_IN_TYPEREF` | `UNDERSCORE_USAGE_WITHOUT_BACKTICKS,UNRESOLVED_REFERENCE` | 17 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 15 |
| `AMBIGUOUS_COLLECTION_LITERAL` | `ARGUMENT_TYPE_MISMATCH,CANNOT_INFER_PARAMETER_TYPE` | 13 |
| `NO_VARARG_OVERLOAD_OF_OPERATOR_OF` | `INAPPLICABLE_OPERATOR_MODIFIER` | 13 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_PARAMETER_TYPE` | 13 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 12 |
| `RETURN_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 12 |
| `UNRESOLVED_COLLECTION_LITERAL` | `ARGUMENT_TYPE_MISMATCH,UNSUPPORTED` | 12 |
| `UNRESOLVED_COLLECTION_LITERAL` | `INITIALIZER_TYPE_MISMATCH` | 12 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 10 |
| `CONTEXT_SENSITIVE_RESOLUTION_AMBIGUITY` | `IMPOSSIBLE_IS_CHECK_ERROR` | 10 |
| `INCONSISTENT_PARAMETER_TYPES_IN_OF_OVERLOADS` | `INAPPLICABLE_OPERATOR_MODIFIER` | 10 |
| `INCONSISTENT_RETURN_TYPES_IN_OF_OVERLOADS` | `INAPPLICABLE_OPERATOR_MODIFIER` | 10 |
| `UNRESOLVED_REFERENCE` | `INITIALIZER_TYPE_MISMATCH` | 10 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 9 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 9 |
| `LEADING_WHITESPACE_REQUIRED` | `UNRESOLVED_REFERENCE,UNSUPPORTED` | 9 |
| `UNRESOLVED_COLLECTION_LITERAL` | `CANNOT_INFER_PARAMETER_TYPE` | 9 |
| `AMBIGUOUS_COLLECTION_LITERAL` | `CANNOT_INFER_PARAMETER_TYPE` | 8 |
| `INCONSISTENT_TYPE_PARAMETERS_IN_OF_OVERLOADS` | `INAPPLICABLE_OPERATOR_MODIFIER` | 8 |
| `INITIALIZER_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 8 |
| `MEMBER_PROJECTED_OUT` | `ARGUMENT_TYPE_MISMATCH` | 8 |
| `NULL_FOR_NONNULL_TYPE` | `ARGUMENT_TYPE_MISMATCH` | 8 |
| `NULL_FOR_NONNULL_TYPE` | `INAPPLICABLE_CANDIDATE,UPPER_BOUND_VIOLATED` | 8 |
| *551 more* | | |

Names kc gives its errors that kotlinc doesn't declare as errors (a plugin's, or a mistake): `INVALID_VERSIONING_ON_NONFINAL_FUNCTION` (6).

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 560 |
| `CANNOT_INFER_PARAMETER_TYPE` | 389 |
| `ARGUMENT_TYPE_MISMATCH` | 312 |
| `INITIALIZER_TYPE_MISMATCH` | 172 |
| `INAPPLICABLE_OPERATOR_MODIFIER` | 155 |
| `REDECLARATION` | 92 |
| `NONE_APPLICABLE` | 52 |
| `ASSIGNMENT_TYPE_MISMATCH` | 36 |
| `RETURN_TYPE_MISMATCH` | 36 |
| `NO_ELSE_IN_WHEN` | 21 |
| `INVISIBLE_REFERENCE` | 19 |
| `TYPE_PARAMETER_AS_REIFIED` | 15 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 15 |
| `SMARTCAST_IMPOSSIBLE` | 14 |
| `ASSIGN_OPERATOR_AMBIGUITY` | 13 |
| `UNSUPPORTED` | 13 |
| `CONFLICTING_JVM_DECLARATIONS` | 12 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 12 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 10 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 9 |
| `UNSAFE_CALL` | 9 |
| `CONDITION_TYPE_MISMATCH` | 6 |
| `DEPRECATION_ERROR` | 6 |
| `INCOMPATIBLE_MODIFIERS` | 6 |
| `NO_COMPANION_OBJECT` | 5 |
| `NULL_FOR_NONNULL_TYPE` | 5 |
| `TYPE_PARAMETER_AS_REIFIED_ARRAY_ERROR` | 5 |
| `VAL_REASSIGNMENT` | 5 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 4 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| *61 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

| Feature | Tests | Only blocker | Examples |
|:---|---:|---:|:---|
| `parse error: expected identifier, found '_'` | 21 | 15 | `tests/destructuring/destructuringVariableNamedValue.kt`, `tests/destructuring/localVariableTargetOnDestructuringAfter.kt` |
| `parse error: expected expression, found '_'` | 13 | 8 | `tests/collectionLiterals/cfg/nonCLArgumentInfluencesOverloadForCL.kt`, `tests/destructuring/destructuringVariableNamedValue.kt` |
| `name-based destructuring` | 6 | 6 | `tests/destructuring/nameBasedDestructuringContextErrorFullFrom.kt`, `tests/destructuring/nameBasedDestructuringFullFormErrors.kt` |
| `positional destructuring` | 2 | 2 | `tests/destructuring/positionalDestructuringFullFormErrors.kt`, `tests/destructuring/positionalDestructuringShortFormErrors.kt` |
| `checker: non-reified type parameters with recursive bounds are not supported yet: _` | 1 | 1 | `tests/jvm/typeOf/nonReifiedTypeParameterWithRecursiveBoundEnabled.kt` |
| `parse error: expected newline or '_', found '_'` | 1 | 0 | `tests/destructuring/positionalDestructuringShortForm.kt` |

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

| Step | Feature | Tests unblocked | Total |
|---:|:---|---:|---:|
| 1 | `parse error: expected identifier, found '_'` | 15 | 15 |
| 2 | `parse error: expected expression, found '_'` | 13 | 28 |
| 3 | `name-based destructuring` | 6 | 34 |
| 4 | `positional destructuring` | 2 | 36 |
| 5 | `checker: non-reified type parameters with recursive bounds are not supported yet: _` | 1 | 37 |
| 6 | `parse error: expected newline or '_', found '_'` | 1 | 38 |

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 4169 of the 4372 warnings the tests expect (95.4%) on their lines, and 65 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 126 warnings kc reports, 79 are on every line the tests expect them and nowhere else; the table lists the other 47.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `RETURN_VALUE_NOT_USED` | 408 | 408 | 3 |
| `DEPRECATION` | 205 | 203 | 3 |
| `UNREACHABLE_CODE` | 162 | 161 | 2 |
| `UNUSED_EXPRESSION` | 152 | 151 | 0 |
| `USELESS_IS_CHECK` | 131 | 128 | 0 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 130 | 120 | 0 |
| `UNNECESSARY_SAFE_CALL` | 108 | 106 | 0 |
| `ERROR_SUPPRESSION` | 104 | 103 | 0 |
| `CAST_NEVER_SUCCEEDS` | 103 | 99 | 4 |
| `SENSELESS_COMPARISON` | 93 | 91 | 0 |
| `UNCHECKED_CAST` | 93 | 91 | 0 |
| `USELESS_CAST` | 92 | 90 | 0 |
| `OPT_IN_USAGE` | 83 | 80 | 0 |
| `FINAL_UPPER_BOUND` | 71 | 68 | 0 |
| `USELESS_ELVIS` | 69 | 52 | 0 |
| `EXTENSION_SHADOWED_BY_MEMBER` | 68 | 66 | 0 |
| `PLATFORM_CLASS_MAPPED_TO_KOTLIN` | 64 | 62 | 0 |
| `IMPOSSIBLE_IS_CHECK_WARNING` | 61 | 58 | 0 |
| `TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 60 | 49 | 0 |
| `NO_TAIL_CALLS_FOUND` | 52 | 48 | 2 |
| `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 49 | 36 | 0 |
| `NO_REFLECTION_IN_CLASS_PATH` | 36 | 36 | 1 |
| `REDUNDANT_ELSE_IN_WHEN` | 35 | 29 | 0 |
| `UNUSED_VARIABLE` | 35 | 35 | 10 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 32 | 30 | 0 |
| `NON_TAIL_RECURSIVE_CALL` | 27 | 23 | 0 |
| `INLINE_CLASS_DEPRECATED` | 26 | 26 | 4 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 23 | 22 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 23 | 20 | 0 |
| `INFERRED_INVISIBLE_RETURN_TYPE_WARNING` | 20 | 20 | 2 |
| `DIVISION_BY_ZERO` | 18 | 10 | 15 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 16 | 9 | 1 |
| `ARRAY_EQUALITY_OPERATOR_CAN_BE_REPLACED_WITH_CONTENT_EQUALS` | 13 | 12 | 9 |
| `ILLEGAL_TYPE_ARGUMENT_FOR_VARARG_PARAMETER_WARNING` | 13 | 10 | 0 |
| `TAIL_RECURSION_IN_TRY_IS_NOT_SUPPORTED` | 12 | 12 | 1 |
| `WRONG_INVOCATION_KIND` | 12 | 10 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_POSSIBLE_EMPTY_INTERSECTION` | 10 | 10 | 2 |
| `WRONG_TYPE_FOR_JAVA_OVERRIDE` | 9 | 7 | 0 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `REDUNDANT_EXPLICIT_BACKING_FIELD` | 7 | 6 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_ANNOTATION` | 7 | 6 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 5 | 0 |
| `NEWER_VERSION_IN_SINCE_KOTLIN` | 3 | 2 | 0 |
| `REDUNDANT_RETURN` | 3 | 2 | 0 |
| `TYPE_ARGUMENTS_REDUNDANT_IN_SUPER_QUALIFIER` | 3 | 2 | 0 |
| `MISSING_DEPENDENCY_SUPERCLASS_WARNING` | 0 | 0 | 4 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR` | 24 |
| `RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED` | 12 |
| `WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA` | 11 |
| `JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER` | 5 |
| `SMARTCAST_TO_TYPE_VARIABLE` | 3 |
| `MISSING_DEPENDENCY_CLASS_IN_PARAMETER_WITH_DEFAULT_VALUE` | 2 |
| `NULLABILITY_MISMATCH_BASED_ON_EXPLICIT_TYPE_ARGUMENTS_FOR_JAVA` | 2 |
| `CANNOT_CHANGE_ACCESS_PRIVILEGE_WARNING` | 1 |
| `CANNOT_INFER_VISIBILITY_WARNING` | 1 |
| `DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING` | 1 |
| `EXPANSIVE_INHERITANCE_IN_JAVA` | 1 |
| `FINITE_BOUNDS_VIOLATION_IN_JAVA` | 1 |
| `K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY` | 1 |
| `MUTABLE_PROPERTY_WITH_CAPTURED_TYPE` | 1 |
| `WRAPPED_LHS_IN_ASSIGNMENT_WARNING` | 1 |

