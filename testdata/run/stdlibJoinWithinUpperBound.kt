fun take(l: List<CharSequence>) = l.size

fun <T : CharSequence> longest(a: T, b: T): T = if (a.length >= b.length) a else b

fun main() {
    println(take(listOf("a", StringBuilder("b"))))
    val l: List<CharSequence> = listOf("a", StringBuilder("bc"))
    println(l)
    val m: Map<String, Appendable> = mapOf("x" to StringBuilder("s"), "y" to java.io.StringWriter())
    println(m.keys)
    println(longest("abc", StringBuilder("de")))
    println(longest("ab", StringBuilder("cde")).length)
    val c: Comparable<*> = listOf("a", StringBuilder("b")).first()
    println(c)
}
