// Value classes compared with == and equals, which call equals-impl0 and
// equals-impl as kotlinc's do, with nulls on either side.

@JvmInline value class I(val v: Int)
@JvmInline value class S(val s: String)
@JvmInline value class NS(val s: String?)
@JvmInline value class G<T>(val t: T)
@JvmInline value class II(val i: I)
@JvmInline value class Wrap(val w: S)
@JvmInline value class U(val u: UInt)

data class D(val i: I, val s: S, val ns: S?, val ii: II, val u: UInt)

var calls = 0
fun counted(v: Int): I {
    calls++
    return I(v)
}
fun countedS(v: String?): S? {
    calls++
    return v?.let(::S)
}

fun eqI(a: I, b: I) = a == b
fun neI(a: I, b: I) = a != b
fun eqIAny(a: I, b: Any?) = a == b
fun eqNI(a: I?, b: I) = a == b
fun eqINI(a: I, b: I?) = a == b
fun eqNINI(a: I?, b: I?) = a == b
fun eqSNSN(a: S?, b: S?) = a == b
fun neSNSN(a: S?, b: S?) = a != b
fun eqSNS(a: S?, b: S) = a == b
fun eqSSN(a: S, b: S?) = a == b
fun eqSAny(a: S?, b: Any?) = a == b
fun eqNS(a: NS, b: NS) = a == b
fun <T> eqG(a: G<T>, b: G<T>) = a == b
fun eqU(a: UInt, b: UInt) = a == b
fun eqUN(a: UInt?, b: UInt) = a == b
fun eqUL(a: ULong, b: ULong) = a != b
fun eqWrap(a: Wrap, b: Wrap) = a == b
fun eqUU(a: U, b: U) = a == b
fun eqResult(a: Result<Int>, b: Result<Int>) = a == b
fun equalsCall(a: I, b: Any?) = a.equals(b)
fun equalsCallS(a: S, b: S) = a.equals(b)
fun smart(a: Any, b: I) = if (a is I) a == b else false
fun whenS(a: S?) = when (a) {
    S("x") -> "x"
    null -> "null"
    else -> "other"
}

fun main() {
    println("${eqI(I(1), I(1))} ${eqI(I(1), I(2))} ${neI(I(1), I(2))}")
    println("${eqIAny(I(1), I(1))} ${eqIAny(I(1), 1)} ${eqIAny(I(1), null)}")
    println("${eqNI(null, I(1))} ${eqNI(I(1), I(1))} ${eqINI(I(1), null)} ${eqINI(I(1), I(1))}")
    println("${eqNINI(null, null)} ${eqNINI(I(1), null)} ${eqNINI(I(2), I(2))}")
    println("${eqSNSN(null, null)} ${eqSNSN(S("a"), null)} ${eqSNSN(null, S("a"))} ${eqSNSN(S("a"), S("a"))} ${eqSNSN(S("a"), S("b"))}")
    println("${neSNSN(null, null)} ${neSNSN(S("a"), null)} ${neSNSN(null, S("a"))} ${neSNSN(S("a"), S("a"))} ${neSNSN(S("a"), S("b"))}")
    println("${eqSNS(null, S("a"))} ${eqSNS(S("a"), S("a"))} ${eqSSN(S("a"), null)} ${eqSSN(S("a"), S("a"))}")
    println("${eqSAny(null, null)} ${eqSAny(null, "a")} ${eqSAny(S("a"), S("a"))} ${eqSAny(S("a"), "a")}")
    println("${eqNS(NS(null), NS(null))} ${eqNS(NS("a"), NS(null))}")
    println("${eqG(G("a"), G("a"))} ${eqG(G(1), G(2))} ${eqG(G(null), G(null))}")
    println("${eqU(1u, 1u)} ${eqU(1u, 2u)} ${eqUN(null, 1u)} ${eqUN(3u, 3u)} ${eqUL(1uL, 1uL)}")
    println("${eqWrap(Wrap(S("a")), Wrap(S("a")))} ${eqUU(U(1u), U(2u))} ${II(I(3)) == II(I(3))}")
    println("${eqResult(Result.success(1), Result.success(1))} ${eqResult(Result.success(1), Result.failure(Error()))}")
    println("${equalsCall(I(1), I(1))} ${equalsCall(I(1), 1)} ${equalsCallS(S("a"), S("a"))}")
    println("${smart(I(4), I(4))} ${smart("a", I(4))} ${whenS(S("x"))} ${whenS(null)} ${whenS(S("y"))}")
    val d = D(I(1), S("s"), null, II(I(2)), 3u)
    println("${d == d.copy()} ${d == d.copy(ns = S("n"))} ${d.copy(ns = S("n")) == d.copy(ns = S("n"))} ${d == d.copy(u = 4u)}")
    calls = 0
    println("${counted(1) == counted(1)} ${countedS(null) == countedS("a")} ${countedS("a") != countedS(null)} $calls")
}
