// The diagnostics kotlinc 2.5.0 reports of the code below, as
// TestResolutionCases reads them (error for an error). Type arguments of
// the package right before the first class are an error, those of an
// enclosing package a warning, as in generics/innerClasses/
// qualifiedTypesResolution.
package p.q.r

class C
class G<T>
class O { class N<T> { inner class I<U> } }

val a: p<Int>.q.r.C = C() // TYPE_ARGUMENTS_NOT_ALLOWED_WARNING
val b: p.q<Int>.r.G<String> = G() // TYPE_ARGUMENTS_NOT_ALLOWED_WARNING
val d: p.q.r<Int>.C = C() // error
fun e(): p.q.r<String>.O.N<Int>.I<Long> = null!! // error
