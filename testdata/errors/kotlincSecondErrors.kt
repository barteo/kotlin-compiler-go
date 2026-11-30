// Errors kotlinc reports beside another one, or names otherwise.

inline fun cross(crossinline f: () -> Unit) { f() }

fun jumps() {
    cross { return } // ERROR 'return' is not allowed here: 'cross' takes the lambda as crossinline
    for (i in 0..1) {
        cross { break } // ERROR 'break' is not allowed here: 'cross' takes the lambda as crossinline
    }
}

class Outer {
    fun f() = 1

    class Nested {
        fun g() = this@Outer.f() // ERROR outer class 'Outer' of non-inner class cannot be used as receiver
        fun h() = this@Nope // ERROR unresolved label: Nope
    }
}

open class Takes(y: Int)
open class Defaults(y: Int = 1)
class Closed(y: Int)
open class Base

class T : Takes {} // ERROR no value passed for parameter 'y'
object O : Takes {} // ERROR no value passed for parameter 'y'
class D : Defaults {} // ERROR this type has a constructor, and thus must be initialized here
class F : Closed {} // ERROR this type has a constructor, and thus must be initialized here
class G(b: Base) : Base by b {} // ERROR this type has a constructor, and thus must be initialized here
