package cleanup

import kotlin.coroutines.*
import kotlin.coroutines.intrinsics.*
import kotlin.coroutines.suspendCoroutine

var pending: Continuation<Unit>? = null
suspend fun pause(): Unit = suspendCoroutineUninterceptedOrReturn { c -> pending = c; COROUTINE_SUSPENDED }
suspend fun pauseWith(s: String): String { pause(); return s }
fun use(vararg xs: Any?) { sink += xs.size }
var sink = 0

suspend fun straight(n: Int) {
    val a = "a" + n
    val b = "b" + n
    pause()
    use(a, b)
    pause()
    use(n)
}

suspend fun branches(c: Boolean) {
    if (c) {
        val a = "a"
        val b = "b"
        pause()
        use(a, b)
    } else {
        pause()
    }
    pause()
}

suspend fun loop(n: Int) {
    var i = 0
    while (i < n) {
        val x = pauseWith("x$i")
        val y = "y$i"
        pause()
        use(x, y)
        i++
    }
}

suspend fun copies(list: List<String>) {
    list.forEach { pause(); use(it) }
    val m = list.map { it.length }
    pause()
    use(m)
}

suspend fun stdlibCopies(list: List<String>): Int {
    repeat(2) { pause(); use(it) }
    val joined = list.mapIndexed { i, s -> pause(); s + i }
    val total = list.fold(0) { acc, s -> pause(); acc + s.length }
    java.io.StringReader("r").use { r -> pause(); use(r.read()) }
    val got = suspendCoroutine<String> { c -> pending = Continuation(c.context) { c.resumeWith(Result.success("s")) } }
    val big = list.filter { pause(); it.isNotEmpty() }.takeIf { it.isNotEmpty() }?.let { l -> pause(); l.size } ?: 0
    use(joined, got)
    return total + big
}

// The tail call jumps back to the start: the first point clears what the
// second saved.
tailrec suspend fun countdown(n: Int, acc: String): String {
    if (n == 0) return acc
    pause()
    val x = "x$n"
    pause()
    use(acc, x)
    return countdown(n - 1, acc + x)
}

fun main() {
    var done = 0
    val all = listOf<suspend () -> Unit>({ straight(1) }, { branches(true) }, { branches(false) }, { loop(3) }, { copies(listOf("p", "q")) }, { sink += stdlibCopies(listOf("ab", "c")) }, { sink += countdown(2, "").length })
    for (f in all) {
        f.startCoroutine(Continuation(EmptyCoroutineContext) { it.getOrThrow(); done++ })
        while (true) { val p = pending ?: break; pending = null; p.resume(Unit) }
    }
    println("done $done sink $sink")
}
