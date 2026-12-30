// The warnings kotlinc 2.5.0 reports of the contracts' callsInPlace
// effects below, as TestWarningsInPlace reads them: each line ends with a
// comment naming the warnings it reports, if any.
@file:OptIn(ExperimentalContracts::class)
import kotlin.contracts.*

fun bar(x: () -> Unit) {}
inline fun inl(x: () -> Unit) { x() }
inline fun cross(crossinline x: () -> Unit) { x() }
fun cond(): Boolean = true

fun once(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    f()
}
fun twice(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    f()
    f()
}
fun zero(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
}
fun maybe(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    if (cond()) f()
}
fun branches(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    if (cond()) f() else f()
}
fun earlyReturn(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    if (cond()) {
        f()
        return
    }
    f()
}
fun earlyReturnMissing(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    if (cond()) return
    f()
}
fun throwing(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    if (cond()) throw Exception()
    f()
}
fun erroring(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    if (cond()) error("x") else f()
}
fun atMost(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    if (cond()) f()
}
fun atMostTwice(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // WRONG_INVOCATION_KIND
    f()
    if (cond()) f()
}
fun atLeast(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) }
    f()
    while (cond()) f()
}
fun atLeastLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) } // WRONG_INVOCATION_KIND
    while (cond()) f()
}
fun atLeastDo(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) }
    do { f() } while (cond())
}
fun forLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 1..3) f()
}
fun unknown(f: () -> Unit) {
    contract { callsInPlace(f) }
    for (i in 1..3) f()
}
fun viaRun(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    run { f() }
}
fun viaInl(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    inl { f() }
}
fun viaInlArg(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    inl(f)
}
fun viaOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    once(f)
}
fun viaInvoke(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    f.invoke()
}
fun viaWhen(f: () -> Unit, x: Int) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    when (x) {
        1 -> f()
        else -> f()
    }
}
fun tryCatch(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    try { f() } catch (e: Exception) { }
}
fun tryFinally(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    try { f() } finally { }
}
fun tryRethrow(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    try { f() } catch (e: Exception) { throw e }
}
fun finallyCalls(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    try { cond() } finally { f() }
}
fun returnInTry(f: () -> Int): Int {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    try { return f() } catch (e: Exception) { return 1 }
}
fun andAnd(f: () -> Boolean): Boolean {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    return cond() && f()
}
fun elvis(f: () -> String?): String {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    return f() ?: "x"
}
fun leakArg(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    bar(f) // LEAKED_IN_PLACE_LAMBDA
}
fun leakVal(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    val g = f // LEAKED_IN_PLACE_LAMBDA
    g()
}
fun leakAssign(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    val g: () -> Unit
    g = f // LEAKED_IN_PLACE_LAMBDA
    g()
}
fun leakReturn(f: () -> Unit): () -> Unit {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    return f // LEAKED_IN_PLACE_LAMBDA
}
fun leakLocalFun(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    fun g() { f() } // LEAKED_IN_PLACE_LAMBDA
    g()
}
fun leakObject(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    object : Runnable { override fun run() { f() } }.run() // LEAKED_IN_PLACE_LAMBDA
}
fun leakLambda(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    bar { f() } // LEAKED_IN_PLACE_LAMBDA
}
fun leakLet(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    f.let { it() } // LEAKED_IN_PLACE_LAMBDA
}
fun leakToString(f: () -> Unit): String {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    return f.toString() // LEAKED_IN_PLACE_LAMBDA
}
fun crossLambda(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // LEAKED_IN_PLACE_LAMBDA
    cross { f() } // LEAKED_IN_PLACE_LAMBDA
}
fun two(f: () -> Unit, g: () -> Unit) {
    contract {
        callsInPlace(f, InvocationKind.EXACTLY_ONCE)
        callsInPlace(g, InvocationKind.AT_MOST_ONCE) // WRONG_INVOCATION_KIND
    }
    f()
    g()
    g()
}
fun inlineLambdaInLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // WRONG_INVOCATION_KIND
    listOf(1).forEach { f() }
}
fun compareIt(f: () -> Unit, g: () -> Unit): Boolean {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    return f == g
}
fun whileTrue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) } // WRONG_INVOCATION_KIND
    while (true) {
        f()
    }
}
fun whileTrueMostOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // WRONG_INVOCATION_KIND
    while (true) {
        f()
    }
}
fun doWhileTrue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) }
    do {
        f()
    } while (true)
}

// A parameter that leaks is called no times, which the kind may not
// allow.
fun leakOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // LEAKED_IN_PLACE_LAMBDA WRONG_INVOCATION_KIND
    anyArg(f) // LEAKED_IN_PLACE_LAMBDA
}
fun leakAtLeastOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) } // LEAKED_IN_PLACE_LAMBDA WRONG_INVOCATION_KIND
    f()
    anyArg(f) // LEAKED_IN_PLACE_LAMBDA
}
fun leakReceiver(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // LEAKED_IN_PLACE_LAMBDA WRONG_INVOCATION_KIND
    f()
    val s = f.toString()::length // LEAKED_IN_PLACE_LAMBDA
}
fun leakWith(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // LEAKED_IN_PLACE_LAMBDA WRONG_INVOCATION_KIND
    with(f) { this() } // LEAKED_IN_PLACE_LAMBDA
}
fun anyArg(x: Any?) {}
inline fun many(g: () -> Unit) { g(); g() }

// A callable reference reads its receiver, which neither leaks nor is
// called.
fun refRun(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    run(f::invoke)
}
fun refMostOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    bar(f::invoke)
}
fun refArg(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    f()
    anyArg(f::invoke)
}
fun refInline(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    many(f::invoke)
    f()
}
fun refVal(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    val r = f::toString
    r() // RETURN_VALUE_NOT_USED
}

// The receiver of a safe call is checked for null: it neither leaks nor
// is called, and the call may not run.
fun safeInvoke(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    f?.invoke() // UNNECESSARY_SAFE_CALL
}
fun safeAndCall(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    f()
    f?.invoke() // UNNECESSARY_SAFE_CALL
}
fun safeLet(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    f?.let { it() } // UNNECESSARY_SAFE_CALL
}
fun safeLetCalls(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    f?.let { f() } // UNNECESSARY_SAFE_CALL
}
fun safeChain(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    val n = f?.toString()?.length // UNNECESSARY_SAFE_CALL
    f()
}
fun safeVal(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    f()
    val g = f?.toString() // UNNECESSARY_SAFE_CALL
}
fun safeCond(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    if (f?.invoke() == null) f() // UNNECESSARY_SAFE_CALL
}
fun safeElvis(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    val r = f?.invoke() ?: f() // UNNECESSARY_SAFE_CALL
}
fun safeElse(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    if (cond()) f?.invoke() else f() // UNNECESSARY_SAFE_CALL
}
fun safeLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    for (i in 0..2) f?.invoke() // UNNECESSARY_SAFE_CALL
}
