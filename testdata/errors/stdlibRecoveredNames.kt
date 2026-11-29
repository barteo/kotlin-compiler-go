// Of code with syntax errors, what kotlinc's tree keeps is checked, and
// its errors are named as kotlinc names them: the checker's errors on a
// line with a syntax error are reported before it, and on a line whose
// code recovery kept.

annotation class Ann

fun three(a: Int, b: Int, c: Int) {}

fun calls() {
    three(, 2) // ERROR no function 'three' takes 2 arguments
    three(1, , ) // ERROR Expecting an argument
}

fun () {} // ERROR function declaration must have a name

class C {
    fun () {} // ERROR function declaration must have a name
    @Ann @Unknown // ERROR unresolved reference: Unknown
}

fun expressions(y: Int) {
    val g = fun named() {} // ERROR anonymous functions with names are prohibited
    fun local() // ERROR a local function must have a body
    val h = fun () // ERROR an anonymous function must have a body
    y<Int> // ERROR explicit type arguments are not allowed on a property access
    1."a" // ERROR the expression cannot be a selector
}
