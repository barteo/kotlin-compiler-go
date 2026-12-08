// Equality with a value of a platform type, such as a Java static field,
// smart casts only the other side itself, to the platform type: since Kotlin 2.5
// (ProhibitNotNullSmartCastsBasedOnFlexibleComponentsInEqualities), not
// the receivers of its safe calls, as kotlinc 2.5.0 reports.
import java.io.File

class Req(val action: String?, val data: String?)

fun whenSafeCall(r: Req?): String? =
    when (r?.action) {
        File.separator -> r.data // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
        else -> null
    }

fun whenJavaGetter(f: File?): String? =
    when (f?.name) {
        File.separator -> f.path // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
        else -> null
    }

fun notEqualReturn(r: Req?): String? {
    if (r?.action != File.separator) return null
    return r.data // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
}

fun equalReversed(f: File?): Int =
    if (File.pathSeparator == f?.name) f.path.length else -1 // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed

fun identity(r: Req?): String? =
    if (r?.action === File.separator) r.data else null // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed

fun literal(r: Req?): String? = if (r?.action == "x") r.data else null
