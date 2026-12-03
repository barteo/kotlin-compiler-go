// The common supertype of two builtin types is K2's: Comparable<*> &
// Serializable, or Number & Comparable<*> for two numbers; Unit's is Any.

fun <T> sel(a: T, b: T): T = a
fun <T : Number> num(a: T, b: T): T = a

fun test(b: Boolean, i: Int, l: Long, s: String) {
    val x: Int = sel(1, "") // ERROR inferred type is Comparable<*> & Serializable but Int was expected
    val c: Comparable<*> = sel(i, s)
    val ser: java.io.Serializable = if (b) i else s
    val n: Number = if (b) i else l
    val nc: Comparable<*> = if (b) i else l
    val d = num(i, l).toDouble()
    val u: Comparable<*> = sel(Unit, 1) // ERROR type mismatch
    val arr = arrayOf("a", 1) // ERROR type argument for reified type parameter 'T' was inferred to the intersection of ['Comparable<*>' & 'Serializable']
    val ok = arrayOf<Any>("a", 1)
    sel(i, s).length // ERROR unresolved reference: length
}
