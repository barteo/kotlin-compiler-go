// x op= v on a val of an error type: kotlinc resolves it to the standard
// library's plusAssign or minusAssign, which take any receiver, so only
// the operators without an opAssign extension are a reassignment.
class C {
    val p = unres1() // ERROR unresolved reference: unres1
}

fun f(c: C) {
    val x = unres2<Int>() // ERROR unresolved reference: unres2
    x += 0
    x -= 0
    x *= 2 // ERROR val cannot be reassigned
    c.p += 1
    c.p /= 1 // ERROR val cannot be reassigned
    x = 3 // ERROR val cannot be reassigned
    val w = 1
    w += 1 // ERROR val cannot be reassigned
}
