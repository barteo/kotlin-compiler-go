@file:MustUseReturnValues
fun f() = 1
fun g() = "s"
fun u() {}
class C { val p = 1 }
fun t(c: Boolean, s: String?, xs: List<Int>, cc: C) {
    run { f() } // RETURN_VALUE_NOT_USED
    run { 42 } // RETURN_VALUE_NOT_USED
    run { "abc" } // RETURN_VALUE_NOT_USED
    run { "a$c" } // RETURN_VALUE_NOT_USED
    run { c }
    run { u() }
    run { if (c) f() else g() } // RETURN_VALUE_NOT_USED
    run { run { f() } } // RETURN_VALUE_NOT_USED
    run { if (c) return@run f(); g() } // RETURN_VALUE_NOT_USED
    with(s) { f() } // RETURN_VALUE_NOT_USED
    s?.let { f() } // RETURN_VALUE_NOT_USED
    s.let { it }
    s?.let { it.length } // RETURN_VALUE_NOT_USED
    xs.let { it.size } // RETURN_VALUE_NOT_USED
    cc.let { it.p } // RETURN_VALUE_NOT_USED
    run(::f) // RETURN_VALUE_NOT_USED
    run(::u)
    val fn = { 1 }
    run(fn) // RETURN_VALUE_NOT_USED
    1.let { f(); 2 } // RETURN_VALUE_NOT_USED
    listOf(1).forEach { run { f() } } // RETURN_VALUE_NOT_USED_COERCION
    synchronized(cc) { f() } // RETURN_VALUE_NOT_USED
    run { f() + 1 } // RETURN_VALUE_NOT_USED
    run { throw Exception() }
}
fun h(): () -> Unit = { run { f() } } // RETURN_VALUE_NOT_USED_COERCION

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.
