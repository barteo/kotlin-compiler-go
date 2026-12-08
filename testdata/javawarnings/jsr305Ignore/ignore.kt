// kotlinc: -Xjsr305=ignore
// Under -Xjsr305=ignore, JSR-305's nicknames and defaults are as if
// absent; its own @Nonnull and @CheckForNull still make types.

fun use(j: J) {
    j.maybe().length
    j.take(null, null)
    j.strict()?.length
}
