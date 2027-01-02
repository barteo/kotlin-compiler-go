// The names of lambdas' methods, as kotlinc's: numbered in the scope of a
// function, a property's initializer or the constructors and init blocks,
// where inlined lambdas take numbers and name the lambdas in them, local
// functions number theirs in the scope around them, and a lambda in code
// inlined twice is one method.

inline fun twice(b: () -> Unit) { b(); b() }
inline fun <T> own(f: () -> T): T = f()
fun foo(i: Int) = i

fun a(): Int { run { }; val f = { 1 }; return f() }
fun b(): () -> Int = run { run { { 2 } } }
fun c(): Int { listOf(1).map(::foo); val f = { 3 }; return f() }
fun d(): () -> Int = own { { 4 } }
fun e(): Int = run {
    fun g() = 5
    val h = { g() }
    h()
}
fun h(): Int {
    val q = { 8 }
    run { val r = { 9 }; r() }
    return q() + listOf(1).sumOf { it }
}
fun m(): Int {
    val a = { 1 }
    fun g() = { 2 }
    fun g(x: Int) = { x }
    return a() + g()() + g(1)()
}
fun t(n: Int) { twice { val f = { n + 3 }; println(f()) } }
fun fin() { try { println("try") } finally { val f = { "finally" }; println(f()) } }
fun x(): Int {
    fun g(): Int { val q = { 1 }; return q() }
    val f = { 2 }
    return g() + f()
}
fun sam() { run { val r = Runnable { println("run") }; r.run() } }
fun lazy(): Int = run { val x by lazy { 3 }; x }
fun defaults(f: () -> Int = { 1 }, g: () -> Int = run { { 2 } }): Int { val k = { 3 }; return f() + g() + k() }
fun nested() {
    fun g() {
        fun h() { val f = { 6 }; println(f()) }
        h()
        val q = { 7 }
        println(q())
    }
    g()
}
fun trace(): String = run { run { val f = { Throwable().stackTrace[0].methodName }; f() } }

class A(val p: Int, val dflt: () -> Int = { 0 }) {
    val v: () -> Int
    init { v = run { { 1 } } }
    val w: () -> Int = run { { 2 } }
    constructor() : this(0) { val z = { 3 }; println(z()) }
    constructor(s: String) : this(1) { val z = run { { 4 } }; println(z() + s.length) }
    fun m(): () -> Int = run { { 5 } }
    val x: Int get() = run { { 6 } }.invoke()
}

class B {
    val a: () -> () -> Int
    val b: Int
    init {
        a = { { 1 } }
        fun g(): Int { val q = { 2 }; return q() }
        b = g() + run { 3 }
    }
}

object O {
    val c = run { { 4 } }
    init { val d = { 5 }; println(d()) }
    fun u() = twice { val k = { 10 }; println(k()) }
}

interface I { fun t() = run { { 9 } } }

fun describe(c: Class<*>) {
    println(c.simpleName + ":")
    for (n in c.declaredMethods.map { it.name }.filter { '$' in it }.sorted()) println("  $n")
}

fun main() {
    println(a() + b()() + c() + d()() + e() + h() + m() + x() + lazy() + defaults())
    t(1); fin(); sam(); nested(); O.u()
    println(trace())
    println(A().v() + A("s").w() + A(2).m()() + A(3).x + B().a()() + B().b + O.c() + object : I {}.t()())
    describe(Class.forName("StdlibLambdaNamesKt"))
    describe(A::class.java)
    describe(B::class.java)
    describe(O::class.java)
}
