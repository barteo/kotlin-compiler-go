// An inner class without type parameters of its own on the left of :: in
// its outer class's code, or in a subclass's, takes the outer classes'
// type parameters as in scope (Kotlin 2.5,
// ProperSupportOfInnerClassesInCallableReferenceLHS); in a nested class,
// where they aren't, it needs them, and A.Inner needs A's anywhere.
abstract class Outer<X> {
    inner class Inner(val x: X) {
        fun foo() {}
    }

    val refFoo: Inner.() -> Unit = Inner::foo
    val kRefX = Inner::x

    class Nested {
        val kRefX = Inner::x // ERROR type arguments of the outer class of Outer.Inner are needed here
    }
}

object Sub : Outer<String>() {
    val kRefFoo = Inner::foo
    val kRefIncorrect = Outer.Inner::foo // ERROR one type argument expected for class Outer
}
