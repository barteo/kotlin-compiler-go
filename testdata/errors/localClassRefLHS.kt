// On a callable reference's left side, kotlinc 2.5 wants type arguments
// for a local class's own type parameters only; 2.4 wanted them for those
// it captures of the classes around it too.

class C<U, V> {
    fun <T> foo() {
        class L
        val a = L::toString
        val b = L<Int>::toString // ERROR no type arguments expected for 'class L<Outer(T), Outer(U), Outer(V)> : Any'
        val c = L<Int, Long>::toString // ERROR no type arguments expected for 'class L<Outer(T), Outer(U), Outer(V)> : Any'
    }
    fun bar() {
        class M
        val f = M<Int, Int>::toString // ERROR no type arguments expected for 'class M<Outer(U), Outer(V)> : Any'
    }
}

fun <T> top() {
    class N
    val g = N<Int>::toString // ERROR no type arguments expected for 'class N<Outer(T)> : Any'
    val h = N::toString
}
