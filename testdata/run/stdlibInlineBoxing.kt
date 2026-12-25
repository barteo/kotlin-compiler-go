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
}
