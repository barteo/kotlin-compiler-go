# Kotlin's diagnostics tests on kc

The diagnostics tests of JetBrains/kotlin v2.5.0-RC2 for the JVM (`compiler/testData/diagnostics/`: tests/, testsWithStdLib/, testsWithJvmBackend/, testsWithAnyBackend/, foreignAnnotationsTests/), each compiled by kc. A test's markup marks the diagnostics kotlinc reports, and its `RUN_PIPELINE_TILL` says whether kotlinc stops with errors before code generation (`FRONTEND`, `FIR2IR`, `LOWERINGS`) or goes on to the backend (`CODEGEN`). `bench/kotlin-tests.sh diagnostics` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 11558 test files, 2303 are skipped and 9255 run.

| Result | Tests | Share |
|:---|---:|---:|
| rejects invalid | 4771 | 51.6% |
| accepts valid | 4395 | 47.5% |
| accepts invalid | 44 | 0.5% |
| rejects valid | 44 | 0.5% |
| parse/unsupported | 1 | 0.0% |
| crash | 0 | 0.0% |

*Rejects invalid* and *accepts valid* agree with kotlinc. *Accepts invalid* is code kotlinc rejects that kc compiles; *rejects valid*, code kotlinc compiles that kc's checker rejects. Both are bugs. A *parse/unsupported* test uses a feature kc doesn't support, which says nothing about its checks.

Of the 4771 tests both reject, kc reports an error on the line of an expected one in 4743.

A test is invalid if it stops before the backend or marks an error: one that runs to it (`CODEGEN`) can mark the JVM backend's errors, such as `CONFLICTING_JVM_DECLARATIONS`. Of the tests run, 224 stop at `FRONTEND` but mark no error: most add the `CHECK_TYPE` helpers, whose names (`_`) kotlinc reports outside the test infrastructure, and count as valid; the others leave their errors out with the `DIAGNOSTICS` directive. 123 run to the backend and mark one. 3 marked names have no declared severity (debug information, for one), and count as neither.

The names without a severity: `DEBUG_INFO_EXPRESSION_TYPE` (888), `DEBUG_INFO_CALL` (31), `DEBUG_INFO_CALLABLE_OWNER` (6).

## Skipped

