// The left side of a callable reference can be the type of an inner class
// of a generic class, in parentheses too. Where its classes' type arguments
// don't fit, kotlinc 2.5 reports the leftmost class whose own don't; 2.4
// took them, the innermost class's first, with a warning.
class W<T> {
    inner class A<K> {
        fun foo() {}
    }
}

class Outer<A> {
    inner class Middle<B> {
        inner class Inner<C>
    }
}

fun Outer<Int>.Middle<String>.Inner<Char>.foo() {}

fun test() {
    (W<String, Int>.A)::foo // ERROR one type argument expected for 'class W<T> : Any'
    (W<String, Int>).A::foo // ERROR one type argument expected for 'class W<T> : Any'
    (W.A<String, Int>)::foo // ERROR one type argument expected for 'class W<T> : Any'
    (W).A<String, Int>::foo // ERROR one type argument expected for 'class W<T> : Any'
    (W<String>).A<Int>::foo
    W<String>.A<Int>::foo

    Outer<Int>.Middle<String>.Inner<Char>::foo
    Outer<Int>.Middle.Inner<Char, String>::foo // ERROR one type argument expected for 'inner class Middle<B, Outer(A)> : Any'
    Outer.Middle.Inner<Char, String, Int>::foo // ERROR one type argument expected for 'class Outer<A> : Any'
    Outer<Char, String, Int>.Middle.Inner::foo // ERROR one type argument expected for 'class Outer<A> : Any'
    Outer.Middle<Int>.Inner<Char, String>::foo // ERROR one type argument expected for 'class Outer<A> : Any'
    Outer<Int>.Middle<Int>.Inner<Char>::foo // ERROR type mismatch
}
