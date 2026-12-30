// Lambdas passed for crossinline parameters that the program's inline
// functions invoke in nested suspend lambdas: kotlinc regenerates the
// suspend lambda's class at each call site, Caller$m$$inlined$f$1, with
// the lambda inlined into its invokeSuspend, rather than passing the
// lambda to the function's own class as a function object.

import kotlin.coroutines.*

fun <T> block(f: suspend () -> T): T {
    var r: Result<T>? = null
    f.startCoroutine(Continuation(EmptyCoroutineContext) { r = it })
    return r!!.getOrThrow()
}

// A scope that runs its lambdas at once, as a launch whose dispatcher
// doesn't dispatch.
class Scope {
    val log = mutableListOf<String>()
    fun launch(f: suspend Scope.() -> Unit) = block { f() }
}

suspend fun pause(x: Int): Int = suspendCoroutine { it.resume(x) }

inline fun Scope.launchLogged(name: String, crossinline block: suspend Scope.() -> Unit) = launch {
    log.add("start $name")
    block()
    log.add("end $name")
}

inline fun deferred(crossinline f: () -> Int): suspend () -> Int = { f() + pause(1) }

inline fun twice(crossinline f: suspend () -> Int): suspend () -> Int = { f() + f() }

inline fun <T> collected(crossinline produce: suspend (Int) -> T): suspend () -> List<T> = {
    val out = mutableListOf<T>()
    for (i in 1..3) out.add(produce(i))
    out
}

// Forwarded to another inline function whose nested suspend lambda
// invokes it.
inline fun forwarded(crossinline f: () -> Int): suspend () -> Int = deferred { f() * 10 }

class Holder(val k: Int) {
    inline fun withSusp(crossinline f: () -> Int): suspend () -> Int = { f() + k }
    fun use(z: Int) = withSusp { z * k }
    fun self() = withSusp { k + this.k }
}

@JvmInline
value class Wrap(val v: Int) {
    inline fun later(crossinline f: (Int) -> Int): suspend () -> Int = { f(v) }
    fun doubled() = later { it * 2 + v }
}

// Callable references are copied as lambdas are, bound ones too: a bound
// one's receiver is evaluated once, where the call is.
fun seven() = 7

var made = 0

fun make(): Holder {
    println("make")
    return Holder(++made)
}

fun main() {
    val q = 3
    var shared = 0
    println(block(deferred { q * 2 }))
    println(block(twice { pause(q) + 1 }))
    println(block(twice { q }))
    println(block(collected { i -> "${pause(i)}:$q" }))
    println(block(forwarded { q }))
    println(block(Holder(2).use(4)))
    println(block(Holder(5).self()))
    println(block(Wrap(7).doubled()))
    val counter = deferred { ++shared }
    println(block(counter) + block(counter))
    println(shared)
    val s = Scope()
    s.launchLogged("a") { log.add("body ${pause(q)}") }
    s.launchLogged("b") { shared += pause(10) }
    println(s.log)
    println(shared)
    println(block(deferred(::seven)))
    val bound = deferred(make()::k)
    println("created")
    println(block(bound) + block(bound))
}
