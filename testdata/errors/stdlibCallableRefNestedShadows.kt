// On the left of :: a name is resolved as an expression, where a class's
// nested classes come before its type parameters: in class C<A> with an
// inner class A, A<K>::Deep is the inner class's, as with kotlinc 2.4 and
// 2.5, while the type A<K> is the type parameter with type arguments. So
// is a local class of a function with a type parameter of its name.
class C<A> {
    inner class A<K> {
        inner class Deep
        val ref = A<K>::Deep::class
        val noArgs = A::Deep // ERROR one type argument expected
        val member = A<K>::hashCode
        val lit = A<K>::class // ERROR only classes are allowed on the left hand side of a class literal
        val plain = A::class
        fun f(): A<K>? = null // ERROR type arguments are not allowed for type parameters
    }
}

class D<T> {
    fun g() = T::hashCode // ERROR left-hand side of callable reference cannot be a type parameter
}

fun <A> local() {
    class A
    val r = A::hashCode // the local class
}
