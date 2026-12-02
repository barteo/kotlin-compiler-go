class Q { val nonLocal = 1 }
fun interface Foo { fun method() }
fun test(q: Q, a: Any) {
    (@MustUseReturnValues object {
        val number: Int = 42
    }).number // RETURN_VALUE_NOT_USED
    (@MustUseReturnValues object {
        fun compute(): Int = 24
    }).compute() // RETURN_VALUE_NOT_USED
    object : Foo { // RETURN_VALUE_NOT_USED
        override fun method() {}
    }
    object { // RETURN_VALUE_NOT_USED
        val x = 1
    }
    q.nonLocal::class // RETURN_VALUE_NOT_USED
    a::class // UNUSED_EXPRESSION
    String::class // UNUSED_EXPRESSION
}
interface I { fun foo(): String; val p: Int }
class X(val i: I): I by i
@MustUseReturnValues class C(val a: Int, val b: Int)
fun test2(x: X, c: C, m: MutableList<String>, s: MutableMap<String, String>) {
    x.foo() // full:RETURN_VALUE_NOT_USED
    x.p // full:RETURN_VALUE_NOT_USED
    c.a // RETURN_VALUE_NOT_USED
    m.isEmpty() // RETURN_VALUE_NOT_USED
    m.add("")
    s.get("") // RETURN_VALUE_NOT_USED
    s["a"] // RETURN_VALUE_NOT_USED
    s["a"] = ""
}

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.
