// A type variable fixed from its upper constraints alone is their
// intersection with its declared bound, as K2 infers it: a lambda that
// takes it sees the members of both.
interface Foo { fun foo() = "foo" }
interface Bar { fun bar() = "bar" }
open class Base { fun base() = "base" }
class FB : Base(), Foo, Bar

@Suppress("UNCHECKED_CAST")
fun <T : Foo> build(init: T.() -> Unit): T? {
    val t = FB() as T
    t.init()
    return t
}

@Suppress("UNCHECKED_CAST")
fun <T : Base> withIt(f: (T) -> String): T? {
    val t = FB() as T
    println(f(t))
    return t
}

fun <T : Foo> none(): T? = null

fun interface Getter<out V> {
    operator fun getValue(thisRef: Any?, property: kotlin.reflect.KProperty<*>): V
}

@Suppress("UNCHECKED_CAST")
fun <T : Foo> delegate(): Getter<T> = Getter { _, p -> FB() as T }

class Holder {
    // T is a Foo & Bar: getValue returns one.
    val bar: Bar by delegate()
}
fun <T> id(x: T): T = x

fun main() {
    val b: Bar? = build { println(foo() + bar()) }
    val c: Foo? = withIt { it.base() + it.foo() }
    val d: Bar? = id(none())
    println(listOf(b is FB, c is FB, d))
    println(Holder().bar.bar())
}
