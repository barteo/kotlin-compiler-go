// The warnings kotlinc 2.5.0 reports with -Wextra of the unreachable
// code below, as TestWarningsUnreachable reads them: each line ends with
// a comment naming the warnings it reports, if any.
fun todo(): Nothing = throw Exception()
fun bar(a: Any? = null) {}
fun bar2(a: Int) {}
fun baz(a: Any?) {}
fun <T> gen(a: T) {}
fun u1_a() {
    return
    bar() // UNREACHABLE_CODE
    bar() // UNREACHABLE_CODE
    if (true) { // UNREACHABLE_CODE
        bar() // UNREACHABLE_CODE
    }
}
fun u1_b(x: Int) {
    val y = todo() // UNREACHABLE_CODE UNUSED_VARIABLE
    bar(); bar() // UNREACHABLE_CODE
}
fun u1_c(x: Int) {
    bar(todo()) // UNREACHABLE_CODE
    bar() // UNREACHABLE_CODE
}
fun u1_d(x: Int) {
    if (x > 1) return else throw Exception()
    bar() // UNREACHABLE_CODE
}
fun u1_e(x: Int): Int {
    while (true) { }
    bar() // UNREACHABLE_CODE
}
fun u1_f(x: Int) {
    for (i in 1..2) {
        continue
        bar() // UNREACHABLE_CODE
    }
}
fun u1_h(x: Int) {
    val l = l@{ return@l; bar() } // UNREACHABLE_CODE
    l()
}

fun u2_a1(x: Int) {
    run { return }
}
fun u2_a2(x: Int) {
    run {
        return
    }
}
fun u2_a3(x: Int) {
    if (todo()) bar() else bar() // UNREACHABLE_CODE
}
fun u2_a4(x: Int) {
    return todo() // UNREACHABLE_CODE
}
fun u2_a5(x: Int) {
    throw todo() // UNREACHABLE_CODE
}
fun u2_a6(x: Int?) {
    val y = x ?: return
    bar(y)
}
fun u2_a7(x: Int) {
    val s = "a${todo()}" // UNREACHABLE_CODE UNUSED_VARIABLE
}
fun u2_a8(x: Int) {
    todo().hashCode() // UNREACHABLE_CODE RETURN_VALUE_NOT_USED
}
fun u2_a9(x: Int) {
    bar( // UNREACHABLE_CODE
        todo()
    )
}
fun u2_a10(x: Int) {
    var z = 1 // VARIABLE_NEVER_READ
    z = todo() // UNREACHABLE_CODE ASSIGNED_VALUE_IS_NEVER_READ
}
fun u2_a11(x: Int) {
    if (x > 0) {
        return
    } else {
        todo()
    }
}
fun u2_a12(x: Int) {
    when (x) {
        1 -> return
        else -> throw Exception()
    }
    bar() // UNREACHABLE_CODE
}
fun u2_a13(x: Int) {
    try { return } finally { bar() }
    bar() // UNREACHABLE_CODE
}
fun u2_a14(x: Int) {
    try { todo() } catch (e: Exception) { return }
    bar() // UNREACHABLE_CODE
}
fun u2_a15(x: Int) {
    val q = listOf(1).map { todo() }
    bar(q)
}
fun u2_a16(x: Int) {
    return
    when (x) { // UNREACHABLE_CODE
        1 -> bar() // UNREACHABLE_CODE
        else -> bar() // UNREACHABLE_CODE
    }
    for (i in 1..2) { // UNREACHABLE_CODE
        bar()
    }
    while (x > 0) { // UNREACHABLE_CODE
        bar()
    }
    try { // UNREACHABLE_CODE
        bar()
    } finally {
        bar()
    }
    do { // UNREACHABLE_CODE
        bar()
    } while (x > 0)
    if (x > 0) // UNREACHABLE_CODE
        bar() // UNREACHABLE_CODE
    else
        bar() // UNREACHABLE_CODE
    val l = { // UNREACHABLE_CODE UNUSED_VARIABLE
        bar()
    }
    fun loc() { // UNREACHABLE_CODE
        bar()
    }
    bar(1 + // UNREACHABLE_CODE
        2)
}

