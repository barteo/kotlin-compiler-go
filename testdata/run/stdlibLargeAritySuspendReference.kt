// A reference to a suspend function of 22 parameters, a KSuspendFunction22,
// whose invoke would take 23 with the continuation, which kotlinc warns of
// (K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY): its object is made,
// but calling it would throw AbstractMethodError, as kotlinc's.
import kotlin.reflect.KFunction

suspend fun mySuspendFunction(
    p01: Int, p02: Int, p03: Int, p04: Int, p05: Int, p06: Int, p07: Int, p08: Int, p09: Int, p10: Int,
    p11: Int, p12: Int, p13: Int, p14: Int, p15: Int, p16: Int, p17: Int, p18: Int, p19: Int, p20: Int,
    p21: Int, p22: Int,
): Int = p01 + p22

fun hold(f: Any) = f

fun main() {
    val r = ::mySuspendFunction
    println((hold(r) as KFunction<*>).name)
    println(hold(r) is Function<*>)
}
