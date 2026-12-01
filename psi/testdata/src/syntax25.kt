// Kotlin 2.5 lexer and parser changes.

fun unions(x: Int | String, y: (A | B)?): List<C | D> = TODO()

fun unionNotInCasts(x: Any) {
    val a = x as A | B
    val b = x is A | B
    val c = a | b
}

fun A | B.receiver() {}

fun intersectionThenUnion(x: T & Any | E) {}

class Destructuring {
    fun f(p: Pair<Int, Int>) {
        val (a, b) = p
        get() = 1
    }
}

enum class Entries {
    data(1),
    open { },
    value,
}

error class NotFound(val key: String)

error object Missing

fun errors() {
    error("not a modifier here")
    val error = 1
    error class Local
}
