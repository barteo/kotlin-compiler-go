@file:MustUseReturnValues
package r
fun f() = 1
fun n(): Nothing = throw Exception()
fun g(a: Int, l: List<Int>, b: Boolean, s: String?) {
    "${f()}" // RETURN_VALUE_NOT_USED
    "$a" // UNUSED_EXPRESSION
    a in l // RETURN_VALUE_NOT_USED
    a !in l // RETURN_VALUE_NOT_USED
    a === a // DEPRECATED_IDENTITY_EQUALS RETURN_VALUE_NOT_USED
    a !== a // DEPRECATED_IDENTITY_EQUALS RETURN_VALUE_NOT_USED
    -a // RETURN_VALUE_NOT_USED
    b && b // RETURN_VALUE_NOT_USED
    b && n()
    a..a // RETURN_VALUE_NOT_USED
    a until a // RETURN_VALUE_NOT_USED
    a shl 1 // RETURN_VALUE_NOT_USED
    s?.length // RETURN_VALUE_NOT_USED
    s!!.length // RETURN_VALUE_NOT_USED
    (f()) // RETURN_VALUE_NOT_USED
    f() as Int // RETURN_VALUE_NOT_USED USELESS_CAST
    f() as? Int // RETURN_VALUE_NOT_USED USELESS_CAST
    a.let { f() } // RETURN_VALUE_NOT_USED
    a.also { f() } // RETURN_VALUE_NOT_USED_COERCION
    if (b) f() // RETURN_VALUE_NOT_USED
    when { b -> f() } // RETURN_VALUE_NOT_USED
    (if (b) f() else 2) // RETURN_VALUE_NOT_USED UNUSED_EXPRESSION
    val r = run { f(); f() } // RETURN_VALUE_NOT_USED
    l.forEach { f(); f() } // RETURN_VALUE_NOT_USED RETURN_VALUE_NOT_USED_COERCION
    l.forEach { if (b) f() else 2 } // RETURN_VALUE_NOT_USED_COERCION UNUSED_EXPRESSION
    b || return
    f().also { }
}
fun h(): Int { return f() }
fun k(): Unit = f2()
fun f2() {}

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.
