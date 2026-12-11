// kotlinc: -Xcontext-sensitive-resolution
// A name whose expected type is a builder's variable resolves against
// the type its constraints so far give it, as in K2.

enum class MyEnum {
    X, Y
}

class Controller<T> {
    fun yield(t: T): Boolean = true
}

fun <S> generate(g: suspend Controller<S>.() -> Unit): S = TODO()

fun foo(m: MyEnum) {
    generate {
        yield(m)
        yield(X)
    }
    generate {
        yield(X) // ERROR unresolved reference: X
        yield(m)
    }
}
