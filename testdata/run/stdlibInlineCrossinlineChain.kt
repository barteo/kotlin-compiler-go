// A crossinline lambda that the program's inline function invokes in a
// lambda it passes to another inline function's crossinline parameter,
// whose copy copies that lambda into an object, where a third copy
// copies its own lambda into an object of its own: the first lambda is
// copied through all of them, as kotlinc copies it (the box test
// coroutines/tailCallOptimizations/crossinline.kt, in suspend form).
import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

interface Src<out E> { fun consume(sink: Sk<E>) }
interface Sk<in E> { fun send(item: E) }

inline fun <E> src(crossinline action: Sk<E>.() -> Unit): Src<E> = object : Src<E> {
    override fun consume(sink: Sk<E>) { action(sink) }
}

inline fun <E> Src<E>.each(crossinline action: (E) -> Unit) {
    consume(object : Sk<E> { override fun send(item: E) = action(item) })
}

inline fun <E> Src<E>.filt(crossinline p: (E) -> Boolean) = src<E> { each { if (p(it)) send(it) } }

inline fun <E, R> Src<E>.mapped(crossinline f: (E) -> R) = src<R> { each { send(f(it)) } }

fun range(n: Int) = src<Int> { for (i in 1..n) send(i) }

interface SuspendSrc<out E> { suspend fun consume(sink: SuspendSk<E>) }
interface SuspendSk<in E> { suspend fun send(item: E) }

inline fun <E> suspendSrc(crossinline action: suspend SuspendSk<E>.() -> Unit): SuspendSrc<E> = object : SuspendSrc<E> {
    override suspend fun consume(sink: SuspendSk<E>) { action(sink) }
}

suspend inline fun <E> SuspendSrc<E>.each(crossinline action: suspend (E) -> Unit) {
    consume(object : SuspendSk<E> { override suspend fun send(item: E) = action(item) })
}

inline fun <E> SuspendSrc<E>.filt(crossinline p: (E) -> Boolean) = suspendSrc<E> { each { if (p(it)) send(it) } }

fun suspendRange(n: Int) = suspendSrc<Int> { for (i in 1..n) send(i) }

// An explicit invoke, f.invoke(), in an object expression's method is
// copied as f() is, also for a callable reference, bound or not, in a
// property's initializer (the box test
// callableReference/bound/inlineFunctionRefToAnonymousObject.kt).
inline fun viaObject(crossinline f: () -> String) = object {
    fun foo(): String = f.invoke() + f()
}.foo()

fun topName() = "top"

class Named(val name: String) {
    val implied = viaObject(::name)
    val bound = viaObject(this::name)
    val top = viaObject(::topName)
    fun lambda() = viaObject { name.uppercase() }
}

fun main() {
    var s = 0
    val k = 3
    range(10).filt { it % k == 0 }.each { s += it }
    println(s)
    range(4).mapped { "<$it>" }.filt { it != "<2>" }.each { print(it) }
    println()
    var t = 0
    suspend { suspendRange(11).filt { it % 4 == 0 }.each { t += it } }
        .startCoroutine(Continuation(EmptyCoroutineContext) { it.getOrThrow() })
    println(t)
    val n = Named("n")
    println("${n.implied} ${n.bound} ${n.top} ${n.lambda()}")
}