Tests for other platforms, that need language features off by default or compiler options, or modules other than plain dependencies, or whose FIR diagnostics aren't checked.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 1007 | `foreignAnnotationsTests/java8Tests/jspecify/warnMode/DnnOverridesFlexibleDisabled.kt`, `foreignAnnotationsTests/java8Tests/jspecify/warnMode/forkPointCausedByWarnAnnotationDisableConsiderForkPointsWhenCheckingContradictions.kt` |
| `LANGUAGE +MultiPlatformProjects (directory)` | 370 | `tests/multiplatform/abstractEnumInIr.kt`, `tests/multiplatform/actualAnnotationsNotMatchExpect/actualInnerClassMissingMember.kt` |
| `LANGUAGE +CollectionLiterals (directory)` | 211 | `tests/collectionLiterals/cfg/clArgumentInfluencesOverload.kt`, `tests/collectionLiterals/cfg/collectionLiteralsAndSmartcasts.kt` |
| `LANGUAGE_FEATURE_TOGGLED` | 143 | `tests/annotatedPackageQualifiers.kt`, `tests/annotationUsedAsAnnotationArgument.kt` |
| `LANGUAGE +ContextSensitiveResolutionUsingExpectedType (directory)` | 139 | `tests/contextSensitiveResolutionUsingExpectedType/alignmentWithCollectionLiterals/boundsFromShallowDependencies.kt`, `tests/contextSensitiveResolutionUsingExpectedType/alignmentWithCollectionLiterals/kt81558gradlePropertyLike.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 101 | `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictA.kt`, `foreignAnnotationsTests/java11Tests/jspecify/moduleAnnotations/strict/NullUnmarkedAndNullMarkedConflictB.kt` |
| `JSPECIFY_STATE: warn` | 60 | `foreignAnnotationsTests/java8Tests/jspecify/WhenWarn.kt`, `foreignAnnotationsTests/java8Tests/jspecify/strictMode/nullUnmarkedOverrides.kt` |
| `LANGUAGE +StrictEquals (directory)` | 59 | `tests/strictEquals/enabled/aliasedEqualityBound.kt`, `tests/strictEquals/enabled/attributeThroughMultipleFiles.kt` |
| `API_VERSION` | 54 | `tests/deprecated/deprecatedSinceKotlin/error.kt`, `tests/deprecated/deprecatedSinceKotlin/hidden.kt` |
| `JDK_KIND` | 33 | `tests/annotations/DeprecatedWithArguments.kt`, `tests/errorProneAtomicArrayPrimitivesAllJavaMethods.kt` |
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
| `ARGUMENT_TYPE_MISMATCH` | 6 | 3 | `foreignAnnotationsTests/java8Tests/jspecify/strictMode/NonPlatformTypeParameter.kt`, `foreignAnnotationsTests/java8Tests/jspecifyOld/strictMode/NonPlatformTypeParameter.kt` |
| `UNRESOLVED_REFERENCE` | 6 | 2 | `tests/annotations/compilerRequiredArguments/argumentOfSinceKotlinIsNotLiteral.kt`, `tests/annotations/sameNameAsCompilerRequiredButWithTypeArguments.kt` |
| `UNSUPPORTED_FEATURE` | 6 | 3 | `tests/annotations/arrayLiteralFalseNegativeInsideLambda.kt`, `tests/annotations/arrayLiteralInAnnotationCompanion.kt` |
| `(no error marked)` | 4 | 4 | `tests/j+k/missingTypeOfParameterInFakeOverride_1.kt`, `tests/nullableTypes/nullAssertOnTypeWithNullableUpperBound.kt` |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 2 | 0 | `tests/override/overrideWithFlexibleBaseBox.kt`, `tests/override/overrideWithFlexibleBaseBox2.kt` |
| `IMPLEMENTATION_BY_DELEGATION_WITH_DIFFERENT_GENERIC_SIGNATURE_ERROR` | 2 | 2 | `tests/delegation/Delegation_DifferentGenerics_Intersection_After.kt`, `tests/delegation/Delegation_DifferentGenerics_RawType_After.kt` |
| `JAVA_FIELD_SHADOWED_BY_KOTLIN_PROPERTY` | 2 | 2 | `tests/properties/javaFieldAndKotlinProperty/javaFieldAndCompanionProperty.kt`, `tests/properties/javaFieldAndKotlinProperty/javaFieldAndKotlinPropertySuperAccess.kt` |
| `MODIFIER_FORM_FOR_NON_BUILT_IN_SUSPEND` | 2 | 2 | `testsWithStdLib/coroutines/modifierFormForNonBuiltInSuspendAfter.kt`, `testsWithStdLib/coroutines/modifierFormForNonBuiltInSuspendWithAnyParameterAfter.kt` |
| `NON_MODIFIER_FORM_FOR_BUILT_IN_SUSPEND` | 2 | 2 | `testsWithStdLib/coroutines/nonModifierFormForBuiltInAfter.kt`, `testsWithStdLib/coroutines/nonModifierFormForBuiltInRenameOnImportAfter.kt` |
| `NOTHING_TO_OVERRIDE` | 2 | 0 | `tests/override/overrideWithFlexibleBaseBox.kt`, `tests/override/overrideWithFlexibleBaseBox2.kt` |
| `UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR` | 2 | 0 | `tests/annotations/arrayLiteralFalseNegativeInsideLambda.kt`, `tests/annotations/arrayLiteralInAnnotationCompanion.kt` |
| `ABSTRACT_MEMBER_INCORRECTLY_DELEGATED_ERROR` | 1 | 1 | `tests/checkers/delegationToItselfEnabled.kt` |
| `CANNOT_INFER_PARAMETER_TYPE` | 1 | 0 | `foreignAnnotationsTests/java8Tests/misc/classTypeParameterBound.kt` |
| `COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR` | 1 | 0 | `tests/annotations/compilerRequiredArguments/argumentOfSinceKotlinIsNotLiteral.kt` |
| `CONTRACT_NOT_ALLOWED` | 1 | 1 | `testsWithStdLib/contracts/propertyAccessors/openSetterNotAllowed.kt` |
| `DATA_CLASS_CONSISTENT_COPY_AND_EXPOSED_COPY_ARE_INCOMPATIBLE_ANNOTATIONS` | 1 | 1 | `tests/dataClassNonPublicConstructor/deprecationPhase1_incompatibleAnnotations.kt` |
| `DATA_CLASS_CONSISTENT_COPY_WRONG_ANNOTATION_TARGET` | 1 | 1 | `tests/dataClassNonPublicConstructor/deprecationPhase1_wrongAnnotationTarget.kt` |
| `DEPRECATION_ERROR` | 1 | 1 | `tests/annotations/compilerRequiredAliased.kt` |
| `INAPPLICABLE_CANDIDATE` | 1 | 0 | `tests/annotations/sameNameAsCompilerRequiredButWithTypeArguments.kt` |
| `INAPPLICABLE_JVM_NAME` | 1 | 1 | `testsWithStdLib/annotations/annotationApplicability/jvmNameOnMangledNames.kt` |
| `INAPPLICABLE_OPERATOR_MODIFIER` | 1 | 1 | `testsWithStdLib/versionOverloads/operatorSet.kt` |
| `INAPPLICABLE_TARGET_ON_PROPERTY` | 1 | 1 | `tests/annotations/withUseSiteTarget/propertyTargetOnEnumEntry_error.kt` |
| `INITIALIZER_TYPE_MISMATCH` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/typeVariableInvariantReturnTypeFeatureDisabled.kt` |
| `INTERFACE_AS_FUNCTION` | 1 | 0 | `tests/testsWithJava17/sealedClasses/sealedJavaInterfaceSam.kt` |
| `JVM_EXPOSE_BOXED_CANNOT_EXPOSE_SEALED_CONSTRUCTOR` | 1 | 1 | `tests/inlineClasses/jvmExposeBoxed/sealedConstructor.kt` |
| `JVM_SERIALIZABLE_LAMBDA_ON_INLINED_FUNCTION_LITERALS_ERROR` | 1 | 0 | `tests/annotations/JvmSerializableLambdaAnnotation.kt` |
| `MISSING_DEPENDENCY_CLASS` | 1 | 0 | `tests/j+k/differentFilename.kt` |
| `MISSING_DEPENDENCY_SUPERCLASS` | 1 | 1 | `tests/inlineClasses/missingDependencyInSupertype.kt` |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 1 | 0 | `tests/callResolution/eagerLambdaAnalysis/kt73197FeatureDisabled.kt` |
| `TYPEALIAS_EXPANDS_TO_COMPILER_REQUIRED_ANNOTATION_ERROR` | 1 | 0 | `tests/strictEquals/disabled/aliasedEqualityBound.kt` |
| `UPPER_BOUND_VIOLATED` | 1 | 0 | `foreignAnnotationsTests/java8Tests/misc/classTypeParameterBound.kt` |
| `VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR` | 1 | 1 | `tests/inlineClasses/recursiveTypeParameters.kt` |
| `WRONG_ANNOTATION_TARGET` | 1 | 0 | `tests/annotations/JvmSerializableLambdaAnnotation.kt` |

