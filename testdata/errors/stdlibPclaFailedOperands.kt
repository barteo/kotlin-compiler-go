// A call on a builder's receiver that no extension takes fails the
// builder's shared system for the synthetic calls after it: the operands
// of an equality with an if or a when, and the branches of an if or a
// when used as a value or ending the lambda, as in K2 (KT-87881).
class A

fun Number.f() {}
fun A.g() {}

fun f1(bar: String = "20") = buildList {
    add(30)
    this.f() // ERROR inferred type is MutableList<Int> but Number was expected
    bar == if (true) 10 else "20" // ERROR inferred type is String but Any? was expected
}

fun f2(bar: String = "20") = buildList {
    add(30)
    this.f() // ERROR inferred type is MutableList<Int> but Number was expected
    if (bar == if (true) 10 else "20") { // ERROR inferred type is String but Any? was expected
        bar.length > 0 // ERROR inferred type is Boolean but K was expected
    }
}

fun f3(bar: A) = buildList {
    add(bar)
    g() // ERROR inferred type is MutableList<A> but A was expected
    val x = when {
        bar == when { // ERROR inferred type is A but Any? was expected
            true -> bar // ERROR inferred type is A but K was expected
            else -> bar // ERROR inferred type is A but K was expected
        } -> 1 // ERROR inferred type is Int but K was expected
        else -> 2 // ERROR inferred type is Int but K was expected
    }
}

// Without the failed call, or before it, the same code is valid.
fun ok1(bar: String = "20") = buildList {
    add(30)
    if (bar == if (true) 10 else "20") {
        bar.length > 0
    }
}

fun ok2(bar: String = "20") = buildList {
    add(30)
    bar == if (true) 10 else "20"
    this.f() // ERROR inferred type is MutableList<Int> but Number was expected
}

fun ok3(bar: String): Boolean = bar == if (bar.isEmpty()) 10 else "20"

fun f4(b: Boolean, s: String?) = buildList {
    add(30)
    this.f() // ERROR inferred type is MutableList<Int> but Number was expected
    val x = b && s == null
    val y = s ?: "a"
    val z = try { 1 } catch (e: Exception) { 2 } // ERROR inferred type is Int but K was expected
}
