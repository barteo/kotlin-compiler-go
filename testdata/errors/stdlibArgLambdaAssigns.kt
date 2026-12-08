// A lambda in a call that is an argument, even one run in place, is
// analyzed with the outer call, as K2 does: a smart cast of a var it
// assigns, made in the arguments after it, is unstable.
inline fun inl(x: () -> Unit): Any = Unit
fun bar(z: Any, a: Any, b: Int) {}

fun inPlace() {
    var y: Int? = 42
    bar(inl { y = null }, y!!, y) // ERROR smart cast to 'Int' is impossible
}

fun contract() {
    var y: Int? = 42
    bar(run { y = 1 }, y!!, y) // ERROR smart cast to 'Int' is impossible
}

fun after() {
    var y: Int? = 42
    val z = inl { y = null }
    bar(z, y!!, y)
}
