// The local classes and functions of an inline function or accessor are
// reported wherever they are in its body, in its local functions,
// lambdas and local classes' members too, but not in an object
// expression's members, as kotlinc reports them.
inline fun f() {
    fun l() { // ERROR local functions are not yet supported in inline functions
        class C // ERROR local classes are not yet supported in inline functions
    }
    class A { // ERROR local classes are not yet supported in inline functions
        fun a() { // ERROR local functions are not yet supported in inline functions
            class AInner // ERROR local classes are not yet supported in inline functions
            fun b() {} // ERROR local functions are not yet supported in inline functions
        }
        val p: Int get() { class G; return 1 } // ERROR local classes are not yet supported in inline functions
    }
    val o = object { fun m() { class InObj } }
}

inline val z: Int
    get() {
        class A { fun a() { class AInner {} } } // ERROR local classes are not yet supported in inline functions
        return 1
    }
