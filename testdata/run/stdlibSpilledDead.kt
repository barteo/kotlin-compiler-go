// A state machine doesn't hold on to an object that isn't used after the
// suspension point, also if the function suspends again.
import kotlin.coroutines.*
import kotlin.coroutines.intrinsics.*

class Big(val n: Int)

// Says whether the function that calls it has saved a Big.
suspend fun pause(at: String) = suspendCoroutineUninterceptedOrReturn<Unit> { c ->
    val kept = c.javaClass.declaredFields.filter { '$' in it.name }.any { it.isAccessible = true; it.get(c) is Big }
    println("$at: ${if (kept) "kept" else "gone"}")
}

suspend fun straight(b: Big) {
    pause("straight ${b.n}")
    pause("straight, after")
    pause("straight, at the end")
}

suspend fun used(b: Big) {
    pause("used")
    pause("used, later")
    println(b.n)
    pause("used, at the end")
}

suspend fun branches(b: Big, more: Boolean) {
    if (b.n > 2) pause("branch")
    if (more) {
        pause("more")
        println(b.n)
    } else {
        pause("no more")
    }
    pause("branches, at the end")
}

suspend fun caught(b: Big) {
    pause("caught")
    try {
        pause("in try")
        error("failed")
    } catch (e: IllegalStateException) {
        println("${e.message} ${b.n}")
        pause("in catch")
    }
    pause("caught, at the end")
}

suspend fun loop(b: Big) {
    println(b.n)
    for (i in 0..1) pause("loop $i")
}

suspend fun loopUsed(b: Big) {
    for (i in 0..1) {
        pause("used in loop $i")
        println(b.n)
    }
    pause("loop, at the end")
}

suspend fun assigned(first: Big) {
    var b = first
    println(b.n)
    pause("assigned, before")
    b = Big(b.n + first.n)
    pause("assigned")
    println(b.n)
    pause("assigned, at the end")
}

suspend fun scoped(b: Big) {
    b.let {
        println(it.n)
        pause("scoped")
    }
    pause("scoped, at the end")
}

fun main() {
    val body: suspend () -> Unit = {
        straight(Big(1))
        used(Big(2))
        branches(Big(3), true)
        branches(Big(4), false)
        caught(Big(5))
        loop(Big(6))
        loopUsed(Big(7))
        assigned(Big(8))
        scoped(Big(9))
        val inLambda = Big(10)
        println(inLambda.n)
        pause("lambda")
        pause("lambda, at the end")
    }
    body.startCoroutine(Continuation(EmptyCoroutineContext) { println(it) })
}
