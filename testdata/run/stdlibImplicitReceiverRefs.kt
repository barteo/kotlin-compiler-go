// Calls and references that resolve through implicit receivers, the
// written receiver of a reference, or an object expression's own type.
import kotlin.reflect.KProperty

class A(val n: String)
class B(val n: String)
class C(val n: String)

val A.foo: B.() -> String get() = { "A.foo(" + n + "," + this@foo.n + ")" }

class D {
    val B.bar: C.() -> String get() = { "B.bar(" + n + "," + this@bar.n + ")" }
}

enum class Color { RED, GREEN }

open class Outer<E>(val tag: String) {
    inner class Inner<F> { override fun toString() = "Inner of $tag" }
}

class WithCompanion {
    companion object : Outer<String>("companion")
    fun make(): Outer<String>.Inner<Char> = Inner<Char>()
}

class Box(val n: String) {
    inner class Item { override fun toString() = "Item of $n" }
}

fun Box.itemRef() = ::Item

class Q {
    inner class Inner(val s: String)
    companion object {
        fun Inner(x: String) = "companion Inner($x)"
    }
}

fun expectString(f: () -> String) = f()
fun top(): String = "top"

class M {
    fun top(): Int = 1
    fun test() = expectString(::top)
}

interface IA
interface IB : IA
fun IA.extFun(x: IB) = "IA.extFun"
fun IB.extFun(x: IA) = "IB.extFun"

class Holder {
    var count = 0
    var delegated: String by object {
        operator fun getValue(thisRef: Any?, desc: KProperty<*>) = "read $count"
        operator fun setValue(thisRef: Any?, desc: KProperty<*>, value: String) { count += value.length }
    }
}

fun callArgs(a: Int, f: Any?, b: Int) = a + b

fun main() {
    with(A("a")) { with(B("b")) { println(B("x").foo()) } }
    with(D()) { with(B("b")) { println(C("c").bar()) } }
    println(Color.entries)
    println(WithCompanion().make())
    println(Box("b").itemRef()())
    println(Q.Inner("q"))
    println(M().test())
    val e: IB.(IB) -> String = IA::extFun
    val b = object : IB {}
    println(b.e(b))
    val s = ::String
    println("[" + s() + "]")
    val h = Holder()
    h.delegated = "four"
    println(h.delegated)
    var x: String? = "abc"
    if (x != null) println(callArgs(x.length, { x = "" }, x.length))
}
