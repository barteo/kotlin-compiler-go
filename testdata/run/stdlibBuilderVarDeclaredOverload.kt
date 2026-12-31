// A var that a builder's value is assigned to, while the builder's
// variable isn't fixed, is passed to an overloaded function by its
// declared type, as in K2.
class Buildee<T> {
    var v: T? = null
    fun set(t: T) { v = t }
    fun get(): T = v!!
}

fun <T> build(f: Buildee<T>.() -> Unit): Buildee<T> = Buildee<T>().apply(f)

fun show(x: Any?) = "any $x"
fun show(x: String) = "string $x"

fun main() {
    build { set("s"); var x: Any? = null; x = get(); println(show(x)); println(x) }
    build<String> { set("t"); var x: Any? = null; x = get(); println(show(x)) }
    build { set("u"); var x: Any? = 1; if (x is Int) println(show(x)); x = get(); println(show(x)) }
}
