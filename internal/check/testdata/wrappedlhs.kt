// WRAPPED_LHS_IN_ASSIGNMENT_WARNING: the left-hand side of an assignment
// in parentheses, with annotations or after a label.
@Target(AnnotationTarget.EXPRESSION)
@Retention(AnnotationRetention.SOURCE)
annotation class A
class P { var w: Int = 0 }
fun t(a: IntArray, p: P) {
    var x = 1
    (x) = 2 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (x) += 1 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (a[0]) = 1 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (a[0]) += 1 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (a[0])++ // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (x)++ // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    ++(x) // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (p.w) = 3 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    ((x)) = 5 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (@A x) = 3 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    @A
    x = 6
    x = (x)
    a[0] = x
    p.w = x
    x++
    l@ x = 4 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    m@ a[0] = 2 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    n@ x += 3 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    o@ x++
    println(x)
}
@Suppress("WRAPPED_LHS_IN_ASSIGNMENT_WARNING")
fun s() {
    var y = 1
    (y) = 2
    println(y)
}
// Not of a compound assignment that calls plusAssign, which assigns
// nothing, nor of red code.
class H { var ml = mutableListOf(1); val arr = intArrayOf(1) }
class Cell { operator fun get(i: Int) = 1 }
fun u(a: H?, h: H, c: Cell) {
    val l = mutableListOf(1)
    (l) += 2
    (h.ml) += 3
    (a?.arr[0]) = 1 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (h.arr[0]) += 1 // WRAPPED_LHS_IN_ASSIGNMENT_WARNING
    (c[0])++ // error
}
