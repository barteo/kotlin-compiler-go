# Unsupported Kotlin

`kc` compiles Kotlin 2 for the JVM with `kotlinc`'s ABI (see [The JVM
ABI](design.md#the-jvm-abi)). This lists what it doesn't compile, or
compiles only in part, and then, in [Differences from
kotlinc](#differences-from-kotlinc), where what it compiles differs from
`kotlinc`'s output. What isn't listed is meant to work as with `kotlinc`.
[Conformance](conformance.md) measures how far that holds on `kotlinc`'s
own tests.

## The language

- Warnings: `kc` reports `kotlinc`'s warnings by their names and
  messages, but only where the types make them certain, so that
  `-Werror` doesn't reject what `kotlinc` compiles.
  These warnings that `kotlinc` 2.5.0 reports with its default
  settings are reported only in part:
  - Those of useless type arguments (KTLC-390), in part: `kc` reports
    `TYPE_ARGUMENTS_NOT_ALLOWED_WARNING` (of a package, of a qualifier
    before a static member or a SAM constructor, and of a reified type
    parameter's class literal),
    `EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS_WARNING` (of `Unit<T>`
    and a typealias to an object) and
    `WRONG_NUMBER_OF_TYPE_ARGUMENTS_IN_GET_CLASS_WARNING`, each the
    error it becomes in Kotlin 2.6 with
    `-XXLanguage:+ForbidUselessTypeArgumentsIn26` (see below). Its own
    parser doesn't take type arguments without a call (`Unit<Int>`,
    `C<Int>.x`, `C<Int>?.x`); a file it rejects only for those is
    compiled from the tree of `kotlinc`'s grammar instead, as is
    `(x)<Int>`, a call of `x`'s `invoke` that doesn't resolve, and a
    package name with type arguments, `kotlin<Int>.annotation`, which
    is unresolved, as in `kotlinc`. In an annotation's argument, which
    that parser reads apart, it takes them, as `kotlinc`'s grammar
    does: `@A(X<Int>)`, `@A(kotlin<Int>.x.Y)`, but not a list of more
    than one, `@A(X<Int, Int>)`, which is a syntax error, as is an
    annotation's package qualifier with type arguments, `@p<Int>.q.A`.
  - Of the diagnostics that are a `_WARNING` until a language version
    makes them an `_ERROR`, `kc` reports `IMPOSSIBLE_IS_CHECK_WARNING`,
    `IMPOSSIBLE_IS_CHECK_RELYING_ON_NULL_WARNING`,
    `MULTIPLE_DEFAULTS_INHERITED_FROM_SUPERTYPES_DEPRECATION_WARNING`,
    `UPPER_BOUND_VIOLATED_IN_TYPEALIAS_EXPANSION_DEPRECATION_WARNING`,
    `UPPER_BOUND_VIOLATED_IN_LHS_OF_CLASS_LITERAL_WARNING`,
    `CLASS_LITERAL_LHS_NOT_A_CLASS_WARNING` (of a typealias written with
    type arguments), `DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING`,
    `DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING`,
    `NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE_WARNING` (not of a
    library's data class in an inline function; these three are errors,
    under their `_ERROR` names, with
    `ErrorAboutDataClassCopyVisibilityChange`),
    `TYPE_PARAMETER_AS_REIFIED_DEPRECATION_WARNING`,
    `TYPE_INTERSECTION_AS_REIFIED_DEPRECATION_WARNING`,
    `IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE` and
    `SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS` (of a primitive, a
    value class or a class annotated `@jdk.internal.ValueBased`), and,
    in part, `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING`
    and `UPPER_BOUND_VIOLATED_DEPRECATION_WARNING` (see below).
  - Of the return value checker (`-Xreturn-value-checker=check`, the
    default, or `full`), `kc` reports `RETURN_VALUE_NOT_USED`,
    `RETURN_VALUE_NOT_USED_COERCION` and
    `OVERRIDING_IGNORABLE_WITH_MUST_USE`, and reads `returnsResultOf`
    and `returnsParameter` contracts, with the conformance tests' gaps
    listed in `bench/results/`.

  Warnings that `kotlinc` 2.5.0 declares but doesn't report with its
  default settings aren't reported either.

  Of a program with a syntax error, `kc` checks what `kotlinc`'s FIR
  keeps of the broken code, but leaves out the statements and
  declarations it can't lower. Where it left something out, only the
  warnings that what is left out can't be the reason for are reported:
  those judged by the syntax and modifiers of what is kept, by literals
  alone, by the types of a declaration's header, or by two declarations
  that are both kept, such as `REDUNDANT_MODIFIER`, `FINAL_UPPER_BOUND`
  and a `USELESS_IS_CHECK` of a literal; not those of what isn't used or
  reached, of an expression's type, of what a name resolves to, or of
  overrides. That is so in the whole module if it left out a
  declaration, or code other declarations see (an inline function's
  body, a contract, an expression body or initializer whose type is
  inferred); else only in the outermost declarations whose bodies lost
  statements, with a class's whole body for an `init` block. The other
  warnings are all reported. `kotlinc`'s command line prints no
  warnings at all with an error.

  These are reported only in part:
  - The null checks, such as `UNNECESSARY_SAFE_CALL`,
    `SENSELESS_COMPARISON` and `USELESS_ELVIS`, never of a platform
    type, a type parameter or a type `kc` couldn't resolve, but
    `UNNECESSARY_SAFE_CALL` and `UNNECESSARY_NOT_NULL_ASSERTION` of a
    value that Java annotations that only warn say isn't null (see
    the next item), and of a Java collection that an annotation or
    null-marked code makes not null, which stays a platform type, being
    both the mutable collection and the read-only one: the result of a
    Java method, a Java field, or a `val` initialized with them, where
    K2's type is `(Mutable)List<T>`, and of a lambda's parameter of type
    `V` of an extension on `ConcurrentMap<K, V>` called on a
    `ConcurrentHashMap<String, Int>`, which K2 warns of as an `Int`
    until language version 2.6 (KTLC-416).
  - The warnings of the nullability that Java annotations give at the
    `warn` level (JSR-305's nicknames and defaults, androidx's
    `RecentlyNonNull` and `RecentlyNullable`, Chromium's annotations,
    jSpecify's with `-Xjspecify-annotations=warn`, and those that
    `-Xjsr305` and `-Xnullability-annotations` set to `warn`):
    `RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` only of an
    explicit receiver of a member, of an extension on a type that isn't
    nullable, of an operator or a `for` loop, and
    `TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS` only of an argument, an
    assigned value, a condition, a thrown value, and the value of a
    declaration of a type that isn't nullable. The values judged are
    calls of Java methods, reads of Java fields, and `val`s and the
    file's properties initialized with them without a declared type;
    not implicit receivers (in `with`, context arguments),
    destructuring, delegates, a generic callee's parameter of a type
    parameter, or a value `kc` smart casts. A type argument's warn-level
    nullability is judged only of a value read through a member whose
    result is the class's type parameter (`list[0]`), and one inferred
    from a lambda's result only where a `val` is initialized with the
    call, by the lambda's last expression. The warn-level nullability a
    Java method inherits from those it overrides isn't read, and a Java
    override's strict nullability is merged with that of the methods it
    overrides only by the top of its types, as is
    `WRONG_TYPE_FOR_JAVA_OVERRIDE` judged of a Kotlin override.
  - The warnings of Java collections' mutability annotations at the
    `warn` level only of a call of a mutable collection's member on a
    value they make read-only
    (`RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS`), of such
    a value passed or assigned where a mutable one is expected, or
    extended by a mutable collection's extension that has no read-only
    overload (`TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS`), and of a
    Kotlin override that returns a read-only collection where the
    method returns a mutable one (`WRONG_TYPE_FOR_JAVA_OVERRIDE`), each
    also of a lambda's parameter that a Java SAM type's annotated type
    argument types, and of a value of a type parameter captured with
    such a bound.
  - Type checks and casts, such as `USELESS_IS_CHECK`,
    `IMPOSSIBLE_IS_CHECK_WARNING`, `USELESS_CAST` and
    `CAST_NEVER_SUCCEEDS`, are judged as `kotlinc` judges them, by the
    declared type and then by its smart casts, but never where a type
    `kc` couldn't resolve is involved, and a platform operand only by
    its nullable upper bound, for `USELESS_IS_CHECK` and `USELESS_CAST`.
  - `UNCHECKED_CAST` only of a cast to a type parameter that isn't
    reified (of another type parameter's value only where it isn't
    smart cast), to a generic type from `Any` or a star-projected
    supertype, to a function type from another of its class, or to a
    generic type whose type arguments its operand's type, smart casts
    included, doesn't tell (a primitive or a `String` only where it
    isn't smart cast), judged as `kotlinc` does but only where
    that type's arguments map to the target class's type parameters
    one by one, without projections, and not of a lambda or a
    reference to an interface; of a platform operand only where its
    type arguments are all stars, as a cast of `Class.forName(name)`.
  - `REDUNDANT_ELSE_IN_WHEN` only of a `when` over a Boolean, an enum
    or a sealed class, or one exhaustive through an unguarded `is`
    check of a supertype of the subject's type, also over a Java enum
    or a Java sealed class.
  - `INCOMPATIBLE_ENUM_COMPARISON` and
    `FORBIDDEN_IDENTITY_EQUALS_WARNING` not where a platform type is
    involved, but for `FORBIDDEN_IDENTITY_EQUALS_WARNING` between two
    values of platform type parameters, judged by their bounds.
  - `EQUALITY_NOT_APPLICABLE_WARNING` of smart-cast values, not of
    enums nor an identity comparison of a value without identity, of
    unrelated types that K1 let both have subtypes, as an interface
    and a class compared with `===`, and of two values of type
    parameters whose class bounds are incompatible,
    `fun <T : Number, K : String> eq(a: T, b: K) = a == b`; not where
    one of the bounds is an enum class.
  - `UPPER_BOUND_VIOLATED_DEPRECATION_WARNING` of a typealias's
    constructor call that infers the typealias's type arguments, of a
    class in its type's type arguments, and of a call's inferred type
    argument out of a bound over its type parameter and the call's
    others, as `B : Builder<B, S>`, which K2 doesn't solve as a
    constraint, so that the call compiles, of one inferred for a call
    given too few type arguments, and of a provideDelegate's, of a
    delegate whose type is inferred with its operators, whose result
    then has no `getValue` (KT-61077). Not of a platform type, nor
    of a type parameter that `kc` approximates as a captured star, nor
    of a call `kc` reports an error of the type argument for: one out
    of a proper bound is K2's `CANNOT_INFER_PARAMETER_TYPE`, with
    `ARGUMENT_TYPE_MISMATCH` on the argument whose type puts it out of
    the bound, or on the call where it is an argument for a parameter
    of a proper type; one out of a bound over the type parameter alone,
    as `E : Enum<E>`, and one out of a proper bound in a builder's
    lambda, is named `UPPER_BOUND_VIOLATED`. Where an argument's call's
    type argument is out of such a bound by the type an outer call's
    variable is fixed to, as `K` of `select(SubInv<String>(),
    create())` for `<K : Number> create(): Inv<K>`, the error is the
    outer call's `TYPE_MISMATCH` and the argument's call has the
    warning, as in K2.
  - `INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING` and
    `INFERRED_TYPE_VARIABLE_INTO_POSSIBLE_EMPTY_INTERSECTION` of a call's
    type argument that `kc` infers as an intersection, or that only
    upper constraints and its declared bounds give, of a delegated
    property's `getValue`, and of a lambda's last call after a bare
    `return`, with Unit.
  - `REDUNDANT_EXPLICIT_BACKING_FIELD` not of a delegated property's
    field without a type.
  - `LEAKED_IN_PLACE_LAMBDA` and `WRONG_INVOCATION_KIND` not of a
    parameter used in a callable reference, a safe call or a context
    argument, nor the invocation kind where its calls are in a loop
    that jumps, a lambda that jumps, or a `when` without `else` that
    isn't exhaustive, or in a function that never returns normally but
    by a last `throw` or `TODO()` without using the parameter.
  - With `-Wextra`: `UNREACHABLE_CODE` only after a statement that
    always jumps, in the right operand of `true ||` and `false &&` and
    in the body of `while (false)`, not after a loop whose only `break`
    is in such an operand, nor the dead code of a class's
    initialization order; once for each statement, where its dead code
    starts, as `kotlinc`'s command line prints it, though the test data
    marks each range of it apart, as the arguments after one of type
    `Nothing` on a later line (`deadCode/commentsInDeadCode.kt`);
    `ASSIGNED_VALUE_IS_NEVER_READ` and
    `VARIABLE_INITIALIZER_IS_REDUNDANT` only where no statement that
    may read the value comes before it is overwritten or out of scope,
    through `if`, `when`, `try` and loops, and through a `break` or
    `continue` only where it is a statement of its own (not in an `if`
    or a `when`, nor after the value is written in the same statement),
    a catch taken as entered after any statement of the `try`, and, for
    a variable that a lambda not passed to an inline function, a local
    function or a local class reads, only before the first of them and
    outside loops, and in a lambda that only assigns it only where
    nothing reads it after the lambda; a lambda passed to an inline
    function, not for a `crossinline` parameter, runs where it is
    passed, as in `kotlinc`'s graph, its value going on in the rest of
    that statement, left to right, then after it, and to the lambda's
    start again unless a contract says it runs at most once, but not
    from a loop's condition nor past a `return@label` to the lambda
    after the write.

- Language features still experimental in Kotlin 2.5 (no
  `sinceVersion` in kotlinc's `LanguageFeature`), which `kotlinc` 2.5
  also rejects without their `-XXLanguage` flags. `kc` turns on, as
  `kotlinc` does, the name-based destructuring short form
  (`-Xname-based-destructuring=only-syntax|name-mismatch|complete`, or
  `-XXLanguage:+EnableNameBasedDestructuringShortForm` and
  `+DeprecateNameMismatchInShortDestructuringWithParentheses`) and
  explicit context arguments (`-Xexplicit-context-arguments`, or
  `-XXLanguage:+ExplicitContextArguments`) and context-sensitive
  resolution by the expected type (`-Xcontext-sensitive-resolution`, or
  `-XXLanguage:+ContextSensitiveResolutionUsingExpectedType`),
  strict equality (`-XXLanguage:+StrictEquals`), full value classes
  (`-XXLanguage:+FullValueClasses`), references to declarations with
  context parameters (`-Xcallable-references-to-contextual`, or
  `-XXLanguage:+CallableReferencesToContextual`), collection literals
  (`-Xcollection-literals`, or `-XXLanguage:+CollectionLiterals` with
  `+CollectionLiteralsBasedAnnotationResolution`), local typealiases
  (`-Xlocal-type-aliases`, or `-XXLanguage:+LocalTypeAliases`:
  `typealias` in a block or a local class, resolved where it is
  declared, with pre-release binaries, as `kotlinc` writes them), the
  constructor's visibility of a data class's `copy()`
  (`-Xconsistent-data-class-copy-visibility`, or
  `-XXLanguage:+DataClassCopyRespectsConstructorVisibility`), the errors
  of a `copy()` that exposes a non-public constructor
  (`-XXLanguage:+ErrorAboutDataClassCopyVisibilityChange`), the
  errors of useless type arguments
  (`-XXLanguage:+ForbidUselessTypeArgumentsIn26`: the KTLC-390 warnings
  are errors, and a typealias of an object written with type arguments
  as a value is the object, `val v by TObj<Int>`, as in `kotlinc`),
  the warning of escaping captured variables
  (`-XXLanguage:+ReportEscapingCapturedVariable` with `-Wextra`, and
  `-Xescaping-functions`: `ESCAPING_CAPTURED_VARIABLE` of a local `var`
  read in a lambda passed to `Thread`, `Executor.execute` and the like,
  which a write after the lambda is created, or in another lambda, may
  change while it runs; `kc` follows the code's structure, through ifs,
  whens, tries and loops, where `kotlinc` follows its control flow
  graph, so a write after a `return` or a `break` still counts) and the
  error for
  wrapped assignment targets
  (`-XXLanguage:+ForbidParenthesizedLhsInAssignments`): `(x) = v`,
  `l@ x = v`, `@A x = v` and `(x)++` report
  `WRAPPED_LHS_IN_ASSIGNMENT_ERROR` in place of the warning, and
  `(x) += v` is only `x.plusAssign(v)`, as in `kotlinc`. A `-XXLanguage` that sets a
  feature as it is by default changes nothing; one that turns on any
  other experimental feature, or turns off one that is on, fails the
  compile (`language feature X is not supported`), so the Gradle
  integration hands the module to `kotlinc`.

  Collection literals are checked and compiled as `kotlinc` 2.5 does:
  `[a, b]` calls the `operator fun of` of its expected type's class, in
  its companion object or companion block (a Java class's static `of`
  too), or the standard library's `listOf`, `setOf`, `arrayOf`,
  `intArrayOf` and the like, by its qualified name; without an expected
  type, or where `Unit` is expected (`return [1]` in a function that
  returns `Unit`), `listOf`. A literal passed to a generic or overloaded call takes
  its class from the parameter's type, or its type variable's bounds,
  after the other arguments, and makes a candidate it can't be passed to
  inapplicable; one in an `if`, `when`, elvis or `try` takes it from the
  other branches; one that ends a lambda passed to a generic call takes
  it from the call that call is an argument of,
  `select(run { [] }, setOf<Int>())`. As `kotlinc`'s postponed literals,
  those of an `if` or `when` passed to an overloaded call don't tell its
  candidates apart: `[1] + if (c) [2] else [3]` is ambiguous.
  `operator fun of` and its overloads are checked as `kotlinc` checks
  them. With
  `CollectionLiteralsBasedAnnotationResolution` alone, literals in
  annotation arguments are resolved by their expected type and others are
  `UNSUPPORTED_FEATURE`. Neither marks the classes pre-release. The checks
  differ from `kotlinc`'s in these shapes:
  - A branch of such an `if` or `when` with statements before its
    literal, `if (c) { val q = 1; [q] } else [3]` passed to overloads,
    is a `List` that no candidate takes (`NONE_APPLICABLE`), where
    `kotlinc` reports `OVERLOAD_RESOLUTION_AMBIGUITY`.
  - A callable reference in a literal for a type variable bounded by a
    fun interface isn't resolved by that bound.

  Companion blocks and companion extensions (`-Xcompanion-blocks`,
  `-Xcompanion-blocks-and-extensions`, or `-XXLanguage:+CompanionBlocks`
  and `+CompanionExtensions`) are checked as `kotlinc` 2.5 checks them:
  a block's members are statics of its class, and a companion extension
  is a static its receiver class's name calls, whose reference `C::f`
  takes no type arguments or `?` on `C` or its outer classes. `kc`
  compiles them as
  `kotlinc` does: static methods and fields of the class, an interface's
  fields in its `I$$PrivateFieldsN` classes, initialized in source order
  with the companion object's, and a companion extension a static of its
  file facade without a receiver parameter, with their metadata, which it
  reads from libraries too. It marks the classes of a program that turns
  on companion extensions pre-release, as `kotlinc` 2.5 does (companion
  blocks alone no longer do), and reports `PRE_RELEASE_CLASS` where a
  program that doesn't turn on a feature that does, companion extensions or
  rich errors, names such a class of the class path as a type, an
  annotation, a class literal, a reference or a constructor call (not as
  the qualifier of a member, where `kotlinc` reports it too). Without the
  flags, `kc` reports them as `kotlinc` 2.5 does: `UNSUPPORTED_FEATURE` on
  a block's `companion` and on the uses of its members, which are still
  declared, also those of a library's class, whose companion object's
  member of the name comes first, and a companion extension is left out
  of resolution. The checks differ
  from `kotlinc`'s in this shape: a companion block member's modifiers
  `abstract`, `open` and `override` aren't reported.

  Strict equality (`-XXLanguage:+StrictEquals`) is checked and compiled
  as `kotlinc` 2.5 does: `@EqualityBound(X::class)` on the parameter of
  an `equals` override bounds the values it can equal, an override
  without it inherits the bounds of those it overrides, and a data or
  value class's generated `equals` is bounded by its class. The body of
  such an `equals` sees its parameter as an `X`, `a == b` and
  `a.equals(b)` being true smart cast `b` to the bound of `a`'s type,
  comparisons outside the bounds are warned of
  (`EQUALITY_NOT_APPLICABLE_BY_EQUALITY_BOUNDS`,
  `EQUALITY_SUSPICIOUS_BY_EQUALITY_BOUNDS`), and the bounds' errors at
  the declaration and between overrides are reported. The `equals`
  starts with `kotlinc`'s checks, true for `this === other` and false
  for an argument that isn't an `X`, and the bound goes in the
  parameter's metadata, which `kc` reads from libraries too. `kotlinc`
  2.5 allows the feature only in its own tests: it rejects
  `-XXLanguage:+StrictEquals` on the command line, which `kc` accepts.
  StrictEqualsForStructuralClasses, which bounds data and value classes'
  `equals` without the annotation, isn't supported.

  Full value classes (`-XXLanguage:+FullValueClasses`) are checked and
  compiled as `kotlinc` 2.5 does: a `value class` without `@JvmInline`
  (and not `inline`) has any number of `val` properties in its primary
  constructor, may be `abstract` or `sealed` (and extended by value
  classes or ordinary ones, but extends only those), and `value object`
  declares a value singleton. Neither is inlined: each compiles to an
  ordinary class whose generated `equals`, `hashCode` and `toString`,
  when it is final, compare and print its constructor's properties, as
  a data class's do (without the `this === other` shortcut, and without
  `componentN` or `copy`), and whose constructor stores its properties
  before the superclass's runs, as `kotlinc`'s does. `==` of references
  calls `Intrinsics.areEqual`, as `kotlinc`'s does, so that a value's
  `equals` decides. The short destructuring form in parentheses,
  `val (x, y) = p`, reads a full value class's properties by name. The
  classes are marked value classes in their metadata, without an
  underlying property, which `kc` reads from libraries, and pre-release.
  The declaration checks are `kotlinc`'s (`VALUE_CLASS_OPEN`,
  `VALUE_CLASS_CANNOT_EXTEND_IDENTITY_CLASSES`,
  `ABSTRACT_VALUE_CLASS_CONSTRUCTOR_PROPERTY_PARAMETER`,
  `VALUE_CLASS_EMPTY_CONSTRUCTOR`, recursion through other value
  classes, and the rest), `===` on one is `FORBIDDEN_IDENTITY_EQUALS`,
  and a final one may be a `@JvmRecord`. Without the flag, `kc` reports
  `UNSUPPORTED_FEATURE` on a value class of more than one property, as
  `kotlinc` does. The checks differ from `kotlinc`'s in this shape:
  - `-XXLanguage:-ForbidValueClassRecursionViaTypeParameters` can't be
    turned off, so a full value class recursive through its type
    parameters' bounds stays an error.

  Rich errors (`-XXLanguage:+RichErrors`; `kotlinc` 2.5 marks the
  feature test-only, has no `-X` flag for it, and takes the
  `-XXLanguage` only with `-Dkotlinc.test.allow.testonly.language.features=true`)
  are checked as `kotlinc` 2.5 checks them: `error class` and
  `error object` extend `kotlin.RichError`, union types `T | E1 | E2`
  (with `kotlin.NonError`) resolve, flatten and subtype as kotlinc's,
  and `|.` calls a member of a union's non-error type. Like `kotlinc`'s
  conformance tests, a program must declare `kotlin.RichError` itself
  (`-Xallow-kotlin-package`), as the standard library doesn't yet. An
  error class or object compiles as a class that extends it, marked
  pre-release. `kotlinc`'s JVM backend fails on a union type in a
  declaration's signature (it can't write it in metadata), and `kc`
  rejects one too, with an error of its own if there are no others.
  Without the flag, `kc` reports `UNSUPPORTED_FEATURE` where `kotlinc`
  does: on the `error` modifier, a union type and `|.`. The checks differ
  from `kotlinc`'s in these shapes:
  - `UNSAFE_CALL` and the related errors on a union-typed receiver have
    the messages of a nullable receiver, not `kotlinc`'s union wording.
  - A misplaced `error` in an expression (`val x = error object {}`)
    reports only the syntax error, without `kotlinc`'s
    `UNRESOLVED_REFERENCE` (`errorModifierApplicability`).

  Multiplatform compilation (`-Xmulti-platform`, `-Xfragments`,
  `-Xfragment-sources`, `-Xfragment-refines`, `-Xcommon-sources`,
  `-Xexpect-actual-classes` and `-XXlenient-mode`) compiles a module's fragments together for the JVM,
  matches expect declarations with actual ones by kind, name and shape,
  and checks each common fragment's files again on their own, against
  its expect declarations, as K2 does. An error that only the whole
  module's view finds in a common file (where common code resolves
  against the actual declarations) is reported only if the module has
  no other error, as code generation can't go on past it. The
  `ACTUAL_TYPE_ALIAS_*` checks on an actual typealias's right side are
  K2's. `-Xseparate-kmp-compilation` reports, as K2's platform
  compilation in that scheme does, `MISSING_DEPENDENCY_SUPERCLASS` on a
  declaration's receiver, parameter and result types whose supertypes
  the class path lacks. An `@OptionalExpectation`
  annotation class without an actual one is written, as `kotlinc` writes
  it, in the module's `.kotlin_module` file, from which other modules'
  common code, compiled by either compiler, resolves it. It differs from `kotlinc`'s in
  these shapes (the conformance tests' gaps are listed in
  `bench/results/`):
  - `ACTUAL_ANNOTATIONS_NOT_MATCH_EXPECT` compares the arguments of an
    annotation on a Java source class that an actual typealias expands
    to only where they are integral, `Boolean`, `Char` or `String`
    constants, or arrays of them, not floating-point numbers, enum
    entries, class literals or annotations.
  - An actual property or class `@Deprecated(level = HIDDEN)` hides the
    expect one from common code too; an actual function doesn't
    (`deprecatedAnnotationOnlyOnActual_useInCommon`).
  - The experimental features `ExpectRefinement` and
    `DirectJavaActualization` can't be turned on.

  Context-sensitive resolution differs from `kotlinc`'s in one shape
  (the conformance tests' gaps are listed in `bench/results/`): in an
  `if` or a `when` without an expected type, a name resolves by the
  types of the branches before its own, `Right` of
  `if (b) MySealed.Left else Right`, but not by those after it.

  Explicit context arguments are evaluated in the order written, except
  that in a call of an inline function of the program being compiled
  they are evaluated before all the value arguments, and in any call
  before the values of a vararg written ahead of them; `kotlinc`
  evaluates them in the order written.
- Local `external` functions inside an interface's members when the
  interface's methods are JVM default methods (`-jvm-default=enable`,
  the default, or `no-compatibility`), which are reported as unsupported: kotlinc writes
  them as native interface methods, which the JVM refuses to load.
