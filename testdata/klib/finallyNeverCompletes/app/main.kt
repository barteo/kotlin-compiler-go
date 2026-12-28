import lib.*

fun a(): Int { alwaysThrows { return 1 } }
fun b(): Int { throwsAfterTry { return 2 } }
fun c(x: Boolean): Int { throwsEither(x) { return 3 } }
fun d(): Int { nestedThrows { return 4 } }
fun e(x: Boolean): Int { val r = returns(5) { if (x) return 6; 7 }; return r * 10 }
fun f(): Int { returnsUnit { return 8 }; return 9 }
fun g(): String { val n = breaks(5) { if (it == 0) return "early" }; return "broke at $n" }
fun h(): String { val s = continues(4) { if (it % 2 == 0) return "even $it" }; return "sum $s" }
fun i(): Int { for (k in 0..2) { alwaysThrows { if (k == 1) break; continue } }; return 0 }
fun j(): String { val s = continues(3) { try { if (it == 1) return "j" } finally { log("mine $it") } }; return "j sum $s" }
fun k(): Int { var n = 0; while (true) { n++; breaks(3) { if (n == 2) break } ; if (n > 3) return -1 }; return n }
inline fun mine(f: () -> Int): Int = alwaysThrows(f)
inline fun mineReturns(f: () -> Int): Int = returns(21, f)
fun l(): Int { mine { return 20 }; return 0 }
fun m(): Int { val r = mineReturns { return 22 }; return r + 1 }

fun <T> attempt(f: () -> T): String = try { f().toString() } catch (e: RuntimeException) { "${e::class.simpleName}: ${e.message}" }

fun main() {
    println(attempt(::a)); println(attempt(::b))
    println(attempt { c(true) }); println(attempt { c(false) })
    println(attempt(::d))
    println(e(true)); println(e(false))
    println(f()); println(g()); println(h()); println(attempt(::i))
    println(attempt { alwaysThrows { 10 } })
    println(returns(11) { 12 })
    println(j()); println(k()); println(attempt(::l)); println(m())
}
