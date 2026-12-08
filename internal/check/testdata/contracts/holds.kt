@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

inline fun <R> runIf(c: Boolean, block: () -> R): R? {
    contract { c holdsIn block }
    return if (c) block() else null
}
inline fun Any?.ifString(block: () -> Unit) {
    contract { (this@ifString is String) holdsIn block }
    if (this is String) block()
}
fun t(a: Any, b: String?) {
    runIf(a is String) { a.length }
    runIf(b != null && a is Int) { b.length + a }
    a.ifString { a.length }
    runIf(b == null) { b.length } // UNSAFE_CALL
}

inline fun testCondition(condition: Boolean, block: () -> Unit) {
    contract { condition holdsIn block }
    block()
}
fun notNothing(a: String?, b: String?) {
    testCondition(a !is Nothing?) {
        a.length
    }
    if (b !is Nothing?) {
        b.length
    }
    if (b is Nothing?) {
        b.length // UNSAFE_CALL
    }
}
