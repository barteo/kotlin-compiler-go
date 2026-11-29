// An argument outside its type parameter's bound, as K2 reports it: no
// type is inferred from it, and with explicit type arguments the
// candidate is inapplicable.

fun <T : CharSequence> take(t: T) = t

fun use() {
    take(1) // ERROR cannot infer type for type parameter 'T'
    take(2) // ERROR argument type mismatch: actual type is Int, but CharSequence was expected
    take<Int>(3) // ERROR inapplicable candidate
}
