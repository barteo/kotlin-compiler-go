# Kotlin's box tests on kc

The box tests of JetBrains/kotlin v2.5.0-RC2 (`compiler/testData/codegen/box`), each compiled by kc and run: its `box()` must return `"OK"`. `bench/kotlin-tests.sh box` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.

Of 7740 test files, 1000 are skipped and 6740 run. 6703 pass (99.5%).

| Result | Tests | Share |
|:---|---:|---:|
| pass | 6703 | 99.5% |
| parse/unsupported | 10 | 0.1% |
| check error | 15 | 0.2% |
| crash | 1 | 0.0% |
| codegen error | 0 | 0.0% |
| VerifyError | 1 | 0.0% |
| linkage error | 0 | 0.0% |
| exception | 3 | 0.0% |
| wrong result | 7 | 0.1% |
| timeout | 0 | 0.0% |

## Skipped

Tests for other backends, that kotlinc's JVM backend ignores, or that need what the harness doesn't do: language features off by default, compiler options, Java sources, or modules other than plain dependencies.

| Reason | Tests | Examples |
|:---|---:|:---|
| `LANGUAGE` | 642 | `annotations/instances/multiplatformInstantiation.kt`, `arithmetic/division.kt` |
| `TARGET_BACKEND: WASM` | 121 | `casts/kt73931.kt`, `casts/wasmCastMessages.kt` |
| `IGNORE_BACKEND: JVM_IR` | 52 | `binaryOp/call.kt`, `binaryOp/callNullable.kt` |
| `TARGET_BACKEND: JS_IR, JS_IR_ES6` | 37 | `builtins/stringTemplateWithValueOf.kt`, `casts/functions/isFunKSmallJS.kt` |
| `TARGET_BACKEND: JS_IR` | 35 | `bridges/jsName.kt`, `bridges/jsNative.kt` |
| `TARGET_BACKEND: NATIVE` | 33 | `annotations/nativeThrows.kt`, `argumentOrder/varargAndDefaultParameters_ForNative.kt` |
| `DONT_TARGET_EXACT_BACKEND: JVM_IR` | 28 | `associatedObjects/associatedObjectNested.kt`, `associatedObjects/findAssociatedObject.kt` |
| `FREE_COMPILER_ARGS` | 20 | `basics/kt7972.kt`, `basics/unchecked_cast11.kt` |
| `Java sources` | 12 | `constants/numberLiteralCoercionToInferredType.kt`, `fakeOverride/kt40180.kt` |
| `API_VERSION` | 10 | `delegatedProperty/beforeDeclarationContainerOptimization.kt`, `volatile/volatileBool.kt` |
| `LAMBDAS: CLASS` | 4 | `functions/functionNtoString.kt`, `functions/functionNtoStringGeneric.kt` |
| `ALLOW_KOTLIN_PACKAGE` | 2 | `annotations/intrinsicConstEvaluationInSources.kt`, `package/packageLocalClassNotImportedWithDefaultImport.kt` |
| `ASSERTIONS_MODE` | 2 | `assert/alwaysDisable.kt`, `assert/alwaysEnable.kt` |
| `TARGET_BACKEND: WASM_JS` | 1 | `casts/wasmCastMessagesWasmJs.kt` |
| `needs a JDK before 21` | 1 | `extensionFunctions/kt475.kt` |

## By directory

*Bad bytecode* is VerifyError and linkage errors; *wrong* is a wrong result, an exception or a timeout.

