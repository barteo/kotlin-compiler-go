// The right side of an elvis without an expected type needn't be of the
// left's: a lambda there may return null.
class Picked(val n: Int)

fun find(n: Int): Picked? = if (n > 0) Picked(n) else null
fun <T> within(f: () -> T): T = f()
class Store(val size: Int) {
    fun adopt(n: Int, progress: (Int) -> Unit): Picked? { progress(size); return find(n) }
}

fun local(n: Int): Int? {
    val p = find(n) ?: run { println("none"); null }
    return p?.n
}
fun inLambda(store: Store?, n: Int): Picked? {
    val p = within { store?.adopt(n) { println("size $it") } ?: run { println("no store or pick"); null } }
    return p
}
fun let(n: Int): Picked? {
    val p = find(n) ?: "x".let { if (it.isEmpty()) Picked(9) else null }
    return p
}
fun kept(n: Int): Int {
    val p = find(n) ?: run { println("made"); Picked(7) }
    return p.n // not null: the lambda's result isn't
}
fun other(n: Int): Any {
    val p = find(n) ?: run { "text" }
    return if (p is Picked) p.n else p
}

fun main() {
    println(local(1)); println(local(0))
    println(inLambda(Store(3), 2)?.n); println(inLambda(null, 2)?.n); println(inLambda(Store(4), 0)?.n)
    println(let(0)?.n); println(kept(0)); println(kept(5)); println(other(0)); println(other(6))
}
