// The program's inline functions inline the lambdas of the parameters
// their bodies invoke explicitly, block.invoke(args), as block(args):
// the lambdas may return from their callers and call suspend functions.

import kotlin.coroutines.*

inline fun <T> T.alsoX(block: (T) -> Unit): T {
    block.invoke(this)
    return this
}

inline fun twice(block: () -> Int): Int = block.invoke() + block()

inline fun String.withLen(block: String.(Int) -> String): String = block.invoke(this, length)

inline fun each(xs: IntArray, action: (Int) -> Unit) {
    for (x in xs) action.invoke(x)
}

fun firstOver(xs: IntArray, limit: Int): Int {
    xs.alsoX { for (x in it) if (x > limit) return x }
    return -1
}

fun sumUntil(xs: IntArray, stop: Int): Int {
    var sum = 0
    for (x in xs) {
        each(intArrayOf(x, x)) {
            if (it == stop) return sum
            sum += it
        }
    }
    return sum
}

fun skipEven(xs: IntArray): String {
    val sb = StringBuilder()
    for (x in xs) {
        twice {
            if (x % 2 == 0) return@twice 0
            sb.append(x)
            x
        }
    }
    return sb.toString()
}

suspend fun value(x: Int): Int = suspendCoroutine { it.resume(x * 10) }

inline fun runX(block: () -> Unit) {
    block.invoke()
}

suspend fun suspending(): Int {
    var r = 0
    runX { r = value(4) }
    return r
}

fun main() {
    println(firstOver(intArrayOf(1, 5, 9), 4))
    println(firstOver(intArrayOf(1, 2), 4))
    println(sumUntil(intArrayOf(1, 2, 3), 3))
    println(skipEven(intArrayOf(1, 2, 3, 4, 5)))
    println(twice { 21 })
    println("abc".withLen { n -> this + n })
    var result = 0
    ::suspending.startCoroutine(Continuation(EmptyCoroutineContext) { result = it.getOrThrow() })
    println(result)
}
