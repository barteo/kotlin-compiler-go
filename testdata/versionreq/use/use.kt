import lib.*

fun use(m: M) {
    warn() // WARNING VERSION_REQUIREMENT_DEPRECATION
    err() // ERROR 'err' is only available since Kotlin 2.6 and cannot be used in Kotlin 2.5. needs new things.
    hidden() // ERROR unresolved reference
    met()
    api() // WARNING VERSION_REQUIREMENT_DEPRECATION
    compiler() // WARNING VERSION_REQUIREMENT_DEPRECATION
    compilerMet()
    C() // WARNING VERSION_REQUIREMENT_DEPRECATION
    p // WARNING VERSION_REQUIREMENT_DEPRECATION
    q = 2 // ERROR 'q' is only available since Kotlin 2.6 and cannot be used in Kotlin 2.5.
    val t: TA = "" // WARNING VERSION_REQUIREMENT_DEPRECATION
    D()
    m.member() // WARNING VERSION_REQUIREMENT_DEPRECATION
    m.prop // WARNING VERSION_REQUIREMENT_DEPRECATION
    val c: C? = null // WARNING VERSION_REQUIREMENT_DEPRECATION
}

@Suppress("VERSION_REQUIREMENT_DEPRECATION")
fun suppressed() = warn()
