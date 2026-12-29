// A name that a local variable, a parameter or a lambda parameter hides is
// still called as the function-typed property of the class around it.
class Timer(private val clock: () -> Long) {
    fun local(): Long {
        val clock = 5
        return clock + clock()
    }
    fun param(clock: String): String = clock + clock()
    fun loop(): List<Long> = listOf(1, 2).map { clock -> clock + clock() }
    fun shown(clock: () -> Long): Long = clock() // the nearest that can be
}

class Tagged(val tag: (String) -> String) {
    fun tag(n: Int): String = "fun $n"
    fun own(tag: Int): String = tag(tag)
}

open class Base(protected val step: (Int) -> Int)
class Derived : Base({ it * 2 }) {
    fun twice(step: Int): Int = step(step(step))
}

class Counter { operator fun invoke(n: Int): Int = n + 100 }
class Holder(private val count: Counter) {
    fun of(count: Int): Int = count(count)
}

fun main() {
    val t = Timer { 37L }
    println(t.local())
    println(t.param("p"))
    println(t.loop())
    println(t.shown { 1L })
    println(Tagged { "tag $it" }.own(3))
    println(Derived().twice(3))
    println(Holder(Counter()).of(1))
}
