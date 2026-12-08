@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

// A disjunction whose alternatives are conjunctions, (a && b) || c, and
// one whose conjunctions hold disjunctions in turn: as kotlinc, a value
// has the join of what each alternative makes it, an alternative's parts
// all holding.

interface A { fun foo() }
interface B : A { fun bar() }
interface C : A { fun baz() }

fun andOr(x: Any?, y: String?): Boolean {
    contract { returns(true) implies ((x is B && y != null) || x is C) }
    return x is B && y != null || x is C
}
fun orAnd(x: Any?, y: String?): Boolean {
    contract { returns(true) implies (x is C || (y != null && x is B)) }
    return x is C || y != null && x is B
}
fun both(x: Any?): Boolean {
    contract { returns(true) implies ((x is B && x is C) || x is B) }
    return x is B
}
fun nested(x: Any?, y: Any?): Boolean {
    contract { returns(true) implies ((x is B && (y is B || y is C)) || (x is C && y is B)) }
    return x is B && (y is B || y is C) || x is C && y is B
}
fun infix(x: Any?, y: String?): Boolean {
    contract { returns(true) implies (((x is B) and (y != null)) or (x is C)) }
    return x is B && y != null || x is C
}
fun req(b1: Boolean, b2: Boolean, b3: Boolean) {
    contract { returns() implies ((b1 && b2) || b3) }
    if (!(b1 && b2 || b3)) throw IllegalStateException()
}
fun sameY(x: Any?, y: String?): Boolean {
    contract { returns(true) implies ((x is B && y != null) || (x is C && y != null)) }
    return (x is B || x is C) && y != null
}

fun test1(x: Any?, y: String?) {
    if (andOr(x, y)) {
        x.foo()
        x.bar() // UNRESOLVED_REFERENCE
        y.length // UNSAFE_CALL
    }
    x.foo() // UNRESOLVED_REFERENCE
}
fun test2(x: Any?, y: String?) {
    if (orAnd(x, y)) {
        x.foo()
        x.baz() // UNRESOLVED_REFERENCE
        y.length // UNSAFE_CALL
    }
}
fun test3(x: Any?) {
    if (both(x)) {
        x.bar()
        x.baz() // UNRESOLVED_REFERENCE
    }
}
fun test4(x: Any?, y: Any?) {
    if (nested(x, y)) {
        x.foo()
        y.foo()
        y.bar() // UNRESOLVED_REFERENCE
    }
}
fun test5(x: Any?, y: String?) {
    if (infix(x, y)) {
        x.foo()
        y.length // UNSAFE_CALL
    }
}
fun test6(x: Any, y: Any?) {
    req(x is B, y != null, x is C)
    x.foo()
    x.bar() // UNRESOLVED_REFERENCE
}
fun test7(x: Any?, y: String?) {
    if (sameY(x, y)) {
        x.foo()
        y.length
    }
}
