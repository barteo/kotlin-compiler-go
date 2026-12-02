// A return through an inline lambda of a function with an expression body
// and no return type: an error in kotlinc 2.5.0, a warning in 2.4.
fun f1(b: Boolean) = run {
    if (b) return 1 // error
    2
}
fun f2(b: Boolean): Int = run {
    if (b) return 1
    2
}
fun f3(xs: List<Int>) = xs.forEach {
    if (it == 0) return // error
}
fun f4(b: Boolean) = run {
    run {
        if (b) return 1 // error
    }
    2
}
fun f5(b: Boolean) = run {
    @Suppress("RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_WARNING")
    if (b) return 1 // error
    2
}
fun f6(b: Boolean) = run {
    val g = { -> 3 }
    if (b) return g() // error
    2
}
fun f7(b: Boolean) = run label@{
    if (b) return@label 1
    2
}
class C {
    fun m(b: Boolean) = run {
        if (b) return "x" // error
        "y"
    }
}
