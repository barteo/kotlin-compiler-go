// A class declared in a lambda that is a class of its own, a suspend
// lambda's or a @JvmSerializableLambda's, is nested in the lambda's class
// and enclosed by its method, as kotlinc's: reflection shows them.
import kotlin.coroutines.*

interface Shape {
    fun name(): String
}

fun info(c: Class<*>) =
    "${c.name} class=${c.enclosingClass?.name} method=${c.enclosingMethod?.name} local=${c.isLocalClass} anonymous=${c.isAnonymousClass}"

fun run(block: suspend () -> Unit) = block.startCoroutine(Continuation(EmptyCoroutineContext) { it.getOrThrow() })

fun serial(): () -> Class<*> = @JvmSerializableLambda {
    class L
    L::class.java
}

fun serialObject(): () -> Shape = @JvmSerializableLambda { object : Shape { override fun name() = "serial" } }

fun plain(): () -> Shape = { object : Shape { override fun name() = "plain" } }

inline fun <T> keep(crossinline f: () -> T): () -> T = { f() }

fun inlined(): () -> Shape = keep { object : Shape { override fun name() = "inlined" } }

suspend fun local(): Class<*> {
    class Local
    return Local::class.java
}

fun main() {
    println(info(serial()()))
    println(info(serialObject()()::class.java))
    println(info(plain()()::class.java))
    println(info(inlined()()::class.java))
    run {
        val o = object : Shape { override fun name() = "suspend" }
        println(info(o::class.java))
        class InSuspend
        println(info(InSuspend::class.java))
        println(info(local()))
        val nested = suspend { object : Shape { override fun name() = "nested" } }
        println(info(nested()::class.java))
    }
}
