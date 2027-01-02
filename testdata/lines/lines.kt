package lines

import kotlin.coroutines.Continuation
import kotlin.coroutines.CoroutineContext
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

// TestLineTables compares the line tables of this file's methods with
// kotlinc's: after inlined calls, at catch clauses and after try
// expressions, and in suspend lambdas and state machines.

inline fun <T> twice(x: T, f: (T) -> T): T {
    val y = f(x)
    return f(y)
}

inline fun each(n: Int, f: (Int) -> Unit) {
    for (i in 0 until n) f(i)
}

inline fun <T> pick(c: Boolean, a: () -> T, b: () -> T): T =
    if (c) a() else b()

inline fun <T> wrap(crossinline f: () -> T): suspend () -> T = {
    val v = f()
    v
}

fun use(a: Int, b: Int) = a + b

fun sameLine(xs: List<Int>): Int {
    val n = xs.map { it + 1 }.size
    val s = n.let { it + 1 }.toString()
    println(s)
    return n
}

fun condition(xs: List<Int>): Int {
    if (xs.any { it > 2 } && xs.size > 1) {
        println("a")
    }
    var i = 0
    while (xs.count { it > i } > 0) i++
    return i
}

fun own(a: Int): Int {
    val b = twice(a) { it * 2 }.plus(1)
    each(2) { println(it) }
    val c = pick(a > 1, { a }, { b }).inc()
    return b + c
}

fun discarded(xs: List<Int>): Int {
    xs.map { it }
    xs.filter { it > 0 }.size
    each(1) { }
    return xs.size
}

fun branches(xs: List<Int>, c: Boolean): Int {
    val r = if (c) xs.first { it > 0 } else xs.last { it > 0 }
    val w = when {
        c -> xs.sumOf { it }
        else -> 0
    }
    return r + w
}

fun argument(xs: List<Int>): Int = use(xs.first { it > 0 }, xs.maxOf { it })

fun returned(xs: List<Int>): Int {
    return xs.sumOf { it * 2 }
}

fun assigned(xs: List<Int>): Int {
    var x = 0
    x = xs.maxOf { it }
    x += xs.minOf { it }
    return x
}

fun nested(xs: List<Int>): Int {
    val n = xs.map { x -> x.let { it + 1 } }.filter { it > 1 }.size
    return n
}

fun multiLine(xs: List<Int>): Int {
    val n = xs
        .map { it + 1 }
        .filter { it > 1 }
        .size
    return n
}

fun printed(s: String) {
    println(s.toInt())
    println(s.length); println(s.uppercase())
}

fun tryStatement(s: String) {
    try {
        println(s.toInt())
    } catch (e: NumberFormatException) {
        println("bad")
    } catch (e: IllegalStateException) {
        println("state")
    }
}

fun tryExpression(s: String): Int {
    val v = try {
        s.toInt()
    } catch (e: NumberFormatException) {
        -1
    }
    return v
}

fun tryFinally(s: String): Int {
    val v = try {
        s.toInt()
    } catch (e: NumberFormatException) {
        -1
    } finally {
        println("finally")
    }
    return v
}

fun tryOneLine(s: String): Int = try { s.toInt() } catch (e: Exception) { 0 }

fun tryArgument(s: String) {
    println(try { s.toInt() } catch (e: Exception) { 0 })
}

fun tryNoInline(s: String): Int {
    var r = 0
    try {
        r = Integer.parseInt(s)
    } catch (e: Exception) {
        r = 2
    }
    return r
}

fun tryReturn(s: String): Int {
    return try {
        Integer.parseInt(s)
    } catch (e: Exception) {
        3
    }
}

fun seq(xs: List<Int>): List<Int> = sequence {
    val n = xs.map { it }.size
    yield(n)
    val m = xs.first { it > 0 }.plus(1)
    yield(m)
    yield(xs.sumOf { it })
    try {
        yield(xs.single())
    } catch (e: IllegalArgumentException) {
        yield(-1)
    }
}.toList()

suspend fun id(x: Int): Int = x

suspend fun points(xs: List<Int>): Int {
    val a = id(1) + id(xs.size)
    println(a)
    return a + id(xs.map { it }.size) +
        id(2)
}

suspend fun wrapped(xs: List<Int>): Int {
    val f = wrap { xs.size }
    return f()
}

// Suspend calls in chains and calls over several lines: the point's line
// is the call's, marked before its receiver and again after its
// arguments, an invoke's the start of the expression it invokes.
suspend fun Int.plusId(y: Int): Int = this + y

suspend fun chains(xs: List<Int>, fs: List<suspend (Int) -> Int>): Int {
    val a = xs.size
        .coerceAtLeast(1)
        .plusId(2)
    val b = xs.size
        .plusId(1)
        .coerceAtLeast(2)
    val c = xs.size.plusId(1)
        .plusId(2)
    val d = id(
        xs.size
    )
    val e = id(xs.size
        .coerceAtLeast(1))
    val g = fs
        .first()(3)
    return a + b + c + d + e + g
}

fun main() {
    println(sameLine(listOf(1, 2)))
    println(condition(listOf(1, 2, 3)))
    println(own(3))
    println(discarded(listOf(1)))
    println(branches(listOf(1, 2), true))
    println(argument(listOf(1, 2)))
    println(returned(listOf(1, 2)))
    println(assigned(listOf(1, 2)))
    println(nested(listOf(1, 2)))
    println(multiLine(listOf(1, 2)))
    printed("12")
    tryStatement("x")
    println(tryExpression("x"))
    println(tryFinally("1"))
    println(tryOneLine("2"))
    tryArgument("z")
    println(tryNoInline("q"))
    println(tryReturn("q"))
    println(seq(listOf(1, 2)))
    var out = 0
    suspend { wrapped(listOf(1, 2, 3)) + points(listOf(1, 2)) + chains(listOf(1, 2), listOf { it + 1 }) }.startCoroutine(object : Continuation<Int> {
        override val context: CoroutineContext = EmptyCoroutineContext
        override fun resumeWith(result: Result<Int>) {
            out = result.getOrThrow()
        }
    })
    println(out)
}
