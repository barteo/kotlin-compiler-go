import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

fun interface Step<P> : suspend (P) -> Unit

fun interface Text : suspend () -> String

fun interface Twice : (Int) -> Int

fun <P> step(s: Step<P>): Any = s

fun text(t: Text): Any = t

fun twice(t: Twice): Any = t

fun double(n: Int) = n * 2

suspend fun hello() = "reference"

fun run(block: suspend () -> Unit) {
    block.startCoroutine(Continuation(EmptyCoroutineContext) { it.getOrThrow() })
}

fun main() {
    val log = mutableListOf<String>()
    val s = step<Int> { log += "step $it" }
    val t = text { "lambda" }
    val r = text(::hello)
    val d = twice { it * 2 }
    val e = twice(::double)
    println(listOf(s is Step<*>, t is Text, r is Text, d is Twice, e is Twice))
    @Suppress("UNCHECKED_CAST")
    run { (s as Step<Int>)(4) }
    run { log += (t as Text)() }
    run { log += (r as Text)() }
    log += "${(d as Twice)(3)} ${(e as Twice)(5)}"
    println(log)
    println(text(::hello) == r)
}