fun u3_foo(x: String) {
    x as Nothing // CAST_NEVER_SUCCEEDS
}
fun u3_bar() {
    val y: Nothing = null!! // UNREACHABLE_CODE UNUSED_VARIABLE
}

fun u5_a1() { val y: Int = null!! } // UNUSED_VARIABLE
fun u5_a2() { val y = null!! } // UNREACHABLE_CODE UNUSED_VARIABLE
fun u5_a3() { bar2(null!!) } // UNREACHABLE_CODE
fun u5_a4(x: String) { bar2(x as Nothing) } // CAST_NEVER_SUCCEEDS
fun u5_a5(x: String) { val z: Int = x as Nothing } // CAST_NEVER_SUCCEEDS UNUSED_VARIABLE
fun u5_a6() { baz(null!!) } // UNREACHABLE_CODE
fun u5_a7() { gen(null!!) } // UNREACHABLE_CODE
fun u5_a8() { val y: Int = todo() } // UNREACHABLE_CODE UNUSED_VARIABLE
fun u5_a9(x: String?) { val y: Int = x!! as Nothing } // CAST_NEVER_SUCCEEDS UNUSED_VARIABLE
fun u5_a10() { val y: String = "a" + null!! } // UNREACHABLE_CODE UNUSED_VARIABLE
fun u5_a11() { var y = 1; y = null!! } // ASSIGNED_VALUE_IS_NEVER_READ VARIABLE_NEVER_READ
fun u5_a12() { listOf(1)[null!!] } // UNREACHABLE_CODE RETURN_VALUE_NOT_USED

fun u6_a1() {
    val y: Int = null!! // UNUSED_VARIABLE
    bar()
}
fun u6_a2(x: String) {
    x as Nothing // CAST_NEVER_SUCCEEDS
    bar()
}
fun u6_a3(x: String) {
    val y = x as Nothing // CAST_NEVER_SUCCEEDS UNUSED_VARIABLE
    bar()
}
fun u6_a4() {
    var y = 1 // VARIABLE_NEVER_READ
    y = null!! // ASSIGNED_VALUE_IS_NEVER_READ
    bar()
}
fun u6_a5(): Int {
    return null!!
    bar() // UNREACHABLE_CODE
}
fun u6_a6(x: String?) {
    val y: String = x ?: null!! // UNUSED_VARIABLE
    bar()
}
fun u6_a7() {
    val y: Int = if (true) null!! else null!! // UNREACHABLE_CODE UNUSED_VARIABLE
    bar() // UNREACHABLE_CODE
}
fun u6_a8() {
    null!!
    bar() // UNREACHABLE_CODE
}
fun dw1() {
    do {
    } while (todo())
    bar() // UNREACHABLE_CODE
}
fun dw2(b: Boolean) {
    do {
        if (b) break
    } while (todo())
    bar()
}
fun dw3(b: Boolean) {
    do {
        if (b) continue
    } while (todo())
    bar() // UNREACHABLE_CODE
}
fun dw4(): Int {
    do { } while (todo())
}
fun dw5(b: Boolean) {
    do {
        while (b) { break }
    } while (todo())
    bar() // UNREACHABLE_CODE
}
open class UFoo(i: Int)
fun u9_a() {
    todo()
    val k = { // UNREACHABLE_CODE
        val x: Int by lazy { 1 } // UNREACHABLE_CODE
        baz(x)
    }
    baz(k) // UNREACHABLE_CODE
}
fun u9_b() {
    todo()
    class L { // UNREACHABLE_CODE
        fun f() {
            val y: Int by lazy { 1 } // UNREACHABLE_CODE
            baz(y)
        }
        val z by lazy { 2 } // UNREACHABLE_CODE
    }
}
fun u9_c(n: Nothing) {
    n // UNUSED_EXPRESSION
    baz(1) // UNREACHABLE_CODE
}
fun u9_d(n: Nothing) {
    baz(n) // UNREACHABLE_CODE
    baz(2) // UNREACHABLE_CODE
}
class U9E : UFoo(todo()) { // UNREACHABLE_CODE
    val p = 1 // UNREACHABLE_CODE
    init { baz(3) } // UNREACHABLE_CODE
}
fun u9_f() {
    class C : UFoo(todo()) { // UNREACHABLE_CODE
        val q = 2 // UNREACHABLE_CODE
    }
    baz(4)
}
fun u9_g(): Int {
    (if (true) return 1 else return 0)::hashCode // UNREACHABLE_CODE
    return 0 // UNREACHABLE_CODE
}
fun u9_h() {
    val o = object : UFoo(todo()) {} // UNREACHABLE_CODE
    baz(o) // UNREACHABLE_CODE
}
fun u9_i() {
    operator fun Nothing.invoke(): Nothing = this
    todo()() // UNREACHABLE_CODE
    baz(5) // UNREACHABLE_CODE
}
fun u9_j() {
    todo()
    val w = object { // UNREACHABLE_CODE
        fun g() { val v by lazy { 3 }; baz(v) } // UNREACHABLE_CODE
    }
    baz(w) // UNREACHABLE_CODE
}
fun u9_k() {
    while (true) {
        (break)::hashCode // UNREACHABLE_CODE
        baz(6) // UNREACHABLE_CODE
    }
}
fun u9_m(a: Any?, b: Any?) {}
fun u9_l() {
    u9_m( // UNREACHABLE_CODE
        todo(),
        ""
    )
}
// A break in a finally block, or in a do-while's condition, leaves the
// loop.
fun breakInFinally(): String {
    while (true) {
        try {
            continue
        } finally {
            break
        }
    }
    return "OK"
}
fun breakInDoWhileCond(): String {
    var i = 0
    while (true) {
        do { ++i } while (break)
        if (i != 1) return "FAIL1"
    }
    return "OK" // UNREACHABLE_CODE
}
// A do-while's condition, after a body that always jumps, but not by a
// continue of the loop.
fun dwj1(c: Boolean) { do { if (c) continue; return } while (c) }
fun dwj2(c: Boolean) { do { break } while (c) } // UNREACHABLE_CODE
fun dwj3(c: Boolean) { do { throw Exception() } while (c) } // UNREACHABLE_CODE
fun dwj4(c: Boolean) { l@ do { for (i in 0..1) { if (c) continue@l }; return } while (c) }
fun dwj5(c: Boolean) { do { if (c) return else throw Exception() } while (c) } // UNREACHABLE_CODE
fun dwj6(c: Boolean) { do { while (true) {} } while (c) } // UNREACHABLE_CODE

