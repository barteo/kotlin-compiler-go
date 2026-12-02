// Inner::f in the code of Inner's generic outer class, or of a subclass of
// it, is a reference to a member of Inner with the outer class's type
// arguments in scope (Kotlin 2.5).
open class Box<X>(val value: X) {
    inner class Inner {
        fun get(): X = value
        val size: Int get() = value.toString().length
    }

    val getter = Inner::get
    val sizer: Inner.() -> Int = Inner::size
}

class Strings : Box<String>("OK") {
    val upper = Inner::get
}

fun main() {
    val b = Box(42)
    println(b.getter(b.Inner()))
    println(b.sizer(b.Inner()))
    val s = Strings()
    println(s.upper(s.Inner()).lowercase())
}
