// A local delegated property's accessors, as kotlinc makes them: private
// static methods of the class, named and numbered with the function's
// lambdas, where the property is declared, that take the delegate, and a
// var's setter the value. Code in another class, an object's or a
// suspend lambda's, calls them through accessors.

import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine
import kotlin.reflect.KProperty

class D(var s: String) {
    operator fun getValue(t: Any?, p: KProperty<*>): String {
        if (s == "boom") throw IllegalStateException("boom")
        return s + p.name
    }
    operator fun setValue(t: Any?, p: KProperty<*>, v: String) { s = v }
}

fun f(a: Int): String {
    val x by lazy { "L$a" }
    var y by D("d")
    y = "q"
    y += "r"
    val g = { y + 1 }
    return x + y + g()
}

fun <T> gen(v: T): T {
    val x by lazy { v }
    return x
}

fun captured(): String {
    val x by D("c")
    val o = object { fun r() = x }
    return o.r()
}

fun suspendy(): suspend () -> String {
    val x by D("s")
    return { x }
}

class C {
    fun m(): String {
        val z by D("m")
        return z
    }
}

fun thrower(): String {
    val t by D("boom")
    return t
}

fun describe(c: Class<*>) {
    val own = c.declaredMethods.filter { '$' in it.name && !it.name.startsWith("main") && !it.name.startsWith("describe") }
    for (m in own.sortedBy { it.name }) {
        val mods = java.lang.reflect.Modifier.toString(m.modifiers)
        println("  $mods ${m.name}(${m.genericParameterTypes.joinToString { it.typeName }}): ${m.genericReturnType.typeName}")
    }
}

fun main() {
    println(f(1))
    println(gen(5))
    println(captured())
    println(C().m())
    var done: String? = null
    suspendy().startCoroutine(Continuation(EmptyCoroutineContext) { done = it.getOrThrow() })
    println(done)
    try {
        thrower()
    } catch (e: IllegalStateException) {
        println(e.stackTrace.take(3).joinToString { it.methodName })
    }
    val file = Class.forName("StdlibLocalDelegateAccessorsKt")
    println("file:")
    describe(file)
    println("C:")
    describe(C::class.java)
}
