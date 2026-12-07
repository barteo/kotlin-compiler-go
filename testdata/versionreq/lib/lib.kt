@file:Suppress("INVISIBLE_REFERENCE", "INVISIBLE_MEMBER")
package lib

import kotlin.internal.RequireKotlin
import kotlin.internal.RequireKotlinVersionKind

@RequireKotlin("2.6", level = DeprecationLevel.WARNING)
fun warn() {}

@RequireKotlin("2.6", message = "needs new things", level = DeprecationLevel.ERROR)
fun err() {}

@RequireKotlin("2.6", level = DeprecationLevel.HIDDEN)
fun hidden() {}

@RequireKotlin("2.4")
fun met() {}

@RequireKotlin("2.6", versionKind = RequireKotlinVersionKind.API_VERSION, level = DeprecationLevel.WARNING)
fun api() {}

@RequireKotlin("2.5.20", versionKind = RequireKotlinVersionKind.COMPILER_VERSION, level = DeprecationLevel.WARNING)
fun compiler() {}

@RequireKotlin("2.5.0", versionKind = RequireKotlinVersionKind.COMPILER_VERSION)
fun compilerMet() {}

@RequireKotlin("2.6", level = DeprecationLevel.WARNING)
class C

@RequireKotlin("2.6", level = DeprecationLevel.WARNING)
val p = 1

@RequireKotlin("2.6", level = DeprecationLevel.ERROR)
var q = 1

@RequireKotlin("2.6", level = DeprecationLevel.WARNING)
typealias TA = String

// A constructor's own requirement, which kotlinc doesn't report.
class D @RequireKotlin("2.6", level = DeprecationLevel.WARNING) constructor()

class M {
    @RequireKotlin("2.6", level = DeprecationLevel.WARNING)
    fun member() {}

    @RequireKotlin("2.6", level = DeprecationLevel.WARNING)
    val prop = 1
}
