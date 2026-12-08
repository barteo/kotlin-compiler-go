// kotlinc: -Xcollection-literals
// A literal [a, b] for an annotation's parameter that isn't an array
// doesn't resolve, and isn't constant. Only the array of the
// annotation's own argument is then not constant either.
annotation class Anno(val x: Int)
annotation class Bar(val arr: Array<Anno>)
annotation class Baz(val bar: Bar)
annotation class Q(val bars: Array<Bar>)
annotation class V(vararg val a: Anno)

val nc = 1

@Anno(x = []) // ERROR collection literal cannot be resolved: no operator 'of' in 'Int'
fun a() {}
@Anno([1]) // ERROR annotation argument must be a compile-time constant
fun b() {}
@Anno(*[]) // ERROR the spread operator (*foo) can only be applied in a vararg position
fun c() {}
@Bar([[]]) // ERROR only 'const val' can be used in constant expressions
fun d() {}
@Baz(Bar([[]])) // ERROR collection literal cannot be resolved: no operator 'of' in 'Anno'
fun e() {}
@Q([Bar([[]])]) // ERROR only 'const val' can be used in constant expressions
fun f() {}
@V(*[[]]) // ERROR only 'const val' can be used in constant expressions
fun g() {}
@Bar([Anno(1)])
fun ok() {}