| Directory | Run | Pass | Unsupported | Check error | Crash | Bad bytecode | Wrong |
|:---|---:|---:|---:|---:|---:|---:|---:|
| ranges | 805 | 805 | 0 | 0 | 0 | 0 | 0 |
| inlineClasses | 787 | 786 | 0 | 1 | 0 | 0 | 0 |
| coroutines | 511 | 511 | 0 | 0 | 0 | 0 | 0 |
| callableReference | 309 | 304 | 0 | 1 | 0 | 0 | 4 |
| inference | 208 | 208 | 0 | 0 | 0 | 0 | 0 |
| controlStructures | 159 | 159 | 0 | 0 | 0 | 0 | 0 |
| delegatedProperty | 155 | 155 | 0 | 0 | 0 | 0 | 0 |
| bridges | 140 | 140 | 0 | 0 | 0 | 0 | 0 |
| inline | 139 | 138 | 1 | 0 | 0 | 0 | 0 |
| properties | 124 | 124 | 0 | 0 | 0 | 0 | 0 |
| classes | 120 | 120 | 0 | 0 | 0 | 0 | 0 |
| objects | 117 | 116 | 0 | 0 | 0 | 1 | 0 |
| closures | 108 | 108 | 0 | 0 | 0 | 0 | 0 |
| functions | 106 | 106 | 0 | 0 | 0 | 0 | 0 |
| when | 106 | 103 | 0 | 0 | 0 | 0 | 3 |
| enum | 105 | 105 | 0 | 0 | 0 | 0 | 0 |
| primitiveTypes | 99 | 99 | 0 | 0 | 0 | 0 | 0 |
| defaultArguments | 82 | 82 | 0 | 0 | 0 | 0 | 0 |
| arrays | 79 | 79 | 0 | 0 | 0 | 0 | 0 |
| compileKotlinAgainstKotlin | 79 | 79 | 0 | 0 | 0 | 0 | 0 |
| regressions | 75 | 75 | 0 | 0 | 0 | 0 | 0 |
| contextParameters | 70 | 70 | 0 | 0 | 0 | 0 | 0 |
| casts | 68 | 68 | 0 | 0 | 0 | 0 | 0 |
| diagnostics | 61 | 61 | 0 | 0 | 0 | 0 | 0 |
| evaluate | 56 | 43 | 0 | 10 | 0 | 0 | 3 |
| dataClasses | 53 | 53 | 0 | 0 | 0 | 0 | 0 |
| annotations | 52 | 52 | 0 | 0 | 0 | 0 | 0 |
| extensionFunctions | 52 | 52 | 0 | 0 | 0 | 0 | 0 |
| inlineEvaluationOrder | 52 | 52 | 0 | 0 | 0 | 0 | 0 |
| innerNested | 52 | 52 | 0 | 0 | 0 | 0 | 0 |
| reflection | 52 | 50 | 1 | 0 | 1 | 0 | 0 |
| funInterface | 49 | 49 | 0 | 0 | 0 | 0 | 0 |
| reified | 47 | 47 | 0 | 0 | 0 | 0 | 0 |
| unsignedTypes | 44 | 44 | 0 | 0 | 0 | 0 | 0 |
| versionOverloads | 43 | 41 | 0 | 2 | 0 | 0 | 0 |
| boxingOptimization | 41 | 41 | 0 | 0 | 0 | 0 | 0 |
| ir | 41 | 41 | 0 | 0 | 0 | 0 | 0 |
| delegation | 40 | 40 | 0 | 0 | 0 | 0 | 0 |
| localClasses | 40 | 40 | 0 | 0 | 0 | 0 | 0 |
| strings | 40 | 40 | 0 | 0 | 0 | 0 | 0 |
| ieee754 | 39 | 39 | 0 | 0 | 0 | 0 | 0 |
| super | 39 | 39 | 0 | 0 | 0 | 0 | 0 |
| syntheticAccessors | 39 | 39 | 0 | 0 | 0 | 0 | 0 |
| function | 37 | 37 | 0 | 0 | 0 | 0 | 0 |
| smartCasts | 36 | 36 | 0 | 0 | 0 | 0 | 0 |
| operatorConventions | 35 | 35 | 0 | 0 | 0 | 0 | 0 |
| traits | 34 | 34 | 0 | 0 | 0 | 0 | 0 |
| typealias | 34 | 34 | 0 | 0 | 0 | 0 | 0 |
| typeErasure | 32 | 32 | 0 | 0 | 0 | 0 | 0 |
| extensionProperties | 31 | 31 | 0 | 0 | 0 | 0 | 0 |
| basics | 30 | 30 | 0 | 0 | 0 | 0 | 0 |
| secondaryConstructors | 30 | 30 | 0 | 0 | 0 | 0 | 0 |
| try | 27 | 27 | 0 | 0 | 0 | 0 | 0 |
| increment | 26 | 26 | 0 | 0 | 0 | 0 | 0 |
| initializers | 26 | 26 | 0 | 0 | 0 | 0 | 0 |
| fir | 25 | 25 | 0 | 0 | 0 | 0 | 0 |
| fp | 25 | 25 | 0 | 0 | 0 | 0 | 0 |
| specialBuiltins | 25 | 25 | 0 | 0 | 0 | 0 | 0 |
| finally | 24 | 24 | 0 | 0 | 0 | 0 | 0 |
| intrinsics | 23 | 23 | 0 | 0 | 0 | 0 | 0 |
| sam | 22 | 22 | 0 | 0 | 0 | 0 | 0 |
| binaryOp | 21 | 21 | 0 | 0 | 0 | 0 | 0 |
| boxing | 21 | 21 | 0 | 0 | 0 | 0 | 0 |
| lambda | 21 | 21 | 0 | 0 | 0 | 0 | 0 |
| contracts | 20 | 20 | 0 | 0 | 0 | 0 | 0 |
| controlflow | 20 | 20 | 0 | 0 | 0 | 0 | 0 |
| wasmStringSwitch | 20 | 20 | 0 | 0 | 0 | 0 | 0 |
| platformTypes | 19 | 19 | 0 | 0 | 0 | 0 | 0 |
| bce | 18 | 18 | 0 | 0 | 0 | 0 | 0 |
| lazyCodegen | 18 | 18 | 0 | 0 | 0 | 0 | 0 |
| suspendConversion | 18 | 18 | 0 | 0 | 0 | 0 | 0 |
| vararg | 18 | 18 | 0 | 0 | 0 | 0 | 0 |
| inlineSizeReduction | 17 | 17 | 0 | 0 | 0 | 0 | 0 |
| safeCall | 17 | 17 | 0 | 0 | 0 | 0 | 0 |
| directInvokeOptimization | 16 | 16 | 0 | 0 | 0 | 0 | 0 |
| escapeAnalysis | 16 | 16 | 0 | 0 | 0 | 0 | 0 |
| argumentOrder | 15 | 15 | 0 | 0 | 0 | 0 | 0 |
| fakeOverride | 15 | 15 | 0 | 0 | 0 | 0 | 0 |
| innerClass | 15 | 14 | 0 | 1 | 0 | 0 | 0 |
| jsAstOptimizations | 15 | 15 | 0 | 0 | 0 | 0 | 0 |
| unit | 15 | 15 | 0 | 0 | 0 | 0 | 0 |
| labels | 13 | 13 | 0 | 0 | 0 | 0 | 0 |
| branching | 12 | 12 | 0 | 0 | 0 | 0 | 0 |
| classDelegation | 12 | 12 | 0 | 0 | 0 | 0 | 0 |
| constants | 12 | 12 | 0 | 0 | 0 | 0 | 0 |
| elvis | 12 | 12 | 0 | 0 | 0 | 0 | 0 |
| privateConstructors | 12 | 12 | 0 | 0 | 0 | 0 | 0 |
| inlineArgsInPlace | 11 | 11 | 0 | 0 | 0 | 0 | 0 |
| lateinit | 11 | 11 | 0 | 0 | 0 | 0 | 0 |
| package | 11 | 11 | 0 | 0 | 0 | 0 | 0 |
| arithmetic | 10 | 10 | 0 | 0 | 0 | 0 | 0 |
| localClass | 10 | 10 | 0 | 0 | 0 | 0 | 0 |
| lower | 9 | 9 | 0 | 0 | 0 | 0 | 0 |
| object | 9 | 9 | 0 | 0 | 0 | 0 | 0 |
| classLiteral | 8 | 8 | 0 | 0 | 0 | 0 | 0 |
| exceptions | 8 | 8 | 0 | 0 | 0 | 0 | 0 |
| propertyCallableReference | 8 | 8 | 0 | 0 | 0 | 0 | 0 |
| sealed | 8 | 8 | 0 | 0 | 0 | 0 | 0 |
| statics | 8 | 8 | 0 | 0 | 0 | 0 | 0 |
| builtinStubMethods | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| collections | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| ktype | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| sameFileInSourceAndDependencies | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| serialization | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| topLevelInitializtion | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| typeMapping | 7 | 7 | 0 | 0 | 0 | 0 | 0 |
| destructuringDeclInLambdaParam | 6 | 6 | 0 | 0 | 0 | 0 | 0 |
| devirtualization | 6 | 6 | 0 | 0 | 0 | 0 | 0 |
| mangling | 6 | 6 | 0 | 0 | 0 | 0 | 0 |
| nullCheckOptimization | 6 | 6 | 0 | 0 | 0 | 0 | 0 |
| typeInfo | 6 | 6 | 0 | 0 | 0 | 0 | 0 |
| interfaceCallsNCasts | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| javaInterop | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| jdk | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| multiDecl | 5 | 2 | 3 | 0 | 0 | 0 | 0 |
| nameBasedDestructuring | 5 | 0 | 5 | 0 | 0 | 0 | 0 |
| storeStackBeforeInline | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| companion | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| deadCodeElimination | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| exclExcl | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| inlineClass | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| mixedNamedPosition | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| nonLocalReturns | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| objectExpression | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| unaryOp | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| underscoredTypeArguments | 4 | 4 | 0 | 0 | 0 | 0 | 0 |
| checkcastOptimization | 3 | 3 | 0 | 0 | 0 | 0 | 0 |
| cycles | 3 | 3 | 0 | 0 | 0 | 0 | 0 |
| dataObjects | 3 | 3 | 0 | 0 | 0 | 0 | 0 |
| fieldRename | 3 | 3 | 0 | 0 | 0 | 0 | 0 |
| nothingValue | 3 | 3 | 0 | 0 | 0 | 0 | 0 |
| publishedApi | 3 | 3 | 0 | 0 | 0 | 0 | 0 |
| dataflow | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| instructions | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| invokedynamic | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| kclass | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| literals | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| private | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| toArray | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| topLevelPrivate | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| compatibility | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| correctFrontendCode | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| equivalentCalls | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| expression | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| inlineStdlib | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| jvm8 | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| klib | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| localEscapeAnalysis | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| nameClashes | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| objectIntrinsics | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| optimizations | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| propertyAccess | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| returnInExpressionBody | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| rtti | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| stringTrim | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| suppressions | 1 | 1 | 0 | 0 | 0 | 0 | 0 |
| trailingComma | 1 | 1 | 0 | 0 | 0 | 0 | 0 |