// The right operand of true || y and false && y: only of the literal.
const val ULIT = true
fun ulit(x: Boolean) {
    val t = true
    baz(t || x)
    baz(ULIT || x)
    baz((true) || x) // UNREACHABLE_CODE
    baz(!false || x)
    baz(true || x) // UNREACHABLE_CODE
    baz(false && x) // UNREACHABLE_CODE
    baz(false || x)
    baz(true && x)
    baz(x || true || x)
    baz(true || x && (x || false && x)) // UNREACHABLE_CODE
    baz((true || x) && x) // UNREACHABLE_CODE
    if (true || x) bar(1) else bar(2) // UNREACHABLE_CODE
    while (true || x) { if (x) break } // UNREACHABLE_CODE
}
fun ulit2(): Boolean { return true || return false } // UNREACHABLE_CODE
fun ulit3(): Boolean {
    return true && return false // UNREACHABLE_CODE
}
fun ulit4(): String {
    while (true) {
        if (true && break) {
            return "fail" // UNREACHABLE_CODE
        }
    }
    return "OK"
}
fun ulit5(): String {
    while (true) {
        if (true || throw Exception()) { // UNREACHABLE_CODE
            return "OK"
        }
    }
    return "fail" // UNREACHABLE_CODE
}

// A while loop whose condition is false, at its start: only the literal.
fun uwf(x: Boolean) {
    while (false); // UNREACHABLE_CODE
    while (false) { bar(1) } // UNREACHABLE_CODE
    while (false) bar(2) // UNREACHABLE_CODE
    while (false) { // UNREACHABLE_CODE
        bar(3)
        bar(4)
    }
    while (false && x) { bar(5) } // UNREACHABLE_CODE
    do { bar(6) } while (false)
    while ((false)) {} // UNREACHABLE_CODE
    bar(8)
}
// An elvis whose left operand only gives null in kotlinc's graph, and
// whose right operand always jumps, never completes: kotlinc reports the
// code after it, and the safe calls of its left operand that can't run,
// but not the elvis itself.
fun ue_int(): Int = 1
fun ue_a(x: Throwable?): Int = x?.let { throw it } ?: todo()
fun ue_b(x: Throwable?): Int = x?.let { throw it } ?: ue_int()
fun ue_c(): Int = null ?: todo() // USELESS_ELVIS_LEFT_IS_NULL
fun ue_d(): Int { val n: Nothing? = null; return n ?: todo() } // UNREACHABLE_CODE
fun ue_e(c: Boolean): Int = (if (c) null else throw Exception()) ?: todo()
fun ue_f(x: String?): Int { x?.run { return 1 } ?: todo() }
fun ue_g(x: Throwable?): Int = x?.let { throw it } ?: return 0
fun ue_h(x: Throwable?): Int {
    x?.let { throw it } ?: todo()
    return 3 // UNREACHABLE_CODE
}
fun ue_i(x: Throwable?): Int = ue_use(x?.let { throw it } ?: todo()) // UNREACHABLE_CODE
fun ue_use(i: Int) = i
fun ue_j(x: String?): Int = x?.let { it.length } ?: todo()
fun ue_k(x: Throwable?): Int = x?.apply { throw this }?.hashCode() ?: todo() // UNREACHABLE_CODE
fun ue_l(x: Throwable?): Int = x?.also { throw it }?.hashCode() ?: ue_int() // UNREACHABLE_CODE
fun ue_m(x: Throwable?, y: Int?): Int = x?.let { throw it } ?: y ?: todo()
fun ue_n(x: Throwable?): Int { val r = x?.let { throw it }; return r ?: todo() } // UNREACHABLE_CODE
fun ue_o(x: Throwable?): Int = x?.let { y -> if (y.message == null) throw y else throw y } ?: todo()
fun ue_p(x: Throwable?, z: Int): Int = if (z > 0) ue_int() else x?.let { throw it } ?: todo()
fun ue_q(x: String?): Int = x?.let { if (it.isEmpty()) return@let 2 else throw Exception() } ?: todo()
fun ue_r(x: Throwable?) {
    x?.also { throw it }?.hashCode() // UNREACHABLE_CODE RETURN_VALUE_NOT_USED
    bar()
}