## Rejects valid

Tests kotlinc compiles that kc's checker rejects, by kc's first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `unresolved reference: _` | 11 | `tests/contracts/checkForErased.kt`, `tests/crv/ignorabilityOnClassMembers.kt` |
| `only safe (?.) or non-null asserted (!!.) calls are allowed on a nullable receiver of type _` | 8 | `testsWithStdLib/contracts/dsl/holdsIn/withInfixFunction.kt`, `testsWithStdLib/contracts/dsl/holdsIn/withOperatorFunction.kt` |
| `cannot infer type for type parameter '_'. Specify it explicitly.` | 5 | `tests/when/TypeParameterWarning.kt`, `testsWithStdLib/contracts/dsl/holdsIn/combinedContractWithReturnImplies.kt` |
| `type mismatch: inferred type is _ but _ was expected` | 5 | `tests/implicitWhenSubjectSmartCastWithComplexExpression.kt`, `tests/inference/emptyIntersectionTypes/kt45461_35.kt` |
| `'_' expression must be exhaustive, add necessary '_' branch` | 4 | `tests/when/ExhaustiveNullableSelfType.kt`, `tests/when/ExhaustiveOnTypeParameterWithSealedClassUpperBound.kt` |
| `conflicting declarations: _` | 2 | `tests/crvDisabled/underscore.kt`, `tests/unnamedLocalVariables/withUnitType.kt` |
| `operator '_' cannot be applied to Int? and Int` | 2 | `testsWithStdLib/contracts/dsl/accessorsAllowedInK2.kt`, `testsWithStdLib/contracts/propertyAccessors/simple.kt` |
| `'_' is deprecated with level ERROR` | 1 | `tests/annotations/compilerRequiredArguments/enumEntryAliasedToAnotherEntry.kt` |
| `ambiguous call: n candidates for '_' take (_)` | 1 | `testsWithStdLib/contracts/genericsInContractTypeAssertions/withGenericListTypeArg.kt` |
| `cannot use '_' as reified type parameter` | 1 | `tests/generics/tpAsReified/InDnnTypeNotReportProblemsInDnnAndFlexible.kt` |
| `cannot use '_' as reified type parameter: use a class instead` | 1 | `tests/generics/tpAsReified/DeprecationWarnings.kt` |
| `class '_' is not abstract and does not implement abstract members: '_', '_'` | 1 | `tests/override/overridesWithFlexibleBase2.kt` |
| `no get method providing array access` | 1 | `testsWithStdLib/contracts/genericsInContractTypeAssertions/starProjection.kt` |
| `type arguments are only allowed on an outer class of an inner class: _` | 1 | `tests/typeArguments/inTypeRefsInPackagesInternalError.kt` |

## Errors by diagnostic

For each expected error of the tests kc checked (not unsupported), whether kc reported an error on its line. Sorted by the errors kc missed.

kc reports 23570 of 23886 expected errors (98.7%) on their lines. Of the 627 diagnostics expected, kc reports every one of 557 on its line; the table lists the other 70.

