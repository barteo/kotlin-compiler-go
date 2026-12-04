// A member extension's dispatch receiver is the innermost implicit
// receiver whose class declares it: with(delegate) { calculate(2) } in an
// override of calculate is the delegate's, not this's.

class Scope

interface Strategy {
    fun Scope.calculate(n: Int): String
}

class Leaf : Strategy {
    override fun Scope.calculate(n: Int): String = "leaf"
}

class Wrapper(private val delegate: Strategy) : Strategy {
    override fun Scope.calculate(n: Int): String {
        if (n > 1) return "own"
        val a = with(delegate) { calculate(2) }
        val b = with(delegate) { this@calculate.calculate(2) }
        val c = calculate(2)
        return "$a $b $c"
    }

    fun outside(): String = object {
        fun go() = with(Scope()) { calculate(2) }
    }.go()
}

fun main() {
    with(Wrapper(Leaf())) { println(Scope().calculate(1)) }
    println(Wrapper(Leaf()).outside())
}
