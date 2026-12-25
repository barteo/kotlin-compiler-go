// Type arguments of an invoke operator on any receiver, as kotlinc's
// grammar takes them after every postfix expression: a string literal,
// "price"<BigDecimal>(), as query DSLs name a column, a template, a
// number, a parenthesized expression, a constructor call's result with a
// trailing lambda and a function call's result.
inline operator fun <reified T> String.invoke(): String = this + ":" + T::class.java.simpleName

inline operator fun <reified T> Int.invoke(s: String): String = "$this$s:" + T::class.java.simpleName

class Cols(val name: String)

inline operator fun <reified T> Cols.invoke(f: () -> String): String = name + f() + ":" + T::class.java.simpleName

fun column() = "col"

fun main() {
    println("a"<Int>())
    println("price"<java.math.BigDecimal>())
    val n = 1
    println("x$n"<String>())
    println(("b")<Long>())
    println(1<Int>("q"))
    println(Cols("l")<Int> { "!" })
    println(column()<Double>())
    // Comparisons are still comparisons.
    val a = 3
    val b = 2
    println(1 < 2)
    println(a < b && b > 1)
    println("a" < "b" == 2 > 1)
}
