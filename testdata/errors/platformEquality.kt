// Since Kotlin 2.5 (ProhibitNotNullSmartCastsBasedOnFlexibleComponentsInEqualities)
// equality with a value of a platform type doesn't smart cast the other
// side to non-null, but a nullable value of its class to the platform
// type, and equality with a value that isn't null smart casts a platform
// value to non-null, as kotlinc 2.5.0 reports.

fun Thread.ext() = Unit

fun <T> id(t: T): T = t

fun notEqualReturn() {
    val t: Thread? = if (System.nanoTime() > 0) Thread.currentThread() else null
    if (Thread.currentThread() != t) return
    t.ext() // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
}

fun identity() {
    val t: Thread? = if (System.nanoTime() > 0) Thread.currentThread() else null
    if (Thread.currentThread() === t) {
        t.ext()
        var u = id(t)
        u = null
    }
}

fun anyEqualsPlatform(a: Any) {
    val x = Thread.currentThread()
    if (a == x) {
        var b = id(x)
        b = null // ERROR inferred type is Nothing? but Thread was expected
    }
}

fun Any.callOnNotNull() = Unit

fun <T> typeParameter(a: T) {
    val x = Thread.currentThread()
    if (a == x) {
        a.callOnNotNull() // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    }
}
