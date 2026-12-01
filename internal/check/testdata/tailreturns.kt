// A lambda with labelled returns that ends with a generic call whose type
// variables are inferred with the call it is passed to: the call's
// variables are fixed with the lambda's result type, as in K2, not joined
// unfixed with the returns' types into Any?. kotlinc reports nothing.
fun <A> id(a: A): A = a
fun takesInt(a: Int) = Unit
fun takesPair(p: Pair<Int, Int>) = Unit
inline fun <T> f(block: () -> T): T = block()
fun <T> g(block: () -> T): T = block()

fun r1(flag: Boolean) {
    val v = run {
        if (flag) return@run 0
        id(1)
    }
    takesInt(v)
}

fun r2(flag: Boolean) {
    val (a, b) = run {
        if (flag) return@run 0 to 0
        1 to 2
    }
    takesInt(a + b)
}

fun r3(xs: List<Int>) {
    val ys = xs.map {
        if (it < 0) return@map 0 to it
        it to it
    }
    takesInt(ys[0].first)
}

fun t1(b: Boolean) = takesInt(f { if (b) return@f 0; id(1) })
fun t2(b: Boolean) = takesPair(f { if (b) return@f 0 to 0; 1 to 2 })
fun t3(b: Boolean) = takesPair(f { if (b) return@f Pair(0, 0); Pair(1, 2) })
fun t4(b: Boolean) = takesPair(f { if (b) return@f Pair<Int, Int>(0, 0); 1 to 2 })
fun t5(b: Boolean, x: Pair<Int, Int>) = takesPair(f { if (b) return@f x; 1 to 2 })
fun t6(b: Boolean) = takesInt(g { if (b) return@g 0; id(1) })
fun t7(b: Boolean) = takesPair(g { if (b) return@g 0 to 0; 1 to 2 })
fun t8(xs: List<Int>, b: Boolean) = takesInt(xs.map { if (b) return@map listOf(it); listOf() }[0][0])

// Results of different types still widen to their common supertype.
fun w1(b: Boolean): Comparable<*> { val v = run { if (b) return@run 1; id("a") }; return v }
fun w2(b: Boolean): Int? { val v = run { if (b) return@run null; id(1) }; return v }
fun w3(b: Boolean): Number { val v = run { if (b) return@run 1.5; id(1) }; return v }
