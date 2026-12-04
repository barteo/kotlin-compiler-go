package p

inline fun twice(f: () -> Unit) {
    f()
    f()
}

fun main() {
    val xs = listOf(1, 2, 3)
    xs.forEach { x ->
        println(x)
    }
    twice {
        println("hi")
    }
    val y = "a".let { it + other(it) }
    println(y)
}
