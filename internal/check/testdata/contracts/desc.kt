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
