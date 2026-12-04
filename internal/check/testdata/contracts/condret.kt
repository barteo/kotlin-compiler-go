@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

fun decode(e: String?): String? {
    contract { (e != null) implies returnsNotNull() }
    return e
}
fun notNum(e: Any): String? {
    contract { (e !is Number) implies returnsNotNull() }
    return if (e is Number) null else e.toString()
}
fun isNotString(x: Any): Boolean {
    contract { returns(false) implies (x !is String) }
    return x is String
}
fun t(a: Any, n: Int) {
    decode("x").length
    notNum("ab").length
    notNum(n).length // UNSAFE_CALL
    if (!isNotString(a)) a.length // UNRESOLVED_REFERENCE
    var i: Int? = null
    i = decode(null)?.length
    val s = decode("v")
    s.length
}
fun String?.nrf(): Boolean? {
    contract { returnsNotNull() implies (this@nrf is String) }
    return if (this !is String) null else true
}
fun t2(s: String?) {
    val r = s.nrf()
    if (r != null) s.length
    if (r == null) s.length // UNSAFE_CALL
}

fun impliesReturn(encoded: String?): String? {
    contract { (encoded != null) implies (returnsNotNull()) }
    return encoded
}
fun returnNotNullImplies(x: Any?): String? {
    contract { returnsNotNull() implies (x is String) }
    return x as? String
}
fun rnnNull(x: Any?): String? {
    contract { returnsNotNull() implies (x != null) }
    return x?.toString()
}
fun nestedCalls(x: String, y: Any, z: Any?) {
    returnNotNullImplies(x).length // UNSAFE_CALL
    impliesReturn(impliesReturn(x)).length
    impliesReturn(returnNotNullImplies(x)).length
    impliesReturn(returnNotNullImplies(y)).length // UNSAFE_CALL
    impliesReturn(rnnNull(y)).length
    impliesReturn(rnnNull(z)).length // UNSAFE_CALL
    val v = returnNotNullImplies(x)
    impliesReturn(v).length
    var w = returnNotNullImplies(x)
    impliesReturn(w).length // UNSAFE_CALL
}
