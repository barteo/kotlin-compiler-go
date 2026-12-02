// suspend { } is a lambda with the suspend modifier, which may have
// annotations and a label (Kotlin 2.3's ParseLambdaWithSuspendModifier);
// another function named suspend is called with parentheses, or with a
// receiver and type arguments.
import kotlin.coroutines.*

@Target(AnnotationTarget.EXPRESSION)
@Retention(AnnotationRetention.SOURCE)
annotation class Ann

class A {
    infix fun <R> suspend(block: suspend () -> R): suspend () -> String = { "A:" + block() }

    // The modifier, not this.suspend.
    fun inScope(): String = runSuspend(suspend { "modifier" })
}

fun <T> runSuspend(f: suspend () -> T): T {
    var result: Result<T>? = null
    f.startCoroutine(Continuation(EmptyCoroutineContext) { result = it })
    return result!!.getOrThrow()
}

fun main() {
    val a = suspend { "plain" }
    val b = @Ann suspend { "annotated" }
    val c = suspend @Ann l@{
        if (a is SuspendFunction0<*>) return@l "labeled"
        "unreachable"
    }
    val d = suspend { x: Int -> x * 2 }
    println(runSuspend(a))
    println(runSuspend(b))
    println(runSuspend(c))
    println(runSuspend { d(21) })
    println(runSuspend(A().suspend() { "call" }))
    println(runSuspend(A() suspend ({ "infix" })))
    println(runSuspend(A().suspend<String> { "typed" }))
    println(A().inScope())
}
