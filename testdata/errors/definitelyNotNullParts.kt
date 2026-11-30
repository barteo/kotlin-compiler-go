// Each part of an intersection is checked on its own, as in K2.

fun <F> nullable(x: (F & Any)?) {} // ERROR definitely non-nullable type cannot be marked as nullable
fun <F> nested(x: (F & Any) & Any) {} // ERROR left part must be a type parameter with nullable bounds
fun <F> both(x: Double & String) {} // ERROR left part must be a type parameter with nullable bounds
fun <F> chain(x: F & Any & String) {} // ERROR right part must be non-nullable 'Any'

fun <F> fine(x: F & Any, y: (F & Any).() -> Unit): F & Any = x
fun <F> (F & Any).ext() {}
