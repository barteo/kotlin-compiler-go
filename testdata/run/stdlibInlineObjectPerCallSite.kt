// Object expressions in inline functions that capture a crossinline
// parameter, copied from source: as kotlinc regenerates such an object's
// class at each call site that passes a lambda, each call site creates an
// object of a class of its own, which typeOf reports too. A function value
// passed for the parameter leaves the function's own class.

import kotlin.reflect.*

interface Action {
    fun run(): String
}

inline fun <reified T> typeOfX(x: T) = typeOf<T>()

inline fun typeOfLocal(crossinline f: () -> Unit): Pair<Any, KType> {
    val x = object {
        fun foo() = f()
    }
    return x to typeOfX(x)
}

inline fun action(crossinline f: () -> String): Action = object : Action {
    override fun run() = "[" + f() + "]"
}

inline fun plain(f: () -> String): Action {
    val s = f()
    return object : Action {
        override fun run() = s
    }
}

inline fun twice(crossinline f: () -> String): Action = action { f() + f() }

inline fun forward(crossinline f: () -> String): Action = action(f)

inline fun lambdaOf(crossinline f: () -> Int): () -> Int = { f() + 1 }

class Holder(val tag: String) {
    inline fun wrap(crossinline f: () -> String): Action = object : Action {
        override fun run() = tag + ":" + f()
    }
}

fun main() {
    val (a1, t1) = typeOfLocal { 123 }
    val (a2, t2) = typeOfLocal { 1234 }
    println(a1::class == t1.classifier)
    println(a2::class == t2.classifier)
    println(a1::class == a2::class)
    println(t1.classifier == t2.classifier)

    var n = 0
    val loop = (1..3).map { i -> action { n++; "$i/$n" } }
    println(loop.joinToString { it.run() })
    println(loop[0]::class == loop[2]::class)

    val x = action { "x" }
    val y = action { "y" }
    println(x.run() + y.run())
    println(x::class == y::class)

    val g: () -> String = { "g" }
    val h: () -> String = { "h" }
    val vg = action(g)
    val vh = action(h)
    println(vg.run() + vh.run())
    println(vg::class == vh::class)

    val r = action(::refTarget)
    println(r.run())
    println(r::class == x::class)

    val p = plain { "p" }
    val q = plain { "q" }
    println(p.run() + q.run())
    println(p::class == q::class)

    val t = twice { "t" }
    val u = twice { "u" }
    println(t.run() + u.run())
    println(t::class == u::class)

    val f1 = forward { "f1" }
    val f2 = forward { "f2" }
    println(f1.run() + f2.run())
    println(f1::class == f2::class)
    println(f1::class == x::class)

    val l1 = lambdaOf { 1 }
    val l2 = lambdaOf { 2 }
    println(l1() + l2())
    println(l1::class == l2::class)

    val hold = Holder("h")
    val w1 = hold.wrap { "1" }
    val w2 = hold.wrap { "2" }
    println(w1.run() + w2.run())
    println(w1::class == w2::class)
}

fun refTarget() = "ref"