- Several labels on a `for` loop, `l1@ l2@ for (...)`: `kotlinc`'s
  frontend doesn't report them, as it does on other loops and
  expressions (`MULTIPLE_LABELS_ARE_FORBIDDEN`), but its JVM backend
  fails on them. `kc` reports an error of its own, where the module has
  no other errors.
- Builder inference follows K2's PCLA, but for these shapes:
  - A call that fails K2's shared constraint system, a generic
    extension called on an unresolved receiver with a lambda or the
    lambda's `this` (`Unresolved().apply { }`), fails the calls after
    it as K2 does, but leaves the builder's variables uninferred even
    where a call before it gave them a type, and words the errors of
    the members of a value whose type wasn't inferred differently.
    A call on the lambda's receiver of an extension that doesn't take
    it, `this.f()` for `fun Number.f()` in `buildList { }`, fails the
    system as K2's does (KT-87881), leaving the builder's variables
    inferred: kc reports the receiver, then the arguments of the
    synthetic calls after it, the operands of an equality with an `if`
    or a `when` and the branches of an `if`, a `when` or a `try` used as
    a value or ending the lambda, with `SMARTCAST_TO_TYPE_VARIABLE` on a
    variable compared with one. Only these three tests' cases and
    `try` were checked against K2.
  - A variable that is a component of a smart cast's intersection,
    `OTv & A` after `x is A` or an assignment, is fixed for a member as
    K2 fixes it, but where nothing bounds it yet K2 reports that the
    receiver's type hasn't been inferred, and kc reports nothing there.
    kc fixes one for `++x[i]` and `x[i]++` too, which K2 doesn't
    (KT-71778).
  - A call whose constraints contradict the others' in a builder's
    lambda, `baz(a, 1)` after `baz(a, w)` fixed the builder's variable
    to `T`, is that call's error, as in K2, and the builder's variables
    are inferred without it; kc reports it at the call's receiver and
    the argument that tied its variable, where K2 reports the argument
    that doesn't fit (`1`). In nested builders, whose one system K2
    fixes in an order kc doesn't follow, it still fails the calls after
    it. A call of a Java generic method between the variables of two
    nested builders, `select(get(), Test.foo(this@outer.getInv()))`, is
    accepted where K2 reports its argument.
  - The positions of K2's "cannot infer" on a parameter or a type
    argument (`CANNOT_INFER_PARAMETER_TYPE`) in a lambda with errors
    are kc's own. Of a lambda that a builder's lambda returns before its
    end, `if (b) return@build { arg -> arg.length }`, only the errors of
    a parameter nothing infers whose member the lambda ends with were
    checked against K2.
  - An extension called on the lambda's receiver whose receiver type
    contradicts the builder's variable's equality constraint,
    `consumeBuildeeReceiver()` of a `Buildee<TargetType>` after
    `setTypeVariable(DifferentType())`, is reported at the call as a
    wrong receiver, with one `ARGUMENT_TYPE_MISMATCH` where K2 reports
    it twice, and the builder's call is inferred with the receiver's
    type, `TargetType`, as in K2 (KT-59426); the lambda's own tree keeps
    the type the other calls gave it.
  - A builder's variable whose only bound is a top-level `Any?`, as of
    `consumeNullableAny(getTypeVariable())`, is inferred as `Any?`, as
    in K2, but not where the builder is smart cast, after
    `this as DerivedBuildee<*>` (KT-55281). There K2 still counts the
    bound of a local that the value was assigned to first,
    `val x = getTypeVariable()`, and kc doesn't.
  - A collection literal whose expected type is a builder's variable,
    `getOrPut(k) { [] }`, is postponed as in K2 and takes its class from
    the builder's other constraints. A smart cast of a builder's value,
    `x as B` of `x = get()`, makes it the intersection of the builder's
    variable and `B`, as in K2, without constraining the variable.
  - A fork of the constraint system over a builder's variables waits
    for its lambda's constraints. A call's variable that captures an
    `out` projection of a builder's variable is reported as uninferred,
    and its argument as a mismatch, as K2 reports them, but kc infers
    its other captures of builders' variables, which K2 may not.
  - An `if` or `when` whose branches mention a builder's variable joins
    them into its inference. A branch's generic call that only the
    builder's variable, not yet bounded, gives a type to, as
    `removeLast()` before `add(42)` in the other branch, takes the
    other branches' join as its bound, as K2's fixation of the join's
    variable first does; K2's own order of fixation isn't modeled
    otherwise, but for KT-58232: a builder call returned by the
    one-branch `when` a lambda ends with can't infer its variables,
    which are `Nothing`.
  - A builder's lambda that casts its receiver to a star-projected
    subtype, `this as DerivedBuildee<*>`, infers the variable as
    `Unit`, where K2 infers a captured type.
  - The right side of an elvis gives the call on its left its
    variables before that call's lambda is analyzed, as K2's `K` of
    `elvis(x: K?, y: K)` does, where the elvis's type is inferred from
    it alone: `val x = find { it.length } ?: ""`, an inferred body, a
    receiver, a statement or an argument for a type that the call
    infers, `listOf(find { it.length } ?: "")`. Not in a builder's
    lambda where the right side has a lambda, an `if`, a `when` or a
    `try`, or is a call on a literal, `1 to 2`. On the right of `==`, or
    in `"" + x`, `kc` compiles it, where K2 expects an `Any?` and
    rejects it.
  - A builder's variable read on the left of an elvis that is an
    `Any?` argument, `consume(get() ?: 1)`, is inferred from the right
    side, `Int?`, where K2 infers `Any?`.
  - A call with two lambdas whose first returns a builder's call,
    `b(first = { buildList { add("") } }, second = { it.myExt() })`,
    infers the builder's variable before it checks the second lambda,
    where K2 analyzes the second with the variable open. An extension
    called on the second lambda's parameter that doesn't take it is
    reported as in K2, a wrong receiver and the receiver's argument
    type mismatch (`pcla/multiLambdaRestriction.kt`), but on another
    value of the variable's type, as a local initialized with the
    parameter, only as a wrong receiver.
  - In the lambda of `b { }` for a `b(lambda: R.(List<R>) -> Unit)`,
    whose `R` kc fixes to the error type before it checks the lambda,
    `this()` calls the one `invoke` operator in scope whose receiver
    isn't a type parameter, as K2, whose receiver is `R`'s type
    variable, which `operator fun <T> T.invoke()` can't take: the
    standard library's `DeepRecursiveFunction<T, R>.invoke(value: T)`,
    without its argument (`NO_VALUE_FOR_PARAMETER`,
    `pcla/stubTypes/stubTypeReceiverRestriction.kt`). With arguments,
    or among several such operators, kc calls none.

