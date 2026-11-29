// More errors kc reports as kotlinc 2.4.21 does, each line as kotlinc
// reports it.
package names2

fun bar(first: Int, second: Double = 2.71, third: Boolean) {}
fun baz(f: () -> Unit, other: Boolean = true) {}

class Foo<T> {
    class Bar<X>
}

fun overloaded(x: Int) {}
fun overloaded(y: String) {}

fun <T> take(f: (T) -> Unit) {}

class Box<R>

fun <R> Box<R>.a() {}

fun calls() {
    bar(1, true) // ERROR type mismatch: inferred type is Boolean but Double was expected
    baz() {} // ERROR a lambda is passed, but Boolean was expected
    val k: Foo<String>.Bar<Int>? = null // ERROR type arguments are only allowed on an outer class
    val j: Foo<String>.Bar? = null // ERROR one type argument expected
    take(::overloaded) // ERROR overload resolution ambiguity for ::overloaded
    1.a() // ERROR cannot infer type for type parameter 'R'
}