fun ue_loop(b: Boolean): Int {
    try {
        while (true) {
            if (b) break
        }
    } finally {
        println()
    }
    return 1
}

fun ue_loopForever(): Int {
    try {
        while (true) {
            println()
        }
    } finally {
        println()
    }
    return 1 // UNREACHABLE_CODE
}

// A break or continue that never runs, in the right operand of true || or
// false && or after a jump, doesn't end a loop.
fun loopDeadOr(): Int {
    while (true) { true || break } // UNREACHABLE_CODE
    bar() // UNREACHABLE_CODE
}
fun loopDeadAnd(): Int {
    while (true) { if (false && break) return 1 } // UNREACHABLE_CODE
    bar() // UNREACHABLE_CODE
}
fun loopDeadNested(): Int {
    while (true) { true || (false || break) } // RETURN_VALUE_NOT_USED UNREACHABLE_CODE
}
fun loopDeadDo(): Int {
    do { (true) || break } while (true) // UNREACHABLE_CODE
}
fun loopDeadLambda(): Int {
    while (true) { true || run { break } } // UNREACHABLE_CODE
}
fun loopDeadLabel(): Int {
    l@ while (true) {
        while (true) { true || break@l; break } // UNREACHABLE_CODE
    }
}
fun loopAfterReturn(): Int {
    while (true) {
        return 1
        break // UNREACHABLE_CODE
    }
    bar() // UNREACHABLE_CODE
}
fun loopLiveBreak(): Int {
    while (true) { true || break; break } // UNREACHABLE_CODE
    return 1
}
