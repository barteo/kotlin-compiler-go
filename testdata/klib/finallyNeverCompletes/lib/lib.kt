// Inline functions that call their lambda in a try whose finally block
// never completes normally, which a jump out of the lambda, in another
// module, runs: it throws, returns, or leaves a loop.
@file:Suppress("WRAPPED_LHS_IN_ASSIGNMENT_WARNING")
package lib

fun log(s: Any?) = println("  $s")

inline fun <T> alwaysThrows(f: () -> T): T = try { f() } finally { log("fin"); throw IllegalStateException("always") }
inline fun <T> throwsAfterTry(f: () -> T): T = try { f() } finally {
    try { log("inner") } finally { log("inner fin") }
    throw IllegalStateException("after")
}
inline fun <T> throwsEither(b: Boolean, f: () -> T): T = try { f() } finally {
    if (b) throw IllegalStateException("yes") else throw UnsupportedOperationException("no")
}
inline fun <T> nestedThrows(f: () -> T): T = try { try { f() } finally { log("in") } } finally { log("out"); throw IllegalStateException("out") }
@Suppress("RETURN_IN_FINALLY_BLOCK")
inline fun <T> returns(d: T, f: () -> T): T { try { return f() } finally { log("ret"); return d } }
@Suppress("RETURN_IN_FINALLY_BLOCK")
inline fun returnsUnit(f: () -> Unit) { try { f() } finally { log("ret unit"); return } }
inline fun breaks(n: Int, f: (Int) -> Unit): Int {
    var i = 0
    while (i < n) { try { f(i) } finally { log("b $i"); if (i >= 1) break; i++ } }
    return i
}
inline fun continues(n: Int, f: (Int) -> Unit): Int {
    var sum = 0
    for (i in 0 until n) { try { f(i) } finally { log("c $i"); sum += i; continue } }
    return sum
}