| Diagnostic | Expected | Reported | Missed |
|:---|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2726 | 2684 | 42 |
| `UNSUPPORTED_FEATURE` | 56 | 33 | 23 |
| `CONTRACT_NOT_ALLOWED` | 45 | 26 | 19 |
| `ARGUMENT_TYPE_MISMATCH` | 1591 | 1575 | 16 |
| `CONFLICTING_JVM_DECLARATIONS` | 1016 | 1001 | 15 |
| `ERROR_IN_CONTRACT_DESCRIPTION` | 81 | 66 | 15 |
| `UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR` | 20 | 7 | 13 |
| `NON_MODIFIER_FORM_FOR_BUILT_IN_SUSPEND` | 11 | 0 | 11 |
| `IMPLEMENTATION_BY_DELEGATION_WITH_DIFFERENT_GENERIC_SIGNATURE_ERROR` | 12 | 2 | 10 |
| `WRONG_ANNOTATION_TARGET` | 413 | 404 | 9 |
| `DEPRECATION_ERROR` | 67 | 60 | 7 |
| `JAVA_FIELD_SHADOWED_BY_KOTLIN_PROPERTY` | 33 | 26 | 7 |
| `VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR` | 7 | 0 | 7 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 78 | 72 | 6 |
| `REPEATED_ANNOTATION` | 75 | 69 | 6 |
| `ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR` | 6 | 1 | 5 |
| `CANNOT_INFER_PARAMETER_TYPE` | 688 | 683 | 5 |
| `JAVA_CLASS_INHERITS_KT_PRIVATE_CLASS` | 17 | 12 | 5 |
| `JVM_SERIALIZABLE_LAMBDA_ON_INLINED_FUNCTION_LITERALS_ERROR` | 4 | 0 | 4 |
| `MISSING_DEPENDENCY_IN_INFERRED_TYPE_ANNOTATION_ERROR` | 7 | 3 | 4 |
| `MODIFIER_FORM_FOR_NON_BUILT_IN_SUSPEND` | 4 | 0 | 4 |
| `NO_ELSE_IN_WHEN` | 227 | 223 | 4 |
| `RETURN_TYPE_MISMATCH` | 434 | 430 | 4 |
| `UPPER_BOUND_VIOLATED_IN_TYPEALIAS_EXPANSION` | 54 | 50 | 4 |
| `ACCIDENTAL_OVERRIDE` | 56 | 53 | 3 |
| `INAPPLICABLE_CANDIDATE` | 133 | 130 | 3 |
| `INITIALIZER_TYPE_MISMATCH` | 439 | 436 | 3 |
| `INVISIBLE_REFERENCE` | 531 | 528 | 3 |
| `NOTHING_TO_OVERRIDE` | 111 | 108 | 3 |
| `NOT_FUNCTION_AS_OPERATOR` | 34 | 31 | 3 |
| `TAILREC_ON_VIRTUAL_MEMBER_ERROR` | 18 | 15 | 3 |
| `UNRESOLVED_IMPORT` | 58 | 55 | 3 |
| `UPPER_BOUND_VIOLATED` | 173 | 170 | 3 |
| `BUILDER_INFERENCE_STUB_RECEIVER` | 17 | 15 | 2 |
| `DATA_CLASS_CONSISTENT_COPY_AND_EXPOSED_COPY_ARE_INCOMPATIBLE_ANNOTATIONS` | 2 | 0 | 2 |
| `DATA_CLASS_CONSISTENT_COPY_WRONG_ANNOTATION_TARGET` | 2 | 0 | 2 |
| `JVM_EXPOSE_BOXED_CANNOT_EXPOSE_SEALED_CONSTRUCTOR` | 2 | 0 | 2 |
| `MISSING_DEPENDENCY_CLASS` | 96 | 94 | 2 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 189 | 187 | 2 |
| `UNSAFE_OPERATOR_CALL` | 25 | 23 | 2 |
| `ABSTRACT_MEMBER_INCORRECTLY_DELEGATED_ERROR` | 1 | 0 | 1 |
| `ABSTRACT_SUPER_CALL` | 22 | 21 | 1 |
| `ARGUMENT_PASSED_TWICE` | 16 | 15 | 1 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 113 | 1 |
| `CANNOT_CHECK_FOR_ERASED` | 33 | 32 | 1 |
| `COMPANION_BLOCK_MEMBER_EXTENSION` | 1 | 0 | 1 |
| `COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR` | 1 | 0 | 1 |
| `FORBIDDEN_VARARG_PARAMETER_TYPE` | 23 | 22 | 1 |
| `INAPPLICABLE_JVM_NAME` | 13 | 12 | 1 |
| `INAPPLICABLE_LATEINIT_MODIFIER` | 65 | 64 | 1 |
| `INAPPLICABLE_OPERATOR_MODIFIER` | 146 | 145 | 1 |
| `INAPPLICABLE_TARGET_ON_PROPERTY` | 22 | 21 | 1 |
| `INLINE_PROPERTY_WITH_BACKING_FIELD_DEPRECATION_ERROR` | 1 | 0 | 1 |
| `INNER_CLASS_INSIDE_VALUE_CLASS` | 3 | 2 | 1 |
| `INTERFACE_AS_FUNCTION` | 18 | 17 | 1 |
| `JVM_STATIC_NOT_IN_OBJECT_OR_COMPANION` | 10 | 9 | 1 |
| `MISSING_DEPENDENCY_SUPERCLASS` | 14 | 13 | 1 |
| `NAMED_PARAMETER_NOT_FOUND` | 30 | 29 | 1 |
| `NON_PUBLIC_CALL_FROM_PUBLIC_INLINE` | 90 | 89 | 1 |
| `NO_VALUE_FOR_PARAMETER` | 179 | 178 | 1 |
| `OPT_IN_USAGE_ERROR` | 103 | 102 | 1 |
| `PARENTHESIZED_PACKAGE_QUALIFIER_ERROR` | 1 | 0 | 1 |
| `RECURSIVE_TYPEALIAS_EXPANSION` | 16 | 15 | 1 |
| `RETURN_NOT_ALLOWED` | 64 | 63 | 1 |
| `THROWS_IN_ANNOTATION_ERROR` | 1 | 0 | 1 |
| `TYPEALIAS_EXPANDS_TO_COMPILER_REQUIRED_ANNOTATION_ERROR` | 10 | 9 | 1 |
| `UNSAFE_CALL` | 724 | 723 | 1 |
| `UNSUPPORTED` | 164 | 163 | 1 |
| `VALUE_CLASS_CONSTRUCTOR_NOT_FINAL_READ_ONLY_PARAMETER` | 8 | 7 | 1 |
| `WRONG_MODIFIER_TARGET` | 399 | 398 | 1 |

### Missed errors by cause

