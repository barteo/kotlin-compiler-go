# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.5.0 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/, foreignAnnotationsTests/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors before code generation (`FRONTEND`, `FIR2IR`, `LOWERINGS`) or goes on to the backend (`CODEGEN`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 11608 test files, 2205 are skipped and 9403 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 4901 | 52.1% |
| accepts valid | 4477 | 47.6% |
| accepts invalid | 20 | 0.2% |
| rejects valid | 5 | 0.1% |
| parse/unsupported | 0 | 0.0% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 4901 tests both reject, kc reports an error on the line of an expected one in 4881.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`CODEGEN`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 238 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 123 run to the backend and mark one. 3 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (897), `DEBUG_INFO_CALL` (31), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 1008 | `foreignAnnotationsTests/java8Tests/jspecify/warnMode/DnnOverridesFlexibleDisabled.kt`, `foreignAnnotationsTests/java8Tests/jspecify/warnMode/forkPointCausedByWarnAnnotationDisableConsiderForkPointsWhenCheckingContradictions.kt` |
| `LANGUAGE +MultiPlatformProjects (directory)` | 370 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `LANGUAGE +CollectionLiterals (directory)` | 226 | `tests/collectionLiterals/cfg/clArgumentInfluencesOverload.kt`, `tests/collectionLiterals/cfg/collectionLiteralsAndSmartcasts.kt` |
| `LANGUAGE +ContextSensitiveResolutionUsingExpectedType (directory)` | 139 | `tests/contextSensitiveResolutionUsingExpectedType/alignmentWithCollectionLiterals/boundsFromShallowDependencies.kt`, `tests/contextSensitiveResolutionUsingExpectedType/alignmentWithCollectionLiterals/kt81558gradlePropertyLike.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 102 | `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictA.kt`, `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictB.kt` |
| `JSPECIFY_STATE: warn` | 60 | `foreignAnnotationsTests/java8Tests/jspecify/WhenWarn.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/nullUnmarkedOverrides.kt` |
| `LANGUAGE +StrictEquals (directory)` | 59 | `tests/strictEquals/enabled/aliasedEqualityBound.kt`, `tests/strictEquals/enabled/attributeThroughMultipleFiles.kt` |
| `API_VERSION` | 54 | `tests/deprecated/deprecatedSinceKotlin/error.kt`, `tests/deprecated/deprecatedSinceKotlin/hidden.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 34 | `tests/annotations/positionedValueArgumentForJava.kt`, `tests/callableReference/generic/innerConstructorsThroughInheritedCompanion.kt` |
| `JDK_KIND` | 27 | `tests/annotations/DeprecatedWithArguments.kt`, `tests/j+k/javaModuleImportDeclarations.kt` |
| `JSR305_GLOBAL_REPORT: strict` | 27 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/kt48261.kt`, `foreignAnnotationsTests/java8Tests/jspecifyOld/strictMode/kt48261.kt` |
| `NULLABILITY_ANNOTATIONS` | 24 | `foreignAnnotationsTests/java8Tests/chromium/errors.kt`, `foreignAnnotationsTests/java8Tests/chromium/ignore.kt` |
| `-Xjava-direct` | 16 | `tests/jvm/javaDirect/ambiguousInheritedInnerClassAcrossSourceAndKotlinSupertypes.kt`, `tests/jvm/javaDirect/inheritedInnerShadowsOuterDeclared.kt` |
| `IGNORE_FIR_DIAGNOSTICS` | 16 | `tests/jvm/contextParameters/kt59590WithContextParameters.kt`, `tests/jvm/duplicateJvmSignature/accidentalOverrides/overridesNothing.kt` |
| `LANGUAGE +RichErrors (directory)` | 15 | `tests/richErrors/diagnostics/classExtendsRichError.kt`, `tests/richErrors/diagnostics/errorClassSuperTypesAndTypeParameters.kt` |
| `other sources (.xml)` | 8 | `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull.kt`, `foreignAnnotationsTests/tests/externalAnnotations/constructorParameterNotNull2.kt` |
| `JSR305_GLOBAL_REPORT: ignore` | 5 | `foreignAnnotationsTests/tests/jsr305/ignore/parametersAreNonnullByDefault.kt`, `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/customMigration.kt` |
| `DONT_TARGET_EXACT_BACKEND: JVM_IR` | 3 | `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInMemberScope_klib.kt`, `testsWithAnyBackend/tailrec/overload/noConflictingOverloadsWithDeprecatedHidden/FunctionsInPackage_klib.kt` |
| `JSR305_MIGRATION_REPORT` | 3 | `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/globalWarningMigrationIgnore.kt`, `foreignAnnotationsTests/tests/jsr305NullabilityWarnings/migration/migrationError.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR, WASM` | 2 | `testsWithAnyBackend/inlineOverrideDefaultWarning.kt`, `testsWithAnyBackend/inlineOverrideDefaultWarningWithInlinedFunInKlib.kt` |
| `modules with dependsOn` | 2 | `tests/noLibraryProvidersDuplication.kt`, `tests/smartCasts/variables/propertyFromDependsOnModule.kt` |
| `@UnderMigration` | 1 | `foreignAnnotationsTests/tests/typeQualifierDefault/defaultAndNicknameMigrationPolicy.kt` |
| `IDE_MODE error` | 1 | `tests/resolve/implicitPropertyTypeThatMakesBehaviorOrderDependantIdeMode.kt` |
| `TARGET_BACKEND: NATIVE, JS_IR` | 1 | `testsWithAnyBackend/crossFileInlineCycle.kt` |
| `io.vertx.codegen.annotations not in the checkout` | 1 | `foreignAnnotationsTests/tests/vertx/default.kt` |
| `jakarta.annotation not in the checkout` | 1 | `foreignAnnotationsTests/tests/jakarta/default.kt` |

## Accepts invalid

Tests kotlinc rejects that kc compiles, by the errors their markup expects. A test counts for each; *Only error* counts the tests it is the only expected error of, which implementing it alone would fix.

| Expected error | Tests | Only error | Examples |
|:---|---:|---:|:---|
| `(no error marked)` | 13 | 13 | `tests/constantEvaluator/constant/typeAliasToUnsigned.kt`, `tests/contextParameters/explicit/ambiguityBetweenRegularAndContextual.disabled.kt` |
| `SPREAD_ON_SIGNATURE_POLYMORPHIC_CALL_ERROR` | 2 | 2 | `tests/j+k/polymorphicSignature/spreadOperator.kt`, `tests/j+k/polymorphicSignature/spreadOperator_jdkRelease.kt` |
| `UNSAFE_CALL` | 2 | 2 | `tests/smartCasts/kt87278/enhancedNotNullWarn.kt`, `tests/smartCasts/kt87278/flexibleAndNullableTypeParameter.kt` |
| `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 1 | 0 | `tests/inline/exposingPackagePrivateTypeInInternal.kt` |
| `LESS_VISIBLE_TYPE_IN_INLINE_ACCESSED_SIGNATURE_ERROR` | 1 | 0 | `tests/inline/exposingPackagePrivateTypeInInternal.kt` |
| `NULL_FOR_NONNULL_TYPE` | 1 | 1 | `tests/smartCasts/kt87278/flexibleAndNotNull.kt` |
| `RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE` | 1 | 1 | `tests/returnInExpressionBodies/returnInAnonymousExpressionBody.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `'_' is deprecated with level HIDDEN` | 2 | `tests/deprecated/kt82555/deprecatedHiddenCompanionObject.kt`, `tests/deprecated/kt82555/deprecatedHiddenCompanionObjectReferencedByTypealias.kt` |
| `illegal usage of inline-parameter '_' in '_': add '_' modifier to the parameter declaration` | 1 | `tests/arrays/inlineConstructors/usageInlinable.kt` |
| `type mismatch: inferred type is _ but _ was expected` | 1 | `tests/deprecated/kt82555/propertyInCompanionVsDeprecatedHiddenObject.kt` |
| `unresolved reference: _` | 1 | `tests/callableReference/nullableMarkAndStatics/javaStatics.kt` |

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 24481 of 24606 expected errors (99.5%) on their lines. Of the 632 diagnostics expected, kc reports every one of 612 on its line; the table lists the other 20.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 241 | 216 | 25 |
| `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 53 | 37 | 16 |
| `UNRESOLVED_REFERENCE` | 2786 | 2772 | 14 |
| `PARENTHESIZED_PACKAGE_QUALIFIER_ERROR` | 20 | 7 | 13 |
| `SPREAD_ON_SIGNATURE_POLYMORPHIC_CALL_ERROR` | 12 | 0 | 12 |
| `CALLABLE_REFERENCE_TO_LESS_VISIBLE_DECLARATION_IN_INLINE_ERROR` | 11 | 0 | 11 |
| `RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE` | 35 | 28 | 7 |
| `UNSAFE_CALL` | 785 | 779 | 6 |
| `LESS_VISIBLE_TYPE_IN_INLINE_ACCESSED_SIGNATURE_ERROR` | 35 | 31 | 4 |
| `REDECLARATION` | 210 | 206 | 4 |
| `UNRESOLVED_IMPORT` | 58 | 55 | 3 |
| `RETURN_TYPE_MISMATCH` | 438 | 436 | 2 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 201 | 200 | 1 |
| `ARGUMENT_PASSED_TWICE` | 16 | 15 | 1 |
| `ARGUMENT_TYPE_MISMATCH` | 1599 | 1598 | 1 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 206 | 205 | 1 |
| `IMPLICIT_NOTHING_RETURN_TYPE` | 18 | 17 | 1 |
| `LATEINIT_VAL_OVERRIDDEN_BY_VAL` | 1 | 0 | 1 |
| `NULL_FOR_NONNULL_TYPE` | 279 | 278 | 1 |
| `RETURN_NOT_ALLOWED` | 65 | 64 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package or a member that only the real one has (`java.util.function`, `Method.parameters`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 27 | 21.6% | `SPREAD_ON_SIGNATURE_POLYMORPHIC_CALL_ERROR` 12, `UNSAFE_CALL` 5, `RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE` 4, `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` 3, `LESS_VISIBLE_TYPE_IN_INLINE_ACCESSED_SIGNATURE_ERROR` 2 |
| environment | 6 | 4.8% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 3 |
| syntax-error | 4 | 3.2% | `UNRESOLVED_REFERENCE` 2, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 0 | 0.0% |  |
| nearby | 9 | 7.2% | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` 5, `UNRESOLVED_REFERENCE` 3, `ARGUMENT_PASSED_TWICE` 1 |
| missing-check | 79 | 63.2% | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` 20, `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` 13, `PARENTHESIZED_PACKAGE_QUALIFIER_ERROR` 13, `CALLABLE_REFERENCE_TO_LESS_VISIBLE_DECLARATION_IN_INLINE_ERROR` 11, `UNRESOLVED_REFERENCE` 6 |

### Errors by name

kc reports 23638 of the 24606 expected errors (96.1%) on their lines under kotlinc's names, and 843 (3.4% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 423 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 367 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 53 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 423 | `UNRESOLVED_REFERENCE` 82, `ARGUMENT_TYPE_MISMATCH` 43, `CANNOT_INFER_PARAMETER_TYPE` 37, `RETURN_TYPE_MISMATCH` 12, `NONE_APPLICABLE` 11 |
| other name | 367 | `UNRESOLVED_REFERENCE` 51, `WRONG_NUMBER_OF_TYPE_ARGUMENTS` 26, `NONE_APPLICABLE` 23, `ARGUMENT_TYPE_MISMATCH` 19, `INAPPLICABLE_CANDIDATE` 13 |
| mixed | 53 | `CANNOT_INFER_PARAMETER_TYPE` 7, `UNRESOLVED_REFERENCE` 5, `INAPPLICABLE_CANDIDATE` 4, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 4, `ARGUMENT_TYPE_MISMATCH` 2 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2786 | 2772 | 2634 | 138 |
| `ARGUMENT_TYPE_MISMATCH` | 1599 | 1598 | 1534 | 64 |
| `CANNOT_INFER_PARAMETER_TYPE` | 689 | 689 | 635 | 54 |
| `NONE_APPLICABLE` | 174 | 174 | 139 | 35 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 241 | 216 | 187 | 29 |
| `INAPPLICABLE_CANDIDATE` | 138 | 138 | 115 | 23 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 266 | 266 | 244 | 22 |
| `RETURN_TYPE_MISMATCH` | 438 | 436 | 417 | 19 |
| `NO_VALUE_FOR_PARAMETER` | 182 | 182 | 164 | 18 |
| `SMARTCAST_IMPOSSIBLE` | 187 | 187 | 176 | 11 |
| `ANNOTATION_USED_AS_ANNOTATION_ARGUMENT` | 10 | 10 | 0 | 10 |
| `TOO_MANY_ARGUMENTS` | 122 | 122 | 112 | 10 |
| `INVISIBLE_REFERENCE` | 531 | 531 | 522 | 9 |
| `SYNTAX` | 961 | 961 | 952 | 9 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 114 | 106 | 8 |
| `INITIALIZER_TYPE_MISMATCH` | 444 | 444 | 436 | 8 |
| `WRONG_MODIFIER_TARGET` | 401 | 401 | 393 | 8 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 206 | 205 | 198 | 7 |
| `NULL_FOR_NONNULL_TYPE` | 279 | 278 | 271 | 7 |
| `UNSAFE_CALL` | 785 | 779 | 772 | 7 |
| `UNSAFE_CALLABLE_REFERENCE` | 17 | 17 | 10 | 7 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 94 | 94 | 88 | 6 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 189 | 189 | 183 | 6 |
| `TYPE_MISMATCH` | 34 | 34 | 28 | 6 |
| `UNSUPPORTED` | 196 | 196 | 190 | 6 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 201 | 200 | 195 | 5 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 8 | 8 | 3 | 5 |
| `EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS` | 60 | 60 | 55 | 5 |
| `FUNCTION_CALL_EXPECTED` | 30 | 30 | 25 | 5 |
| `INFIX_MODIFIER_REQUIRED` | 52 | 52 | 47 | 5 |
| `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 53 | 37 | 32 | 5 |
| `NO_CONTEXT_ARGUMENT` | 107 | 107 | 102 | 5 |
| `NO_TYPE_ARGUMENTS_ON_RHS` | 26 | 26 | 21 | 5 |
| `UNSUPPORTED_FEATURE` | 59 | 59 | 54 | 5 |
| `UPPER_BOUND_VIOLATED` | 174 | 174 | 169 | 5 |
| `VAL_REASSIGNMENT` | 238 | 238 | 233 | 5 |
| `VARIABLE_EXPECTED` | 25 | 25 | 20 | 5 |
| `VARIABLE_WITH_NO_TYPE_NO_INITIALIZER` | 16 | 16 | 11 | 5 |
| `CANNOT_INFER_RECEIVER_PARAMETER_TYPE` | 8 | 8 | 4 | 4 |
| `INCORRECT_CHARACTER_LITERAL` | 5 | 5 | 1 | 4 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 41 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | `UNRESOLVED_REFERENCE` | 20 |
| `UNRESOLVED_REFERENCE` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 13 |
| `ANNOTATION_USED_AS_ANNOTATION_ARGUMENT` | `SYNTAX` | 10 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 10 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 9 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 9 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 8 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 8 |
| `UNRESOLVED_REFERENCE` | `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 8 |
| `CANNOT_INFER_PARAMETER_TYPE` | `ARGUMENT_TYPE_MISMATCH` | 6 |
| `UNRESOLVED_REFERENCE` | `PARENTHESIZED_PACKAGE_QUALIFIER_ERROR` | 6 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 5 |
| `NONE_APPLICABLE` | `OVERLOAD_RESOLUTION_AMBIGUITY` | 5 |
| `NONE_APPLICABLE` | `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 5 |
| `UNRESOLVED_REFERENCE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 5 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `UNRESOLVED_REFERENCE` | 5 |
| `UNSAFE_CALLABLE_REFERENCE` | `UNSAFE_CALL` | 5 |
| `ARGUMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NO_VALUE_FOR_PARAMETER` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `BUILDER_INFERENCE_STUB_RECEIVER` | 4 |
| `CANNOT_INFER_PARAMETER_TYPE` | `INAPPLICABLE_CANDIDATE,UPPER_BOUND_VIOLATED` | 4 |
| `EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS` | `UNRESOLVED_REFERENCE` | 4 |
| `INAPPLICABLE_CANDIDATE` | `CANNOT_INFER_PARAMETER_TYPE` | 4 |
| `NON_PUBLIC_CALL_FROM_PUBLIC_INLINE` | `LESS_VISIBLE_TYPE_ACCESS_IN_INLINE_ERROR` | 4 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | `UNRESOLVED_REFERENCE` | 4 |
| `RETURN_TYPE_MISMATCH` | `RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE` | 4 |
| `RETURN_TYPE_MISMATCH` | `RETURN_NOT_ALLOWED` | 4 |
| `UNRESOLVED_REFERENCE` | `CANNOT_INFER_PARAMETER_TYPE` | 4 |
| `UNRESOLVED_REFERENCE` | `NO_COMPANION_OBJECT` | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 4 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `TYPE_ARGUMENTS_FOR_OUTER_CLASS_WHEN_NESTED_REFERENCED,WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 4 |
| `UNSAFE_CALL` | `UNRESOLVED_REFERENCE` | 4 |
| `VARIABLE_WITH_NO_TYPE_NO_INITIALIZER` | `SYNTAX` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `INNER_CLASS_CONSTRUCTOR_NO_RECEIVER` | 3 |
| `ARGUMENT_TYPE_MISMATCH` | `NO_COMPANION_OBJECT` | 3 |
| `ARGUMENT_TYPE_MISMATCH` | `UNSAFE_CALL` | 3 |
| `ASSIGNMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 3 |
| `CANNOT_INFER_PARAMETER_TYPE` | `NONE_APPLICABLE` | 3 |
| *427 more* | | |

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 65 |
| `ARGUMENT_TYPE_MISMATCH` | 37 |
| `CANNOT_INFER_PARAMETER_TYPE` | 26 |
| `DEPRECATION_ERROR` | 12 |
| `INITIALIZER_TYPE_MISMATCH` | 10 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 7 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 5 |
| `USAGE_IS_NOT_INLINABLE` | 5 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 4 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| `EXTENDING_AN_ANNOTATION_CLASS_ERROR` | 4 |
| `UNRESOLVED_IMPORT` | 4 |
| `ASSIGNMENT_TYPE_MISMATCH` | 3 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 3 |
| `NO_ELSE_IN_WHEN` | 3 |
| `SYNTAX` | 3 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 3 |
| `UNDERSCORE_USAGE_WITHOUT_BACKTICKS` | 3 |
| `UNSAFE_CALL` | 3 |
| `VAL_REASSIGNMENT` | 3 |
| `there'_'B.Bn'` | 3 |
| `CONFLICTING_JVM_DECLARATIONS` | 2 |
| `CONFLICTING_OVERLOADS` | 2 |
| `INNER_CLASS_CONSTRUCTOR_NO_RECEIVER` | 2 |
| `INVISIBLE_REFERENCE` | 2 |
| `MULTIPLE_VARARG_PARAMETERS` | 2 |
| `NON_LOCAL_SUSPENSION_POINT` | 2 |
| `NOTHING_TO_OVERRIDE` | 2 |
| `NO_VALUE_FOR_PARAMETER` | 2 |
| `NULL_FOR_NONNULL_TYPE` | 2 |
| *39 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 4570 of the 4799 warnings the tests expect (95.2%) on their lines, and 46 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 150 warnings kc reports, 111 are on every line the tests expect them and nowhere else; the table lists the other 39.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `RETURN_VALUE_NOT_USED` | 408 | 408 | 3 |
| `DEPRECATION` | 207 | 206 | 2 |
| `UNREACHABLE_CODE` | 162 | 161 | 0 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 121 | 120 | 0 |
| `UNNECESSARY_SAFE_CALL` | 109 | 105 | 0 |
| `ERROR_SUPPRESSION` | 104 | 103 | 0 |
| `UNCHECKED_CAST` | 92 | 91 | 0 |
| `USELESS_CAST` | 92 | 91 | 0 |
| `OPT_IN_USAGE` | 85 | 82 | 0 |
| `FINAL_UPPER_BOUND` | 76 | 73 | 0 |
| `EXTENSION_SHADOWED_BY_MEMBER` | 75 | 73 | 0 |
| `REDUNDANT_PROJECTION` | 61 | 61 | 2 |
| `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 50 | 48 | 0 |
| `USELESS_ELVIS` | 50 | 49 | 0 |
| `INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING` | 43 | 18 | 16 |
| `TYPE_ARGUMENTS_NOT_ALLOWED_WARNING` | 41 | 17 | 0 |
| `NO_REFLECTION_IN_CLASS_PATH` | 37 | 36 | 1 |
| `UNUSED_VARIABLE` | 35 | 35 | 10 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 32 | 31 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 32 | 28 | 3 |
| `REDUNDANT_ELSE_IN_WHEN` | 30 | 28 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 25 | 25 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 23 | 20 | 0 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `EQUALITY_NOT_APPLICABLE_WARNING` | 16 | 15 | 0 |
| `TRIM_MARGIN_BLANK_PREFIX` | 16 | 14 | 0 |
| `ARRAY_EQUALITY_OPERATOR_CAN_BE_REPLACED_WITH_CONTENT_EQUALS` | 13 | 12 | 0 |
| `WRONG_INVOCATION_KIND` | 12 | 11 | 0 |
| `CLASS_LITERAL_LHS_NOT_A_CLASS_WARNING` | 10 | 9 | 0 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS_IN_GET_CLASS_WARNING` | 10 | 9 | 0 |
| `REDUNDANT_NULLABLE` | 9 | 9 | 7 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `REDUNDANT_EXPLICIT_BACKING_FIELD` | 7 | 6 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 5 | 0 |
| `REDUNDANT_RETURN` | 6 | 5 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_ANNOTATION` | 6 | 5 | 0 |
| `NEWER_VERSION_IN_SINCE_KOTLIN` | 3 | 2 | 0 |
| `OVERLOADS_WITHOUT_DEFAULT_ARGUMENTS` | 3 | 2 | 0 |
| `TYPE_ARGUMENTS_REDUNDANT_IN_SUPER_QUALIFIER` | 3 | 2 | 0 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE` | 78 |
| `EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS_WARNING` | 25 |
| `SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS` | 11 |
| `MISSING_DEPENDENCY_SUPERCLASS_WARNING` | 6 |
| `POSITIONED_VALUE_ARGUMENT_FOR_JAVA_ANNOTATION_WARNING` | 5 |
| `JAVA_CLASS_PROPERTY_REFERENCE_WARNING` | 4 |
| `SUBCLASS_CANT_CALL_COMPANION_PROTECTED_NON_STATIC_WARNING` | 1 |
| `WRAPPED_LHS_IN_ASSIGNMENT_WARNING` | 1 |