## Unsupported features

Tests that use a feature kc doesn't support, or syntax its parser doesn't, by the features the parser (with error recovery) and the checker found. A test counts for each; *Only blocker* counts the tests it is the only one found in.

| Feature | Tests | Only blocker | Examples |
|:---|---:|---:|:---|
| `parse error: expected expression, found '_'` | 6 | 4 | `multiDecl/nameBasedDestructuringFullForm.kt`, `multiDecl/positionalDestructuringFullForm.kt` |
| `parse error: expected identifier, found '_'` | 5 | 2 | `inline/positionBasedDestructuring.kt`, `multiDecl/nameBasedDestructuringFullForm.kt` |
| `checker: non-reified type parameters with recursive bounds are not supported yet: _` | 1 | 1 | `reflection/typeOf/nonReifiedTypeParameters/recursiveBoundWithoutInline.kt` |
| `parse error: expected newline or '_', found '_'` | 1 | 0 | `multiDecl/positionalDestructuringShortForm.kt` |

### Greedy order

At each step, the feature that unblocks the most tests given the ones before it. A test is unblocked when every feature found in it is; it can still fail later.

| Step | Feature | Tests unblocked | Total |
|---:|:---|---:|---:|
| 1 | `parse error: expected expression, found '_'` | 4 | 4 |
| 2 | `parse error: expected identifier, found '_'` | 4 | 8 |
| 3 | `checker: non-reified type parameters with recursive bounds are not supported yet: _` | 1 | 9 |
| 4 | `parse error: expected newline or '_', found '_'` | 1 | 10 |

