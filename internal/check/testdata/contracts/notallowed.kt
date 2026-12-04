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

// Operators whose contracts kotlinc rejects, but reads all the same at
// their operator calls (KT-77175).
class V(var v: Int = 0)
operator fun Boolean.plus(x: Boolean): Boolean {
    contract { returns() implies (x) } // CONTRACT_NOT_ALLOWED
    return x
}
operator fun Boolean.minus(x: Boolean): Boolean {
    contract { returns(true) implies (x) } // CONTRACT_NOT_ALLOWED
    return x
}
operator fun V.compareTo(a: V?): Int {
    contract { returns() implies (a != null) } // CONTRACT_NOT_ALLOWED
    return v.compareTo(a!!.v)
}
operator fun V.get(i: Int?): Int {
    contract { returns() implies (i != null) } // CONTRACT_NOT_ALLOWED
    return v
}
operator fun V?.set(i: Int, vnew: Int) {
    contract { returns() implies (this@set != null) } // CONTRACT_NOT_ALLOWED
    this!!.v = vnew
}
fun ops(x: Any, y: Any, v: V, v2: V?, v3: V?, i: Int?, j: Int?) {
    if (true + (x is String)) {
        x.length
    }
    if (true - (y is Int)) {
        y.toChar()
    }
    if (v < v2) {
        v2.v
    }
    if (v[i] == 0) {
        i + 1
    }
    v[j]
    j + 1
    v3[0] = 1
    v3.v
}
