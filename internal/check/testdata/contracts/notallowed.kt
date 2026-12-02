@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

open class A {
    open fun f(x: Any?): Boolean {
        contract { returns(true) implies (x is String) } // CONTRACT_NOT_ALLOWED
        return x is String
    }
    operator fun plus(x: Any?): Boolean {
        contract { returns(true) implies (x is String) } // CONTRACT_NOT_ALLOWED
        return x is String
    }
}
interface I {
    fun g(x: Any?) {
        contract { returns() implies (x is String) } // CONTRACT_NOT_ALLOWED
    }
}
val anon = fun(x: Any?) {
    contract { returns() implies (x is String) } // CONTRACT_NOT_ALLOWED
}
fun h(x: Any?) {
    println()
    contract { returns() implies (x is String) } // CONTRACT_NOT_ALLOWED
}
