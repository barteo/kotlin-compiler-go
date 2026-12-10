// Without collection literals, [a, b] is arrayOf(a, b), whose array isn't
// the type of an annotation's parameter that isn't an array.
annotation class Anno(val x: Int)
annotation class Bar(val arr: Array<Anno>)
annotation class Baz(val bar: Bar)

@Anno(x = []) // ERROR actual type is Array<uninferred T (of fun <T> arrayOf)> but Int was expected
fun a() {}
@Anno([1]) // ERROR actual type is Array<Int> but Int was expected
fun b() {}
@Baz(Bar([[1]])) // ERROR actual type is Array<Array<Int>> but Array<Anno> was expected
fun c() {}
@Anno([{ "a" }]) // ERROR only 'const val' can be used in constant expressions
fun d() {}
@Bar([Anno(1)])
fun ok() {}
