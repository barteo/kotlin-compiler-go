// The warnings kotlinc 2.5.0 reports of the valid code below, as
// TestResolutionCases reads them. From
// annotations/compilerRequiredArguments/enumEntryAliasedToAnotherEntry
// (KT-87025): ERROR names the entry WARNING it is an alias of.
import kotlin.DeprecationLevel.WARNING as ERROR

@Deprecated("", level = ERROR)
fun aliasedLevel() {}

@Deprecated("", level = DeprecationLevel.WARNING)
fun plainLevel() {}

fun use() {
    aliasedLevel() // DEPRECATION
    plainLevel() // DEPRECATION
}
