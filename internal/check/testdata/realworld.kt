// The warnings kotlinc 2.5.0 reports below, as TestWarningsRealWorld reads them: each
// line ends with a comment naming the warnings it reports, if any. Each case is
// reduced from a library that kotlinc compiles without these warnings, where kc
// reported them: kotlinx.coroutines, kotlinpoet and Ktor.
package realworld

open class Key<E>(val base: Any, val cast: (Any) -> E?)

abstract class Dispatcher {
    @Deprecated("Use another key")
    companion object Key : realworld.Key<Dispatcher>(1, { it as? Dispatcher })
}

// A @Suppress on a declaration without a body covers its superclass's
// constructor call, whose arguments go on to further lines.
abstract class ExecutorDispatcher : Dispatcher() {
    @Suppress("DEPRECATION")
    companion object Key : realworld.Key<ExecutorDispatcher>(
        Dispatcher,
        { it as? ExecutorDispatcher })
}

@Deprecated("Not used anymore")
interface OldType

// And a secondary constructor's parameters, on further lines.
class TypeInfo(val name: String) {
    @Suppress("DEPRECATION")
    constructor(
        name: String,
        old: OldType,
    ) : this(name)
}

// To kotlinc, java.lang.annotation.Annotation isn't kotlin.Annotation,
// nor java.lang.CharSequence kotlin.CharSequence: the casts aren't useless.
@Suppress("PLATFORM_CLASS_MAPPED_TO_KOTLIN")
fun javaAnnotation(a: Annotation) = a as java.lang.annotation.Annotation
@Suppress("PLATFORM_CLASS_MAPPED_TO_KOTLIN")
fun javaCharSequence(s: CharSequence) = s as java.lang.CharSequence
fun kotlinCharSequence(s: CharSequence) = s as CharSequence // USELESS_CAST

// A typealias's @Suppress names an error too.
@Suppress("ACTUAL_WITHOUT_EXPECT") // ERROR_SUPPRESSION
internal typealias Frame = java.lang.StackTraceElement
