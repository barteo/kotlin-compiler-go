// Calls that name their arguments wrongly, reported as kotlinc 2.4.21
// does: with the parameters they leave without a value.
package named

fun foo(x: Int) {}

fun three(p1: Int, p2: String, p3: Double) {}

fun calls(f: (Int) -> Unit, g: (value: Int) -> Unit, h: String.(Int) -> Unit) {
    foo(y = 1) // ERROR no value passed for parameter 'x'
    three(1, p3 = 2.0, "") // ERROR no value passed for parameter 'p2'
    f(p0 = 1) // ERROR named arguments are not allowed for function types
    g(value = 1) // ERROR named arguments are not allowed for function types
    g.invoke(value = 1) // ERROR named arguments are not allowed for function types
    f.invoke(p0 = 1) // ERROR cannot find a parameter with this name: p0
    "".h(p0 = 1) // ERROR no value passed for parameter 'p2'
}
