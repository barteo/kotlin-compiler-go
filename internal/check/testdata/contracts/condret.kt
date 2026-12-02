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
