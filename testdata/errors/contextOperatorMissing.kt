// An operator, invoke or call whose function lacks its context argument
// is NO_CONTEXT_ARGUMENT, as K2 reports, not an unresolved operator.

class Ctx
class Box(var n: Int)

context(c: Ctx)
operator fun Box.plusAssign(i: Int) { n += i }

context(c: Ctx)
operator fun Box.invoke(): Int = n

context(c: Ctx)
fun test() {}

fun use(b: Box) {
    b += 1 // ERROR no context argument for 'c: Ctx' found
    b() // ERROR no context argument for 'c: Ctx' found
    test(Ctx()) // ERROR no context argument for 'c: Ctx' found
}

context(c: Ctx)
fun ok(b: Box) {
    b += 1
    b()
    test()
}
