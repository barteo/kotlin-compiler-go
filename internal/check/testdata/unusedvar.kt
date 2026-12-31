// The warnings kotlinc 2.5.0 reports with -Wextra of the local variables
// below, as TestWarningsUnusedVar reads them: each line ends with a
// comment naming the warnings it reports, if any.
import kotlin.reflect.KProperty
fun use(x: Any?) {}
fun <T> run2(f: () -> T): T = f()
object Dg { operator fun getValue(t: Any?, p: KProperty<*>) = 1; operator fun setValue(t: Any?, p: KProperty<*>, v: Int) {} }
fun a1(c: Boolean, p: Pair<Int, Int>) {
    val a = 1 // UNUSED_VARIABLE
    val b: Int // UNUSED_VARIABLE
    var d = 2 // VARIABLE_NEVER_READ
    d = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    val (e, f) = p // UNUSED_VARIABLE
    use(e)
    val (_, g) = p // UNUSED_VARIABLE
    lateinit var h: String // CAN_BE_VAL_LATEINIT UNUSED_VARIABLE
    val i by Dg // UNUSED_VARIABLE
    var j by Dg
    j = 2
    when (val k = 3) { else -> use(1) } // UNUSED_VARIABLE
    try { use(1) } catch (ex: Exception) { }
    for (l in 0..1) { }
    val m = 1
    run2 { m }
    val n = 1
    fun lf() = n
    lf()
}
fun a2(c: Boolean) {
    var a = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    a = 2
    use(a)
    var b = 1
    use(b)
    b = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    var d = 1
    if (c) d = 2
    use(d)
    var e = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    if (c) { e = 2 } else { e = 3 }
    use(e)
    var f = 1
    f = f + 1
    use(f)
    var g = 1
    g++ // ASSIGNED_VALUE_IS_NEVER_READ
    var h = 1
    use(h++) // ASSIGNED_VALUE_IS_NEVER_READ
    var i = 1
    use(++i)
    var j = 1
    j += 1 // ASSIGNED_VALUE_IS_NEVER_READ
    var k = 1
    if (c) { k = 2; return } // ASSIGNED_VALUE_IS_NEVER_READ
    use(k)
}
fun a3(c: Boolean) {
    var a = 1
    use(a)
    while (c) { a = 2; a = 3; use(a) } // ASSIGNED_VALUE_IS_NEVER_READ
    var b = 1
    try { b = 2; use(1); b = 3 } catch (ex: Exception) { use(b) }
    var d = 1
    run2 { d = 2 }
    use(d)
    var e = 1
    run2 { use(e) }
    e = 2
    var f = 1
    while (c) { f = 2; if (c) break; f = 3 }
    use(f)
    var h = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    h = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    if (c) return
    h = 3
    use(h)
    var i = 1
    use(i)
    i = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    if (c) { i = 3 } // ASSIGNED_VALUE_IS_NEVER_READ
}
class Cl {
    init { val a = 1 } // UNUSED_VARIABLE
    val p: Int get() { val q = 1; return 2 } // UNUSED_VARIABLE
    fun m() { var r = 1; r = 2; use(r) // VARIABLE_INITIALIZER_IS_REDUNDANT
        val s = object { // UNUSED_VARIABLE
            fun t() { val u = 1 } // UNUSED_VARIABLE
        }
    }
}
fun a4(c: Boolean) {
    var a = 1
    use(a)
    a = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    var b = 1
    use(b)
    b = 2
    use(b)
    when { c -> b = 3 } // ASSIGNED_VALUE_IS_NEVER_READ
    var d: Int // CAN_BE_VAL_DELAYED_INITIALIZATION VARIABLE_NEVER_READ
    d = 1 // ASSIGNED_VALUE_IS_NEVER_READ
    var e: Int // CAN_BE_VAL_DELAYED_INITIALIZATION
    e = 1
    use(e)
    var f = 1
    use(f)
    f = 2; f = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    use(f)
}
// Captured variables: kotlinc judges their writes before the first
// lambda, local function or local class that uses them.
fun later3(block: () -> Unit) {}
inline fun inl3(block: () -> Unit) { block() }
interface I3 { fun f() }

