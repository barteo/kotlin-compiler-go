// Type arguments without a call after a parenthesized expression, (x)<Int>,
// which kc's parser doesn't take and kotlinc's grammar does: FIR calls
// the value's invoke with them, which doesn't resolve. And a nullable
// type with type arguments before ::, Unit<Int>?::foo, which K2 reads as
// a type.
object O
fun g() = 1
fun <T> T.foo() {}

fun f(x: Int) {
    (Unit)<Int> // ERROR unresolved reference: Unit
    (O)<Int> // ERROR unresolved reference: O
    (x)<Int> // ERROR unresolved reference: x
    (g)<Int> // ERROR function invocation 'g()' expected
    (zzz)<Int> // ERROR unresolved reference: zzz
    ((Unit))<Int> // ERROR unresolved reference: Unit
    Unit<Int>?::foo // ERROR no type arguments expected for class Unit
    O<Int>?::foo // ERROR no type arguments expected for class O
}
