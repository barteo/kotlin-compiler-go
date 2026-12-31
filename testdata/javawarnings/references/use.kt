// Callable references to Java methods and fields whose nullability
// androidx's annotations only warn by: kotlinc reports the reference's
// own kotlin.reflect type, as the annotations make it, where the
// function type it is checked against returns a type null isn't of and
// the result may be null, or takes null for a parameter that can't be.
import kotlin.reflect.*

fun takeF(f: () -> String) {}
fun takeP(f: (String?) -> Unit) {}
fun takeK(s: String?) {}
fun <T> id(t: T): T = t
fun <R> myRun(f: () -> R): R = f()

class Sub : J() {
    fun g() {
        val f: () -> String = ::inst // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    }
}

fun results(j: J) {
    val a: () -> String = J::nullable // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeF(J::nullable) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val b: () -> String = j::inst // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val c: (J) -> String = J::inst // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val d: () -> String = J::field // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val e: () -> String = J::CONST // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val f: KFunction0<String> = J::nullable // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val g: KProperty0<String> = J::field // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val h: () -> String = J::gen // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val i: (Int) -> String = J::over // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val k: () -> List<String> = J::list // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val l: () -> Any = J::nullable // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val m: suspend () -> String = J::nullable // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

// The type K2 fixes a call's type parameter to: the reference's value of
// id's T is reported at the call, and so is the value of a call whose
// result a reference's result gives.
fun inferred() {
    val a: () -> String = id(J::nullable) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val b: java.util.function.Supplier<String> = java.util.function.Supplier(J::nullable) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val c: String = myRun(J::nullable) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val d: String = run(J::nullable) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val e: Lazy<String> = lazy(J::nullable) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

// Parameters that can't take null, of a function type that passes it.
fun params() {
    val a: (String?) -> Unit = J::take // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeP(J::take) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val b: (String?, String?) -> String? = J::two // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

// None: the types fit, or the reference's own type is the expected one.
fun none() {
    val a: () -> String = J::nonNull
    val b: (String) -> Unit = J::take
    val c: (String) -> Unit = J::takeN
    val d: (String?) -> Unit = ::takeK
    val e: () -> String? = J::nullable
    val f: () -> Unit = J::nullable
    val g = listOf(J::nullable)
    val h: (String) -> String = J::over
    J.sup(J::nullable)
    val i: () -> J = ::J
    val k: (J) -> String? = J::inst
    val l: Function0<String?> = J::nullable
    val m: () -> String = J.nonNull()::toString
}
