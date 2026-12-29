// Smart casts that K2 types as intersections with a function type, which
// is still invoked, and with CharSequence, whose get is still an index:
// x() of a () -> Int after x is A, and x[0] of a CharSequence & A.
import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

interface A { fun a() = 1 }
class FA : () -> Int, A { override fun invoke() = 41 }
class F1A : (Int) -> Int, A { override fun invoke(x: Int) = x * 2 }
class CSA(val s: String) : CharSequence by s, A
class SR : Runnable, A {
    var ran = 0
    override fun run() { ran++ }
}
class SFA : suspend () -> Int, A { override suspend fun invoke() = 7 }

fun inv(x: () -> Int): Int = if (x is A) x() + x.a() else -1
fun inv1(x: (Int) -> Int): Int = if (x is A) x(20) + x.a() else -1
fun inv2(x: Any): Int = if (x is Function0<*> && x is A) (x() as Int) + x.a() else -1
fun inv3(x: Any): Int = if (x is A && x is Function1<*, *>) x.a() else -1
fun invNull(x: (() -> Int)?): Int = if (x is A) x() + x.a() else -1
fun <T : A> param(x: T): Any? = if (x is Function0<*>) x() to x.a() else null
fun same(x: () -> Int, y: A): Int = if (x === y) x() + x.a() else -1
fun idx(x: Any): String = if (x is CharSequence && x is A) "" + x[0] + x.get(1) + x.length + x.a() else "-"
fun idx2(x: CharSequence): String = if (x is A) "" + x[2] + x.a() else "-"
fun run2(x: Any): Int = if (x is A && x is Runnable) { x.run(); x.a() } else -1
suspend fun sus(x: suspend () -> Int): Int = if (x is A) x() + x.a() else -1

fun main() {
    println(listOf(inv(FA()), inv1(F1A()), inv2(FA()), inv3(F1A()), invNull(FA()), invNull(null), run2(SR())))
    val fa = FA()
    println("${param(fa)} ${same(fa, fa)} ${same({ 0 }, fa)}")
    println("${idx(CSA("ab"))} ${idx2(CSA("xyz"))} ${idx("ab")}")
    suspend { sus(SFA()) }.startCoroutine(Continuation(EmptyCoroutineContext) { println(it.getOrThrow()) })
}
