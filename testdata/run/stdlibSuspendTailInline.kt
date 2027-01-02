// Suspend functions whose only suspension points are copies of inline
// suspend functions in tail position, and inline suspend functions that
// nothing calls: as kotlinc, kc gives neither a state machine.

import kotlin.coroutines.*
import kotlin.coroutines.intrinsics.*

val pending = ArrayDeque<() -> Unit>()

fun later(f: () -> Unit) { pending.addLast(f) }

// suspendCoroutine's body marks its suspension point as returning its
// type parameter, Unit here: the copy is a tail call in a Unit function.
suspend fun skipOrWait(t: Long) {
    if (t <= 0) return
    return suspendCoroutine { c ->
        later { c.resume(Unit) }
    }
}

suspend fun waitUnit(): Unit = suspendCoroutine { c ->
    later { c.resume(Unit) }
}

suspend fun waitStatement() {
    suspendCoroutine<Unit> { c ->
        later { c.resume(Unit) }
    }
}

suspend fun fail() {
    suspendCoroutine<Unit> { c ->
        later { c.resumeWithException(IllegalStateException("boom")) }
    }
}

// The program's own inline function, as kotlinx.coroutines'
// suspendCancellableCoroutine is in its module.
private suspend inline fun <T> parked(crossinline f: (Continuation<T>) -> Unit): T =
    suspendCoroutineUninterceptedOrReturn { c ->
        f(c)
        COROUTINE_SUSPENDED
    }

suspend fun parkUnit() {
    parked<Unit> { c ->
        later { c.resume(Unit) }
    }
}

suspend fun parkIf(t: Long) {
    if (t > 0) parked<Unit> { c ->
        later { c.resume(Unit) }
    }
}

// Inline suspend functions that can't be called: their own methods are
// the bodies to inline, without state machines or $$forInline twins.
class Waiter {
    var n = 2

    private suspend inline fun <reified T> privateReified(crossinline more: () -> Boolean) {
        while (more()) {
            suspendCoroutine<Unit> { c ->
                later { c.resume(Unit) }
            }
            println(T::class.java.simpleName)
        }
    }

    private suspend inline fun private(crossinline more: () -> Boolean) {
        while (more()) {
            suspendCoroutine<Unit> { c ->
                later { c.resume(Unit) }
            }
        }
    }

    suspend inline fun <reified T> publicReified(crossinline more: () -> Boolean) {
        while (more()) {
            suspendCoroutine<Unit> { c ->
                later { c.resume(Unit) }
            }
            println(T::class.java.simpleName)
        }
    }

    suspend fun run() {
        privateReified<String> { n-- > 0 }
        n = 1
        private { n-- > 0 }
        n = 1
        publicReified<Int> { n-- > 0 }
    }
}

private suspend inline fun topPrivate(crossinline more: () -> Boolean) {
    while (more()) {
        suspendCoroutine<Unit> { c ->
            later { c.resume(Unit) }
        }
    }
}

suspend fun topCaller() {
    var n = 2
    topPrivate { n-- > 0 }
}

fun main() {
    var result: Result<Unit>? = null
    suspend {
        skipOrWait(0)
        skipOrWait(1)
        println("skipOrWait")
        waitUnit()
        println("waitUnit")
        waitStatement()
        println("waitStatement")
        println(runCatching { fail() }.exceptionOrNull()?.message)
        parkUnit()
        println("parkUnit")
        parkIf(1)
        parkIf(0)
        println("parkIf")
        Waiter().run()
        topCaller()
        println("topCaller")
    }.startCoroutine(Continuation(EmptyCoroutineContext) { result = it })
    while (pending.isNotEmpty()) pending.removeFirst()()
    println(result)
}