Why kc reports no error on the line of an expected one, the first that applies: *accepted*, it compiled the test; *environment*, the test has no `WITH_STDLIB`, which gives kotlinc the test infrastructure's minimal standard library, and the error is an unsigned literal, a name, index operator or package that only the full one, which kc gets, declares (`println`, `listOf`, `MutableMap.set`, `kotlin.math`), or the test has no `FULL_JDK`, which gives kotlinc the mock JDK, and the error is an import of a package that only the real one has (`java.util.function`); *syntax-error*, kc's parser rejected the code, and kc checked it as recovered from kotlinc's grammar, and the error is in a statement or declaration that recovery left out; *module-not-compiled*, the error is in a module after one that failed, which isn't compiled; *nearby*, kc reported an error within 3 lines of it on a line the markup expects none on (most likely the error, at another position); *missing-check*, none of those.

| Cause | Missed | Share | Most missed |
|:---|---:|---:|:---|
| accepted | 127 | 40.2% | `UNSUPPORTED_FEATURE` 23, `UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR` 13, `NON_MODIFIER_FORM_FOR_BUILT_IN_SUSPEND` 11, `UNRESOLVED_REFERENCE` 10, `ARGUMENT_TYPE_MISMATCH` 8 |
| environment | 6 | 1.9% | `UNRESOLVED_IMPORT` 3, `UNRESOLVED_REFERENCE` 3 |
| syntax-error | 6 | 1.9% | `UNRESOLVED_REFERENCE` 3, `COMPANION_BLOCK_MEMBER_EXTENSION` 1, `RETURN_NOT_ALLOWED` 1, `RETURN_TYPE_MISMATCH` 1 |
| module-not-compiled | 0 | 0.0% |  |
| nearby | 32 | 10.1% | `CONFLICTING_JVM_DECLARATIONS` 10, `UNRESOLVED_REFERENCE` 5, `ACCIDENTAL_OVERRIDE` 3, `REPEATED_ANNOTATION` 3, `INVISIBLE_REFERENCE` 2 |
| missing-check | 145 | 45.9% | `UNRESOLVED_REFERENCE` 21, `CONTRACT_NOT_ALLOWED` 17, `ERROR_IN_CONTRACT_DESCRIPTION` 15, `ARGUMENT_TYPE_MISMATCH` 7, `IMPLEMENTATION_BY_DELEGATION_WITH_DIFFERENT_GENERIC_SIGNATURE_ERROR` 6 |

### Errors by name

kc reports 22345 of the 23886 expected errors (93.5%) on their lines under kotlinc's names, and 1225 (5.2% of those it reports on their lines) under other names: the error is found, but called something else, or kc reports another error first. [diagnostics-misnamed.tsv](diagnostics-misnamed.tsv) lists each expected error kc doesn't report under its name, with the names kc reports on its line.

Of those, 457 are *secondary*: each of kc's errors on the line is another diagnostic the line expects, so kc found the line's error but not this one, which kotlinc reports as well, most often as a consequence of the first. 670 are *other name*: none of kc's errors on the line is expected there, so kc called the error something else or reported another first. 98 are *mixed*.

| Kind | Errors | Most often |
|:---|---:|:---|
| secondary | 457 | `UNRESOLVED_REFERENCE` 75, `ARGUMENT_TYPE_MISMATCH` 50, `CANNOT_INFER_PARAMETER_TYPE` 35, `AMBIGUOUS_ANNOTATION_ARGUMENT` 22, `UNRESOLVED_REFERENCE_WRONG_RECEIVER` 10 |
| other name | 670 | `PLACEHOLDER_PROJECTION_IN_TYPEREF` 50, `UNRESOLVED_REFERENCE` 36, `LEADING_WHITESPACE_REQUIRED` 34, `ARGUMENT_TYPE_MISMATCH` 33, `NONE_APPLICABLE` 29 |
| mixed | 98 | `LEADING_WHITESPACE_REQUIRED` 13, `NULL_FOR_NONNULL_TYPE` 10, `CANNOT_INFER_PARAMETER_TYPE` 7, `TRAILING_WHITESPACE_REQUIRED` 6, `INAPPLICABLE_CANDIDATE` 4 |

The diagnostics kc reports most often under other names:

