// Suspend functions whose only suspension points end the lambdas of the
// library's inline functions in tail position, which return the lambdas'
// results as they are (run, let, with): as kotlinc, which sees the calls
// after inlining, kc gives them no state machine. The ones whose copies
// do something after the lambda (also, apply, use, takeIf) or convert
// its result (an Int's unboxing) keep theirs.

import kotlin.coroutines.*

val pending = ArrayDeque<() -> Unit>()

fun later(f: () -> Unit) { pending.addLast(f) }

class Res(val n: Int) : AutoCloseable {
    suspend fun str(): String = suspendCoroutine { c ->
        later { c.resume("s$n") }
    }

    suspend fun num(): Int = suspendCoroutine { c ->
        later { c.resume(n) }
    }

    suspend fun unit() {
        suspendCoroutine<Unit> { c ->
            later { c.resume(Unit) }
        }
        println("unit$n")
    }

    suspend fun nul(): String? = suspendCoroutine { c ->
        later { c.resume(null) }
    }

    override fun close() {
        println("close$n")
    }
}

// As kotlinx.coroutines' select: SelectImplementation(...).run { doSelect() }.
suspend fun viaRun(): String = Res(1).run {
    str()
}

suspend fun viaLet(): String = Res(2).let {
    it.str()
}

suspend fun viaWith(): String = with(Res(3)) {
    str()
}

suspend fun branches(b: Boolean): String = Res(4).let {
    if (b) it.str() else "no"
}

suspend fun labeled(b: Boolean): String = Res(5).let {
    if (b) return@let "early"
    it.str()
}

suspend fun nonLocal(b: Boolean): String {
    Res(6).let {
        if (b) return it.str()
    }
    return "none"
}

suspend fun nested(): String = Res(7).run {
    let {
        it.str()
    }
}

suspend fun unitLet() {
    Res(8).let {
        it.unit()
    }
}

suspend fun unitRun() = Res(9).run {
    unit()
}

suspend fun nullable(i: Res?): String? = i?.let {
    it.nul()
}

suspend fun elvis(i: Res?): String = i?.let {
    it.str()
} ?: "elvis"

suspend fun folded(r: Result<Res>): String = r.fold({
    it.str()
}, {
    "failed"
})

suspend fun found(xs: List<Res>): String {
    xs.forEach {
        if (it.n > 10) return it.str()
    }
    return "none"
}

// State machines in both compilers.
suspend fun also(): Res = Res(10).also {
    it.unit()
}

suspend fun used(): String = Res(11).use {
    it.str()
}

suspend fun unboxed(): Int = Res(12).let {
    it.num()
}

suspend fun twice(): String = Res(13).let {
    it.str()
    it.str()
}

suspend fun dropped() {
    Res(14).let {
        it.str()
    }
}

suspend fun tried(): String {
    try {
        Res(15).let {
            return it.str()
        }
    } finally {
        println("finally")
    }
}

suspend fun results(): List<Any?> {
    val out = mutableListOf<Any?>()
    out += viaRun()
    out += viaLet()
    out += viaWith()
    out += branches(true)
    out += branches(false)
    out += labeled(true)
    out += labeled(false)
    out += nonLocal(true)
    out += nonLocal(false)
    out += nested()
    out += unitLet()
    out += unitRun()
    out += nullable(Res(16))
    out += nullable(null)
    out += elvis(Res(17))
    out += elvis(null)
    out += folded(Result.success(Res(18)))
    out += folded(Result.failure(Exception()))
    out += found(listOf(Res(1), Res(19)))
    out += found(listOf())
    out += also().n
    out += used()
    out += unboxed()
    out += twice()
    out += dropped()
    out += tried()
    return out
}

fun main() {
    var r: Any? = null
    ::results.startCoroutine(Continuation(EmptyCoroutineContext) { r = it })
    while (pending.isNotEmpty()) pending.removeFirst()()
    println(r)
}
