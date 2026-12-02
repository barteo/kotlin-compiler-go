@file:MustUseReturnValues
package p

class C(val x: Int) { var y = 1; operator fun get(i: Int) = i; operator fun set(i: Int, v: Int) {}; operator fun plus(o: C) = this; fun u() {} }
data class D(val a: Int)
enum class E { A, B }
fun f(): Int = 1
fun g(): String? = null
fun h(c: C, a: Int, b: Int, l: List<Int>, e: E) {
    f() // RETURN_VALUE_NOT_USED
    a == b // RETURN_VALUE_NOT_USED
    a < b // RETURN_VALUE_NOT_USED
    a + b // RETURN_VALUE_NOT_USED
    c + c // RETURN_VALUE_NOT_USED
    c[1] // RETURN_VALUE_NOT_USED
    c[1] = 2
    c.x // RETURN_VALUE_NOT_USED
    c.y // RETURN_VALUE_NOT_USED
    c.y = 3
    c.u()
    a is Int // USELESS_IS_CHECK
    a as Any
    g()?.length // RETURN_VALUE_NOT_USED
    g()!! // RETURN_VALUE_NOT_USED
    g() ?: f() // RETURN_VALUE_NOT_USED
    if (a > 0) f() else f() // RETURN_VALUE_NOT_USED
    when (a) { 1 -> f(); else -> 2 } // RETURN_VALUE_NOT_USED UNUSED_EXPRESSION
    try { f() } finally { f() } // RETURN_VALUE_NOT_USED
    l.forEach { f() } // RETURN_VALUE_NOT_USED_COERCION
    l.map { it } // RETURN_VALUE_NOT_USED
    run { f() } // RETURN_VALUE_NOT_USED
    C(1) // RETURN_VALUE_NOT_USED
    D(1) // RETURN_VALUE_NOT_USED
    D(1).copy() // RETURN_VALUE_NOT_USED
    D(1).component1() // RETURN_VALUE_NOT_USED
    E.A // RETURN_VALUE_NOT_USED
    E.valueOf("A") // RETURN_VALUE_NOT_USED
    E.entries // RETURN_VALUE_NOT_USED
    f().toString() // RETURN_VALUE_NOT_USED
    a.inc() // RETURN_VALUE_NOT_USED
    !(a > 0) // RETURN_VALUE_NOT_USED
    a > 0 || return
    listOf(1).let(::println)
    val r: () -> Unit = ::f // RETURN_VALUE_NOT_USED_COERCION
    a.let(::f2) // RETURN_VALUE_NOT_USED
    l.forEach(::f2) // RETURN_VALUE_NOT_USED_COERCION
}
fun f2(x: Int) = x

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.
