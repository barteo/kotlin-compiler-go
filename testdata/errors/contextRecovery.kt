// Context parameters where kotlinc's grammar takes them but its checkers
// don't: kc's parser rejects them, and the code is recovered from psi's
// tree and kept, as FIR keeps it, with the context parameters reported.

class Box(val first: Int, val second: Int) {
    operator fun component1() = first
    operator fun component2() = second
}

context(_: String) // ERROR context parameters on delegation operators are unsupported
operator fun Any.getValue(thiz: Any?, metadata: Any?): Int = 1

context(_: String) // ERROR delegated property cannot have context parameters
val Int.d by "" // ERROR context argument

context(String) class Unnamed // ERROR context parameters must be named

fun loops(boxes: Array<Box>) {
    for (context(a: String) i: Int in 1..10) { // ERROR context parameters are unsupported in this position
        val s: String = i // ERROR type mismatch
    }
    for (context(a: String) (x, y) in boxes) { // ERROR context parameters are unsupported in this position
        val s: String = x + y // ERROR type mismatch
    }
    when (context(s: String) val z = 1) { // ERROR context parameters are unsupported in this position
        else -> z.foo() // ERROR unresolved reference: foo
    }
    context(a: String) // ERROR context parameters are unsupported in this position
    val (p, q) = Box(1, 2)
    val s: String = p + q // ERROR type mismatch
    context(a: String) val v = 1 // ERROR context parameters are unsupported in this position
    v.bar() // ERROR unresolved reference: bar
}

fun local(context(a: String) f: Int = 1) {} // ERROR context parameters on value parameters are unsupported
