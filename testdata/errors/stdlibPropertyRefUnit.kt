// As kotlinc, a reference to a property isn't adapted to drop its value,
// as one to a function is: where a function, or a fun interface's
// method, returning Unit is expected, it is a mismatch, unless the
// property's type is Unit or Nothing.

fun interface U { fun f(s: String) }
fun interface UN { fun f(): Unit? }

class C(var n: Int) {
    val m = 2
    val u: Unit = Unit
    val nothing: Nothing get() = TODO()
}

val top = 1
val unitTop = Unit

fun take(f: (String) -> Unit) = f("x")
fun takeU(u: U) = u.f("x")
fun <T> gen(f: (T) -> Unit) {}
fun result(): () -> Unit = ::top // ERROR type mismatch: inferred type is Int but Unit was expected

fun bad(c: C) {
    U(String::length) // ERROR type mismatch: inferred type is Int but Unit was expected
    val f: (String) -> Unit = String::length // ERROR type mismatch: inferred type is Int but Unit was expected
    take(String::length) // ERROR type mismatch: inferred type is Int but Unit was expected
    takeU(String::length) // ERROR type mismatch: inferred type is Int but Unit was expected
    val g: () -> Unit = ::top // ERROR type mismatch: inferred type is Int but Unit was expected
    val h: () -> Unit = c::m // ERROR type mismatch: inferred type is Int but Unit was expected
    val i: (C) -> Unit = C::n // ERROR type mismatch: inferred type is Int but Unit was expected
    gen<String>(String::length) // ERROR type mismatch: inferred type is Int but Unit was expected
    Runnable(::top) // ERROR type mismatch: inferred type is Int but Unit was expected
    listOf("a").forEach(String::length) // ERROR type mismatch: inferred type is Int but Unit was expected
    "a".also(String::length) // ERROR type mismatch: inferred type is Int but Unit was expected
    val n: () -> Unit? = ::top // ERROR type mismatch: inferred type is Int but Unit? was expected
    UN(::top) // ERROR type mismatch: inferred type is Int but Unit? was expected
    var a: () -> Unit = {}
    a = ::top // ERROR type mismatch: inferred type is Int but Unit was expected
}

fun good(c: C) {
    val a: () -> Unit = ::unitTop
    val b: (C) -> Unit = C::u
    val d: (C) -> Unit = C::nothing
    val e: (String) -> Any = String::length
    val f: (C) -> Unit = C::hashCode
    take(String::hashCode)
    U(::println)
    listOf("a").forEach(::println)
    val r: Int = run(::top)
}
