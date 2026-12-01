// Lambdas with labelled returns that end with a generic call (#330).
fun <A> id(a: A): A = a
fun takesInt(a: Int) = a
fun takesPair(p: Pair<Int, Int>) = p.first + p.second
inline fun <T> f(block: () -> T): T = block()
fun <T> g(block: () -> T): T = block()

fun r1(flag: Boolean): Int { val v = run { if (flag) return@run 0; id(1) }; return takesInt(v) }
fun r2(flag: Boolean): Int { val (a, b) = run { if (flag) return@run 0 to 0; 1 to 2 }; return takesInt(a + b) }
fun r3(xs: List<Int>): Int { val ys = xs.map { if (it < 0) return@map 0 to it; it to it }; return takesInt(ys[0].first) }
fun t1(b: Boolean) = takesPair(f { if (b) return@f Pair(0, 0); Pair(1, 2) })
fun t2(b: Boolean) = takesPair(f { if (b) return@f Pair<Int, Int>(0, 0); 1 to 2 })
fun t3(b: Boolean, x: Pair<Int, Int>) = takesPair(f { if (b) return@f x; 1 to 2 })
fun t4(b: Boolean, y: Pair<Int, Int>) = takesPair(f { if (b) return@f 0 to 0; y })
fun t5(b: Boolean) = takesPair(f { if (b) return@f Pair<Int, Int>(0, 0); Pair<Int, Int>(1, 2) })
fun t6(b: Boolean) = takesPair(f { if (b) return@f 0 to 0; val r = 1 to 2; r })
fun t7(b: Boolean) = takesPair(g { if (b) return@g 0 to 0; 1 to 2 })
fun t8(b: Boolean) = takesInt(g { if (b) return@g 0; id(1) })
fun t9(xs: List<Int>, b: Boolean) = takesInt(xs.map { if (b) return@map listOf(it); listOf() }[0][0])
fun w1(b: Boolean): Comparable<*> = run { if (b) return@run 1; "a" }
fun w2(b: Boolean): Comparable<*> { val v = run { if (b) return@run 1; id("a") }; return v }
fun w3(b: Boolean): Int? { val v = run { if (b) return@run null; id(1) }; return v }
fun w4(b: Boolean): Long { val v = run { if (b) return@run 0L; 1L }; return v }
fun w5(b: Boolean): Number { val v = run { if (b) return@run 1.5; id(1) }; return v }
fun w6(b: Boolean): String { val v = run { if (b) return@run "x"; id("y") }; return v.uppercase() }

fun main() {
    println(listOf(r1(true), r1(false), r2(true), r2(false), r3(listOf(-1)), r3(listOf(5)),
        t1(false), t2(true), t3(true, 3 to 4), t4(false, 5 to 6), t5(false), t6(false), t7(false), t8(false), t9(listOf(7), true)))
    println(listOf(w1(true), w1(false), w2(false), w3(true), w3(false), w4(false), w5(true), w5(false), w6(false)))
}
