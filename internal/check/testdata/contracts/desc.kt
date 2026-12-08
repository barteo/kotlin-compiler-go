@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

fun c1(e: Any): String? {
    contract { // ERROR_IN_CONTRACT_DESCRIPTION
        (e is Number && e !is Int) implies returnsNotNull()
    }
    return null
}
fun c2(flag: Boolean): String? {
    contract { // ERROR_IN_CONTRACT_DESCRIPTION
        flag implies returnsNotNull()
    }
    return null
}
class C<T> {
    fun ck(v: Any?): Boolean {
        contract {
            returns(true) implies (v is T) // ERROR_IN_CONTRACT_DESCRIPTION
        }
        return true
    }
}
val <T> T?.ill: Boolean
    get() {
        contract {
            returns(true) implies (this@ill is T) // ERROR_IN_CONTRACT_DESCRIPTION
        }
        return false
    }
val Boolean?.reallyTrue: Boolean
    get() {
        contract {
            returns(true) implies (this@reallyTrue is Boolean && this@reallyTrue) // ERROR_IN_CONTRACT_DESCRIPTION
        }
        return this == true
    }
fun t(b: Boolean?, x: Any?) {
    if (b.reallyTrue) b.not() // UNSAFE_CALL
    if (x.ill) x.length // UNRESOLVED_REFERENCE
}

// Conditions that kotlinc's ConeEffectExtractor reads: Boolean's and, or
// and not, and as, which it reads as is.
inline fun and1(c: Boolean, c2: Boolean, block: () -> Unit) {
    contract { (c and c2) holdsIn block }
    block()
}
inline fun or1(c: Boolean, c2: Boolean, block: () -> Unit) {
    contract { (c or c2) holdsIn block }
    block()
}
inline fun not1(c: Boolean, block: () -> Unit) {
    contract { c.not() holdsIn block }
    block()
}
inline fun as1(c: Any?, block: () -> Unit) {
    contract { (c as Boolean) holdsIn block }
    block()
}
inline fun bang1(a: Boolean?, block: () -> Unit) {
    contract { a!! holdsIn block } // ERROR_IN_CONTRACT_DESCRIPTION
    block()
}
fun andTest(x: Any?, y: Any?) {
    and1(x is String, y is Int) {
        x.length
        y.inc()
    }
    not1(x !is String) {
        x.length
    }
}
fun requireAnd(b1: Boolean, b2: Boolean) {
    contract { returns() implies (b1 and b2) }
    if (!(b1 && b2)) throw IllegalStateException()
}
fun requireAndTest(x: Any?, y: Any?) {
    requireAnd(x is String, y is Int)
    x.length
    y.inc()
}
