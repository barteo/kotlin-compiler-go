// Vert.x's @Nullable makes types since Kotlin 2.5: errors, not warnings.
fun use(v: V) {
    v.maybe().length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    v.maybe()?.length
    v.plain().length
    v.take(null)
}
