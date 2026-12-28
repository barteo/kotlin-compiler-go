// The lambdas and local functions of an interface companion's
// initializers and init blocks: static methods of the companion, as
// kotlinc writes them, or of the interface, whose static initializer
// runs them, where the companion's properties are @JvmField.
package ifacecompanion

fun interface Fn { fun f(x: Int): Int }

interface I {
    fun d(): Int = 1
    companion object {
        val a: () -> Int = { 1 }
        val b = listOf(1, 2).map { it * 2 }
        val c = Fn { it + 3 }
        @JvmStatic fun s() = listOf(1).map { it }
        init {
            val r = Runnable { println("init") }
            r.run()
            fun loc(x: Int) = x * 3
            println(loc(2))
            val g = fun(i: Int): Int { return i }
            println(g(1))
        }
    }
}

interface J {
    companion object {
        @JvmField val a: () -> Int = { 2 }
        @JvmField val b: () -> Int = { 3 }
        init { val r = Runnable { println("j") }; r.run() }
    }
}
