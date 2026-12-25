// The standard library's inline functions, whose bodies box the
// primitives they pass to their lambdas and unbox the primitives they
// return, which kotlinc's inliner leaves out where the lambda takes or
// returns the primitive (see TestInlineBoxing).

fun sumArray(a: IntArray): Int {
    var s = 0
    a.forEach { s += it }
    return s
}

fun indexed(a: LongArray): Long {
    var s = 0L
    a.forEachIndexed { i, v -> s += i * v }
    return s
}

fun repeated(n: Int): Int {
    var s = 0
    repeat(n) { s += it * 1000 }
    return s
}

fun doubled(l: List<Int>) = l.map { it * 2 }

fun lengths(l: List<String>) = l.sumOf { it.length }

fun folded(a: IntArray) = a.fold(0) { acc, v -> acc * 31 + v }

fun evens(a: IntArray) = a.filter { it % 2 == 0 }

fun anyBig(a: DoubleArray) = a.any { it > 1000.5 }

fun chars(s: String) = s.count { it.isDigit() }

fun maxSquare(a: IntArray) = a.maxOf { it * it }

fun nullable(a: IntArray) = a.toList().mapNotNull { v: Int -> if (v > 2) v else null }

fun boxedParam(a: IntArray): String {
    val b = StringBuilder()
    a.forEach { v: Any -> b.append(v).append(',') }
    return b.toString()
}

fun early(a: IntArray): Int {
    var s = 0
    a.forEach {
        if (it == 3) return@forEach
        s += it
    }
    return s
}

fun nonLocal(a: IntArray): Int {
    a.forEach { if (it > 500) return it }
    return -1
}

fun nested(a: IntArray, b: IntArray): Int {
    var s = 0
    a.forEach { x -> b.forEach { y -> s += x * y } }
    return s
}

fun flags(a: BooleanArray) = a.count { !it }

fun shorts(a: ShortArray): Int {
    var s = 0
    a.forEach { s += it }
    return s
}

fun lets(x: Int) = x.let { it + 1 }

fun longLet(x: Long) = x.let { it * 3 }

fun runs(x: Int): Int = run { x * 2 }

fun withs(s: String): Int = with(s) { length + 1 }

fun alsos(x: Int): Int {
    var seen = 0
    val y = x.also { seen = it }
    return y + seen
}

fun charLet(c: Char) = c.let { it + 1 }

fun orElse(l: List<Int>) = l.getOrElse(5) { it * 2 }

fun longFold(l: List<Int>) = l.fold(0L) { acc, v -> acc + v * 1_000_000_000L }

fun minDouble(a: DoubleArray) = a.minOf { it * 2 }

fun maxLong(a: LongArray) = a.maxOf { it }

fun maxOrNull(a: IntArray) = a.maxOfOrNull { it * it }

fun maybe(x: Int): Int? = x.let { if (it > 0) it else null }

fun kept(x: Int) = x.takeIf { it > 1000 }

fun parsed(s: String) = runCatching { s.toInt() }.fold({ it * 1000 }, { -1000 })

fun main() {
    val a = intArrayOf(1, 2, 3, 300, 600, 1000)
    println(sumArray(a))
    println(indexed(longArrayOf(5_000_000_000L, 7L, 9L)))
    println(repeated(5))
    println(doubled(listOf(1, 200, 3000)))
    println(lengths(listOf("a", "bb", "ccc")))
    println(folded(a))
    println(evens(a))
    println(anyBig(doubleArrayOf(1.0, 1000.75)))
    println(chars("a1b22c333"))
    println(maxSquare(a))
    println(nullable(a))
    println(boxedParam(intArrayOf(1, 1000)))
    println(early(a))
    println(nonLocal(a))
    println(nested(intArrayOf(1, 2), intArrayOf(300, 400)))
    println(flags(booleanArrayOf(true, false, false)))
    println(shorts(shortArrayOf(1000, 2000)))
    println(lets(1000))
    println(longLet(5_000_000_000L))
    println(runs(1000))
    println(withs("abc"))
    println(alsos(1000))
    println(charLet('a'))
    println(orElse(listOf(1, 2)))
    println(longFold(listOf(1, 2, 3)))
    println(minDouble(doubleArrayOf(3.5, -1.25, 2.0)))
    println(maxLong(longArrayOf(-5_000_000_000L, 7L)))
    println(maxOrNull(a))
    println(maxOrNull(intArrayOf()))
    println(maybe(-1000))
    println(maybe(1000))
    println(kept(5))
    println(kept(5000))
    println(parsed("12"))
    println(parsed("x"))
}
