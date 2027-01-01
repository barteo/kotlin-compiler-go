// The state machines of these functions and lambdas are laid out as
// kotlinc 2.5.0's: the dispatch at the start, the stores of null in place,
// and the lines of the entry, of each return of COROUTINE_SUSPENDED, of
// the code after each call and of the dispatch's default.
// TestStateMachineLayout compares them; it prints layout.out.
package layout

import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

@JvmInline
value class Meters(val n: Int)

suspend fun pause(x: Int): Int = x

suspend fun text(x: Int): String = "t$x"

suspend fun meters(x: Int): Meters = Meters(x)

suspend fun unit(x: Int) {
    if (x < 0) println(x)
}

suspend fun straight(n: Int): Int {
    val a = pause(n)
    val s = "x" + a
    println(s)
    val b = pause(a + 1)
    return a + b
}

suspend fun statements(n: Int): Int {
    unit(n)
    println("after")
    pause(n)
    val t = text(n)
    println(t)
    return n
}

suspend fun elvis(n: Int?): Int {
    val v = n ?: pause(3)
    return v + (n ?: pause(4))
}

suspend fun loop(n: Int): Int {
    var t = 0
    for (i in 0 until n) {
        val s = "s$i"
        t += pause(i)
        println(s)
    }
    return t
}

// A point that a backward branch reaches after a later point fills more
// fields clears them in place.
suspend fun clears(n: Int): Int {
    var total = 0
    var i = 0
    while (i < n) {
        total += pause(i)
        val a = "a$i"
        val b = "b$i"
        total += pause(a.length + b.length)
        println(a + b)
        i++
    }
    return total
}

tailrec suspend fun countdown(n: Int, acc: String): String {
    if (n == 0) return acc
    val s = text(n)
    println(s)
    return countdown(n - 1, acc + s)
}

suspend fun tries(n: Int): Int {
    // A catch clause has no line of its own in kc's code, so it is on
    // its try's last line.
    try {
        val x = pause(n)
        println(x)
        return x
    } catch (e: IllegalStateException) { return -1 }
}

suspend fun value(n: Int): Int {
    val m = meters(n)
    println(m.n)
    return m.n
}

val plain: suspend () -> Int = {
    val q = pause(1)
    q + pause(2)
}

val none: suspend () -> Int = {
    println("none")
    7
}

val guarded: suspend () -> Int = {
    val q = pause(1)
    try { q + pause(2) } catch (e: IllegalStateException) { 0 }
}

fun main() {
    var result: Any? = null
    val block: suspend () -> Any? = {
        val all = ArrayList<Any?>()
        all.add(straight(2))
        all.add(statements(3))
        all.add(elvis(null))
        all.add(elvis(5))
        all.add(loop(3))
        all.add(clears(2))
        all.add(countdown(2, ""))
        all.add(tries(4))
        all.add(value(6))
        all.add(plain())
        all.add(guarded())
        all.add(none())
        all
    }
    block.startCoroutine(Continuation(EmptyCoroutineContext) { result = it.getOrThrow() })
    println(result)
}
