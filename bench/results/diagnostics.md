# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.5.0-RC2 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/, foreignAnnotationsTests/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors before code generation (`FRONTEND`, `FIR2IR`, `LOWERINGS`) or goes on to the backend (`CODEGEN`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 11608 test files, 1254 are skipped and 10354 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 5490 | 53.0% |
| accepts valid | 4829 | 46.6% |
| accepts invalid | 16 | 0.2% |
| rejects valid | 18 | 0.2% |
| parse/unsupported | 1 | 0.0% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 5490 tests both reject, kc reports an error on the line of an expected one in 5457.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`CODEGEN`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 268 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, or have a `RUN_PIPELINE_TILL` the test infrastructure doesn't check (`LANGUAGE_FEATURE_TOGGLED`), and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 130 run to the backend and mark one. 5 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (1358), `DEBUG_INFO_CSR_MIGHT_BE_USED` (54), `DEBUG_INFO_CALL` (31), `DEBUG_INFO_CSR_MIGHT_BE_USED_INSTEAD_OF_IMPORT` (16), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 552 | `foreignAnnotationsTests/java8Tests/jspecify/warnMode/DnnOverridesFlexibleDisabled.kt`, `foreignAnnotationsTests/java8Tests/jspecify/warnMode/forkPointCausedByWarnAnnotationDisableConsiderForkPointsWhenCheckingContradictions.kt` |
| `LANGUAGE +MultiPlatformProjects (directory)` | 370 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 102 | `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictA.kt`, `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictB.kt` |
| `LANGUAGE +StrictEquals (directory)` | 59 | `tests/strictEquals/enabled/aliasedEqualityBound.kt`, `tests/strictEquals/enabled/attributeThroughMultipleFiles.kt` |
| `API_VERSION` | 50 | `tests/collectionLiterals/experimentalMarkerWasExperimental.kt`, `tests/deprecated/deprecatedSinceKotlin/error.kt` |
| `JDK_KIND` | 29 | `tests/annotations/DeprecatedWithArguments.kt`, `tests/collectionLiterals/javaInterop/visibilities.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 25 | `tests/annotations/positionedValueArgumentForJava.kt`, `tests/callableReference/generic/innerConstructorsThroughInheritedCompanion.kt` |
| `-Xjava-direct` | 16 | `tests/jvm/javaDirect/ambiguousInheritedInnerClassAcrossSourceAndKotlinSupertypes.kt`, `tests/jvm/javaDirect/inheritedInnerShadowsOuterDeclared.kt` |
| `IGNORE_FIR_DIAGNOSTICS` | 16 | `tests/jvm/contextParameters/kt59590WithContextParameters.kt`, `tests/jvm/duplicateJvmSignature/accidentalOverrides/overridesNothing.kt` |
| `LANGUAGE +RichErrors (directory)` | 15 | `tests/richErrors/diagnostics/classExtendsRichError.kt`, `tests/richErrors/diagnostics/errorClassSuperTypesAndTypeParameters.kt` |
| `other sources (.xml)` | 8 | `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull.kt`, `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull2.kt` |
| `DONT_TARGET_EXACT_BACKEND: JVM_IR` | 3 | `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInMemberScope_klib.kt`, `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInPackage_klib.kt` |
| `LANGUAGE_VERSION` | 2 | `tests/companionBlocks/binaryPoisoningBefore2_5.kt`, `tests/testsWithJava21/newListMethodsImmutable22.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR, WASM` | 2 | `testsWithAnyBackend/inlineOverrideDefaultWarning.kt`, `testsWithAnyBackend/inlineOverrideDefaultWarningWithInlinedFunInKlib.kt` |
| `modules with dependsOn` | 2 | `tests/noLibraryProvidersDuplication.kt`, `tests/smartCasts/variables/propertyFromDependsOnModule.kt` |
| `@UnderMigration` | 1 | `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/customMigration.kt` |
| `IDE_MODE error` | 1 | `tests/resolve/implicitPropertyTypeThatMakesBehaviorOrderDependantIdeMode.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR` | 1 | `testsWithAnyBackend/crossFileInlineCycle.kt` |

## Accepts invalid

Tests kotlinc rejects that kc compiles, by the errors their markup expects. A test counts for each; *Only error* counts the tests it is the only expected error of, which implementing it alone would fix.

| Expected error | Tests | Only error | Examples |
|:---|---:|---:|:---|
| `ARGUMENT_TYPE_MISMATCH` | 5 | 4 | `tests/collectionLiterals/collectionLiteralsWithCsrInAnnotations.disabled.kt`, `tests/collectionLiterals/emptyArrayAsSpreadInAnnotation.disabled.kt` |
| `(no error marked)` | 3 | 3 | `tests/callResolution/eagerLambdaAnalysis/suspendAndSamWithAnonymFun.kt`, `tests/contextSensitiveResolutionUsingExpectedType/callArgumentPosition/shadowedByUnrelatedExtensionCompanionBlocksStarImport.kt` |
| `AMBIGUOUS_COLLECTION_LITERAL` | 2 | 1 | `tests/collectionLiterals/stdlibTypes/trickyCases/directAndIndirectLowerBound.kt`, `tests/collectionLiterals/stdlibTypes/trickyCases/twoLowerBounds.kt` |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 2 | 2 | `tests/collectionLiterals/collectionLiteralsDisabled/breakingChangeWithNestedAnnotations.disabled.kt`, `tests/collectionLiterals/collectionLiteralsDisabled/breakingChangeWithNestedAnnotations.kt` |
| `CANNOT_INFER_PARAMETER_TYPE` | 2 | 0 | `tests/callResolution/eagerLambdaAnalysis/propertyWithLambdaInExtensionReceiver.kt`, `tests/collectionLiterals/stdlibTypes/trickyCases/twoLowerBounds.kt` |
| `UNRESOLVED_REFERENCE` | 2 | 1 | `tests/collectionLiterals/collectionLiteralsWithCsrInAnnotations.disabled.kt`, `tests/contextSensitiveResolutionUsingExpectedType/callArgumentPosition/kt85842.kt` |
| `DEPRECATION_ERROR` | 1 | 1 | `tests/collectionLiterals/deprecatedCompanionObject.kt` |
| `NONE_APPLICABLE` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/propertyWithLambdaInExtensionReceiver.kt` |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/propertyWithLambdaInExtensionReceiver.kt` |
| `RETURN_TYPE_MISMATCH` | 1 | 1 | `tests/callResolution/eagerLambdaAnalysis/nestedLambda.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `unresolved reference: _` | 6 | `tests/annotations/suppressInAnnotation.kt`, `tests/callResolution/eagerLambdaAnalysis/kt7882.kt` |
| `type mismatch: inferred type is _ but _ was expected` | 4 | `tests/callResolution/eagerLambdaAnalysis/complexFixationOrderFeatureEnabled.kt`, `tests/callResolution/eagerLambdaAnalysis/complexFixationOrderNoReturnTypeInVariableFeatureEnabled.kt` |
| `cannot infer type for type parameter '_'. Specify it explicitly.` | 3 | `tests/collectionLiterals/stdlibTypes/flatMap.disabled.kt`, `tests/collectionLiterals/stdlibTypes/kt85842.kt` |
| `'_' is deprecated with level HIDDEN` | 1 | `tests/deprecated/kt82456/deprecatedHidden.kt` |
| `argument type mismatch: actual type is _ but _ was expected` | 1 | `tests/collectionLiterals/kt82964.kt` |
| `collection literal cannot be resolved: no operator '_' in '_', and '_' is not its subtype` | 1 | `tests/collectionLiterals/stdlibTypes/trickyCases/flexibleCollection.kt` |
| `type inference failed. The value of the type parameter '_' must be mentioned in input types (argument types, receiver type, or expected type). Try to specify it explicitly.` | 1 | `tests/collectionLiterals/stdlibTypes/contains.kt` |
| `variable expected` | 1 | `tests/operatorsOverloading/operatorAliasedWithTheSameName.kt` |

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 28808 of 29067 expected errors (99.1%) on their lines. Of the 668 diagnostics expected, kc reports every one of 633 on its line; the table lists the other 35.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 382 | 329 | 53 |
| `CANNOT_INFER_PARAMETER_TYPE` | 1103 | 1069 | 34 |
| `UNRESOLVED_REFERENCE` | 3352 | 3322 | 30 |
| `ARGUMENT_TYPE_MISMATCH` | 2029 | 2002 | 27 |
| `AMBIGUOUS_COLLECTION_LITERAL` | 37 | 23 | 14 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 252 | 244 | 8 |
| `INAPPLICABLE_JVM_FIELD` | 42 | 34 | 8 |
| `NOT_A_MULTIPLATFORM_COMPILATION` | 28 | 20 | 8 |
| `ACCIDENTAL_OVERRIDE` | 66 | 59 | 7 |
| `DEPRECATION_ERROR` | 101 | 94 | 7 |
| `UNSUPPORTED_FEATURE` | 214 | 207 | 7 |
| `SMARTCAST_IMPOSSIBLE` | 209 | 203 | 6 |
| `UNRESOLVED_COLLECTION_LITERAL` | 238 | 232 | 6 |
| `COMPANION_BLOCK_MEMBER_EXTENSION` | 13 | 9 | 4 |
| `WRONG_MODIFIER_TARGET` | 493 | 489 | 4 |
| `NONE_APPLICABLE` | 207 | 204 | 3 |
| `OPT_IN_USAGE_ERROR` | 128 | 125 | 3 |
| `RETURN_TYPE_MISMATCH` | 471 | 468 | 3 |
| `UNINITIALIZED_VARIABLE` | 216 | 213 | 3 |
| `UNRESOLVED_IMPORT` | 58 | 55 | 3 |
| `CONFLICTING_JVM_DECLARATIONS` | 1024 | 1022 | 2 |
| `CONTEXT_PARAMETERS_WITH_BACKING_FIELD` | 5 | 3 | 2 |
| `INCONSISTENT_RETURN_TYPES_IN_OF_OVERLOADS` | 14 | 12 | 2 |
| `NON_ABSTRACT_FUNCTION_WITH_NO_BODY` | 10 | 8 | 2 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | 167 | 165 | 2 |
| `UNINITIALIZED_ENUM_COMPANION` | 75 | 73 | 2 |
| `ARGUMENT_PASSED_TWICE` | 25 | 24 | 1 |
| `CONDITION_TYPE_MISMATCH` | 35 | 34 | 1 |
| `INCONSISTENT_VISIBILITY_IN_OF_OVERLOADS` | 8 | 7 | 1 |
| `INVISIBLE_REFERENCE` | 550 | 549 | 1 |
| `OPERATOR_MODIFIER_REQUIRED` | 36 | 35 | 1 |
| `OPT_IN_OVERRIDE_ERROR` | 5 | 4 | 1 |
| `RETURN_NOT_ALLOWED` | 70 | 69 | 1 |
| `TOO_MANY_ARGUMENTS` | 133 | 132 | 1 |
| `UNSAFE_CALL` | 910 | 909 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package or a member that only the real one has (`java.util.function`, `Method.parameters`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 55 | 21.2% | `ARGUMENT_TYPE_MISMATCH` 20, `UNRESOLVED_REFERENCE` 12, `AMBIGUOUS_COLLECTION_LITERAL` 6, `CANNOT_INFER_PARAMETER_TYPE` 5, `DEPRECATION_ERROR` 4 |
| environment | 6 | 2.3% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 3 |
| syntax-error | 5 | 1.9% | `UNRESOLVED_REFERENCE` 3, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 18 | 6.9% | `UNSUPPORTED_FEATURE` 7, `UNRESOLVED_REFERENCE` 6, `OPT_IN_USAGE_ERROR` 3, `OPT_IN_OVERRIDE_ERROR` 1, `TOO_MANY_ARGUMENTS` 1 |
| nearby | 25 | 9.7% | `CANNOT_INFER_PARAMETER_TYPE` 6, `COMPANION_BLOCK_MEMBER_EXTENSION` 4, `UNRESOLVED_REFERENCE` 3, `ACCIDENTAL_OVERRIDE` 2, `AMBIGUOUS_COLLECTION_LITERAL` 2 |
| missing-check | 150 | 57.9% | `OVERLOAD_RESOLUTION_AMBIGUITY` 50, `CANNOT_INFER_PARAMETER_TYPE` 23, `INAPPLICABLE_JVM_FIELD` 8, `NOT_A_MULTIPLATFORM_COMPILATION` 8, `AMBIGUOUS_COLLECTION_LITERAL` 6 |

### Errors by name

kc reports 27532 of the 29067 expected errors (94.7%) on their lines under kotlinc's names, and 1276 (4.4% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 505 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 630 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 141 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 505 | `UNRESOLVED_REFERENCE` 94, `ARGUMENT_TYPE_MISMATCH` 58, `CANNOT_INFER_PARAMETER_TYPE` 48, `NONE_APPLICABLE` 20, `TOO_MANY_ARGUMENTS` 13 |
| other name | 630 | `ARGUMENT_TYPE_MISMATCH` 101, `UNRESOLVED_COLLECTION_LITERAL` 40, `UNRESOLVED_REFERENCE` 37, `CANNOT_INFER_PARAMETER_TYPE` 30, `OVERLOAD_RESOLUTION_AMBIGUITY` 29 |
| mixed | 141 | `UNRESOLVED_COLLECTION_LITERAL` 51, `ARGUMENT_TYPE_MISMATCH` 9, `INAPPLICABLE_CANDIDATE` 9, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 9, `CANNOT_INFER_PARAMETER_TYPE` 8 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `ARGUMENT_TYPE_MISMATCH` | 2029 | 2002 | 1834 | 168 |
| `UNRESOLVED_REFERENCE` | 3352 | 3322 | 3184 | 138 |
| `UNRESOLVED_COLLECTION_LITERAL` | 238 | 232 | 139 | 93 |
| `CANNOT_INFER_PARAMETER_TYPE` | 1103 | 1069 | 983 | 86 |
| `NONE_APPLICABLE` | 207 | 204 | 155 | 49 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 382 | 329 | 284 | 45 |
| `INAPPLICABLE_CANDIDATE` | 174 | 174 | 133 | 41 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 330 | 330 | 298 | 32 |
| `NULL_FOR_NONNULL_TYPE` | 385 | 385 | 359 | 26 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 252 | 244 | 220 | 24 |
| `AMBIGUOUS_COLLECTION_LITERAL` | 37 | 23 | 0 | 23 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | 167 | 165 | 147 | 18 |
| `RETURN_TYPE_MISMATCH` | 471 | 468 | 452 | 16 |
| `TOO_MANY_ARGUMENTS` | 133 | 132 | 116 | 16 |
| `INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_ERROR` | 15 | 15 | 0 | 15 |
| `NO_VALUE_FOR_PARAMETER` | 197 | 197 | 182 | 15 |
| `INVISIBLE_REFERENCE` | 550 | 549 | 536 | 13 |
| `SMARTCAST_IMPOSSIBLE` | 209 | 203 | 190 | 13 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 114 | 114 | 102 | 12 |
| `INITIALIZER_TYPE_MISMATCH` | 516 | 516 | 504 | 12 |
| `ANNOTATION_PARAMETER_DEFAULT_VALUE_MUST_BE_CONSTANT` | 62 | 62 | 52 | 10 |
| `ASSIGNMENT_TYPE_MISMATCH` | 121 | 121 | 112 | 9 |
| `SYNTAX` | 1063 | 1063 | 1054 | 9 |
| `TYPE_ARGUMENTS_NOT_ALLOWED` | 38 | 38 | 29 | 9 |
| `WRONG_MODIFIER_TARGET` | 493 | 489 | 480 | 9 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 285 | 285 | 276 | 9 |
| `COMPONENT_FUNCTION_MISSING` | 88 | 88 | 80 | 8 |
| `VAL_REASSIGNMENT` | 246 | 246 | 238 | 8 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 206 | 206 | 199 | 7 |
| `UNSAFE_CALL` | 910 | 909 | 902 | 7 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 9 | 9 | 3 | 6 |
| `TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR` | 67 | 67 | 61 | 6 |
| `TYPE_MISMATCH` | 38 | 38 | 32 | 6 |
| `UNSUPPORTED` | 227 | 227 | 221 | 6 |
| `DEPRECATION_ERROR` | 101 | 94 | 89 | 5 |
| `EXTENSION_PROPERTY_WITH_BACKING_FIELD` | 12 | 12 | 7 | 5 |
| `FUNCTION_CALL_EXPECTED` | 30 | 30 | 25 | 5 |
| `INFIX_MODIFIER_REQUIRED` | 52 | 52 | 47 | 5 |
| `ITERATOR_MISSING` | 22 | 22 | 17 | 5 |
| `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 53 | 53 | 48 | 5 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_COLLECTION_LITERAL` | `ARGUMENT_TYPE_MISMATCH,CANNOT_INFER_PARAMETER_TYPE` | 47 |
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 43 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 36 |
| `ARGUMENT_TYPE_MISMATCH` | `INITIALIZER_TYPE_MISMATCH` | 23 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | `NONE_APPLICABLE` | 23 |
| `ARGUMENT_TYPE_MISMATCH` | `RETURN_TYPE_MISMATCH` | 18 |
| `CANNOT_INFER_PARAMETER_TYPE` | `NONE_APPLICABLE` | 16 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 16 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 16 |
| `INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_ERROR` | `UNRESOLVED_REFERENCE` | 15 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | `UNRESOLVED_REFERENCE` | 12 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 11 |
| `UNRESOLVED_COLLECTION_LITERAL` | `CANNOT_INFER_PARAMETER_TYPE` | 11 |
| `NONE_APPLICABLE` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 10 |
| `UNRESOLVED_REFERENCE` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 10 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `UNRESOLVED_REFERENCE` | 10 |
| `AMBIGUOUS_COLLECTION_LITERAL` | `UNRESOLVED_REFERENCE` | 9 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | `ARGUMENT_TYPE_MISMATCH` | 8 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 8 |
| `INAPPLICABLE_CANDIDATE` | `UNRESOLVED_REFERENCE` | 8 |
| `TYPE_ARGUMENTS_NOT_ALLOWED` | `UNRESOLVED_REFERENCE` | 8 |
| `UNRESOLVED_COLLECTION_LITERAL` | `UNRESOLVED_REFERENCE` | 8 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE,UNRESOLVED_REFERENCE` | 7 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 7 |
| `NULL_FOR_NONNULL_TYPE` | `UNRESOLVED_REFERENCE` | 7 |
| `ARGUMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 6 |
| `ARGUMENT_TYPE_MISMATCH` | `TYPE_MISMATCH` | 6 |
| `ARGUMENT_TYPE_MISMATCH` | `UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR,UNSUPPORTED_FEATURE` | 6 |
| `CANNOT_INFER_PARAMETER_TYPE` | `ARGUMENT_TYPE_MISMATCH` | 6 |
| `UNRESOLVED_COLLECTION_LITERAL` | `ARGUMENT_TYPE_MISMATCH` | 6 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | `ARGUMENT_TYPE_MISMATCH,CANNOT_INFER_PARAMETER_TYPE` | 5 |
| `ANNOTATION_PARAMETER_DEFAULT_VALUE_MUST_BE_CONSTANT` | `CANNOT_INFER_PARAMETER_TYPE,INITIALIZER_TYPE_MISMATCH` | 5 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 5 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 5 |
| `NONE_APPLICABLE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 5 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | `ARGUMENT_TYPE_MISMATCH,CANNOT_INFER_PARAMETER_TYPE` | 5 |
| `NULL_FOR_NONNULL_TYPE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_COLLECTION_LITERAL` | `CANNOT_INFER_PARAMETER_TYPE,INITIALIZER_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_REFERENCE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 5 |
| *507 more* | | |

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 214 |
| `CANNOT_INFER_PARAMETER_TYPE` | 208 |
| `ARGUMENT_TYPE_MISMATCH` | 92 |
| `UNSUPPORTED_FEATURE` | 61 |
| `INITIALIZER_TYPE_MISMATCH` | 31 |
| `NONE_APPLICABLE` | 28 |
| `UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR` | 22 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 15 |
| `ASSIGN_OPERATOR_AMBIGUITY` | 13 |
| `ASSIGNMENT_TYPE_MISMATCH` | 11 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 8 |
| `CONFLICTING_JVM_DECLARATIONS` | 6 |
| `WRONG_MODIFIER_CONTAINING_DECLARATION` | 6 |
| `CONFLICTING_OVERLOADS` | 5 |
| `RETURN_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_COLLECTION_LITERAL` | 5 |
| `UNRESOLVED_IMPORT` | 5 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 4 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 4 |
| `EXTENDING_AN_ANNOTATION_CLASS_ERROR` | 4 |
| `SYNTAX` | 4 |
| `USAGE_IS_NOT_INLINABLE` | 4 |
| `ACCIDENTAL_OVERRIDE` | 3 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 3 |
| `INAPPLICABLE_CANDIDATE` | 3 |
| `INTERFACE_AS_FUNCTION` | 3 |
| `NO_CONTEXT_ARGUMENT` | 3 |
| `NO_ELSE_IN_WHEN` | 3 |
| `SMARTCAST_IMPOSSIBLE` | 3 |
| *57 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

| Feature | Tests | Only blocker | Examples |
|:---|---:|---:|:---|
| `parse error: expected expression, found '_'` | 1 | 1 | `tests/collectionLiterals/cfg/nonCLArgumentInfluencesOverloadForCL.kt` |

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

| Step | Feature | Tests unblocked | Total |
|---:|:---|---:|---:|
| 1 | `parse error: expected expression, found '_'` | 1 | 1 |

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 5398 of the 5465 warnings the tests expect (98.8%) on their lines, and 51 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 166 warnings kc reports, 128 are on every line the tests expect them and nowhere else; the table lists the other 38.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `RETURN_VALUE_NOT_USED` | 414 | 414 | 3 |
| `DEPRECATION` | 217 | 210 | 2 |
| `TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 186 | 176 | 6 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 169 | 162 | 0 |
| `UNREACHABLE_CODE` | 162 | 161 | 0 |
| `UNNECESSARY_SAFE_CALL` | 128 | 125 | 0 |
| `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 114 | 110 | 0 |
| `UNCHECKED_CAST` | 101 | 100 | 0 |
| `USELESS_CAST` | 92 | 91 | 0 |
| `EXTENSION_SHADOWED_BY_MEMBER` | 86 | 85 | 0 |
| `FINAL_UPPER_BOUND` | 77 | 75 | 0 |
| `USELESS_ELVIS` | 72 | 71 | 0 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 70 | 69 | 2 |
| `INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING` | 69 | 67 | 0 |
| `REDUNDANT_PROJECTION` | 63 | 63 | 2 |
| `UNUSED_VARIABLE` | 57 | 57 | 10 |
| `NO_TAIL_CALLS_FOUND` | 52 | 52 | 2 |
| `REDUNDANT_ELSE_IN_WHEN` | 39 | 39 | 1 |
| `NO_REFLECTION_IN_CLASS_PATH` | 37 | 36 | 1 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 34 | 28 | 3 |
| `NON_TAIL_RECURSIVE_CALL` | 27 | 27 | 2 |
| `WRONG_TYPE_FOR_JAVA_OVERRIDE` | 27 | 26 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 25 | 25 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 23 | 22 | 0 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `EQUALITY_NOT_APPLICABLE_WARNING` | 16 | 15 | 0 |
| `ARRAY_EQUALITY_OPERATOR_CAN_BE_REPLACED_WITH_CONTENT_EQUALS` | 13 | 13 | 3 |
| `CAN_BE_VAL` | 13 | 11 | 4 |
| `ILLEGAL_TYPE_ARGUMENT_FOR_VARARG_PARAMETER_WARNING` | 13 | 12 | 0 |
| `WRONG_INVOCATION_KIND` | 12 | 11 | 0 |
| `CLASS_LITERAL_LHS_NOT_A_CLASS_WARNING` | 10 | 9 | 0 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 6 | 0 |
| `RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 6 | 2 | 0 |
| `NEWER_VERSION_IN_SINCE_KOTLIN` | 3 | 3 | 3 |
| `OVERLOADS_WITHOUT_DEFAULT_ARGUMENTS` | 3 | 2 | 0 |
| `USELESS_JVM_EXPOSE_BOXED` | 3 | 1 | 4 |
| `JVM_EXPOSE_BOXED_CAN_BE_REPLACED_WITH_JVM_NAME` | 1 | 1 | 1 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `WRAPPED_LHS_IN_ASSIGNMENT_WARNING` | 1 |

