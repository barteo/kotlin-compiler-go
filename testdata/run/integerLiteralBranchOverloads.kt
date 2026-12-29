// A value whose branches are integer literals, or their arithmetic, picks
// the overload that takes a Long, as a literal does.
fun wait(ms: Long): String = "ms $ms"
fun wait(d: String): String = "d $d"

fun maybe(ms: Long?): String = "maybe $ms"
fun maybe(d: String?): String = "d $d"

fun num(n: Int): String = "int $n"
fun num(n: Long): String = "long $n"

fun two(a: String, ms: Long): String = "$a $ms"
fun two(a: Int, ms: String): String = "$a $ms"

class Clock {
    fun tick(ms: Long): String = "tick $ms"
    fun tick(d: String): String = "tick $d"
}

fun pick(k: Int): String = wait(
    when {
        k == 0 -> 10
        k < 3 -> if (k == 1) -20 else 2 * 15
        else -> 1_000 - 1
    }
)

fun subject(k: Int): String = wait(when (val j = k + 1) { 1 -> 1; in 2..3 -> 2; else -> if (j > 9) 9 else 3 })

inline fun with(n: Int, f: (Int) -> Boolean): Boolean = f(n)

fun lambdaInCondition(xs: Array<Int>): String {
    var seen = 0
    val s = wait(if (with(xs.size) { n -> seen += n; n > 1 }) 300 else 5)
    return "$s seen $seen"
}

fun main() {
    println(wait(if (System.nanoTime() != 0L) 300 else 5))
    println(wait(1_000 - 1))
    println(wait(60 * 60 * 1000))
    println(maybe(if (System.nanoTime() != 0L) 7 else 8))
    println(num(if (System.nanoTime() != 0L) 1 else 2))
    println(num(3 * 4))
    println(two("a", if (System.nanoTime() == 0L) 1 else 2))
    println(Clock().tick(if (System.nanoTime() != 0L) 4 else 5 + 6))
    for (k in 0..3) println(pick(k))
    for (k in 0..3) println(subject(k))
    println(lambdaInCondition(arrayOf(1, 2, 3)))
}
