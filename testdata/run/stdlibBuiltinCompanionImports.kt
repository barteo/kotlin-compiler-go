// Imports of the members of the built-in types' companion objects.

import kotlin.Int.Companion.MIN_VALUE
import kotlin.Long.Companion.MAX_VALUE as LMAX
import kotlin.Char.Companion.MIN_HIGH_SURROGATE
import kotlin.Double.Companion.NaN

fun main() {
    val x = MIN_VALUE
    println(listOf(x, LMAX, MIN_HIGH_SURROGATE.code, NaN.isNaN(), Int.Companion.MIN_VALUE == MIN_VALUE))
}
