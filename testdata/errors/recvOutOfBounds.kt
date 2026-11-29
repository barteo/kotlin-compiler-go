// A receiver that gives an extension's type parameter a type out of its
// bound: K2 throws the candidate out for not taking the receiver,
// UNRESOLVED_REFERENCE_WRONG_RECEIVER, or NONE_APPLICABLE if extensions
// of the name are several. An argument's type out of the bound is
// CANNOT_INFER_PARAMETER_TYPE.
interface A
class Inv<T>
fun <T : A> T.c() {}
fun <T : A> Inv<T>.d() {}
fun <T : A> Inv<T>.e() {}
fun <T : A> String.e(t: T) {}
fun <T : A> f(t: T) {}

fun test(a: A, i: Inv<Int>) {
    a.c()
    1.c() // ERROR unresolved reference: c
    i.d() // ERROR unresolved reference: d
    i.e() // ERROR none of the 2 candidates for 'e'
    f(1) // ERROR cannot infer type for type parameter 'T'
}
