// An elvis whose left side is a builder's variable, in the builder's
// lambda: as K2's elvis(x: K?, y: K), the variable is only below K, so
// an expected type bounds it, not the right side's type, and a right
// side that is a generic call doesn't constrain it.

open class Base<T> {
    val xs = mutableListOf<T>()
    fun yield(t: T) { xs.add(t) }
    fun opt(): T? = xs.firstOrNull()
}

fun <T> build(f: Base<T>.() -> Unit): Base<T> = Base<T>().also { it.f() }
fun <T : Any> Base<T>.find(f: (T) -> Unit): T? = xs.firstOrNull()?.also(f)

fun consume(x: Any?) { println("consume $x") }
fun consumeN(x: Number?) { println("consumeN $x") }

fun main() {
    val a = build { consume(opt() ?: 1) }
    a.yield("a")
    val b = build { consumeN(opt() ?: 1) }
    b.yield(2.5)
    val c = build { val v: Any? = opt() ?: 1; println(v) }
    c.yield('c')
    val d = build { yield(""); val p = find { println(it.length) } ?: Pair(1, 2); println(p) }
    val e = build { yield("e"); val l = find { println(it.length) } ?: listOf(1); println(l) }
    val f = build { yield(3); consumeN(opt() ?: 1.0) }
    println(listOf(a.xs, b.xs, c.xs, d.xs, e.xs, f.xs))
}
