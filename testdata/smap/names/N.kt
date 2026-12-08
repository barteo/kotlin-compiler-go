package n

fun interface Sam { fun run(): Int }

class K(val z: Int) {
    val p: Int get() = z.let { it + 1 }
    val q = z.let { it * 2 }
    init { z.let { println(it) } }
    constructor() : this(1) { 2.let { println(it) } }
    fun m(): Int {
        val r = Runnable { }
        val f = ::m
        val a = run {
            val b = 1.let { it + 1 }
            listOf(1).map { x -> x.let { it + b } }.size
        }
        fun local(): Int = 3.let { it }
        val o = object { fun g() = 4.let { it } }
        val s = Sam { 5.let { it } }
        val w = 6.let { 7.let { y -> y } }
        r.run(); f()
        return a + local() + o.g() + s.run() + w + 8.let { it }
    }
}

fun top(): Int {
    class L { fun h() = 9.let { it } }
    val v = L().h()
    return v + listOf(1).sumOf { it.let { q -> q } }
}

inline fun inl(f: (Int) -> Int): Int {
    val t = 1.let { f(it) }
    return t + 2.let { it }
}

fun useInl() = inl { it + 1 }
