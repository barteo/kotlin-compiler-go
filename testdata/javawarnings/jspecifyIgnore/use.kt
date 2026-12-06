// kotlinc: -Xjspecify-annotations=ignore
// Under -Xjspecify-annotations=ignore, jSpecify's annotations are as if
// absent, and with them the defaults of JSR-305, as kotlinc's
// disabledDefaultAnnotations: only JSR-305's own @Nonnull still makes a
// type.

fun use(a: A, d: Defaults) {
    a.nullable().length
    a.nonNull()?.length
    a.marked().length
    a.take(null, null)
    d.take(null)
    d.strict("")
}

class Override : A() {
    override fun nullable(): String = ""
    override fun nonNull(): String? = null
}
