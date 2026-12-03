// Where kotlinc reports JVM signature clashes: at the start of the
// declaration, its annotations, context parameters and modifiers included,
// and the clashes of constructors that take value classes.

class A
class B

context(a: A) // ERROR platform declaration clash
fun foo() {}

fun A.foo() {} // ERROR platform declaration clash

context(a: A) // ERROR platform declaration clash
fun bar(b: B) {}

fun bar(a: A, b: B) {} // ERROR platform declaration clash

class Hidden {
    fun b() {} // ERROR platform declaration clash

    @Deprecated("test", level = DeprecationLevel.HIDDEN) // ERROR platform declaration clash
    fun b() {}

    val a = 1 // ERROR platform declaration clash
    @Deprecated("a", level = DeprecationLevel.HIDDEN) // ERROR platform declaration clash
    val a = 1
}

object O { // ERROR platform declaration clash
    @JvmField // ERROR platform declaration clash
    val INSTANCE: O? = null
}

@JvmInline
value class X(val x: Int)
@JvmInline
value class Z(val x: Int)

class OneCtor(val a: Int) { // ERROR platform declaration clash
    constructor(x: X) : this(x.x) // ERROR platform declaration clash
}

// The two private constructors clash, and so do the public synthetic ones
// that take a DefaultConstructorMarker too, which kotlinc reports at the
// class.
class TwoCtors(val a: Int, val b: Int) { // ERROR platform declaration clash
    constructor(x: X) : this(x.x, 1) // ERROR platform declaration clash
    constructor(z: Z) : this(z.x, 2) // ERROR platform declaration clash
}

// A getter's annotations, which the property keeps.
class Getter {
    val x: Int
        @Suppress("x") // ERROR platform declaration clash
        get() = 1
    fun getX() = 2 // ERROR platform declaration clash
}
