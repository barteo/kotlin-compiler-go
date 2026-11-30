// The intersection override of members of unrelated supertypes has the
// most specific type, as in K2: of two abstract vals, of functions, and
// of generic functions, whose type parameters are matched by position.
interface A {
    val x: CharSequence
    fun foo(): String?
    fun <T, F> bar(x: T, y: F): F?
}

interface B {
    var x: String
    fun foo(): String
    fun <X, Y> bar(x: X, y: Y): Y
}

interface C {
    val x: String
}

interface D1 : A, B
interface D3 : A, C

fun test(d1: D1, d3: D3) {
    val s1: String = d1.x
    val s2: String = d1.foo()
    val s3: String = d1.bar(1, "")
    val s4: String = d3.x
    val s5: String = d3.foo() // ERROR type mismatch
    d3.x = "" // ERROR val cannot be reassigned
}
