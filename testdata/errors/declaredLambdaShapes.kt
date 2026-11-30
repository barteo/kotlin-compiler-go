// A lambda's untyped parameter takes the type another lambda for a
// related variable declares, whose members it then has.

fun <T> select(vararg x: T) = x[0]

fun bad() {
    select({ x: Int, y -> y.length }, { x, y: Number -> x.inv() }) // ERROR unresolved reference: length
    select({ x, y -> x.inv() }, { x: Int -> x }) // ERROR cannot infer
}
