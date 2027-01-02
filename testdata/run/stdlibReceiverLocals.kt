// The locals of receivers, which kotlinc's LocalVariableTable names and
// TestReceiverLocals compares: an extension's, $this$name, a lambda's
// inlined into a copy of an inline function, $this$fun$lambda$N with $
// written _u24, nested ones after their lambda's name, those of the
// copies' own lambdas and receivers with $iv, and those of name$default.

import kotlin.coroutines.*

class Res(val n: Int) {
    companion object {
        inline fun Res.wrap(f: (Int) -> Int = { it }): Int = f(n)
    }
}

@JvmInline
value class V(val x: Int) {
    fun Res.inValue(): Int = n + x
}

class C(val k: Int) {
    inline fun mem(a: Int = 1, f: (Int) -> Int = { it }): Int = f(k + a)

    inline fun Res.memExt(a: Int = 1, f: (Int) -> Int = { it }): Int = f(k + n + a)

    fun use(r: Res): Int = mem() + r.memExt() + mem(2) { it * 2 } + r.memExt(2) { it } + Res(1).run { n + k }

    fun Res.memberExt(): Int = n + k
}

fun Res.ext(): Int = run { n }

fun viaRun(): Int = Res(1).run { n + 1 }

fun labeled(): Int = Res(2).run lbl@{ this@lbl.n }

fun nested(s: Res): Int = with(s) { with(this) { n } + apply { n }.n }

fun built(): String = buildString { append("x"); Res(3).run { append(n) } }

inline fun <T, R> T.my(f: T.() -> R): R = f()

fun own(): Int = Res(4).my { n }

inline fun outer(): Int = Res(5).run { n }

fun callsOuter(): Int = outer()

inline fun passes(crossinline f: Res.() -> Int): Int = Res(6).run { f() }

fun callsPasses(): Int = passes { n + 1 }

fun callsLater(r: Res): Int = r.run { later { it + n } }

inline fun later(f: (Int) -> Int): Int = Res(7).run { f(n) + with(Res(8)) { n } }

fun local(): Int {
    fun Res.loc(): Int = n
    fun Res.loc2(a: Int): Int = run { n + a }
    return Res(9).loc() + Res(10).loc2(1)
}

inline fun Res.top(a: Int = 1, f: (Int) -> Int = { it }): Int = f(n + a)

inline fun Res.mangled(v: V, a: Int = 1): Int = n + v.x + a

fun useTop(r: Res): Int = r.top() + r.top(2) + r.mangled(V(1)) + r.mangled(V(1), 2) + with(Res) { r.wrap() }

// require's lambda takes a number, as kotlinc's: required$lambda$2.
fun required(x: Int): () -> Int {
    require(x > 0) { "positive" }
    check(Res(x).run { n } > 0)
    return { 8 }
}

suspend fun one(): Int = 1

suspend fun susRun(): Int = Res(11).run { n + one() }

suspend inline fun Res.sRead(min: Int = 1, noinline c: (Int) -> Unit): Int {
    c(min)
    return n + one()
}

suspend fun callsRead(): Int = Res(12).sRead { } + Res(13).sRead(2) { }

fun main() {
    val v = V(2)
    val sync = listOf(
        C(1).use(Res(1)), with(C(2)) { Res(3).memberExt() }, Res(4).ext(), viaRun(), labeled(), nested(Res(5)),
        built().length, own(), callsOuter(), callsPasses(), callsLater(Res(6)), local(), useTop(Res(7)),
        required(8)(), with(v) { Res(9).inValue() },
    )
    var r: Any? = null
    suspend { susRun() + callsRead() }.startCoroutine(Continuation(EmptyCoroutineContext) { r = it })
    println(sync)
    println(r)
}
