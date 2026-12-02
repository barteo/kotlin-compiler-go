@file:OptIn(ExperimentalContracts::class)
@file:MustUseReturnValues
import kotlin.contracts.*

fun <T> id(x: T): T {
    contract { returnsParameter(x) }
    return x
}
fun <T> T.self(): T {
    contract { returnsParameter(this@self) }
    return this
}
inline fun <R> my(block: () -> R): R {
    contract { returnsResultOf(block) }
    return block()
}
fun f() = 1
fun t(s: String) {
    id(f()) // RETURN_VALUE_NOT_USED
    id(s)
    f().self() // RETURN_VALUE_NOT_USED
    s.self()
    my { f() } // RETURN_VALUE_NOT_USED
    my { s }
    my { id(f()) } // RETURN_VALUE_NOT_USED
    id(my { f() }) // RETURN_VALUE_NOT_USED
}

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.
