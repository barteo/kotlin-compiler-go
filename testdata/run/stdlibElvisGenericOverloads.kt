// An elvis, an if or a when whose sides are generic calls, passed to an
// overloaded function, infers their type arguments with the candidate it
// fits, as K2's synthetic call does.
fun <T> nul(): List<T>? = null
fun <T> some(vararg xs: T): List<T>? = xs.toList()

fun take(x: Iterable<Int>): String = "iterable ${x.toList()}"
fun take(x: Sequence<Int>): String = "sequence ${x.toList()}"

fun viaElvis(): String = take(nul() ?: emptyList())
fun viaElvisSome(): String = take(some(1, 2) ?: emptyList())
fun viaIf(c: Boolean): String = take(if (c) some(3)!! else emptyList())
fun viaWhen(k: Int): String = take(
    when (k) {
        1 -> listOf(4)
        2 -> nul()!!
        else -> emptyList()
    }
)

fun yielded(): List<Int> = sequence { yieldAll(nul() ?: emptyList()); yieldAll(some(5, 6) ?: emptyList()) }.toList()

fun built(): List<String> = buildList {
    add("a")
    addAll(nul() ?: emptyList())
    addAll(some("b") ?: emptyList())
}

fun plusAssigned(): Set<String> {
    val s = mutableSetOf("x")
    s += nul() ?: emptySet()
    s += some("y") ?: emptySet()
    return s
}

fun single(): List<Int> {
    val l = mutableListOf(0)
    l.addAll(nul() ?: emptyList())
    return l
}

fun main() {
    println(viaElvis())
    println(viaElvisSome())
    println(viaIf(true))
    println(viaIf(false))
    println(viaWhen(1))
    println(viaWhen(3))
    println(yielded())
    println(built())
    println(plusAssigned())
    println(single())
}
