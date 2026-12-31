// The warnings of the tailrec functions below, as TestWarningsTailrec
// reads them: each line ends with a comment naming the warnings it
// reports, if any. They follow kotlinc 2.5.0's diagnostics tests
// tailRec*.kt, and are those it reports of the same code.
@file:Suppress("UNUSED_EXPRESSION", "UNUSED_VARIABLE", "UNREACHABLE_CODE")
tailrec fun foo1() { // NO_TAIL_CALLS_FOUND
    foo1() // NON_TAIL_RECURSIVE_CALL
    1
}
tailrec fun foo4() {
    if (true) foo4()
    else foo1()
}
tailrec fun foo5() {
    return foo5()
    foo4()
}
tailrec fun foo6(b: Boolean) { // NO_TAIL_CALLS_FOUND
    while (b) {
        foo6(!b) // NON_TAIL_RECURSIVE_CALL
    }
}
tailrec fun foo7() {
    while (true) {
        foo7()
        return
    }
}
tailrec fun foo8() {
    while (true) {
        foo8() // NON_TAIL_RECURSIVE_CALL
        throw Exception()
    }
    foo8()
}
tailrec fun foo11(): String { // NO_TAIL_CALLS_FOUND
    return "hello ${foo11()}" // NON_TAIL_RECURSIVE_CALL
}
tailrec fun nested() { // NO_TAIL_CALLS_FOUND
    run {
        nested() // NON_TAIL_RECURSIVE_CALL
    }
    fun bar() {
        nested() // NON_TAIL_RECURSIVE_CALL
    }
    bar()
}
tailrec fun inRun() {
    run {
        return inRun()
    }
}
tailrec fun inTry() { // NO_TAIL_CALLS_FOUND
    try {
        inTry() // TAIL_RECURSION_IN_TRY_IS_NOT_SUPPORTED
    } catch (e: Exception) {
        inTry() // TAIL_RECURSION_IN_TRY_IS_NOT_SUPPORTED
    } finally {
        inTry() // TAIL_RECURSION_IN_TRY_IS_NOT_SUPPORTED
    }
}
tailrec fun foo5(param: Int) {
    if (true) {
        return foo5(param)
    } else {
        try { } finally { }
    }
}
tailrec fun foo4(counter: Int): Int? {
    if (counter < 0) return null
    if (counter == 0) return 777
    return foo4(-1) ?: foo4(counter - 1) // NON_TAIL_RECURSIVE_CALL
}
tailrec fun Int.ext(): Int { // NO_TAIL_CALLS_FOUND
    return boo()?.ext() ?: 1 // NON_TAIL_RECURSIVE_CALL
}
fun Int.boo(): Int? = this + 1
class A(val a: A) {
    tailrec fun other() { // NO_TAIL_CALLS_FOUND
        a.other() // NON_TAIL_RECURSIVE_CALL
    }
    tailrec fun self() {
        this.self()
    }
    tailrec fun implicit() {
        implicit()
    }
    tailrec fun with() { // NO_TAIL_CALLS_FOUND
        with(a) {
            with() // NON_TAIL_RECURSIVE_CALL
            return
        }
    }
}
object O {
    tailrec fun obj(n: Int): Int = if (n == 0) 0 else O.obj(n - 1)
}
// The code after a loop that never ends counts, unlike that after
// another jump.
tailrec fun afterLoop() { // NO_TAIL_CALLS_FOUND
    while (true) { }
    afterLoop() // NON_TAIL_RECURSIVE_CALL
    println()
}
tailrec fun afterDoWhile(x: Boolean) {
    do { throw Exception() } while (x)
    afterDoWhile(x)
}
tailrec fun afterIf(x: Boolean) { // NO_TAIL_CALLS_FOUND
    if (x) throw Exception() else return
    afterIf(x)
}
open class DefaultArgumentBase {
    open fun recurse(value: Int = 0) {}
}
class DefaultArgumentOverride : DefaultArgumentBase() {
    tailrec override fun recurse(value: Int) { // NO_TAIL_CALLS_FOUND
        try {
            recurse() // NON_TAIL_RECURSIVE_CALL
        } finally {
        }
    }
}

// Calls of a member on another instance, through a lambda's receiver
// too, aren't tail calls; an extension's on any receiver are.
class RecvA {
    tailrec fun f(o: RecvA, n: Int): Int = if (n == 0) 0 else o.f(o, n - 1) // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    tailrec fun h(n: Int): Int = if (n == 0) 0 else this.h(n - 1)
    tailrec fun m(n: Int): Int { // NO_TAIL_CALLS_FOUND
        if (n == 0) return 0
        return RecvA().m(n - 1) // NON_TAIL_RECURSIVE_CALL
    }
    tailrec fun p(o: RecvA?, n: Int): Int = if (n == 0) 0 else o!!.p(o, n - 1) // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    tailrec fun q(o: RecvA?, n: Int): Int = if (n == 0) 0 else o?.q(o, n - 1) ?: 0 // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    tailrec fun r(n: Int): Int = if (n == 0) 0 else with(RecvA()) { r(n - 1) } // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    tailrec fun s(n: Int): Int = if (n == 0) 0 else RecvA().run { this.s(n - 1) } // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    tailrec fun v(n: Int, a: RecvA = this): Int = if (n == 0) 0 else a.v(n - 1) // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    inner class I {
        tailrec fun k(n: Int): Int = if (n == 0) 0 else this@RecvA.I().k(n - 1) // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
    }
}
object RecvO {
    tailrec fun f(n: Int): Int = if (n == 0) 0 else RecvO.f(n - 1)
}
class RecvC {
    companion object {
        tailrec fun f(n: Int): Int = if (n == 0) 0 else RecvC.f(n - 1)
    }
}
tailrec fun Int.recvE(n: Int): Int = if (n == 0) 0 else (this + 1).recvE(n - 1)
tailrec fun String.recvF(n: Int): Int = if (n == 0) 0 else with("x") { recvF(n - 1) } // NO_TAIL_CALLS_FOUND NON_TAIL_RECURSIVE_CALL
tailrec fun <T> T.recvG(n: Int): Int = if (n == 0) 0 else listOf(this).recvG(n - 1)
