// kotlinc: -Xcontext-sensitive-resolution
// A name that context-sensitive resolution finds in the expected type's
// companion object uses the companion, whose deprecation is reported.
sealed class C {
    object X : C()

    @Deprecated("", level = DeprecationLevel.ERROR)
    companion object {
        val x: C = X
    }
}

fun use() {
    val b: C = x // ERROR 'C.Companion' is deprecated with level ERROR
}
