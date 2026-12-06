// The warnings kotlinc 2.5.0 reports of callable references whose left
// side is an object, a class with a companion or a Java class whose
// static member they name, written with '?', as
// TestWarningsStaticLHS reads them: each line ends with a comment naming
// the warnings it reports, if any.
class C {
    companion object {
        fun bar() = "bar"
    }
    fun own() = 1
}

object O {
    fun baz() = "baz"
}

fun refs() = listOf(
    C?::bar, // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING
    O?::baz, // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING
    C::bar,
    O::baz,
)

typealias F = java.io.File
typealias NF = java.io.File?

fun javaRefs() {
    System?::lineSeparator // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    F?::separator // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    NF?::pathSeparator // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    NF::separator // UNUSED_EXPRESSION
    val k: NF? = null // REDUNDANT_NULLABLE
}
