package r

inline fun outer(f: () -> Int): Int {
    val a = inner { f() + 1 }
    return a * 2
}

inline fun inner(g: () -> Int): Int {
    val b = g()
    return b
}

inline fun withDefault(x: Int = 5, h: (Int) -> Int): Int {
    return h(x)
}

class Box(val v: Int) {
    fun go(): Int {
        val r = outer {
            v
        }
        return r + withDefault { it + v }
    }
}

fun scopes(s: StringBuilder): String {
    s.apply {
        append("a")
    }.also {
        it.append("b")
    }
    return listOf(1, 2).filter { it > 1 }.joinToString { "x$it" }
}

suspend fun sus(): Int {
    val l = listOf(1)
    l.forEach {
        kotlinx.coroutines.yield()
    }
    return l.sum()
}

fun main() {
    println(Box(3).go())
    println(scopes(StringBuilder()))
}
