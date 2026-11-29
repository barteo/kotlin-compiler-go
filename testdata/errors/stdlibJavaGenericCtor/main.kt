// A Java constructor's own type parameters take no type arguments in a
// supertype's constructor call: A<CharSequence>(...) gives the class's
// E, and the call infers the constructor's T, out of its bound by the
// argument whose type puts it there. Elsewhere, the call is given too
// few type arguments, as in K2.
class B1(x: List<String>) : A<CharSequence>("", x)
class B2(x: List<Int>) : A<CharSequence>("", x) // ERROR argument type mismatch

fun f(x: List<String>) {
    A<CharSequence>("", x) // ERROR 2 type arguments expected
}
