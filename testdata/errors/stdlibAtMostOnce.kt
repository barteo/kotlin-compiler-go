// A val that a lambda called at most once assigns is maybe assigned
// after the call, as in K2: not reassigned in the lambda, but not
// initialized where it is read after the call.
import kotlin.contracts.*

@OptIn(ExperimentalContracts::class)
inline fun inlineRun(block: () -> Unit) {
    contract { callsInPlace(block, InvocationKind.AT_MOST_ONCE) }
    block()
}

@OptIn(ExperimentalContracts::class)
fun myRun(block: () -> Unit) {
    contract { callsInPlace(block, InvocationKind.AT_MOST_ONCE) }
    block()
}

fun inlined(): Int {
    val x: Int
    inlineRun { x = 1 }
    return x // ERROR variable 'x' must be initialized
}

fun notInlined(): Int {
    val x: Int
    myRun { x = 1 }
    return x.inc() // ERROR variable 'x' must be initialized
}

fun again() {
    val x: Int
    inlineRun { x = 1 }
    x = 2 // ERROR val cannot be reassigned
}

fun unread() {
    val x: Int
    myRun { x = 1 }
    inlineRun { val y: Int; myRun { y = 2 } }
}
