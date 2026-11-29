// In property initializers and init blocks, the name of a primary
// constructor parameter that declares a property is the property's: an
// open or mutable one takes no smart cast there: kotlinc reports the one
// it can't make.

open class Open(open val x: Any) {
    init {
        if (x is String) println(x.length) // ERROR smart cast to 'String' is impossible
    }
}

class Mutable(var y: Any) {
    val z = if (y is String) y.length else 0 // ERROR smart cast to 'String' is impossible
}

class Stable(val s: Any, t: Any) {
    init {
        if (s is String) println(s.length)
        if (t is String) println(t.length)
    }
}
