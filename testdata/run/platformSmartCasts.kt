// Equality with a value of a platform type, such as a Java static field,
// smart casts a nullable value of its class on the other side to the
// platform type, whose members it can call. Since Kotlin 2.5 it no longer
// smart casts that side to non-null, nor the receivers of its safe calls
// (testdata/errors/platformSmartCastReceivers.kt, platformEquality.kt).

import java.io.File

class Req(val action: String?, val data: String?)

fun propertyEquality(r: Req): Int =
    if (r.action == File.separator) r.action.length else -1

fun whenSafeCall(r: Req?): String? =
    when (r?.action) {
        File.separator -> r?.data
        else -> null
    }

fun localSubject(s: String?): Int =
    when (s) {
        File.separator -> s.length
        else -> 0
    }

fun localEquality(s: String?): Int = if (s == File.separator) s.length else -1

fun localReversed(s: Any?): Int = if (File.pathSeparator == s) s.hashCode() else -1

fun main() {
    println(propertyEquality(Req("/", "data")))
    println(propertyEquality(Req("x", "data")))
    println(whenSafeCall(Req("/", "data")))
    println(whenSafeCall(null))
    println(localSubject("/"))
    println(localSubject(null))
    println(localEquality("/"))
    println(localEquality("x"))
    println(localReversed(":") != -1)
    println(localReversed(null))
}
