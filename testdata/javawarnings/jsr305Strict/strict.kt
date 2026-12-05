// kotlinc: -Xjsr305=strict
// Under -Xjsr305=strict, JSR-305's nicknames and defaults make types, as
// the annotations kotlinc always reads do: errors, not warnings.

fun results(j: J) {
    j.maybe().length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    j.maybe()?.length
    j.never().length
    j.never()?.length // WARNING UNNECESSARY_SAFE_CALL
    j.plain().length
    j.field.length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    val s: String = j.never()
}

fun arguments(j: J) {
    j.take(null, null) // ERROR inferred type is Nothing? but J was expected
    j.take(j, null)
    j.flexible(null)
}
