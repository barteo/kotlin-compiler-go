// A function that overrides nothing of a Java superclass's method of its
// erasure doesn't hide it, as in K2: both are candidates, and the one
// more specific in the class's scope is called, take(V & Any) over
// take(V), or else the call is ambiguous, as for takeInv (kt41984).

class Inv<T>

open class B<V> : A<Any, V>() { // ERROR does not implement abstract members
    override fun take(value: V): String = "" // ERROR overrides nothing

    override fun takeInv(value: Inv<V>): String = "" // ERROR overrides nothing

    override fun other(value: Inv<Int>): String = "B" // ERROR overrides nothing
}

fun test(b: B<Int>, x: Int, inv: Inv<Int>) {
    b.take(x)
    b.take(null) // ERROR Nothing?
    b.takeInv(inv) // ERROR ambiguous
    b.other(Inv<Int>())
    b.other(Inv<String>())
}
