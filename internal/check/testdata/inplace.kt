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

// A when without else that isn't exhaustive may run no branch.
fun whenNoElse(n: Int, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    when (n) { 1 -> f() }
}
fun whenNoElseMostOnce(n: Int, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    when (n) { 1 -> f(); 2 -> f() }
}
fun whenNoElseThen(n: Int, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    when (n) { 1 -> f() }
    f()
}
fun whenBoolean(b: Boolean, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    when (b) { true -> f(); false -> f() }
}
fun whenReturns(n: Int, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    when (n) { 1 -> return; 2 -> f() }
}

// return@label from a lambda called in place.
fun returnAtRun(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    run { if (cond()) return@run; f() }
}
fun returnAtRunMostOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    run { if (cond()) return@run; f() }
}
fun returnAtRunCalls(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    run { if (cond()) { f(); return@run }; f() }
}
fun returnAtRunThen(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    run { if (cond()) { f(); return@run }; f() }
    f()
}
fun returnAtForEach(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    listOf(1).forEach { if (cond()) return@forEach; f() }
}
fun returnAtOuter(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    run outer@{ listOf(1).forEach { if (cond()) return@outer }; f() }
}
fun returnAtFromLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    run { for (i in 0..2) { if (cond()) return@run } }
    f()
}
fun returnAtFinally(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    run { try { if (cond()) return@run } finally { f() } }
}
fun returnAtValue(f: () -> Int): Int {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    return run { if (cond()) return@run f(); f() }
}
fun returnAtInLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { run { if (cond()) return@run; f() } }
}

// Loops that break, continue or return.
fun breakAfter(xs: List<Int>, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (x in xs) { if (x > 0) { f(); break } }
}
fun breakAfterMostOnce(xs: List<Int>, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    for (x in xs) { if (x > 0) { f(); break } }
}
fun breakBefore(xs: List<Int>, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // WRONG_INVOCATION_KIND
    for (x in xs) { if (x > 0) break; f() }
}
fun returnInLoop(n: Int, f: () -> Int): Int {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    for (i in 0 until n) { if (i == 2) return f() }
    return f()
}
fun continueThenReturn(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { if (i == 1) continue; f(); return }
}
fun continueThenReturnMostOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    for (i in 0..3) { if (i == 1) continue; f(); return }
}
fun elvisContinue(x: String?, f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { val y = x ?: continue; f(); return }
}
fun whenContinue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    for (i in 0..3) {
        when { cond() -> continue; else -> { f(); return } }
    }
    f()
}
fun breakOuter(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    outer@ for (i in 0..3) { for (j in 0..3) { if (cond()) { f(); break@outer } } }
}
fun breakOuterMostOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    outer@ for (i in 0..3) { for (j in 0..3) { if (cond()) { f(); break@outer } } }
}
fun innerContinue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { for (j in 0..3) { if (cond()) continue }; f(); break }
}
fun whileBreak(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    var i = 0
    while (i < 3) { i++; if (i == 2) { f(); break } }
}
fun breakFinally(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { try { if (cond()) break } finally { f() } }
}

// while (true) leaves only by its jumps, but where nothing else leaves
// it, kotlinc counts its condition's false branch: it may not run.
fun whileTrueBreak(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    while (true) { f(); break }
}
fun whileTrueContinue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    while (true) { if (cond()) continue; f(); break }
}
fun whileTrueReturn(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    while (true) { if (cond()) { f(); return } }
}
fun whileTrueReturnThen(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    while (true) { if (cond()) { f(); return } }
    f()
}
fun returnThenWhileTrue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    f()
    while (true) { if (cond()) return }
}
fun doWhileFalse(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    do { f() } while (false)
}
fun doWhileFalseContinue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    do { if (cond()) continue; f() } while (false)
}
fun whileFalse(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    while (false) { f() }
}
fun doWhileTrueOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    do { f() } while (true)
}
fun doWhileTrueBreak(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    do { f(); if (cond()) break } while (true)
}

// A catch block starts where its try block starts or ends, not where it
// throws or returns.
class Boom : Exception()
fun retry(f: () -> Int): Int {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) }
    var n = 0
    while (true) {
        try { return f() } catch (e: Boom) { if (++n > 3) throw e }
    }
}
fun retryOnce(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    while (true) {
        try { f(); return } catch (e: Exception) { }
    }
}
fun catchAfterReturn(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    try { f(); cond(); return } catch (e: Exception) { }
    f()
}
fun catchAfterThrow(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }
    try { f(); f(); throw Boom() } catch (e: Boom) { }
}
fun catchAfterEnd(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) } // WRONG_INVOCATION_KIND
    try { f(); f(); if (cond()) return } catch (e: Exception) { }
}
fun catchNested(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) }
    try { try { f(); return } catch (e: Boom) { throw e } } catch (e: Exception) { }
    f()
}
fun catchInLoop(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.EXACTLY_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { try { f(); break } catch (e: Exception) { } }
}
fun catchContinue(f: () -> Unit) {
    contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) } // WRONG_INVOCATION_KIND
    for (i in 0..3) { try { f(); continue } catch (e: Exception) { } }
}
