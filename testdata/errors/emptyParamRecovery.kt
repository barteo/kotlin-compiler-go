// A parameter or a function type's parameter type left empty is kept, as
// an error type that takes any value, as FIR keeps it: its function's
// calls and lambdas are checked.
fun f(a: Int, , c: Char) {} // ERROR Expecting a parameter declaration
fun h(g: (, ) -> Unit) {} // ERROR Type expected

fun use() {
    f(1, 2, 'c')
    h { a, b -> } // ERROR but 2 were declared
}
