// A private property whose getter returns an object expression has its
// anonymous type, without a backing field too.
object Outer {
    private val x
        get() = object {
            fun bar() = "bar"
        }
    private var y
        get() = object {
            fun baz() = "baz"
        }
        set(v) {}

    fun foo() = x.bar() + y.baz()
}

class C {
    private val z get() = object { val n = 42 }
    fun n() = z.n
}

fun main() {
    println(Outer.foo())
    println(C().n())
}
