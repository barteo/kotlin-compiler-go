// The componentN() calls of entries _, which a destructuring declaration
// doesn't make, are resolved and checked all the same, as kotlinc does.
class A {
    operator fun component1() = 1
    operator fun component2() = ""
}

class B

fun f() {
    val (_, _) = A()
    val (_, _, _) = A() // ERROR requires operator function 'component3()'
    val (_: Int, _: String) = A()
    val (_: String, _) = A() // ERROR operator call 'component1()' returns 'Int', but 'String' is expected
    val (_) = B() // ERROR destructuring of type 'B' requires operator function 'component1()'
    for ((_, _, _) in listOf(A())) {} // ERROR requires operator function 'component3()'
    val g: (A) -> Int = { (_, _, _) -> 2 } // ERROR requires operator function 'component3()'
}
