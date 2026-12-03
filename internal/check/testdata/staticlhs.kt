// The warnings kotlinc 2.5.0 reports of callable references whose left
// side is an object, or a class with a companion, written with '?', as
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
