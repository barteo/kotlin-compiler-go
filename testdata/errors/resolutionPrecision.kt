// Declarations kotlinc resolves where kc reported errors.
interface L<T>
fun <T> emptyL(): L<T> = throw Exception()
fun <T> foo(f: T.() -> Unit, l: L<T>): T = throw Exception("$f$l")
fun <M> make(): M? = null

fun inference(b: Boolean) {
    // An anonymous function's receiver is a declared parameter type: T
    // is Int.
    val q: Int = foo(fun Int.() {}, emptyL())
    foo({}, emptyL()) // ERROR cannot infer type
    // A nullable branch joins a jump as Nothing?.
    if (b) make() else throw Exception()
}

// A nested typealias of a companion object.
class Outer {
    companion object {
        typealias Self = Outer
        val prop = ""
    }
    fun f() = Self.prop
}

// The accessors' field is of the type an explicit backing field, which a
// var can't have, is written with.
var that: Int // ERROR cannot have an explicit backing field
    field: String = ""
    get() = field.length // ERROR cannot have accessors
    set(value) {
        field = value.toString()
    }
