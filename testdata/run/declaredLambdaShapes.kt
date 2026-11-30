// Lambdas passed for related variables take the parameter types the
// others declare, as in K2: both of select({ x: Int, y -> },
// { x, y: Number -> }) take (Int, Number).

fun <K> id(x: K): K = x
fun <T> select(vararg x: T) = x[0]

fun main() {
    val f = select({ x: Int, y -> y.toByte() }, { x, y: Number -> x.inv() })
    println(f(5, 3.7))
    val g = select(id { x, y -> x.inv() + y.toByte() }, { x: Int, y -> y.toByte() }, { x, y: Number -> x.inv() })
    println(g(1, 2L))
    val h = select({ x, y -> "$x/$y" }, id { x: String, y -> y.toString() }, id { x, y: Char -> x })
    println(h("a", 'b'))
}
