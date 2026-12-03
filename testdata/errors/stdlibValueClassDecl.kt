// The declaration checks of value classes: no inner classes, no vararg
// property, no vararg parameters of their types (an anonymous function's
// too, though it ignores vararg), and no lateinit properties or local
// variables of their types.
@JvmInline
value class V(val x: Int) {
    inner class I // ERROR value class cannot have inner classes
}

@JvmInline
value class W(vararg val x: Int) // ERROR value class primary constructor must only have final read-only ('val') property parameters

val g = fun(vararg v: V) {} // ERROR prohibited vararg parameter type 'V'

lateinit var top: V // ERROR 'lateinit' modifier is not allowed on properties of inline class types

fun f() {
    lateinit var u: UInt // ERROR 'lateinit' modifier is not allowed on local variables of unsigned types
    lateinit var v: V // ERROR 'lateinit' modifier is not allowed on local variables of inline class types
}
