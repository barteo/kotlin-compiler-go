// An annotation's @UnderMigration status is its level, under the default
// -Xjsr305 settings.

fun use(j: J) {
    j.strict().length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    j.take(null)
}
