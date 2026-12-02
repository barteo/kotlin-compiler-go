@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

operator fun String?.not(): Boolean {
    contract { returns(false) implies (this@not != null) }
    return this == null
}
operator fun String?.contains(c: Char): Boolean {
    contract { returns(true) implies (this@contains != null) }
    return this != null && c in this
}
fun t(s: String?, r: String?) {
    if (!s) else s.length
    if ('a' in r) r.length
}
