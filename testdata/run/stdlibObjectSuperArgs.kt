// An object expression's superclass's constructor arguments, as kotlinc
// moves them: those that aren't constants or reads of locals and this,
// or casts and checks of those, are evaluated where the object is
// created and passed to its constructor, after its captures; a capture
// that only its constructor and initializers use has no field.

open class Base(val s: String, val n: Int, val f: () -> String)
open class B2(val n: Int, val s: String)
open class A1(val a: Any?)
open class V(vararg val xs: Int)
open class D(val a: Int = 7, val b: String = "d")

val log = StringBuilder()
fun compute(x: Int): Int { log.append("compute$x "); return x * 2 }

fun make(name: String, k: Int): Base {
    val local = k + 1
    return object : Base(name + "!", compute(local), { name + local }) {
        override fun toString() = "obj " + s + n + f() + local
    }
}

class Outer(val q: Int) {
    private fun m(name: String) = object : B2(compute(q), name) { fun g() = name }
    fun mo(name: String): B2 = m(name)
    fun mg(name: String) = m(name).g()
    fun t(): A1 = object : A1(this) {}
}

fun inits(t: String, u: Int) = object : B2(u, t) {
    val p = t.length
    init { log.append("init$t ") }
}

fun varargs(a: IntArray) = object : V(*a, 9) {}
fun empty() = object : V() {}
fun named(x: Int) = object : D(b = "n$x", a = compute(x)) {}
fun cast(o: Any) = object : A1(o as String) {}
fun check(o: Any?) = object : A1(o is String) {}

fun describe(o: Any) {
    val c = o.javaClass
    val ctor = c.declaredConstructors.single().parameterTypes.joinToString { it.simpleName }
    val fields = c.declaredFields.map { it.name }.sorted()
    println("${c.name}($ctor) $fields")
}

fun main() {
    val m = make("a", 2)
    println(m)
    describe(m)
    println(m.f.javaClass.enclosingMethod?.name)
    val o = Outer(3)
    describe(o.mo("b"))
    println(o.mg("c"))
    describe(o.t())
    describe(inits("x", 1))
    val v = varargs(intArrayOf(1, 2))
    describe(v)
    println(v.xs.toList())
    describe(empty())
    val d = named(4)
    describe(d)
    println("${d.a} ${d.b}")
    describe(cast("s"))
    describe(check(1))
    println(check("s").a)
    println(log.toString().trim())
}
