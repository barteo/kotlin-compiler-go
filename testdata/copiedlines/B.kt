package l

import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

fun main() {
    val q = 3
    val g = later {
        val z = q * 2
        z + 1
    }
    println(g())
    obj {
        q + 4
    }.run()
    deferred {
        q + 5
    }.startCoroutine(Continuation(EmptyCoroutineContext) { println(it) })
}
