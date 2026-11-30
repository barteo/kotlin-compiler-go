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

open class Props {
    open var assigned: Int // ERROR property must be initialized, be final, or be abstract
    open var assignedGet: Int get() = field // ERROR property must be initialized or be final
    var unassignedGet: Int get() = field // ERROR property must be initialized
    open var unassigned: Int // ERROR property must be initialized or be abstract
    var fine: Int

    init {
        assigned = 1
        assignedGet = 1
        fine = 1
    }
}

fun invoker(f: () -> Int) = f()

fun leftBare(): Any = { return } // ERROR this function must return a value of type Any
fun leftValue(): String {
    invoker { return 2 } // ERROR type mismatch: inferred type is Int but String was expected
    return ""
}

class Other
class HasExt
val HasExt.flag get() = 4

fun calledProps(s: String, o: Other) {
    s.length() // ERROR expression 'length' of type Int cannot be invoked as a function
    o.flag() // ERROR expression 'flag' of type Int cannot be invoked as a function
}

fun <E> pair(x: E, y: Int): E = x
class Holder<T>(t: T)

fun uninferred() {
    pair() // ERROR cannot infer type for type parameter 'E'
    val s: String = pair() // ERROR no function 'pair' takes 0 arguments
    Holder() // ERROR cannot infer type for type parameter 'T'
    pair("") // ERROR no function 'pair' takes 1 arguments
}

class Twice : Closed, Base() // ERROR only one class may appear in a supertype list

fun <K> made(): K = null!!

class OnUndefined : Undefined(made()) // ERROR cannot infer type for type parameter 'K'

fun over(x: Any?) {}
fun over(x: Int) {}
fun <T> single(x: T): T = x

fun refsToNothing() {
    over(::nothingHere) // ERROR none of the 2 candidates for 'over' is applicable
    single(::nothingHere) // ERROR cannot infer type for type parameter 'T'
}

fun <T : Any> Array<T?>.firstSet(): T = this[0]!!

fun capturedNullable(a: Array<out Int?>, b: Array<Int?>) {
    a.firstSet() // ERROR unresolved reference: firstSet, which needs a receiver of type Array<T?> within its bounds
    b.firstSet()
}