## Check errors

Tests kotlinc compiles that kc's checker rejects, by its first error, with names replaced by _.

| First error | Tests | Examples |
|:---|---:|:---|
| `const '_' initializer should be a constant value` | 9 | `evaluate/importAlias.kt`, `evaluate/intrinsicConst/enumName.kt` |
| `functions with '_' parameters must be final` | 2 | `versionOverloads/interfaceOverride.kt`, `versionOverloads/introducedAtFinalOverride.kt` |
| `annotation argument must be a compile-time constant` | 1 | `evaluate/serialization/intrinsicConst.kt` |
| `left-hand side of callable reference cannot be a type parameter` | 1 | `innerClass/inCallableReferenceLHSclassReference.kt` |
| `modifier '_' is incompatible with '_'` | 1 | `inlineClasses/inlineValueClassSyntax.kt` |
| `type mismatch: inferred type is _ but _ was expected` | 1 | `callableReference/varargOfUnsignedTypes.kt` |

## Crashes

kc panicked, ran out of stack or timed out, or code generation recovered from a panic. The panics name kc's innermost function.

| Panic | Tests | Examples |
|:---|---:|:---|
| `timed out` | 1 | `reflection/typeOf/nonReifiedTypeParameters/recursiveBoundWithInline.kt` |

## VerifyError

The JVM rejected a class kc wrote.

| Error | Tests | Examples |
|:---|---:|:---|
| `java.lang.VerifyError: Method expects a return value` | 1 | `objects/throwingInitializersCompanionObjects.kt` |

## Exceptions

box() threw.

| Exception | Tests | Examples |
|:---|---:|:---|
| `java.lang.NullPointerException` | 3 | `when/NoWhenBranchMatchedExceptionAfter.kt`, `when/NoWhenBranchMatchedExceptionAfterNullable.kt` |

## Wrong results

box() returned something other than `"OK"`, with numbers replaced by n.

| Result | Tests | Examples |
|:---|---:|:---|
| `Fail` | 2 | `evaluate/intrinsicConst/enumNameWithInit.kt`, `evaluate/intrinsicConst/kt58717.kt` |
| `FAIL G<Any?>: _` | 1 | `callableReference/adaptedReferences/genericVarargArrayAgainstTypeVariableBoundaries.kt` |
| `FAIL Objects.hash` | 1 | `callableReference/adaptedReferences/genericVarargArrayAgainstTypeVariableJava.kt` |
| `FAIL flatMap: _` | 1 | `callableReference/adaptedReferences/genericVarargArrayAgainstTypeVariableCallSites.kt` |
| `FAIL listOf: _` | 1 | `callableReference/adaptedReferences/genericVarargArrayAgainstTypeVariableReferencedFunctions.kt` |
| `Fail floatPositiveDivisionNaN -n != n` | 1 | `evaluate/nanBitPattern.kt` |

