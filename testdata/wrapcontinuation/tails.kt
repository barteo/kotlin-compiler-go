// Suspend functions in tail form, which Kotlin 2.5 compiles with a call
// of TailCallAsyncStackTraceEntryKt.wrapContinuation before each tail
// call (WrapContinuationForTailCallFunctions), and suspend lambdas, whose
// state machines check the result before their dispatch unless a
// suspension point is in a try. See internal/driver/wrapcontinuation_test.go.
package tails

import kotlin.coroutines.*
import kotlin.coroutines.intrinsics.*

suspend fun callee(x: Int): Int = x
suspend fun calleeUnit(x: Int) {}
suspend fun withDefault(x: Int, y: String = "d"): String = y + x
class Options
suspend fun compile(makeZip: Boolean = false, options: Options): Int = if (makeZip) 1 else 2

suspend fun locals(a: Int, s: String): Int {
    val local = a + s.length
    return callee(local)
}
suspend fun primitives(a: Long, d: Double, f: Float, b: Byte, sh: Short, c: Char, z: Boolean) {
    calleeUnit(a.toInt() + d.toInt() + f.toInt() + b + sh + c.code + if (z) 1 else 0)
}
suspend fun unit(a: Int): Unit {
    calleeUnit(a)
}
suspend fun defaults(a: Int): String = withDefault(a)
suspend fun namedDefault(): Int = compile(
    options = Options()
)
suspend fun branches(a: Int): Int = if (a > 0) callee(a) else callee(-a)
suspend fun scopes(a: Int, b: Int): Int {
    val x = 1
    val y = 2
    if (a > 0) {
        val z = 3
        return callee(x + y + z)
    }
    return callee(x + b)
}
suspend fun closedScope(a: Int): Int {
    val x = 1
    run { val w = a }
    for (i in 0..1) {
        val q = i
    }
    val y = 2
    return callee(x + y)
}
suspend fun Int.extension(a: Int): Int {
    val x = 1
    return callee(this + x + a)
}
suspend fun invokes(f: suspend (Int) -> Int, a: Int): Int {
    val x = a
    return f(x)
}
suspend fun lambdaLocal(): Int {
    val l = { 1 }
    return callee(l())
}
suspend fun whenBranches(a: Int): Int = when (a) {
    1 -> {
        val k = 2
        callee(k)
    }
    else -> callee(a)
}
suspend fun intrinsic(a: Int): Int = suspendCoroutineUninterceptedOrReturn { c ->
    c.resumeWith(Result.success(a))
    COROUTINE_SUSPENDED
}
suspend fun stdlibInline(a: Int): Int = suspendCoroutine { it.resumeWith(Result.success(a)) }
suspend inline fun inlined(x: Int): Int = callee(x)
suspend fun callsInline(a: Int): Int = inlined(a)
suspend fun reference(a: Int): Int {
    val g: suspend (Int) -> Int = ::callee
    return g(a)
}

@JvmInline
value class V(val i: Int)
suspend fun valueClass(v: V, c: Char): Int = callee(v.i)

class C(val f: Int) {
    suspend fun member(b: Boolean): Int = callee(if (b) f else 0)
}
interface I {
    suspend fun default(a: Int): Int = callee(a)
}
class D : I
fun interface F {
    suspend fun go(a: Int): Int
}
val f = F { a -> callee(a) }

// Not in tail form: a state machine, which isn't wrapped.
suspend fun stateMachine(a: Int): Int {
    val r = callee(a)
    return callee(r)
}
suspend fun inTry(a: Int): Int = try {
    callee(a)
} catch (e: Exception) {
    0
}

suspend fun <T> run(block: suspend () -> T): T = block()

suspend fun lambdas(): Int {
    var n = 0
    // No point in a try: the check is hoisted.
    n += run { callee(1) + callee(2) }
    // One in a try: not hoisted.
    n += run {
        val a = callee(3)
        try {
            callee(a)
        } catch (e: IllegalStateException) {
            0
        }
    }
    // A point after one in a try, and one in a catch with a finally.
    n += run {
        val a = try { callee(5) } finally { n++ }
        val b = try { 1 } catch (e: Exception) { callee(6) } finally { n++ }
        a + b + callee(7)
    }
    // In a catch without a finally: not protected, hoisted.
    n += run {
        try { 1 } catch (e: Exception) { callee(8) } + callee(9)
    }
    // No suspension point.
    n += run { 10 }
    return n
}

fun main() {
    suspend {
        println(locals(1, "ab"))
        primitives(1, 2.0, 3f, 4, 5, 'a', true)
        unit(1)
        println(defaults(1))
        println(namedDefault())
        println(branches(-3) + scopes(1, 2) + scopes(-1, 2) + closedScope(4) + 5.extension(6))
        println(invokes({ it * 2 }, 3) + lambdaLocal() + whenBranches(1) + whenBranches(4))
        println(intrinsic(1) + stdlibInline(2) + callsInline(3) + reference(4) + valueClass(V(5), 'c'))
        println(C(6).member(true) + D().default(7) + f.go(8) + stateMachine(9) + inTry(10))
        println(lambdas())
    }.startCoroutine(Continuation(EmptyCoroutineContext) { it.getOrThrow() })
}
