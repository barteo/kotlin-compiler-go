// A function value passed to an overloaded function that takes a suspend
// function type is converted to it, as in K2; a candidate that needs no
// conversion comes first.

import kotlin.coroutines.*

val plain: () -> String = { "plain" }
val suspending: suspend () -> String = { "suspending" }

@JvmName("pickString")
fun pick(block: suspend () -> String): suspend () -> String = block
fun pick(block: suspend () -> Unit): String = "unit"

fun which(f: () -> String): String = "plain " + f()
fun which(f: suspend () -> String): String = "suspend"

fun run(block: suspend () -> String): String {
    var out = ""
    block.startCoroutine(Continuation(EmptyCoroutineContext) { out = it.getOrThrow() })
    return out
}

fun main() {
    println(run(pick(plain)))
    println(run(pick(suspending)))
    println(which(plain))
    println(which(suspending))
}
