// _ in a type infers nothing: kotlinc reports it as a placeholder
// (PLACEHOLDER_PROJECTION_IN_TYPEREF) unless it names a type parameter
// or a class named _. An anonymous function can't have a name, also in
// an annotation's argument.
class Foo<K>
annotation class Anno(val i: Int)

class Bar<K : _> // ERROR inferred only in calls
fun f(x: Foo<_>) {} // ERROR inferred only in calls
fun g(): (Int) -> _ = TODO() // ERROR inferred only in calls
fun <K : _, `_`> h(): Foo<_> = TODO() // ERROR can be used only in back-ticks
fun test(x: Any) = x is _ // ERROR inferred only in calls

fun <K, T> foo(x: (K) -> T): Foo<T> = TODO()
fun inferred() = foo<Int, _> { it.toFloat() }

@Anno(fun named() = 1) // ERROR anonymous functions with names are prohibited
fun annotated() {}
