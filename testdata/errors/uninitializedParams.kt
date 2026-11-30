val x = ""

class A(a: Int = b, b: Int = a) { // ERROR parameter 'b' is uninitialized here
    constructor(x: Int = x) : this(x, x) // ERROR parameter 'x' is uninitialized here
}

fun local(
    f: () -> Int = {
        fun g(h: () -> Int = { later; 1 }) = h // ERROR parameter 'later' is uninitialized here
        g()()
    },
    later: Int
) {}

interface Foo { fun foo() }

fun getFoo(s: String): Foo = null!!

fun inObject(
    f: Foo = object : Foo {
        val z = later // ERROR parameter 'later' is uninitialized here
        override fun foo() { z + later } // ERROR parameter 'later' is uninitialized here
    },
    later: String = "OK"
) {}

fun inDelegate(f: Foo = object : Foo by getFoo(later) {}, later: String = "OK") {} // ERROR parameter 'later' is uninitialized here

fun fine(s: String = "OK", f: Foo = object : Foo { override fun foo() { s.length } }) {}
