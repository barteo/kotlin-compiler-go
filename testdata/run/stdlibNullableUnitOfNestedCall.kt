// The null of a nested generic call's Unit? is kept where a lambda returns it.
fun <T> plain(b: () -> T): T = b()
fun <T> orNull(none: Boolean, b: () -> T): T? = if (none) null else b()
fun unit() {}
fun unitOrNull(none: Boolean): Unit? = if (none) null else Unit
fun any(): Any? = plain { orNull(true) { unit() } }

fun main() {
    println(plain { orNull(true) { unit() } } == null)
    println(plain { orNull(false) { unit() } } == null)
    println(plain { unitOrNull(true) } == null)
    println(plain { orNull(true) { "s" } } == null)
    println(plain<Unit?> { orNull(true) { unit() } } == null)
    val x: Unit? = plain { orNull(true) { while (true) if (any() == null) break } }
    println(x == null)
    println(any() == null)
    val l = { orNull(true) { unit() } }
    println(l() == null)
    println(plain { plain { orNull(true) { unit() } } })
}
