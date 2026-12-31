// The warnings kotlinc 2.5.0 reports of types inferred to name a private
// or protected nested class, which the code inside the class, or in a
// subclass, can see, as TestWarningsInferredInvisibleNested reads them.
package n

fun <T> sel(x: T, y: T): T = x
fun <T> lst(x: T, y: T): List<T> = listOf(x, y)
fun <T> va(vararg xs: T) = xs.size
inline fun <reified T> re(x: T, y: T) = arrayOf(x, y).size

class Outer {
    private interface P
    object O1 : P
    object O2 : P
    fun inside(c: Boolean) {
        val a = sel(O1, O2)
        val b = if (c) O1 else O2
        re(O1, O2)
    }
    class Nested {
        fun inside2() { val a = sel(O1, O2) }
    }
    inner class Inner {
        fun inside3() { val a = sel(O1, O2) }
    }
    companion object {
        fun inside4() { val a = sel(O1, O2) }
    }
    val lam = { val a = sel(O1, O2) }
    val o = object {
        fun g() = sel(O1, O2)
    }
    fun h() {
        class Loc { fun k() { val a = sel(O1, O2) } }
        val l = { c: Boolean -> if (c) O1 else O2 }
    }
    private class PN {
        interface NI
        object M1 : NI
        object M2 : NI
    }
    fun pn() { val a = sel(PN.M1, PN.M2) }
}

open class Base {
    protected interface Q
    object Q1 : Q
    object Q2 : Q
}
class Sub : Base() {
    fun f(c: Boolean) {
        val a = sel(Q1, Q2)
        val b = if (c) Q1 else Q2
    }
}

fun test(c: Boolean) {
    val a = sel(Outer.O1, Outer.O2) // INFERRED_INVISIBLE_RETURN_TYPE_WARNING
    val l = lst(Outer.O1, Outer.O2) // INFERRED_INVISIBLE_RETURN_TYPE_WARNING
    va(Outer.O1, Outer.O2) // INFERRED_INVISIBLE_VARARG_TYPE_ARGUMENT_WARNING
    re(Outer.O1, Outer.O2) // INFERRED_INVISIBLE_REIFIED_TYPE_ARGUMENT_WARNING
    val b = if (c) Outer.O1 else Outer.O2 // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    val w = when { c -> Outer.O1; else -> Outer.O2 } // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    val d = sel(Base.Q1, Base.Q2) // INFERRED_INVISIBLE_RETURN_TYPE_WARNING
    val e = if (c) Base.Q1 else Base.Q2 // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    val g: Any = if (c) Outer.O1 else Outer.O2 // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    println(if (c) Outer.O1 else Outer.O2) // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    val j: Outer.O1? = if (c) Outer.O1 else null
    val o = object { fun g() = sel(Outer.O1, Outer.O2) } // INFERRED_INVISIBLE_RETURN_TYPE_WARNING
}

class Other {
    fun f(c: Boolean) {
        val x = sel(Outer.O1, Outer.O2) // INFERRED_INVISIBLE_RETURN_TYPE_WARNING
        val r = run { if (c) Outer.O1 else Outer.O2 } // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
        val lst: List<Any> = listOf(if (c) Outer.O1 else Outer.O2) // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    }
    fun ret(c: Boolean): Any = if (c) Outer.O1 else Outer.O2 // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
    fun ret2(c: Boolean): Any { return when (c) { true -> Outer.O1; false -> Outer.O2 } } // INFERRED_INVISIBLE_WHEN_TYPE_WARNING
}
