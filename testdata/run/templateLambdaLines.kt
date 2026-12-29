// A line ends a statement in the braces of a lambda or a when in a string template.
class Out {
    val text = StringBuilder()
    fun put(a: String, b: String) {
        text.append(a).append('=').append(b).append(';')
    }
}

fun out(f: Out.() -> Unit): String {
    val o = Out()
    o.f()
    return o.text.toString()
}

fun raw(i: Int) = """{"items":${out {
    put("id", if (i == 3) "bad" else "u$i")
    put("n", "x" + "y")
}}}"""

fun plain(i: Int) = "${ i
    .toString() }${ when (i) {
    1 -> "one"
    else -> {
        val z = i
        "$z"
    }
} }"

fun main() {
    println(raw(1))
    println(raw(3))
    println(plain(1) + plain(2))
}
