// Smart casts that K2 types as intersections: a type parameter's value
// keeps T after two checks, and a member's result through two instances
// of its class is the intersection of both.
interface A { fun a() = "a" }
interface F { fun f() = "f" }
class SA(val s: String) : CharSequence by s, A { override fun toString() = s }
class Box<T>(val v: T) { fun get(): T = v }

fun <T> keep(x: T): List<T> {
    if (x is CharSequence && x is A) {
        println(x.length.toString() + x.a())
        return listOf(x)
    }
    return emptyList()
}

fun <T> both(x: T): String {
    if (x is String && x is Comparable<*>) return x.uppercase()
    return "-"
}

open class Base { fun base() = "base" }
class D : Base(), A, F

fun three(x: Any) {
    if (x is A && x is F && x is Base) println(x.a() + x.f() + x.base())
}

@Suppress("UNCHECKED_CAST")
fun get(b: Box<String>): String {
    val r = (b as Box<Any>).get()
    return r.toString() + b.get().length
}

fun main() {
    println(keep(SA("xyz")))
    println(both("abc"))
    three(D())
    println(get(Box("four")))
}
