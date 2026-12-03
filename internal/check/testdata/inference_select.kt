// The warnings kotlinc 2.5.0 reports of the valid code below, from
// Kotlin's diagnostics tests on when exhaustiveness, inference and
// reification, as TestResolutionCases reads them: each line ends with a
// comment naming the warnings it reports, if any.

// when/ExhaustiveNullableSelfType: an is check of the subject's type
// after null covers the rest.
fun nullableBoolean(arg: Boolean?) = when (arg) {
    null -> 1
    is Boolean -> 2
}
fun nullableBooleanAgainstAny(arg: Boolean?) = when (arg) {
    null -> 1
    is Any -> 2
}
fun <T> nullableTypeParameter(arg: T?) = when (arg) {
    null -> true
    is T -> false
}

// when/ExhaustiveOnTypeParameterWithSealedClassUpperBound: T & Any of
// a T : Sealed? is a Sealed.
sealed class Sealed
class Sub1 : Sealed()
object Sub2 : Sealed()
fun <T : Sealed?> instanceDnn(value: T & Any) = when (value) {
    is Sub1 -> 1
    is Sub2 -> 2
}

// implicitWhenSubjectSmartCastWithComplexExpression (KT-87788): a
// branch of a non-null type of element?.kind makes element non-null.
sealed class Kind
data object RealKind : Kind()
class Element(val kind: Kind)
class Wrapped(val element: Element, cause: Throwable) : Exception(cause)
fun Throwable.wrap(element: Element?): Throwable =
    when (element?.kind) {
        is RealKind -> Wrapped(element, this)
        else -> this
    }

// inference/emptyIntersectionTypes/kt45461_35: S's upper bound T only
// from its declaration; the call infers to the local takeFoo.
class Foo<T>
class Bar<T>
fun <T> Bar<T>.takeFoo(foo: Foo<out Any?>): Int = 1
class Inv<O>
fun <K : Inv<out Inv<out Int>>> emptyIntersection(): String { // FINAL_UPPER_BOUND
    fun <T, S : T> Bar<T>.takeFoo(foo: Foo<in S>): String = ""
    val foo = Foo<K>()
    return Bar<Inv<in Inv<in Number>>>().takeFoo(foo)
}

// problems/kt44574: the common supertype of Base.WithoutArgument<T>,
// with T still to infer, and Base.WithArgument<Int>.
sealed class Base<T : Any> {
    class WithArgument<T : Any>(val arg: T) : Base<T>()
    class WithoutArgument<T : Any> : Base<T>()
}
fun nested() = listOf(listOf(Base.WithoutArgument(), Base.WithArgument(4), Base.WithoutArgument()))

// tpAsReified/InDnnTypeNotReportProblemsInDnnAndFlexible (KT-74516): T
// inside T & Any is only a deprecation warning in 2.5.
inline fun <reified R> inlineCast(r: R, any: Any): R? {
    if (any is R) return any
    return null
}
fun <T> bad(x: T): T? {
    if (x != null) return inlineCast(x, "") // TYPE_PARAMETER_AS_REIFIED_DEPRECATION_WARNING
    return null
}
