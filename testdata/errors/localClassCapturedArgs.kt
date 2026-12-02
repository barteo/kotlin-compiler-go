// A local class on a callable reference's left side takes the type
// parameters it captures as in scope, and wants arguments only for its
// own; K2 takes any more for those it captures. An inner class of a local class that captures a function's
// type parameter can't be checked for, as it is erased.

class C<U> {
    fun <T> foo() {
        class L

        val x = L::toString
        val z = L<Int, Long>::toString // ERROR no type arguments expected for 'class L<Outer(T), Outer(U)> : Any'

        x(L())
        z(L()) // ERROR type mismatch
    }
}

fun <E> bar(y: Any): Any {
    class Outer<F> {
        inner class Inner
    }
    if (y is Outer<*>.Inner) { // ERROR cannot check for instance of erased type
        return y
    }
    return y
}

fun noParams(y: Any): Any {
    class Outer<F> {
        inner class Inner
    }
    if (y is Outer<*>.Inner) {
        return y
    }
    return y
}
