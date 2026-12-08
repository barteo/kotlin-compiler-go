// A placeholder, _, in a type is reported, and the checks of what uses
// the type go on, as in K2: the type keeps its class or function type,
// with an error type for the placeholder.

class Foo<K>

fun <K, T> foo(x: (K) -> T) {}

fun noReturn(): _ {} // ERROR missing return statement

fun noReturnArg(): Foo<_> {} // ERROR missing return statement

class FinalSuper : Foo<_> // ERROR this type is final

fun lambdas() {
    foo<Int, (_) -> Unit> { { it } } // ERROR cannot infer type for value parameter 'it'
    foo<Int, Foo<(_) -> Int>> { { 1 } } // ERROR type mismatch
    val annotated: Foo<@_ Int>? = null // ERROR type arguments are inferred only in calls
    val fine: (Foo<Int>) -> Int = { x: Foo<_> -> 10 } // ERROR type arguments are inferred only in calls
}

fun lambdaShapes() {
    foo<Int, context(_) () -> Unit> { { "" } } // ERROR cannot infer type for lambda parameter
    foo<Int, (Int) -> _> { { it } } // ERROR unresolved reference: _
    val ctx: context(_) () -> Unit = { "" } // ERROR unresolved reference: _
    val result: (Int) -> _ = { it } // ERROR type arguments are inferred only in calls
}

fun superCall() {
    val o = object : Foo<_>() {} // ERROR this type is final
}
