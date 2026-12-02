// Unnamed local variables, val _ = e (Kotlin 2.5): each evaluates its
// initializer and declares nothing, so it may be repeated.

import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

var calls = 0

fun next(): Int {
    calls++
    println("next $calls")
    return calls
}

fun unit() {
    println("unit")
}

fun big(): Long = 1L shl 40

inline fun twice(f: () -> Unit) {
    f()
    f()
}

suspend fun suspending(): String = "s"

class Holder {
    init {
        val _ = next()
        val _ = next()
    }
}

fun main() {
    val _ = next()
    val _ = next()
    val _: Any = next()
    val _ = big()
    val _: Double = 1.5
    val _: Unit = unit()
    val x = next()
    println("x = $x")
    twice {
        val _ = next()
    }
    val f = { _: Int ->
        val _ = next()
        "lambda"
    }
    println(f(0))
    val (_, b) = Pair(next(), "b")
    println(b)
    for (_ in 1..2) {
        val _ = next()
    }
    when (val _ = unit()) {
        Unit -> println("unit subject")
    }
    when (val u = unit()) {
        is Unit -> println("named unit subject: $u")
    }
    Holder()
    val c = suspend {
        val _ = suspending()
        val _ = suspending()
        "suspend"
    }
    var result: String? = null
    c.startCoroutineDirect { result = it }
    println(result)
    println("calls = $calls")
}

fun <T> (suspend () -> T).startCoroutineDirect(done: (T) -> Unit) {
    startCoroutine(object : Continuation<T> {
        override val context = EmptyCoroutineContext
        override fun resumeWith(result: Result<T>) = done(result.getOrThrow())
    })
}
