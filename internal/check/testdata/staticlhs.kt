// The warnings kotlinc 2.5.0 reports of callable references whose left
// side is an object, a class with a companion, an enum, a class with a
// nested class or a Java class whose static-like member they name,
// written with '?' or type arguments, as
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

enum class CE { X }
typealias TAtoCE = CE
class NC { companion object }
fun NC.Companion.ext() = 1
typealias TAtoNC = NC?
class Outer<A> { class Nested }
object Holder { class Inner }
typealias GHolder<K> = Holder
open class InnerBase { inner class In }
class WithCompanion { companion object : InnerBase() }
typealias TAtoWC = WithCompanion?
class OwnInner : InnerBase() { companion object : InnerBase() }

fun moreRefs() {
    CE?::values // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    TAtoCE?::entries // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    NC?::ext // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    TAtoNC::ext // UNUSED_EXPRESSION
    Outer<*>?::Nested // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    Outer<*>::Nested // UNUSED_EXPRESSION
    Holder?::Inner // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    GHolder<Any>?::Inner // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    WithCompanion::In // UNUSED_EXPRESSION
    WithCompanion?::In // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    TAtoWC::In // UNUSED_EXPRESSION
    TAtoWC?::In // INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING UNUSED_EXPRESSION
    OwnInner::In // UNUSED_EXPRESSION
}
