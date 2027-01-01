// kotlinc: -jvm-default=enable
// The DefaultImpls method of an interface's inline member holds a copy of
// its body, as kotlinc's, with no access$name$jd accessor in the
// interface: its lambdas, objects and references are the interface's own.
@file:Suppress("DECLARATION_CANT_BE_INLINED", "NOTHING_TO_INLINE")

interface Shapes {
    val base: Int get() = 10
    inline fun plus(x: Int): Int = x + base
    inline fun wrap(s: String, f: (String) -> String): String = "[" + f(s) + "]"
    inline fun later(n: Int): () -> Int {
        val o = object { fun v() = n * 3 }
        return { o.v() + base }
    }
    inline fun ref(): (String) -> Int = String::length
    inline fun early(x: Int?): Int {
        if (x == null) return -1
        return x * 2
    }
    inline fun <T> pick(a: T, b: T, first: Boolean): T = if (first) a else b
}

interface Sub : Shapes

fun main() {
    val s = object : Shapes {}
    println(s.plus(1))
    println(s.wrap("a") { it + it })
    println(s.later(2)())
    println(s.ref()("four"))
    println(s.early(null))
    println(s.early(4))
    println(s.pick("a", "b", false))
    // Java callers of the DefaultImpls methods.
    val impls = Class.forName("Shapes\$DefaultImpls")
    println(impls.getMethod("plus", Shapes::class.java, Int::class.javaPrimitiveType).invoke(null, s, 5))
    println(impls.getMethod("early", Shapes::class.java, Int::class.javaObjectType).invoke(null, s, null))
    println((impls.getMethod("later", Shapes::class.java, Int::class.javaPrimitiveType).invoke(null, s, 1) as () -> Int)())
    println(Class.forName("Shapes").declaredMethods.map { it.name }.filter { it.startsWith("access\$") }.sorted())
    println(Class.forName("Sub\$DefaultImpls").declaredMethods.map { it.name }.sorted())
}