## Without the standard library

Without `kotlin-stdlib` on the class path, only these of it are
available, built in: `println`, `print`, the array factories
(`arrayOf`, `emptyArray`, `arrayOfNulls`), `Char(code)`,
`String(chars)`, the `Char` functions that are `java.lang.Character`
methods, and `require`, `check`, `requireNotNull`, `checkNotNull`,
`error` and `TODO` (which throws an `UnsupportedOperationException`).
A library with the standard library's `kotlin.StandardKt` but not its
`kotlin.PreconditionsKt` (as `kotlinc`'s minimal one for its tests) is
taken for a standard library without them: there only `TODO` is built
in. Collection factories and types
(`listOf`, `mutableListOf`, `MutableList`), `map[key] = value`,
`toTypedArray()` and `String.trim()` need the standard library. Use the
Java classes directly for the rest. Also:

- Unsigned literals (`1u`) are an error, as with `kotlinc`
  (`UNSIGNED_LITERAL_WITHOUT_DECLARATIONS_ON_CLASSPATH`): the unsigned
  types are the standard library's.

- Ranges work only in `for` loops and `in` checks; they aren't values
  (`val r = 1..10` needs `IntRange`). With a library that has the range
  classes but not the `until` extension (`kotlinc`'s minimal test
  library), `a..<b` as a value is `a..(b - 1)`, which differs for a `b`
  of `MIN_VALUE`.
- `X::class` isn't a `KClass`; `X::class.java` works.
- Suspend functions and coroutines aren't available.
- Programs that use function types need the interfaces `kc` writes to
  `kc/jvm/functions/` in the output directory.
- A `var` that lambdas, objects or local functions capture is kept in a
  one-element array of its type, not a `kotlin.jvm.internal.Ref`.

## Inlining

- A library's inline function whose body has an `invokedynamic` call
  other than `StringConcatFactory`'s, such as an indy lambda's
  (`LambdaMetafactory`) that refers to a private method of the library's
  class, can't be inlined. A call of one with reified type parameters,
  or of an inline-only one, is reported; another is called as a
  function instead, and its lambdas can't return from the caller.
  `kotlinc` 2.x never writes such a call in an inline function: it
  compiles a lambda there to a class, even with `-Xlambdas=indy`, and
  `kc` copies that class as it inlines. Only libraries built by older
  `kotlinc` versions with `-Xlambdas=indy` or `-Xsam-conversions=indy`,
  or by other compilers, have them.
- An inline function of a class file built for a higher JVM target
  than `-jvm-target` (default 1.8), such as one `kotlinc` compiled for
  JVM 9 and later with `StringConcatFactory` string templates, is an
  error, as with `kotlinc` (`INLINE_FROM_HIGHER_PLATFORM`).
- The program's inline function inlines the lambdas of a parameter that
  its body only invokes, as `c(x)` or `c.invoke(x)`, or passes on to
  another inline function, an operator too (`a + c`), or, for a
  crossinline parameter, only invokes
  or passes on in the lambdas and object expressions of its body, which
  each copy then copies the lambda into, as `kotlinc` does. A lambda for
  a crossinline parameter that a local function or class uses, that is
  passed on to an operator, that a
  nested suspend, composable, `@JvmSerializableLambda` or reflected
  lambda or an object expression with classes of its own invokes, or
  that uses the `this` of a value class, is a function object, where
  `kotlinc` copies the lambda into theirs too, and so is a callable
  reference (`f(::bar)`) for such a parameter. A suspend call in a
  lambda for a parameter that isn't crossinline is inlined with it, and
  would be reported as not supported if `kc` didn't inline the lambda;
  no code is known to need that.
- A `return`, `break` or `continue` out of a lambda that a library's
  inline function calls in a `try` with a `finally` isn't compiled if
  the class file lacks the markers around the block, as those of
  libraries that older versions of `kc` built do: neither the jump nor
  passing such a parameter on as an inline one. Build the library again.
- Open and interface inline members, which `kotlinc` accepts with
  `@Suppress("DECLARATION_CANT_BE_INLINED")`, are inlined from the
  declaration a call resolves to, as with `kotlinc`, and stay virtual
  methods. Their overrides are `ACCIDENTAL_OVERRIDE` errors, as
  `kotlinc`'s JVM back end reports them. Calls of `abstract inline`
  members, which `kotlinc`'s back end fails to inline, are reported as
  not supported, and so are calls of a library interface's inline member
  compiled without JVM default methods (`-jvm-default=disable`), whose
  body is only in `DefaultImpls`.

## kotlinx.serialization (`-serialization`)

Not supported: properties of composable function types. `kc` reports
some classes as not supported that kotlinc 2.5.0 fails on too, with an
internal error of its backend: local classes that capture values (the
enclosing code's locals or `this`), local classes in generic functions
or in the functions of generic classes, even where their serializers
aren't used, subclasses of a superclass from another module annotated
`@Serializable` but compiled without the plugin, which gave it no
`write$Self`, and the properties of a file whose `@UseSerializers` names
a serializer of a type parameter (`KSerializer<T>`), or one whose
constructor takes the serializers of fewer type arguments than the
property's type has.

Without `-serialization`, only classes annotated `@Serializable(with =
S::class)`, generic ones too, get their `serializer()`. kotlinc without
its plugin gives no class one, so `kc` leaves the others without it too.

## Parcelize (`-parcelize`)

A class that kotlinc fails to compile is left to kotlinc: one with a
property of a type parameter whose bound is a collection, or of a
`@DataClass` type whose data class, or one in it, is another module's,
such as `Pair`. So is one with a `Parceler` companion object of another
type than the class's.

## Compose (`-compose`)

Not supported, as `kotlinc`'s plugin fails to compile them or compiles
them to code that leaves groups open or fails at run time:

- composable lambdas with more than 9 parameters;
- `key` with only spread arrays of keys, as a named `keys = ks` is (with
  other keys, the spread arrays are left out and not evaluated, as with
  `kotlinc`);
- `key` whose block is a variable or a reference, as `key(id, block =
  content)`: `kotlinc`'s plugin takes only a lambda, the trailing one or
  `block = { ... }`;
- non-local `break` and `continue` out of the lambdas of inline
  composables;
- returns out of the lambdas of inline composables to the lambda of an
  inline function that isn't composable, as `forEach`'s, to the lambda
  of `key`, or to an inlined composable lambda that returns a value;
- classes that implement composable function types, which `kotlinc`'s
  plugin compiles without the `invoke` that takes the Composer and the
  change flags, so that composable code that calls one fails with an
  `AbstractMethodError`;
- lambdas converted to fun interfaces with composable methods whose
  type arguments, inferred from them, other arguments give otherwise, as
  `both({ 1 }, { "" })` does for a `fun <T> both(x: P<T>, y: P<T>)`:
  `kotlinc` infers a common supertype, whose projections its plugin fails
  on.

Without `-compose`, calls of libraries' composables aren't supported:
`kotlinc` compiles them, without its plugin, to calls of methods that
don't exist, without the Composer and the change flags, which fail with
a `NoSuchMethodError`.

## Metro (`-metro`)

[Metro in kc](metro.md) describes what `kc` implements of Metro 1.6.0.
Its output differs from Metro's in these:

- Metro's graphs hand out one `Provider` of a binding, Metro's or another framework's, to all that request it; `kc`'s make one at each request, so two requests get providers that aren't the same object (`===`).
- `kc` implements a custom `Provider` or `Lazy` type in its graph's code, so its output needs none of Metro's `interop-*` runtime jars, and it calls the constructors and `@Provides` functions of class-path Dagger declarations, Java ones included, where Metro requires the factories that Dagger's processor generates.
- With `generate-contribution-providers`, `kc` doesn't hide the holder with `@Deprecated(HIDDEN)` or mark it `@IROnlyFactories`, so the program can name it; the hash that Metro appends to a function's name for its qualifier or map key, which varies between builds, is a stable hash in `kc`'s; `kc` doesn't shorten long names; a class that a superclass of the class path injects members of takes a `MembersInjector` of the class where Metro passes the members' values; and `kc` reports no `NON_EXPOSED_IMPL_TYPE` warning.

Not supported, and reported as such:

- the options that Metro 1.6.0 marks experimental, `enable-top-level-function-injection`, `enable-suspend-providers`, `interop-include-hilt-annotations` and `enable-circuit-codegen`, with other values than their defaults; `kc` implements Metro's other options that change its output, and ignores those that only tune Metro's own code generation, reports or diagnostics;
- graphs and contributed interfaces with type parameters, on which Metro 1.6.0 itself fails;
- calls of `createDynamicGraph` and `createDynamicGraphFactory` whose type argument is inferred other than from a declared type, a return type or a delegation, as from a parameter's type, and those with an argument that isn't an object, a call of a binding container's constructor, or a parameter or local variable whose declared type, or an initializer of either kind, names the container, such as a property or a function's result.

A module that `kc` compiled without `generate-factories=true` has no
factories, so a graph of another module that needs one of its private constructors or `@Provides` reports a `[Metro/MissingBinding]`, and one that injects its private members reports that it can't.

A graph that `kotlinc` compiles with Metro can use a module that `kc`
compiles only with `generate-factories=true` (see
[metro-factories.md](metro-factories.md)). Even with it, `kc` writes no
factories for these, so Metro reports an error where a graph uses them, such as `[Metro/UnprocessedUpstreamDeclaration]` or `[Metro/MissingBinding]`: `@AssistedFactory` abstract classes, factories whose function is generic or returns a class of another module, and assisted-injected classes whose other parameters' default values use assisted ones, on which Metro 1.6.0 itself fails; `kc`'s graphs and graph extensions, which a `kotlinc` graph can't include or extend; `@Provides` with type parameters, a receiver or `suspend`, named `create`, `invoke` or `declarationMirror`, or of generic containers; classes whose injected members come from more than one class or from the class path, or that are private or inner; and parameters of other frameworks' `Provider` and `Lazy` types. Its contributing classes' nested interfaces keep `kc`'s names, `MetroContributionToDevzacsweersmetroAppScope`, where Metro 1.6.0 writes `MetroContributionToAppScope`; Metro finds them by their annotation either way.

## Differences from kotlinc

Code that compiles, but not to what `kotlinc` writes, by design or not
yet done. [Design](design.md) describes how `kc` compiles it.

**Checking**

- A call on a value of a type parameter's type that its bounds have no
  member or extension of, or on a property of such a type read through
  a star or `out` projection (`c.x` of a `C<*>`, K2's captured type), is
  the wrong receiver of the extensions of the name, the default imports'
  and the built-in `String?.plus` among them, and of the one candidate's
  type, as in K2: `r[1]` of a `T` is `MatchGroupCollection.get`'s,
  a `MatchGroup?`. In a builder's lambda whose system a call failed,
  `Unresolved().apply { }` also reports `apply`'s `T` uninferred, which
  K2 doesn't. As in K2, the first wrong receiver on a local of that
  value, `references[1]`, fixes its type to the candidate's receiver
  (`MatchGroupCollection`), on which the uses after it resolve; and
  K2's `Double` that stands for an arithmetic operator's call that no
  candidate applies to is followed only as the left side of `..`
  (`pcla/regresssions/exponentialErrorsInCSInitial.kt`).
- Intersection types (`A & B`) are inferred only for the shared
  supertypes of Kotlin classes and generic Java ones (a Java class's
  non-generic interfaces only when nothing else is shared), smart casts between a class type, `String` or a
  primitive type and an unrelated interface (`Int & A`, `Box<T> & A`), or of such an intersection to another (`C & A & B`),
  smart casts of a value of a type parameter's type to a class
  type, a primitive type, a value class, `String` or another type parameter
  (`String & T`, `Int & T`, `T & R`), and of such an intersection to
  another class or interface (`String & A & T` after `x is String &&
  x is A`), identity or safe equality of two
  generic class types or a cast of one to the other (`Box<T> & Box<A>`),
  an `is` check or cast of one to a subclass of another instance
  (`B & A<T>` for a `B : A<Int>`) or to a third instance of the class
  (`L<A> & L<B> & L<C>`), identity equality of a value of a generic
  type with one of a class type that has another instance as a
  supertype (`C & MyList<E>` for a `C : MyList<String>`), and
  incomparable upper bounds of a variable. Other smart casts are to the
  target type alone. A member called on an intersection whose
  components are instances of one class has the intersection of its
  results through each, as in K2 (`b.get()` after `b as Box<Int>` of a
  `Box<String>` is a `String & Int`), but a generic member has the
  result of the component it's taken from, as has a member whose
  results are type parameters, of components of different classes. A
  call on an
  intersection takes the first component with a member of the name
  whose parameters take its arguments (of those without parameters, the
  one with the most specific result, a Kotlin one over a Java method's
  platform type);
  where a call's variable is constrained by an intersection whose
  components are different instances of one class, inference forks
  over them as K2 does, taking the first whose constraint system holds,
  but only over the call's own constraints, not its value's use, and
  with the cast's type first.
- A generic candidate of an inner level of scope that doesn't apply once
  its type variables are inferred, out of its bounds or into an empty
  intersection (`INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING`),
  gives way to an outer level's that does, as in K2's tower and its
  compatibility resolution, between a class's members and the objects in
  scope and top-level functions, a local function and top-level ones,
  and a receiver's members and its extensions, but is decided before the
  call's lambdas are checked: a candidate that only a lambda argument
  makes inapplicable keeps the call. Where no outer candidate infers
  without the empty intersection, both choose the first, with the
  warning.
- Variables are fixed in K2's readiness order, but their constraints
  are bounds without K2's kinds and origins: an invariant argument is
  two bounds rather than an equality, and of the origins only declared
  bounds are told apart. A safe call passed to a generic call, whose
  selector K2 completes on its own, is part of the outer call's system,
  with its variables fixed first.
- A lambda's parameter types are fixed from the constraints known when
  the lambda is reached; K2 picks the order from the whole system, so it
  infers some combinations of lambdas `kc` can't. Of K2's ordering,
  `kc` runs the lambdas whose parameter types are known first, and a
  lambda that returns a lambda for a function type whose inputs aren't
  known yet last. As in K2, a lambda written before a nested call whose
  own lambda takes a type with variables in it (`mapValues`'
  `Map.Entry<K, V>`) runs first when only that lambda's result would
  infer its parameter's variable, which then is its declared bound. A
  lambda that declares
  all its parameters' types is checked on its own only when its
  variable has no function type among its bounds.
- The branches of an `if` or `when` aren't K2's synthetic call where
  they are lambdas: one without its parameters' types takes them from
  the other branches only when the `if` has no expected type, and one
  takes an expected receiver and context parameters as its first
  parameters only where it is a branch's value, the initializer of a
  property or variable of a declared type, or an argument for a
  parameter whose type is a type parameter.
- Conversions during inference are partial. A function value passed for
  a suspend function type with variables gives the converted type's
  constraint, and so does a generic call's result (`id(f)`) whose
  variable has one lower bound. A lambda passed for a variable takes
  its type from the variable's upper bound only when that is a suspend
  function type or a Java SAM interface. As in K2, a Java type parameter
  without constraints can't be inferred (`J.make()` of `<V extends
  CharSequence>`), and one whose only constraints tie it to another
  variable, as a SAM constructor's `E` passed for `run`'s
  (`run(Comp { 1 })`), is inferred as its bound; but only when that
  bound is one class other than `Object`. Among overloads, the declared
  bounds of an argument's call's variables rule out a candidate whose
  parameter's class can't meet them (`println(J.v())` is
  `println(Any?)`, `foo(mk())` of a `<T : CharSequence>` is
  `foo(CharSequence)`), as in K2.
- `kc` has no captured types: a projection a variable stands for is
  approximated by its bounds where it is substituted. A variable that
  captures a projection of an argument is inferred as that projection,
  so a parameter of the argument's own or a supertype's type takes it
  (`Future<F>` for a `CompletableFuture<*>`), and a reified one is an
  error. As in K2, a call's arguments can't give such a variable a
  second capture, or a type below it other than `Nothing`: `cp(x, y)`
  for `fun <T> cp(a: MutableList<T>, b: MutableList<T>)` and two
  `MutableList<out Number>`s, or `foo(m)` for a `Map<*, *>` passed for
  a `Map<T, T>`, is an error, and the latter, whose captures conflict
  within one argument, also leaves `T` uninferred; but only where the projections are the
  arguments' own type arguments, not those of a receiver or nested
  deeper in a parameter's type. A member's parameter whose type holds a projected argument
  takes `Nothing` there, except a lambda's function type (see below),
  and a value read directly from the same stable receiver: a parameter,
  a local `val` or a `var` not assigned in the call's arguments, or
  `this`, whose member's declared type is the same capture, or a type
  holding it in the parameter's place (`o.set(o.bar())` of an
  `Outer<out String>` whose `bar()` and `set` take its inner class), as K2
  captures the receiver once (`a[0] = a[1]` of an `Array<*>`,
  `l.add(l[0])` of a `MutableList<*>`, `b.put(b.take())`, a Java
  method's `r.set(r.get())` of an `AtomicReference<*>`, and
  `encodeToString(sv.serializer, sv.value)` for a callee's own type
  parameter); so does a value read through an `in` projection of the
  same stable receiver, whose type is the projection's upper bound
  (`b.set(b.get())` of a `Box<in Int>`). Not a value stored in a local first, nor one read through
  `!!`, an `if` or a scope function's result, most of which K2 rejects
  too, as it approximates the capture. A function value passed
  for such a parameter can't return the capture, and a
  member's type parameter, explicit or inferred, is checked against a
  bound with a projection approximated as such a parameter is (`E :
  Out<T>` of an `A<out CharSequence>` is bounded by `Out<Nothing>`). Two reads
  of one `Out<*>` value are the same type, where they are different
  captures in Kotlin: only an elvis's left call, inferred with the right
  side's type, sees a star of it as below its bound. A star for a
  parameter with a recursive bound reads as that bound with a star for
  the parameter (`Out3<*>` is an `Out3<Out3<*>>` for `Out3<out T :
  Out3<T>>`), as K2 approximates its capture, and a star for a
  parameter whose bound names another, given a type without a projection,
  reads as that bound with the argument (`Box<String, *>` of `Box<A, B
  : List<A>>` holds a `List<String>`). The capture of an
  `in` projection is checked against the variable's bounds only at the
  top of an argument's type. A property written through a projected
  receiver takes `Nothing` for a generic extension property's type
  parameter its receiver projects out, and for an invariant argument of
  a member property's type that a star captures, checked after the
  value is inferred against the read type; so does a Java field or a
  Java setter's parameter. A call's parameter, and a Java synthetic
  setter's, takes `Nothing` for an invariant argument that a star or an
  `in` projection captures (`setW(w)` of a `KC<in String>`); a Kotlin
  property's assignment keeps the projection, as K2 approximates it.
  A call's result that is the receiver of another call keeps its
  captures, as in K2, only where the call is a member's whose result is
  its class's type parameter: `mapper.get().bar(out)` of a
  `Mapper.Impl<*, *>`, whose `get()` is a `Foo<Out<I>>`, takes only an
  `Out` of the capture of `I`.
- Of K2's captured types, `kc` has only those of reading an explicit
  backing field through a stable receiver whose type projects the
  field's type parameters, `o.num` for an `o: C<*>`: the receiver is
  smart cast to its type with the projections captured, whose members
  then take the field's value, `o.consume(o.num)`; and those of a
  receiver's `out` projection, not of an intersection, in the function
  type of a member's parameter that a lambda is passed for: the lambda
  takes the capture, which reads as the projection's type, and returns
  only the capture or `Nothing` (`a.foo { "" }` is a mismatch for
  `foo(block: () -> E)` of an `A<out CharSequence>`, `x.foo { it }`
  isn't for `foo(f: (E) -> E)`). A variable of another lambda's input
  types fixed to the capture takes the projection's type, as K2
  approximates it; other variables keep the capture. A generic
  extension property's value, whose type has an invariant argument
  that captures an `out` projection, is the capture only where it is
  passed directly as a generic call's argument: the variable the
  argument fixes isn't then within its bounds the way the projection
  is (`Enum.valueOf(d::class.myJava, s)` for `KClass<T & Any>.myJava:
  Class<T>` is an argument mismatch, KT-79864). Stored in a value, it
  reads as the projection.
- Where a lambda's result chooses between overloads, one of them
  marked `@OverloadResolutionByLambdaReturnType`, as in K2 without
  EagerLambdaAnalysis (off in 2.5), the lambda is checked once,
  against the first candidate's function type, so a first one
  returning `Unit` coerces its result, and the variables of its input
  types stay fixed in the candidate chosen, before an expected type. With
  `-XXLanguage:+EagerLambdaAnalysis`, as in K2, every overloaded call
  with lambdas checks each one once, without an expected result, before
  the most specific candidate is chosen, and the mark is ignored. A
  lambda or callable reference that is a lambda's result counts only by
  the candidates' function types, and a nested lambda is checked next.
  A class's constructor and the functions of its name are chosen
  together by the lambdas' results only where neither has type
  parameters and the lambdas have no parameters; otherwise a constructor
  more specific by its parameters wins, else the functions. A lambda
  inside another argument is postponed, as K2 does, only in a spread
  call of a function like `arrayOf`, `spread(*arrayOf({ "" }))`, which
  is then ambiguous between candidates taking different function types.
  `@HidesMembers` is read only on the
  program's top-level functions, as K2 reads it on no member extension or
  local function; the standard library's `forEach` hides only
  members that just Java's collection interfaces declare, and, called
  infix, `l forEach { }`, is left out as K2 leaves it out inapplicable,
  for the member's `INFIX_MODIFIER_REQUIRED`.
- `@OnlyInputTypes` (`contains`, `get`, `assertEquals`) is checked only
  when the types a call's variable is constrained by have no captured
  types (star projections) and no type parameters out of scope where
  the call is, and the inferred type isn't an intersection's component.
- Nullability annotations on Java declarations are read as K2 reads
  them, but not on a wildcard itself, `List<@NotNull ?>`. A nullable
  one on a type parameter's only bound, `T extends @Nullable Object`,
  makes an explicit type argument for it a type that isn't flexible
  only inside the type of a parameter, as `nb<String>(JavaBox(null))`
  for a Java `<T extends @Nullable Object> void nb(JavaBox<T>)` is an
  error: not where the parameter's type is the type parameter itself,
  nor of a constructor. K2 rejects `n2<String>(null)` for a `<T extends
  @Nullable Object> void n2(T)`, and `val h: HC<String> = HC(null)` for
  a class `HC<T extends @Nullable Object>` whose constructor takes a
  `T`, which `kc` compiles.
- Java sources compiled with the program see an inner class that a
  Kotlin class inherits through a supertype with type arguments, as
  `Base<String>.Inner` in a Java subclass of `class K :
  Base<String>()`, as raw where an argument is a nested class's type
  with its outer class's arguments, or a context or composable function
  type. Through a function type, `Unit` or `Pair`, `kotlinc` 2.5.0 fails
  to resolve such an inner class ("cannot access class ' kotlin.Unit'"),
  which `kc` resolves.
- The calls in a contract's lambda (`contract { callsInPlace(f) }`)
  are read as its description: only a statement that doesn't describe
  an effect, `ERROR_IN_CONTRACT_DESCRIPTION`, is resolved as code too,
  for the errors K2 reports with it (a missing argument, a receiver an
  extension doesn't take). Their warnings aren't reported.
- An instance of a Java annotation of the program's Java sources,
  `J(x)`, must be given the arguments of the elements whose default
  value is, or holds, a class literal of a class that `kc` doesn't
  find.
- A few diagnostics `kc` reports as the `kotlinc` command line does,
  where Kotlin's diagnostics tests expect otherwise:
  - `EXTENDING_AN_ANNOTATION_CLASS_ERROR` on each class that inherits
    an annotation class through a Java interface, `interface J extends
    kotlin.annotation.Target` (`annotations/inheritFromAnnotationClass2.kt`).
  - `OVERRIDE_DEPRECATION` on an override of `Object.finalize`, which
    the real JDK deprecates and the tests' mock JDK doesn't
    (`TraitOverrideObjectMethods.kt`).
  - `UNREACHABLE_CODE` once, at the first of its ranges, as the
    command line shows it: the tests also mark its second range, the
    arguments after one that always jumps, which can be on a later
    line (`deadCode/commentsInDeadCode.kt`).
  - `ARGUMENT_TYPE_MISMATCH` at a class's declaration, of its `this`
    that a lambda called where it is written, `{ data: Int -> }()`,
    takes as its first argument: the command line reports it there,
    where the tests, whose framework leaves out diagnostics with no
    source of their own, don't
    (`diagnostics/instanceAccessBeforeSuperCallErrorOnRed.kt`).
  - An error that `@Suppress` names but that leaves code the backend
    can't generate, which `kc` reports all the same, with
    `ERROR_SUPPRESSION` on the name: `UNRESOLVED_REFERENCE`, named by a
    constant expression or not (`suppress/complexSuppress.kt`), a missing
    argument (`NO_VALUE_FOR_PARAMETER`), on which `kotlinc`'s JVM backend
    fails, and
    `UNSUPPORTED` of `dynamic`, `run<dynamic> { "" }`, on which
    `kotlinc`'s JVM backend fails
    (`coercionToUnit/coercionToUnitWithNothingType.kt`). The diagnostics
    tests stop at the frontend.

**Classes and members**

- The methods of lambdas whose parameters or results are value classes,
  reified type parameters, `Unit`, `Nothing` or `null`, and of suspend
  and composable lambdas, take and return erased types (`Object`), where
  `kotlinc`'s take the lambda's own types and let `LambdaMetafactory`
  box. A value class's lambda takes its `this` boxed. A local function
  in an `init` block, and a lambda in a property's initializer, take the
  values of the `val` constructor parameters they use, where `kotlinc`'s
  read their fields.
- With `-Xsam-conversions=class`, the class of a lambda converted to a
  generic interface (`Supplier<Int>`) declares no type parameter, where
  `kotlinc`'s declares an unused `<T>` in its generic signature. The
  method of a reference's class takes the function's own parameter types,
  as `kotlinc`'s, but for a function the compiler builds in, such as
  `s::plus` of a `String`, where it takes the interface's instantiated
  types.
  A class or object expression in a lambda that is a class of its own is
  nested in the lambda's enclosing class, not in the lambda's class, and
  a lambda in the arguments of an object expression's superclass
  constructor is created in the object's constructor, not in the
  function around it, which reflection's enclosing method and class
  show.
- Where `kc` inlines an inline function from source, a
  `@JvmSerializableLambda` lambda in it gets a class of the caller's, as
  other classes there do, where `kotlinc` uses the function's own. A
  serializable lambda converted to an interface that extends
  `java.io.Serializable` is deserialized by its class's
  `$deserializeLambda$`, as `kotlinc`'s, but the line number `kc` gives
  that method is the first call site's, where `kotlinc`'s varies.
- A reference to a declaration with context parameters
  (`-Xcallable-references-to-contextual`) passes its context arguments
  to its superclass's constructor, so `equals` and
  `boundContextArguments` see them as in `kotlinc`, but it also keeps
  them in capture fields of its own, which its `invoke`, `get` and `set`
  read, where `kotlinc`'s read `boundContextArguments`.
- Class files for a `-jvm-target` above 1.8 are those for 1.8 with a
  higher version, string concatenation with `StringConcatFactory` from
  9 on, and `PermittedSubclasses` attributes from 17 on, as `kotlinc`
  writes them.
- The boxed form of a companion's `@JvmStatic` member that
  `@JvmExposeBoxed` exposes, in the outer class, calls the companion's
  mangled method and boxes its result, where `kotlinc`'s calls the
  companion's boxed form. The metadata of a `@JvmSerializableLambda`'s
  class lists its strings in another order than `kotlinc`'s.
- A local property delegated to a property reference keeps the
  reference's object, where `kotlinc` reads the property again each time
  in accessors it makes local functions (`f$lambda$0`). A delegate's
  receiver that a local class captures is kept in `x$receiver`, where
  `kotlinc` reads the capture. A local delegated property's accessors are
  inlined where used. The program's own inline `getValue` always gets a
  `KProperty`.

**Inlining**

- A library's inline functions, inlined from their bytecode, leave out
  the boxing of a primitive that only goes between the caller, their
  lambdas, their locals and their result, as `kotlinc`'s inliner does:
  `IntArray.forEach`'s element, `fold`'s accumulator, `maxOf`'s maximum,
  `let`'s receiver and result. Other boxing stays: a value whose web (see
  `docs/design.md`) has any other use, a value of an inline suspend
  function's body, and a caller's box that a later argument's branch
  keeps in place, which the copy unboxes again. In a copy in a suspend
  function, as with `kotlinc`, only a value that goes straight from the
  caller to the lambda or from the lambda to the result is unboxed
  (`let`, `run`); the boxing that stays is `valueOf`, where `kotlinc`'s
  is `Boxing.boxInt` and the others. Their arguments always go through
  locals, with a cast after each reference load, and their `$default`
  bodies' masks are tested at run time rather than folded.
- The program's own inline functions, copied from their AST, leave out
  the boxing of a primitive of a generic type that only goes between the
  caller, their parameters and extension receiver, their locals, the
  arguments and results of their inlined lambdas, an `if`'s branches and
  their result, as `kotlinc`'s inliner does (`inline fun <T, R> f(x: T,
  g: (T) -> R) = g(x)` called with an `Int`, a `timed { … }` that keeps
  the block's result in a local, a `fold` with a `var` accumulator).
  Other boxing stays, where `kotlinc` leaves some of it out: a value that
  a `when` joins, that is compared (`==`, `compareTo`), passed to another
  call or inline function, captured by a lambda or object that isn't
  inlined, or that a lambda taking a nullable type (`Int?`) gets; a
  parameter with a default value; and, in a suspend function's state
  machine, a value that goes through a local of the body's own. There,
  as with `kotlinc`, a value that goes from the caller straight to the
  result stays boxed too.
- A lambda passed for a crossinline parameter that a library's inline
  function keeps in a lambda or object of its own, a template
  (`ComparisonsKt__ComparisonsKt$thenBy$1`, `sortedBy`'s and `Iterable { }`'s
  too), is inlined into a copy of that class that the call regenerates,
  `Caller$f$$inlined$thenBy$1`, as `kotlinc` does, if the class's code only
  invokes it. The copy's source file is the caller's, whose SMAP maps the
  template's lines; `kotlinc` keeps the template's. The lambda is an object
  of the template's class where the template creates classes of its own,
  where its constructor does more than store fields and call its
  superclass's, and in a public inline function's method, where
  `kotlinc` regenerates it too. So is a crossinline suspend lambda that
  an object captures (`Flow.map`): a `SuspendLambda` passed to the copy
  of the template.
- The lambdas of a copy of the program's inline function, the copied
  crossinline lambdas' included, are `invokedynamic` lambdas, where
  `kotlinc` regenerates the function's lambda classes per call site
  (`Caller$f$$inlined$lambdaOf$1`). A copy of an object expression that
  a nested copy makes is named after the innermost function
  (`K$go$$inlined$action$2`), where `kotlinc` names it after the
  outermost call (`K$go$$inlined$twice$1`). The lines of a lambda copied
  into a nested lambda or object aren't mapped in its SMAP.
- In a copy of a library's object or lambda class, `x as? T` of a reified
  `T` calls a private synthetic method of the class (`safeAs$0`), where
  `kotlinc` writes the check in place. A suspend member of such an object
  that captures a crossinline lambda is copied from the member, where
  `kotlinc` copies its `name$$forInline` twin, so a call whose twin has a
  cast to `T` that `kotlinc` left out of the member (`f() as? T`, of the
  lambda's result) is reported as not supported.
- The `DefaultImpls` method of the program's interface inline member
  (under `-jvm-default=enable`) calls the default method through a
  synthetic `access$name$jd`; `kotlinc` copies the body there.

**Coroutines**

- The dispatch is at the end of the method.
- When a suspension point in a loop (or a `tailrec` function) has to
  clear continuation fields that only a later point fills, it jumps to a
  stub at the end of the method that stores null in them; `kotlinc`
  stores it in place. The lines after suspension points come from
  `kc`'s line tables.

**Debug information and metadata**

- A template class that a library inline function's copy copies for its
  reified type parameters, or in a public inline function's method,
  keeps the library's SMAP and gets no `$i$a$` markers.
- A copy keeps some locals that `kotlinc`'s doesn't, such as the
  arguments of omitted parameters, so state machines save them as well.
- `kc` copies an inline function's objects and continuations as its own
  classes (`wrapCause$default$1`, `lookAhead$1`) where `kotlinc` has
  `$$inlined$` copies.
- The types of a local class or an object expression's class that use
  type parameters of the declarations around it, which the class doesn't
  declare, give them other ids than `kotlinc`'s, which numbers them as
  its serializer meets them, member by member. Neither names a type
  parameter a reader can find.
- An inferred type keeps its typealias as `kotlinc`'s does through
  calls (generic ones, safe calls and operators' too), constructor calls
  of aliases, lambdas, callable references, `!!`, smart casts, `?:`,
  `if`, `when` and `try`: `val r = f()` where `f` returns an `Id` is an
  `Id` in metadata. Through other expressions `kc` writes the type
  expanded where `kotlinc` may keep the alias as its abbreviation.
- The nullable type of a type parameter bounded by another that is
  bounded by a primitive type or by a value class over one, `U?` of
  `<T : Int, U : T>`, is the box in descriptors, as `T?` is. `kotlinc`
  uses the primitive (`int`), which holds no null: its code fails
  verification where one is passed.
- The annotations of a local function's type parameters aren't type
  annotations of its method, as `kotlinc` writes them. With
  `-Xemit-jvm-type-annotations`, only the types written in source get
  type annotations: `kotlinc` also carries a Java method's `TYPE_USE`
  annotations of its result into an inferred type, and annotates the
  types of lambdas' methods. Those of suspend and composable functions,
  extension properties' accessors and enum and value classes'
  constructors aren't written either.

**Compiler plugins**

- The parcelize plugin reads a `FileDescriptor` with
  `Parcel.readFileDescriptor()`, which returns a `ParcelFileDescriptor`.
  `kotlinc` casts it to `FileDescriptor`, which fails, except for the
  elements of collections and arrays, which it leaves uncast; `kc` casts
  those too.
- A custom `Parceler`'s `write`, a member extension, is called through an
  inlined `with`, which leaves a `Unit` loaded and popped after the call
  that `kotlinc` doesn't have, and a `Parceler` companion's `newArray` is
  cast to the array type, which `kotlinc` doesn't.
- `kotlinc`'s plugin code casts values to the types they are passed as
  where those are supertypes, as a list read to `List` or the receiver of
  `toPersistentList` to `Iterable`; `kc`'s doesn't, and casts the
  elements of a value class that it reads into a list to the class.
- `Uuid` is written with an inlined `toLongs`, whose lambda's result
  `kc` boxes (see Inlining).
- A reference to a composable converted to a fun interface whose method
  is composable, outside composable code, is a `FunctionReferenceImpl`
  wrapped in the interface's SAM wrapper (`$sam$P$0`), as in composable
  code; `kotlinc` makes one class that implements the interface and
  `FunctionAdapter` there.
