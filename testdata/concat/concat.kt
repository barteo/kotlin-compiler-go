package cc

// String concatenations, which TestStringConcat compiles with kotlinc and
// kc and compares: templates, String +, plus, += and toString calls, by
// -jvm-target, as StringBuilder appends or StringConcatFactory calls.

const val K = 5
const val KS = "ks"

@JvmInline value class V(val x: Int)
@JvmInline value class W(val s: String)
@JvmInline value class VV(val v: V)
data class D(val a: Int, val b: String?, val v: V, val l: LongArray, val w: W?, val c: Char, val by: Byte)
data class E(val x: Double)
annotation class Ann(val q: Int, val s: String, val a: IntArray)
class C { override fun toString() = "C" }
class T2 {
    fun f() = "a" + toString() + this
    override fun toString() = "T2:" + super.toString().length
    fun g() = "b${toString()}"
    fun h() = run { "c" + toString() }
    fun k() = listOf(1).map { "d" + toString() }
    inner class In { fun f() = "e" + toString() }
}
object O2 { fun f() = "o" + toString() }
open class P2 { fun f() = "p" + toString() }
fun C.ext() = "x" + toString()
fun withC(c: C) = with(c) { "w" + toString() }

fun prims(i: Int, l: Long, b: Byte, c: Char, s: String, sn: String?, a: Any?, z: Boolean, d: Double, f: Float, sh: Short) =
    "i=$i l=$l b=$b c=$c s=$s sn=$sn a=$a z=$z d=$d f=$f sh=$sh"
fun others(u: Unit, v: V, vn: V?, w: W, wn: W?, arr: IntArray, ch: CharSequence, vv: VV) = "u=$u v=$v vn=$vn w=$w wn=$wn arr=$arr ch=$ch vv=$vv"
fun javaTypes(ca: CharArray, sb: StringBuffer, cs: CharSequence?, sbn: StringBuilder, bn: Byte?) = "$ca $sb $cs $sbn $bn"
fun single1(i: Int) = "$i"
fun single2(s: String?) = "$s"
fun single3(v: V) = "$v"
fun single4(a: Any) = "$a"
fun single5(s: String) = "$s"
fun single6(w: W?) = "$w"
fun single7(b: Byte) = "$b"
fun single8(u: Unit) = "$u"
fun plus1(s: String, a: Any?) = s + a
fun plus2(a: String, b: String, c: String) = a + b + c
fun plus3(a: String, i: Int) = a + i + "x" + 'c'
fun plus4(s: String, a: Any?) = s.plus(a)
fun plus5(s: String?, a: Any?) = s + a
fun plus6(s: String?, a: Int) = s?.plus(a)
fun plusNull(s: String?) = s + null
fun nested(a: String, b: Int) = "${"$a$b"}c" + "[$a]"
fun ctrl(a: String) = "\u0001$a\u0002"
fun oneChar(a: Int, b: Int) = "($a,$b)"
fun assign(s: String, i: Int): String { var r = s; r += i; r += "x$i"; r += 'c'; return r }
fun assignNullable(s: String?, i: Int): String? { var r = s; r += i; return r }
class Holder(var s: String) { fun add(i: Int) { s += "<$i>" } }
fun charPlus(c: Char, s: String) = "" + c + s
fun constOnly() = "a" + 1 + 'c'
fun constRef(a: Int) = "k=$K ks=$KS a=$a"
fun nul(a: Int) = "n=${null} a=$a"
fun consts(d: Double) = "${1.5}x${1e10}$d${2.0f}${true}${'q'}${10L}"
fun <T : String> gen1(t: T, a: Int) = "$t$a"
fun <T : Int> gen2(t: T, a: Int) = "$t$a"
fun <T> gen3(t: T, a: Int) = "$t$a"
fun lst(l: List<Int>, m: Map<String, Int>) = "${l[0]} ${m["a"]} ${l.first()}"
fun single9(l: List<Int>) = "${l.first()}"
fun ts(c: C, a: Any, i: Int) = "x" + c.toString() + a.toString() + i.toString() + "y"
fun tsAlone(i: Int, a: Any?) = i.toString() + a.toString()
fun manyInts(a: Int) = "$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a$a"
fun manyLongs(l: Long) = "$l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l $l"
fun step(n: Int, s: Int) { for (i in 0..n step s) println(i) }
fun todo(y: Int): Nothing = TODO("x$y")
fun raw(a: Int) = """
    |line $a
    |end
""".trimMargin()
fun annotation(): Any = Ann(1, "s", intArrayOf(2))
fun lambda(a: Int) = { b: String -> "$a$b" }
suspend fun suspending(a: Int, f: suspend () -> String) = "a=$a ${f()} b=$a"
fun lstS(l: List<String>, p: Pair<String, Int>) = "${l[0]}${l.first()} ${p.first} ${p.second}"
fun invoke(f: () -> Int, g: (Int) -> String) = "${f()} ${g(1)}"
class Bx<T>(val v: T)
fun bx(b: Bx<Int>, c: Bx<String>) = "${b.v}${c.v}"
