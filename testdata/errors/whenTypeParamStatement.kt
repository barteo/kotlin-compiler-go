// A when statement, not only an expression, over a value of a type
// parameter bounded by Boolean, an enum or a sealed class must be
// exhaustive, as over the bound.
enum class E { A, B }
sealed class S { class X : S(); class Y : S() }

fun <T : Boolean> f(x: T) {
    when (x) { // ERROR 'when' expression must be exhaustive
        true -> println(1)
    }
    when (x) {
        true -> println(1)
        false -> println(2)
    }
}

fun <T : E> g(x: T) {
    when (x) { // ERROR 'when' expression must be exhaustive
        E.A -> println(3)
    }
    when (x) {
        E.A -> println(3)
        E.B -> println(4)
    }
}

fun <T : S> h(x: T) {
    when (x) { // ERROR 'when' expression must be exhaustive
        is S.X -> println(5)
    }
    when (x) {
        is S.X -> println(5)
        is S.Y -> println(6)
    }
}

fun <T> k(x: T) {
    when (x) {
        is String -> println(7)
    }
}