| Diagnostic | Expected | Reported | Named | Other name |
|:---|---:|---:|---:|---:|
| `UNRESOLVED_REFERENCE` | 2726 | 2684 | 2569 | 115 |
| `ARGUMENT_TYPE_MISMATCH` | 1591 | 1575 | 1490 | 85 |
| `CANNOT_INFER_PARAMETER_TYPE` | 688 | 683 | 623 | 60 |
| `PLACEHOLDER_PROJECTION_IN_TYPEREF` | 53 | 53 | 0 | 53 |
| `LEADING_WHITESPACE_REQUIRED` | 47 | 47 | 0 | 47 |
| `NONE_APPLICABLE` | 165 | 165 | 128 | 37 |
| `TRAILING_WHITESPACE_REQUIRED` | 28 | 28 | 0 | 28 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 262 | 262 | 234 | 28 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | 120 | 120 | 94 | 26 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | 33 | 33 | 8 | 25 |
| `UNSUPPORTED_FEATURE` | 56 | 33 | 9 | 24 |
| `AMBIGUOUS_ANNOTATION_ARGUMENT` | 23 | 23 | 0 | 23 |
| `INAPPLICABLE_CANDIDATE` | 133 | 130 | 110 | 20 |
| `RETURN_TYPE_MISMATCH` | 434 | 430 | 410 | 20 |
| `NO_VALUE_FOR_PARAMETER` | 179 | 178 | 160 | 18 |
| `NESTED_CLASS_NOT_ALLOWED_IN_LOCAL_ERROR` | 16 | 16 | 0 | 16 |
| `INVISIBLE_REFERENCE` | 531 | 528 | 513 | 15 |
| `NULL_FOR_NONNULL_TYPE` | 278 | 278 | 263 | 15 |
| `SMARTCAST_IMPOSSIBLE` | 187 | 187 | 172 | 15 |
| `TYPE_INTERSECTION_AS_REIFIED_ERROR` | 27 | 27 | 13 | 14 |
| `COMPONENT_FUNCTION_RETURN_TYPE_MISMATCH` | 13 | 13 | 0 | 13 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 89 | 89 | 76 | 13 |
| `TOO_MANY_ARGUMENTS` | 120 | 120 | 109 | 11 |
| `MEMBER_PROJECTED_OUT` | 50 | 50 | 41 | 9 |
| `SYNTAX` | 951 | 951 | 942 | 9 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 195 | 195 | 187 | 8 |
| `ASSIGNMENT_TYPE_MISMATCH` | 114 | 113 | 105 | 8 |
| `CANNOT_INFER_IT_PARAMETER_TYPE` | 8 | 8 | 0 | 8 |
| `CANNOT_INFER_VALUE_PARAMETER_TYPE` | 92 | 92 | 84 | 8 |
| `INITIALIZER_TYPE_MISMATCH` | 439 | 436 | 428 | 8 |
| `UNSAFE_CALL` | 724 | 723 | 715 | 8 |
| `UNSUPPORTED` | 164 | 163 | 155 | 8 |
| `WRONG_MODIFIER_CONTAINING_DECLARATION` | 66 | 66 | 58 | 8 |
| `WRONG_MODIFIER_TARGET` | 399 | 398 | 390 | 8 |
| `CANNOT_INFER_RECEIVER_PARAMETER_TYPE` | 8 | 8 | 1 | 7 |
| `CONST_VAL_WITH_CONTROL_FLOW_IN_INITIALIZER` | 7 | 7 | 0 | 7 |
| `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 163 | 163 | 156 | 7 |
| `NOT_FUNCTION_AS_OPERATOR` | 34 | 31 | 24 | 7 |
| `UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR` | 20 | 7 | 0 | 7 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS` | 155 | 155 | 148 | 7 |

What kc reports instead, by the expected error and kc's names of the errors on its line (`-` for an error kc doesn't name):

