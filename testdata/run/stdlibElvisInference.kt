// Elvis operands whose type variables come from the other side: emptySet()
// after a List, a generic operator get before emptyList<Int>().

class C {
    private val m = mutableMapOf<String, Any>()
    @Suppress("UNCHECKED_CAST")
    operator fun <T> get(key: String): List<T>? = m[key] as List<T>?
    fun put(key: String, v: Any) { m[key] = v }
}

fun a(x: List<Int>?): Collection<Int> {
    val r = x ?: emptySet()
    return r
}

fun b(c: Any?): Any {
    val x = c ?: emptyList<Int>()
    return x
}

fun d(c: C): List<Int> {
    val r = c["key"] ?: emptyList<Int>()
    return r
}

fun e(c: C): List<Int> {
    val r = (c["key"]) ?: emptyList<Int>()
    return r
}

fun main() {
    println(a(null)); println(a(listOf(1)))
    println(b(null)); println(b("s"))
    val c = C(); println(d(c)); c.put("key", listOf(2, 3)); println(d(c)); println(e(c))
}
