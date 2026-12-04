@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

interface A { fun foo() }
interface B : A { fun bar() }
interface C : A { fun baz() }
class D : A { override fun foo() {} }

fun myRequireOr(b1: Boolean, b2: Boolean) {
    contract { returns() implies (b1 || b2) }
    if (!(b1 || b2)) throw IllegalStateException()
}
fun myRequireOrInfix(b1: Boolean, b2: Boolean) {
    contract { returns() implies (b1 or b2) }
    if (!(b1 || b2)) throw IllegalStateException()
}
fun isEither(x: Any?): Boolean {
    contract { returns(true) implies (x is B || x is C) }
    return x is B || x is C
}
fun either3(x: Any?, y: Any?): Boolean {
    contract { returns(true) implies (x is B || x is C || x is D) }
    return x is B || x is C || x is D
}
fun mixed(x: Any?, y: Any?): Boolean {
    contract { returns(true) implies (y != null && (x is B || x is C)) }
    return y != null && (x is B || x is C)
}
fun nullOr(x: String?, b: Boolean) {
    contract { returns() implies (x != null || b) }
    if (x == null && !b) throw IllegalStateException()
}

fun test1(x: Any) {
    myRequireOr(x is B, x is C)
    x.foo()
    x.bar() // UNRESOLVED_REFERENCE
    x.baz() // UNRESOLVED_REFERENCE
}
fun test2(x: Any) {
    myRequireOrInfix(x is B, x is C)
    x.foo()
}
fun test3(x: Any?) {
    if (isEither(x)) {
        x.foo()
        x.bar() // UNRESOLVED_REFERENCE
    }
    x.foo() // UNRESOLVED_REFERENCE
}
fun test4(x: Any?) {
    if (either3(x, null)) {
        x.foo()
    }
}
fun test5(x: Any?, y: String?) {
    if (mixed(x, y)) {
        x.foo()
        y.length
    }
}
fun test6(x: String?) {
    nullOr(x, x != null)
    x.length
}
fun test7(x: String?, b: Boolean) {
    nullOr(x, b)
    x.length // UNSAFE_CALL
}
fun test8(x: Any) {
    myRequireOr(x is B, x is String)
    x.foo() // UNRESOLVED_REFERENCE
}