| Expected | kc | Count |
|:---|:---|---:|
| `UNRESOLVED_REFERENCE` | `SYNTAX` | 38 |
| `PLACEHOLDER_PROJECTION_IN_TYPEREF` | `UNRESOLVED_REFERENCE` | 34 |
| `LEADING_WHITESPACE_REQUIRED` | `UNSUPPORTED` | 33 |
| `ANONYMOUS_FUNCTION_WITH_NAME` | `SYNTAX` | 25 |
| `NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION` | `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 24 |
| `TRAILING_WHITESPACE_REQUIRED` | `UNSUPPORTED` | 22 |
| `AMBIGUOUS_ANNOTATION_ARGUMENT` | `ARGUMENT_TYPE_MISMATCH` | 18 |
| `PLACEHOLDER_PROJECTION_IN_TYPEREF` | `UNDERSCORE_USAGE_WITHOUT_BACKTICKS,UNRESOLVED_REFERENCE` | 17 |
| `NESTED_CLASS_NOT_ALLOWED_IN_LOCAL_ERROR` | `NESTED_CLASS_NOT_ALLOWED,WRONG_MODIFIER_CONTAINING_DECLARATION` | 16 |
| `ARGUMENT_TYPE_MISMATCH` | `RETURN_TYPE_MISMATCH` | 14 |
| `NONE_APPLICABLE` | `UNRESOLVED_REFERENCE` | 14 |
| `COMPONENT_FUNCTION_RETURN_TYPE_MISMATCH` | `INITIALIZER_TYPE_MISMATCH` | 13 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE` | 12 |
| `ARGUMENT_TYPE_MISMATCH` | `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 11 |
| `TYPE_INTERSECTION_AS_REIFIED_ERROR` | `TYPE_PARAMETER_AS_REIFIED` | 10 |
| `CANNOT_INFER_PARAMETER_TYPE` | `UNRESOLVED_REFERENCE` | 9 |
| `LEADING_WHITESPACE_REQUIRED` | `UNRESOLVED_REFERENCE,UNSUPPORTED` | 9 |
| `ARGUMENT_TYPE_MISMATCH` | `CANNOT_INFER_PARAMETER_TYPE` | 8 |
| `MEMBER_PROJECTED_OUT` | `ARGUMENT_TYPE_MISMATCH` | 8 |
| `NULL_FOR_NONNULL_TYPE` | `INAPPLICABLE_CANDIDATE,UPPER_BOUND_VIOLATED` | 8 |
| `UNRESOLVED_REFERENCE` | `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | 8 |
| `CONST_VAL_WITH_CONTROL_FLOW_IN_INITIALIZER` | `CONST_VAL_WITH_NON_CONST_INITIALIZER` | 7 |
| `INVISIBLE_REFERENCE` | `UNRESOLVED_REFERENCE` | 7 |
| `CANNOT_INFER_PARAMETER_TYPE` | `ARGUMENT_TYPE_MISMATCH` | 6 |
| `NONE_APPLICABLE` | `UNSAFE_CALL` | 6 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `UNRESOLVED_REFERENCE` | 6 |
| `UNSUPPORTED_FEATURE` | `WRONG_MODIFIER_TARGET` | 6 |
| `WRONG_MODIFIER_CONTAINING_DECLARATION` | `WRONG_MODIFIER_TARGET` | 6 |
| `ADAPTED_CALLABLE_REFERENCE_AGAINST_REFLECTION_TYPE` | `INITIALIZER_TYPE_MISMATCH` | 5 |
| `CANNOT_INFER_PARAMETER_TYPE` | `BUILDER_INFERENCE_STUB_RECEIVER` | 5 |
| `CANNOT_INFER_PARAMETER_TYPE` | `OVERLOAD_RESOLUTION_AMBIGUITY,UNRESOLVED_REFERENCE` | 5 |
| `CANNOT_INFER_PARAMETER_TYPE` | `TOO_MANY_ARGUMENTS` | 5 |
| `NOT_FUNCTION_AS_OPERATOR` | `UNRESOLVED_REFERENCE` | 5 |
| `TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM` | `ANNOTATION_ARGUMENT_MUST_BE_CONST` | 5 |
| `UNRESOLVED_REFERENCE` | `ARGUMENT_TYPE_MISMATCH` | 5 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | `CANNOT_INFER_PARAMETER_TYPE` | 5 |
| `ANNOTATION_ARGUMENT_MUST_BE_CONST` | `UNRESOLVED_REFERENCE` | 4 |
| `ANNOTATION_ON_SUPERCLASS_ERROR` | `WRONG_ANNOTATION_TARGET_WITH_USE_SITE_TARGET` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NONE_APPLICABLE` | 4 |
| `ARGUMENT_TYPE_MISMATCH` | `NO_VALUE_FOR_PARAMETER` | 4 |
| *492 more* | | |

## Errors kotlinc doesn't report

kc's errors on lines where the markup expects no diagnostic, in the tests it checked, by their names, or by their messages with names replaced by _ for those kc doesn't name. Not those of an error the test's `DIAGNOSTICS` directive switches off, which kotlinc reports too, as far as kc's messages name it. In a test kotlinc compiles, one is a false error; in one it rejects, it can also be the same error on another line, or one kotlinc doesn't report after a first.

| Error | Count |
|:---|---:|
| `UNRESOLVED_REFERENCE` | 106 |
| `UNSAFE_CALL` | 77 |
| `CANNOT_INFER_PARAMETER_TYPE` | 49 |
| `ARGUMENT_TYPE_MISMATCH` | 44 |
| `REDECLARATION` | 19 |
| `INITIALIZER_TYPE_MISMATCH` | 18 |
| `OVERLOAD_RESOLUTION_AMBIGUITY` | 15 |
| `RETURN_TYPE_MISMATCH` | 15 |
| `CONFLICTING_JVM_DECLARATIONS` | 12 |
| `UNSAFE_OPERATOR_CALL` | 9 |
| `NO_ELSE_IN_WHEN` | 8 |
| `SMARTCAST_IMPOSSIBLE` | 8 |
| `ABSTRACT_MEMBER_NOT_IMPLEMENTED` | 6 |
| `CAPTURED_VAL_INITIALIZATION` | 6 |
| `CONDITION_TYPE_MISMATCH` | 6 |
| `UNRESOLVED_REFERENCE_WRONG_RECEIVER` | 6 |
| `UNSAFE_IMPLICIT_INVOKE_CALL` | 6 |
| `NONE_APPLICABLE` | 5 |
| `NULL_FOR_NONNULL_TYPE` | 5 |
| `UNRESOLVED_IMPORT` | 5 |
| `VAL_REASSIGNMENT` | 5 |
| `BREAK_OR_CONTINUE_JUMPS_ACROSS_FUNCTION_BOUNDARY` | 4 |
| `EXTENDING_AN_ANNOTATION_CLASS_ERROR` | 4 |
| `NOTHING_TO_OVERRIDE` | 4 |
| `NO_VALUE_FOR_PARAMETER` | 4 |
| `REPEATED_ANNOTATION` | 4 |
| `USAGE_IS_NOT_INLINABLE` | 4 |
| `ACCIDENTAL_OVERRIDE` | 3 |
| `ASSIGNMENT_TYPE_MISMATCH` | 3 |
| `DELEGATE_SPECIAL_FUNCTION_MISSING` | 3 |
| *50 more* | |

## Unsupported features

By the features the parser (with error recovery) and the checker found. A test counts for each.

| Feature | Tests | Only blocker | Examples |
|:---|---:|---:|:---|
| `companion block` | 1 | 1 | `tests/companionBlocks/implicitInvokeLfDisabled.kt` |

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it.

| Step | Feature | Tests unblocked | Total |
|---:|:---|---:|---:|
| 1 | `companion block` | 1 | 1 |

## Warnings

Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports 4249 of the 4462 warnings the tests expect (95.2%) on their lines, and 25 warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.

Of the 125 warnings kc reports, 79 are on every line the tests expect them and nowhere else; the table lists the other 46.

| Warning kc reports | Expected | On their lines | Elsewhere |
|:---|---:|---:|---:|
| `RETURN_VALUE_NOT_USED` | 408 | 408 | 3 |
| `DEPRECATION` | 205 | 203 | 3 |
| `UNREACHABLE_CODE` | 162 | 161 | 0 |
| `UNUSED_EXPRESSION` | 152 | 151 | 0 |
| `USELESS_IS_CHECK` | 137 | 134 | 0 |
| `UNNECESSARY_NOT_NULL_ASSERTION` | 121 | 120 | 0 |
| `UNNECESSARY_SAFE_CALL` | 107 | 105 | 0 |
| `ERROR_SUPPRESSION` | 104 | 103 | 0 |
| `SENSELESS_COMPARISON` | 95 | 92 | 0 |
| `UNCHECKED_CAST` | 92 | 91 | 0 |
| `USELESS_CAST` | 92 | 90 | 0 |
| `CAST_NEVER_SUCCEEDS` | 89 | 88 | 0 |
| `OPT_IN_USAGE` | 83 | 80 | 0 |
| `FINAL_UPPER_BOUND` | 76 | 73 | 0 |
| `EXTENSION_SHADOWED_BY_MEMBER` | 75 | 73 | 0 |
| `PLATFORM_CLASS_MAPPED_TO_KOTLIN` | 62 | 60 | 0 |
| `IMPOSSIBLE_IS_CHECK_WARNING` | 60 | 59 | 0 |
| `TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 60 | 56 | 0 |
| `NO_TAIL_CALLS_FOUND` | 52 | 49 | 0 |
| `USELESS_ELVIS` | 50 | 47 | 0 |
| `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` | 49 | 43 | 0 |
| `REDUNDANT_PROJECTION` | 49 | 49 | 3 |
| `NO_REFLECTION_IN_CLASS_PATH` | 37 | 36 | 1 |
| `UNUSED_VARIABLE` | 35 | 35 | 10 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 32 | 30 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` | 32 | 23 | 2 |
| `REDUNDANT_ELSE_IN_WHEN` | 30 | 28 | 0 |
| `NON_TAIL_RECURSIVE_CALL` | 25 | 24 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 25 | 22 | 2 |
| `REDUNDANT_VISIBILITY_MODIFIER` | 23 | 20 | 0 |
| `INFERRED_TYPE_VARIABLE_INTO_POSSIBLE_EMPTY_INTERSECTION` | 19 | 16 | 0 |
| `DIVISION_BY_ZERO` | 18 | 16 | 0 |
| `DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES` | 16 | 15 | 0 |
| `EQUALITY_NOT_APPLICABLE_WARNING` | 16 | 15 | 0 |
| `ARRAY_EQUALITY_OPERATOR_CAN_BE_REPLACED_WITH_CONTENT_EQUALS` | 13 | 12 | 0 |
| `TAIL_RECURSION_IN_TRY_IS_NOT_SUPPORTED` | 12 | 12 | 1 |
| `WRONG_INVOCATION_KIND` | 12 | 10 | 0 |
| `LABEL_NAME_CLASH` | 9 | 1 | 0 |
| `FORBIDDEN_IDENTITY_EQUALS_WARNING` | 8 | 7 | 0 |
| `REDUNDANT_EXPLICIT_BACKING_FIELD` | 7 | 6 | 0 |
| `UNNECESSARY_LATEINIT` | 7 | 5 | 0 |
| `REDUNDANT_SPREAD_OPERATOR_IN_NAMED_FORM_IN_ANNOTATION` | 6 | 5 | 0 |
| `NEWER_VERSION_IN_SINCE_KOTLIN` | 3 | 2 | 0 |
| `OVERLOADS_WITHOUT_DEFAULT_ARGUMENTS` | 3 | 2 | 0 |
| `REDUNDANT_RETURN` | 3 | 2 | 0 |
| `TYPE_ARGUMENTS_REDUNDANT_IN_SUPER_QUALIFIER` | 3 | 2 | 0 |

The warnings the tests expect that kc doesn't report, as a backlog.

| Warning | Count |
|:---|---:|
| `ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR` | 24 |
| `RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED` | 16 |
| `DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING` | 12 |
| `WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA` | 10 |
| `DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING` | 9 |
| `UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE` | 8 |
| `CLASS_LITERAL_LHS_NOT_A_CLASS_WARNING` | 6 |
| `JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER` | 5 |
| `NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE_WARNING` | 5 |
| `INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING` | 3 |
| `SMARTCAST_TO_TYPE_VARIABLE` | 3 |
| `MISSING_DEPENDENCY_CLASS_IN_PARAMETER_WITH_DEFAULT_VALUE` | 2 |
| `NULLABILITY_MISMATCH_BASED_ON_EXPLICIT_TYPE_ARGUMENTS_FOR_JAVA` | 2 |
| `REDUNDANT_ANNOTATION` | 2 |
| `TYPE_ARGUMENTS_NOT_ALLOWED_WARNING` | 2 |
| `WRONG_NUMBER_OF_TYPE_ARGUMENTS_IN_GET_CLASS_WARNING` | 2 |
| `CANNOT_CHANGE_ACCESS_PRIVILEGE_WARNING` | 1 |
| `CANNOT_INFER_VISIBILITY_WARNING` | 1 |
| `EXPANSIVE_INHERITANCE_IN_JAVA` | 1 |
| `FINITE_BOUNDS_VIOLATION_IN_JAVA` | 1 |
| `K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY` | 1 |
| `MUTABLE_PROPERTY_WITH_CAPTURED_TYPE` | 1 |
| `TYPE_INTERSECTION_AS_REIFIED_DEPRECATION_WARNING` | 1 |
| `TYPE_PARAMETER_AS_REIFIED_DEPRECATION_WARNING` | 1 |
| `WRAPPED_LHS_IN_ASSIGNMENT_WARNING` | 1 |