fun cap1(c: Boolean) {
    var x = 1
    use(x)
    while (c) {
        x = 2
        x = 3
        later3 { use(x) }
    }
}
fun cap2(c: Boolean) {
    var x = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    x = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    if (c) {
        x = 3
        later3 { use(x) }
    } else {
        x = 4
    }
    use(x)
}
fun cap3(c: Boolean) {
    var x = 1
    if (c) {
        x = 2 // ASSIGNED_VALUE_IS_NEVER_READ
        x = 3
    }
    val o = object : I3 { override fun f() { use(x) } }
    o.f()
}
fun cap4() {
    var x = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    x = 2
    class L { fun g() = x }
    L().g()
}
fun cap5() {
    var x = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    x = 2
    inl3 { use(x) }
    x = 3
    use(x)
}
fun cap6() {
    var x = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    later3 { x = 4 }
    x = 2
    use(x)
}
fun cap7(c: Boolean) {
    var x = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    when {
        c -> { x = 2; x = 3 } // ASSIGNED_VALUE_IS_NEVER_READ
        else -> x = 4
    }
    later3 { use(x) }
}
fun cap8() {
    var x = 1
    x++ // ASSIGNED_VALUE_IS_NEVER_READ
    x = 5
    later3 { use(x) }
}
fun cap9() {
    var x = 1
    try {
        x = 2
        x = 3
    } finally {
        later3 { use(x) }
    }
}
fun cap10() {
    var x = 1
    val f = fun() { use(x) }
    x = 2
    f()
}
fun cap12() {
    var x = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    x = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    fun g() { x = 9 }
    x = 3
    g()
    use(x)
}
fun cap13() {
    var x = 1
    x += 2 // ASSIGNED_VALUE_IS_NEVER_READ
    x = 3
    later3 { use(x) }
}
fun cap14() {
    val x = 1
    later3 {
        var y = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
        y = 2
        use(y)
        use(x)
    }
}
fun try1() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    try {
        foo = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    } catch (_: Throwable) {
        foo = 5 // ASSIGNED_VALUE_IS_NEVER_READ
    } finally {
        foo = 6
    }
    use(foo)
}
fun try2() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    try {
        foo = 3
    } catch (_: Throwable) {
        foo = 5
    }
    use(foo)
}
fun try3() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    try {
        foo = 3 // ASSIGNED_VALUE_IS_NEVER_READ
        foo = 4
    } catch (t: Throwable) {
        foo = 5 // ASSIGNED_VALUE_IS_NEVER_READ
        throw t
    }
    use(foo)
}
fun try4() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    try {
        foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
        use(0)
        foo = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    } catch (_: Throwable) {
        foo = 4
        use(foo)
    } finally {
        foo = 5 // ASSIGNED_VALUE_IS_NEVER_READ
        foo = 6 // ASSIGNED_VALUE_IS_NEVER_READ
    }
}
fun try5() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    foo = 2
    try {
        foo = 3
        use(1)
        foo = 4
    } catch (_: Throwable) {
        use(foo)
    }
    use(foo)
}
fun try6() {
    var foo = 1
    try {
        foo = 2
        return
    } finally {
        use(foo)
    }
}
fun try7() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    foo = 2
    try {
        try {
            use(1)
            foo = 3
        } finally {
            use(2)
        }
    } catch (_: Throwable) {
        use(foo)
    }
    use(foo)
}
fun try9() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    try {
        foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    } finally {
        foo = 3 // ASSIGNED_VALUE_IS_NEVER_READ
        foo = 4
    }
    use(foo)
}
fun try10(b: Boolean) {
    var foo = 1
    try {
        if (b) throw Exception()
        foo = 2
    } catch (_: Exception) {
    }
    use(foo)
}
// CAN_BE_VAL: a var initialized and never assigned again; x += v that
// calls plusAssign doesn't assign it.
class PlusAcc { operator fun plusAssign(i: Int) {} }
fun canBeVal(): Int {
    var a = 1 // CAN_BE_VAL
    var b = 2
    b++
    var c = 3
    val l = { c = 4 }
    l()
    var d = PlusAcc() // CAN_BE_VAL
    d += 1
    var e = 5
    e += 1
    return a + b + c + e + d.hashCode()
}
fun loops1(n: Int) {
    var a = 1 // CAN_BE_VAL
    var b = 2 // VARIABLE_INITIALIZER_IS_REDUNDANT
    var c = 3
    for (i in 0..n) {
        if (a == 2) {
            b = c // ASSIGNED_VALUE_IS_NEVER_READ
            c = a
        } else {
            b = a
            c = b
        }
    }
    use(c)
}
fun loops2(n: Int) {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    while (n > 0) {
        x = 1
        use(x)
        x = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    }
    var y = 0
    while (y < n) { y = 5 }
    var z = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    do { z = 1 } while (z < 3)
    var w = 0
    for (i in 0..n) { w = i }
    use(w)
    var v = 0
    for (i in 0..n) { use(v); v = i }
}
fun wonly1() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    try {
        foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
        later3 { foo = 4 }
        foo = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    } catch (_: Throwable) {
        foo = 4
        use(foo)
    } finally {
        foo = 5 // ASSIGNED_VALUE_IS_NEVER_READ
        foo = 6 // ASSIGNED_VALUE_IS_NEVER_READ
    }
}
fun wonly2() {
    later3 {
        var foo = 1
        use(foo)
        later3 {
            foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
        }
    }
}
fun wonly3(c: Boolean) {
    var foo = 1
    use(foo)
    while (c) {
        use(foo)
        later3 { foo = 2 }
    }
    var bar = 1
    later3 { bar = 2 }
    use(bar)
}
// A when's conditions read its subject variable; a do-while's condition
// sees its body's variables.
fun subj1(x: Int) { when (val a = x) { 1 -> use(1); else -> use(2) } }
fun subj2(x: Any) = when (val c = x) { is String -> 1; else -> 2 }
fun subj3(x: Int) { when (val e = x) { in 1..2 -> use(1) } }
fun dw1() { do { var y = 1 } while (y < 10) } // CAN_BE_VAL
fun dw2() { do { val z = 1; use(2) } while (z < 10) }
fun dw3() { do { val q = 1; use(2) } while (true) } // UNUSED_VARIABLE
fun dw4(c: Boolean) { do { var r = 1; r = 2 } while (c && r < 3) } // VARIABLE_INITIALIZER_IS_REDUNDANT
fun postCond(): Int {
    var i = 0
    do continue while (i++ < 3)
    var j = 1
    while (3 > j++) { use(1) }
    var k = 0
    if (k++ < 3) use(1) // ASSIGNED_VALUE_IS_NEVER_READ
    return 0
}
fun loopVars(m: Map<Int, Int>) {
    for (i: Int? in 1 downTo 0) {}
    for (j: Any in listOf(1)) {}
    for ((a, b) in m) {} // UNUSED_VARIABLE
}
inline fun <T> cbvRun(f: () -> T): T = f()
// Variables assigned later: CAN_BE_VAL_DELAYED_INITIALIZATION and
// CAN_BE_VAL_LATEINIT where every path assigns them at most once.
fun cbv1(b: Boolean) { var a: Int; if (b) a = 1 else a = 2; use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv2(b: Boolean) { var a: Int; a = 1; use(a); a = 2; use(a) }
fun cbv3(b: Boolean) { var a: Int; if (b) { a = 1; use(a); return }; a = 2; use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv4(b: Boolean) { var a: Int; while (b) { a = 1; use(a) } }
fun cbv5(b: Boolean) { var a: Int; run { a = 1 }; use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv6(b: Boolean) { var a: Int; cbvRun { a = 1 } } // ASSIGNED_VALUE_IS_NEVER_READ VARIABLE_NEVER_READ
fun cbv7(b: Boolean) { var a: Int; try { a = 1 } catch (e: Exception) { a = 2 }; use(a) }
fun cbv8(b: Boolean) { var a: Int; try { a = 1; use(a) } finally { use(2) } } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv9(b: Boolean) { var a: Int; when { b -> a = 1; else -> a = 2 }; use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv10(b: Boolean) { lateinit var s: String; if (b) s = ""; if (b) use(s) } // CAN_BE_VAL_LATEINIT
fun cbv11(b: Boolean) { lateinit var s: String; s = ""; use(s); s = "x"; use(s) }
fun cbv12(b: Boolean) { var a: Int; a = if (b) 1 else 2; use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv13(b: Boolean) { var a: Int; for (i in 0..1) { if (b) { a = 1; use(a); break } } } // CAN_BE_VAL_DELAYED_INITIALIZATION
// A do-while (false) runs once.
fun cbv14(b: Boolean) { var a: Int; do { a = 1 } while (false); use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv14b(b: Boolean) { var a: Int; do { if (b) { a = 1; continue }; a = 2 } while (false); use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv14c(b: Boolean) { var a: Int; do { a = 1; if (b) break; a = 2 } while (false); use(a) }
fun cbv14d(b: Boolean) { var a: Int; do { a = 1 } while (b); use(a) }
fun cbv15(b: Boolean) { var a: Int; val f = { a = 1 }; f() } // ASSIGNED_VALUE_IS_NEVER_READ VARIABLE_NEVER_READ
fun cbv16(b: Boolean) { var a: Int; fun g() { a = 1 }; g() } // ASSIGNED_VALUE_IS_NEVER_READ VARIABLE_NEVER_READ
fun cbv17(b: Boolean) { var a: Int; if (b) a = 1; use(1) } // ASSIGNED_VALUE_IS_NEVER_READ CAN_BE_VAL_DELAYED_INITIALIZATION VARIABLE_NEVER_READ
fun cbv18(b: Boolean) { var a: Int; use(1) } // CAN_BE_VAL_DELAYED_INITIALIZATION UNUSED_VARIABLE
fun cbv19(b: Boolean) { var a: Int; if (b) { a = 1 } else { throw Exception() }; use(a) } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv20(b: Boolean) { var a: Int; a = 1; a++; use(a) }
fun cbv21(b: Boolean) { var a: Int; try { a = 1; use(a) } catch (e: Exception) { a = 2; use(a) } }
fun cbv22(b: Boolean): Int { var a: Int; if (b) return 0; a = 1; return a } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv23(b: Boolean) { var a: Int; while (true) { a = 1; use(a); break } } // CAN_BE_VAL_DELAYED_INITIALIZATION
fun cbv24(b: Boolean) { var (x, y) = 1 to 2; use(x); use(y) } // CAN_BE_VAL

fun cbv25(d: Double): Long {
    var x: Long // VARIABLE_NEVER_READ
    { if (d > 0) x = 0 else x = 1 } // UNUSED_LAMBDA_EXPRESSION ASSIGNED_VALUE_IS_NEVER_READ
    return 0
}

fun cbv26(): Any {
    var x: Int // VARIABLE_NEVER_READ
    return object { fun f() { x = 1 } } // ASSIGNED_VALUE_IS_NEVER_READ
}

inline fun invokeInline(block: () -> Unit) { block() }
inline fun twiceLater(crossinline block: () -> Unit) { val r = Runnable { block() }; r.run(); r.run() }
fun inl1() {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    foo = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    invokeInline {
        foo = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    }
    foo = 4
    use(foo)
}
fun inl2(b: Boolean) {
    var foo = 1 // VARIABLE_INITIALIZER_IS_REDUNDANT
    invokeInline { if (b) foo = 3 } // ASSIGNED_VALUE_IS_NEVER_READ
    foo = 5
    use(foo)
}
fun inl4() {
    var foo = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    twiceLater { foo = 3 }
    foo = 1
    use(foo)
}
fun inl5() {
    var foo = 0
    invokeInline { foo = 3 }
    use(foo)
}
fun finallyAfterThrow() {
    var n: Int
    try {
        n = 1 // ASSIGNED_VALUE_IS_NEVER_READ
        throw Exception()
    } finally {
        n = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    }
    n.hashCode() // RETURN_VALUE_NOT_USED UNREACHABLE_CODE
}
fun finallyAfterCatchReturns() {
    var n: Int // CAN_BE_VAL_DELAYED_INITIALIZATION VARIABLE_NEVER_READ
    try {
        return
    } catch (e: Exception) {
        throw e
    } finally {
        n = 3 // ASSIGNED_VALUE_IS_NEVER_READ
    }
}
fun finallyReadByOuterCatch(): Int {
    var n = 0
    try {
        try {
            throw Exception()
        } finally {
            n = 2
        }
    } catch (e: Exception) {
        return n
    }
}
fun breakThroughFinally(flag: Boolean): Int {
    var n = 0
    while (flag) {
        try {
            n = 1 // ASSIGNED_VALUE_IS_NEVER_READ
            break
        } finally {
            n = 2
        }
    }
    return n
}
fun continueThroughFinally(flag: Boolean): Int {
    var n = 0
    while (flag) {
        try {
            n = 1 // ASSIGNED_VALUE_IS_NEVER_READ
            continue
        } finally {
            n = 2
        }
    }
    return n
}
fun breakFinallyReads(flag: Boolean): Int {
    var n = 0
    while (flag) {
        try {
            n = 1
            break
        } finally {
            use(n)
            n = 2
        }
    }
    return n
}
fun labeledBreakThroughFinally(flag: Boolean): Int {
    var n = 0
    outer@ while (flag) {
        try {
            while (flag) {
                try {
                    n = 1 // ASSIGNED_VALUE_IS_NEVER_READ
                    break@outer
                } finally {
                    use(0)
                }
            }
        } finally {
            n = 3
        }
    }
    return n
}
fun breakToFinallyOutsideLoop(flag: Boolean): Int {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    try {
        while (flag) {
            n = 1 // ASSIGNED_VALUE_IS_NEVER_READ
            break
        }
    } finally {
        n = 2
    }
    return n
}
fun breakInIfThroughFinally(flag: Boolean): Int {
    var n = 0
    while (flag) {
        try {
            n = 1
            if (flag) break
            use(n)
        } finally {
            n = 2
        }
    }
    return n
}
fun innerBreakThenRead(flag: Boolean) {
    var n = 0
    while (flag) {
        while (flag) {
            n = 1
            break
        }
        use(n)
        n = 5
    }
}
fun labeledContinueOuter() {
    var n = 0
    outer@ for (i in 0..3) {
        use(n)
        for (j in 0..3) {
            n = i
            continue@outer
        }
    }
}
fun declaredInLoopBody(flag: Boolean) {
    while (flag) {
        var m = 1
        try {
            m = 2
            break
        } finally {
            use(m)
        }
    }
}
fun whileTrueKillsThenBreaks(): Int {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    while (true) {
        n = 1
        break
    }
    return n
}

// kotlinc's CanBeValChecker doesn't see the writes of the local variables
// of a class's initialization (classInitVars): its init blocks, property
// initializers and secondary constructors, and what is in them, and its
// companion object's initialization and its enum entries' bodies.
class Ci1(val p: Int) {
    init {
        var a = 0 // CAN_BE_VAL
        a++
        var b = 0 // CAN_BE_VAL CAN_BE_VAL_DELAYED_INITIALIZATION
        use(a + b)
        var c: Int // CAN_BE_VAL_DELAYED_INITIALIZATION VARIABLE_NEVER_READ
        c = 1 // ASSIGNED_VALUE_IS_NEVER_READ
        c = 2 // ASSIGNED_VALUE_IS_NEVER_READ
        lateinit var d: String // CAN_BE_VAL_LATEINIT
        d = "" // ASSIGNED_VALUE_IS_NEVER_READ
        d = "x"
        use(d)
        var (e, f) = 1 to 2 // CAN_BE_VAL
        e++
        use(e + f)
        run {
            var g = 0 // CAN_BE_VAL
            g++
            use(g)
        }
        class L {
            fun h() {
                var i = 0 // CAN_BE_VAL
                i++
                use(i)
            }
        }
    }
    val q = run2 {
        var j = 0 // CAN_BE_VAL
        j += 2
        j
    }
    constructor() : this(1) {
        var k = 0 // CAN_BE_VAL VARIABLE_INITIALIZER_IS_REDUNDANT
        k = 2
        use(k)
    }
    fun m() {
        var n = 0
        n++
        use(n)
    }
    companion object {
        init {
            var o = 0 // CAN_BE_VAL_DELAYED_INITIALIZATION
            o++
            use(o)
        }
        fun r() {
            var s = 0
            s++
            use(s)
        }
    }
}
object Ci2 {
    init {
        var a = 0
        a++
        use(a)
    }
    class N {
        init {
            var b = 0 // CAN_BE_VAL
            b++
            use(b)
        }
    }
}
enum class Ci3 {
    A {
        fun f() {
            var a = 0 // CAN_BE_VAL_DELAYED_INITIALIZATION
            a++
            use(a)
        }
    };
    init {
        var b = 0 // CAN_BE_VAL
        b++
        use(b)
    }
}
fun ci4() = object {
    init {
        var a = 0
        a++
        use(a)
    }
}

// A lambda passed to an inline function runs in place: what it reads, it
// reads before the statement that passes it ends, and the value it writes
// goes on in that statement, then after it, unless it may run again.
inline fun ilLoop(block: (Int) -> Unit): Nothing { while (true) block(1) }
inline fun ilCross(crossinline b: () -> Unit) { val r = Runnable { b() }; r.run() }
fun ilPlain(b: () -> Unit) { b() }
fun il1(xs: List<Int>, e: Boolean): Int {
    var n = false
    xs.forEachIndexed { i, _ ->
        if (!n && i == 0) { n = true }
    }
    if (e) {
        if (!n) { n = true } // ASSIGNED_VALUE_IS_NEVER_READ
    }
    return 0
}
fun il2(xs: List<Int>): Int = with(xs) {
    var n = false
    forEach { if (!n) n = true }
    if (!n) { n = true } // ASSIGNED_VALUE_IS_NEVER_READ
    size
}
fun il3() {
    var n = false
    val r = Runnable { if (!n) n = true }
    if (!n) { n = true }
    r.run()
}
fun il4() {
    var n = false
    ilCross { if (!n) n = true }
    if (!n) { n = true }
}
fun il5() {
    var n = false
    ilPlain { if (!n) n = true }
    if (!n) { n = true }
}
fun il6(xs: List<Int>) {
    var n = 0
    for (x in xs) {
        xs.forEach { if (n > 0) use(it) }
        n = x
    }
}
fun il7(xs: List<Int>) {
    var n = 0
    xs.forEach { n = it }
    use(n)
    n = 5 // ASSIGNED_VALUE_IS_NEVER_READ
}
fun il8(xs: List<Int>) {
    var n = 0
    xs.forEach {
        use(n)
        n = it
    }
}
fun il9(): () -> Unit {
    var n = 0
    run { use(n) }
    val l = { use(n) }
    n = 3
    return l
}
fun il10(c: Any?): Any? {
    var cache: Throwable? = null
    ilLoop { s ->
        when (s) {
            1 -> {
                val r = synchronized(c ?: Any()) {
                    if (c == null) return 1
                    val e = cache ?: Exception().also { cache = it } // ASSIGNED_VALUE_IS_NEVER_READ
                    e.message
                }
                r?.let { use(it) }
                return 2
            }
            else -> {
                val e = cache ?: Exception().also { cache = it }
                use(e)
            }
        }
    }
}
fun il11(xs: List<Int>) {
    var n = 0 // VARIABLE_NEVER_READ
    xs.forEach {
        run { n = it } // ASSIGNED_VALUE_IS_NEVER_READ
    }
}
fun il12(xs: List<Int>) {
    var n = 0
    xs.forEach {
        use(n)
        run { n = it }
    }
}
fun il13() {
    var n = 0
    run { n = 1 }
    use(n)
    run { n = 2 } // ASSIGNED_VALUE_IS_NEVER_READ
}
fun il14(): Int {
    var n = 0
    val k = run { n = 1; 3 } + n
    return k
}
fun il15(xs: List<Int>): Int {
    var n = 0
    xs.forEach lbl@{
        n = it
        if (it > 2) return@lbl
        n = 5
    }
    return n
}
fun il16(xs: List<Int>) {
    var n = 0
    try {
        run { n = 1 }
        xs.first() // RETURN_VALUE_NOT_USED
    } catch (e: Exception) {
        use(n)
    }
}
fun il17(xs: List<Int>) {
    var n = 0
    while (xs.any { n = it; true } && n > 0) { }
}
fun il18(xs: List<Int>, c: Boolean): Int {
    var n = 0
    xs.forEach lbl@{
        if (c) {
            run { n = it } // ASSIGNED_VALUE_IS_NEVER_READ
            return 1
        } else {
            if (it > 0) return@lbl
            use(n)
        }
    }
    return 0
}
inline fun directCross(crossinline block: () -> Unit) { block() }
fun inlCross() {
    var foo = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    directCross { foo = 3 }
    foo = 1
    use(foo)
}

// Jumps nested in a statement, catches that pass the value on, and
// captures after a loop.
fun jumpCond(): Boolean = true
fun jumpParse(s: String): Int = s.length
fun jp1(c: Boolean) {
    var i = 0
    while (c) { if (i++ > 3) break; i = 0 }
    use(i)
}
fun jp2(lines: List<String>) {
    var cur: Int? = null // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (l in lines) {
        cur = null // ASSIGNED_VALUE_IS_NEVER_READ
        if (l.isEmpty()) continue
        cur = jumpParse(l)
        use(cur)
    }
}
fun jp3(lines: List<String>) {
    var cur: Int? = null // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (l in lines) {
        cur = 1 // ASSIGNED_VALUE_IS_NEVER_READ
        if (l.isEmpty()) break
        cur = jumpParse(l)
        use(cur)
    }
}
fun jp4(lines: List<String?>) {
    var cur: Int? = null // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (l in lines) {
        cur = 2 // ASSIGNED_VALUE_IS_NEVER_READ
        val s = l ?: continue
        cur = jumpParse(s)
        use(cur)
    }
}
fun jp5(lines: List<String>) {
    var cur = 0
    for (l in lines) {
        cur = 3
        when { l.isEmpty() -> continue; l.length > 3 -> break }
        cur = jumpParse(l)
        use(cur)
    }
    use(cur)
}
fun jp6() {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    try {
        x = jumpParse("a") // ASSIGNED_VALUE_IS_NEVER_READ
    } catch (e: Exception) {
        use(e)
    }
    x = 5
    use(x)
}
fun jp7() {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    try {
        x = 1
        use(x)
        x = 2 // ASSIGNED_VALUE_IS_NEVER_READ
    } catch (e: Exception) {
    } finally {
    }
    x = 3
    use(x)
}
fun jp8(xs: List<Int>) {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (i in xs) { x = i; use(x) }
    x = 7
    val f = { use(x) }
    f()
}
fun jp9(xs: List<Int>) {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (i in xs) { x = i } // ASSIGNED_VALUE_IS_NEVER_READ
    x = 7
    val f = { use(x) }
    f()
}
fun jp10(lines: List<String>) {
    var cur = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (l in lines) {
        cur = 4 // ASSIGNED_VALUE_IS_NEVER_READ
        if (l.isEmpty()) { use(1); continue }
        cur = jumpParse(l)
        use(cur)
    }
}
fun jp11(lines: List<String>) {
    var cur = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (l in lines) {
        cur = 5
        if (l.isEmpty()) continue
        use(cur)
    }
}
fun jp12(lines: List<String>) {
    var cur = 0
    for (l in lines) {
        cur = 6
        if (l.isEmpty()) break
        cur = 1
        use(cur)
    }
    use(cur)
}

fun jq1(xs: List<String>): Int {
    var last = 0
    for (s in xs) {
        last = 1
        if (s.isEmpty()) continue
        use(last)
    }
    return last
}
fun jq2(xs: List<String>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    while (true) {
        n = 1
        if (jumpCond()) break
        n = 2
        use(n)
    }
    use(n)
}
fun jq3(xs: List<String>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    outer@ for (a in xs) {
        for (b in xs) {
            n = 3 // ASSIGNED_VALUE_IS_NEVER_READ
            if (jumpCond()) continue@outer
            if (jumpCond()) break@outer
            n = 4
            use(n)
        }
    }
}
fun jq4(xs: List<String>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (a in xs) {
        n = 5
        try {
            if (jumpCond()) continue
            n = 6
        } finally {
            use(n)
        }
    }
}
fun jq5(xs: List<String>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (a in xs) {
        n = 7 // ASSIGNED_VALUE_IS_NEVER_READ
        if (jumpCond()) { n = 8; continue } // ASSIGNED_VALUE_IS_NEVER_READ
        n = 9
        use(n)
    }
}
fun jq6(xs: List<String>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    do {
        n = 10
        if (jumpCond()) continue
        n = 11
    } while (n < 3)
}
fun jq7(xs: List<String>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (a in xs) {
        n = 12 // ASSIGNED_VALUE_IS_NEVER_READ
        xs.forEach { if (it.isEmpty()) return@forEach }
        if (jumpCond()) continue
        n = 13
        use(n)
    }
}
fun jq8() {
    var x = 0
    try {
        x = 1
        jumpParse("a")
    } catch (e: Exception) {
        use(x)
    }
    x = 2
    use(x)
}
fun jq9() {
    var x = 0
    try {
        x = 1
        jumpParse("a")
    } catch (e: Exception) {
    }
    use(x)
}
fun jq10() {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (i in 0..3) {
        try {
            x = i // ASSIGNED_VALUE_IS_NEVER_READ
            jumpParse("a")
        } catch (e: Exception) {
            continue
        }
        x = 5
        use(x)
    }
}
fun jq11() {
    var x = 0
    for (i in 0..3) {
        try {
            x = i
            jumpParse("a")
        } catch (e: Exception) {
        }
        use(x)
        x = 9
    }
}
fun jq12(xs: List<Int>) {
    var x = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (i in xs) { x = i; val g = { use(x) }; g() }
    x = 7
    use(x)
}
fun jq13(xs: List<Int>) {
    var x = 0
    while (jumpCond()) { x = 1 }
    val f = { use(x) }
    f()
}
fun jq14(xs: List<Int>) {
    var i = 0
    while (jumpCond()) { if (i++ > 3) continue; i = 0 }
}
fun jq15(xs: List<String?>) {
    var acc = 0
    for (s in xs) {
        acc = 1
        val t = s ?: break
        acc = t.length
        use(acc)
    }
    use(acc)
}
fun jq16(xs: List<String?>): Int {
    var acc = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (s in xs) {
        acc = 1
        when (s) {
            null -> continue
            "a" -> return acc
            else -> acc = 2
        }
        use(acc)
    }
    return 0
}
fun jr1(xs: List<Int>) {
    var n = 0 // VARIABLE_INITIALIZER_IS_REDUNDANT
    for (a in xs) {
        n = 1 // ASSIGNED_VALUE_IS_NEVER_READ
        val y = if (a > 0) continue else 1
        n = y
        use(n)
    }
}
