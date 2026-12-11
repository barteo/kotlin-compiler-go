package ve

@JvmInline value class I(val v: Int)
@JvmInline value class S(val s: String)
@JvmInline value class NS(val s: String?)
@JvmInline value class G<T>(val t: T)
@JvmInline value class L(val l: Long)
@JvmInline value class II(val i: I)

class Holder(val i: I, val j: I, val s: S?)

fun call(): I = I(1)

fun eqI(a: I, b: I) = a == b
fun neI(a: I, b: I) = a != b
fun eqIAny(a: I, b: Any) = a == b
fun eqIAnyN(a: I, b: Any?) = a == b
fun eqNI(a: I?, b: I) = a == b
fun eqINI(a: I, b: I?) = a == b
fun eqNINI(a: I?, b: I?) = a == b
fun eqS(a: S, b: S) = a == b
fun eqSNSN(a: S?, b: S?) = a == b
fun eqSNS(a: S?, b: S) = a == b
fun eqSSN(a: S, b: S?) = a == b
fun neSNSN(a: S?, b: S?) = a != b
fun eqNS(a: NS, b: NS) = a == b
fun eqL(a: L, b: L) = a == b
fun eqII(a: II, b: II) = a == b
fun eqG(a: G<String>, b: G<String>) = a == b
fun <T> eqGT(a: G<T>, b: G<T>) = a == b
fun eqU(a: UInt, b: UInt) = a == b
fun eqUL(a: ULong, b: ULong) = a == b
fun eqUB(a: UByte, b: UByte) = a == b
fun eqUAny(a: UInt, b: Any) = a == b
fun eqUN(a: UInt?, b: UInt) = a == b
fun eqEquals(a: I, b: I) = a.equals(b)
fun eqEqualsAny(a: S, b: Any?) = a.equals(b)
fun eqCalls() = call() == call()
fun eqField(x: Holder) = x.i == x.j
fun eqFieldN(x: Holder, y: Holder) = x.s == y.s
fun eqLit(a: I) = a == I(3)
fun anyEqI(a: Any, b: I) = a == b
fun eqResult(a: Result<Int>, b: Result<Int>) = a == b
fun eqInIf(a: S, b: S) = if (a == b) 1 else 2
fun eqNull(a: I?) = a == null
fun eqNullS(a: S?) = a != null
fun <T : Any> eqTp(a: T, b: I) = a == b
fun whenI(a: I) = when (a) {
    I(1) -> 1
    I(2) -> 2
    else -> 3
}
fun whenS(a: S?) = when (a) {
    S("x") -> 1
    null -> 2
    else -> 3
}
fun eqLocal(): Boolean {
    val a = I(1)
    val b = call()
    return a == b && b != a
}

data class D(val i: I, val s: S, val ns: S?, val ii: II, val u: UInt)

@JvmInline value class Wrap(val w: S)
fun eqWrap(a: Wrap, b: Wrap) = a == b
