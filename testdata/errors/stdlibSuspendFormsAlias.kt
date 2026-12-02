// kotlin.suspend imported under another name can't be called in any
// form, and its name then only names the modifier.
import kotlin.suspend as suspendLambda

fun f() {
    suspend { println() }
    suspendLambda { println() } // ERROR can only be called in the form of a modifier of a lambda
    suspendLambda({ println() }) // ERROR can only be called in the form of a modifier of a lambda
    val w: (suspend () -> Int) -> Any? = ::suspendLambda // ERROR can only be called in the form of a modifier of a lambda
    suspend() { } // ERROR unresolved reference
}
