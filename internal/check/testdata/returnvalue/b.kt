package q
enum class E { A }
data class D(val a: Int)
class C { override fun toString() = "c" }
object O { val p = 1 }
fun g(f: () -> Int, s: suspend () -> Int, e: E, d: D, o: Any, c: C, j: java.util.ArrayList<Int>, opt: java.util.Optional<Int>) {
    f() // RETURN_VALUE_NOT_USED
    f.invoke() // RETURN_VALUE_NOT_USED
    E.valueOf("A") // full:RETURN_VALUE_NOT_USED
    E.values() // full:RETURN_VALUE_NOT_USED
    E.A // RETURN_VALUE_NOT_USED
    e.name // RETURN_VALUE_NOT_USED
    d.copy() // full:RETURN_VALUE_NOT_USED
    d.component1() // full:RETURN_VALUE_NOT_USED
    d.toString() // RETURN_VALUE_NOT_USED
    o.toString() // RETURN_VALUE_NOT_USED
    o.hashCode() // RETURN_VALUE_NOT_USED
    c.toString() // RETURN_VALUE_NOT_USED
    j.size // RETURN_VALUE_NOT_USED
    j.get(0) // RETURN_VALUE_NOT_USED
    j.stream() // RETURN_VALUE_NOT_USED
    opt.get() // RETURN_VALUE_NOT_USED
    StringBuilder().append("x")
    "x".plus("y") // RETURN_VALUE_NOT_USED
    1 + 2 // RETURN_VALUE_NOT_USED
    O.p // full:RETURN_VALUE_NOT_USED
    O // UNUSED_EXPRESSION
    val x = 1; x // UNUSED_EXPRESSION
    "abc"[0] // RETURN_VALUE_NOT_USED
    listOf(1)[0] // RETURN_VALUE_NOT_USED
    fun loc() = 1
    loc() // full:RETURN_VALUE_NOT_USED
    1.toString().let { it }
    var k = 0
    k++
    ++k
    k += 1
    arrayOf(1)[0] = 2
    mutableListOf(1)[0] = 2
    mutableListOf(1).add(2)
    mutableMapOf(1 to 2).put(1, 3)
}

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.
