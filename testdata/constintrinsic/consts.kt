package v
import kotlin.experimental.*
enum class E { AA, BB }
object O { fun foo() = 1; val p = 2 }
fun foo() = 1
const val s1 = "abc".uppercase()
const val s2 = "Straße ŉ ﬃ ᾳ".uppercase()
const val s3 = "ΟΔΟΣ ΣΑ Σ İSTANBUL ABC".lowercase()
const val s4 = "  \t abc   ".trim()
const val s5 = "  abc  ".trimStart()
const val s6 = "  abc  ".trimEnd()
const val s7 = """
    a
      b
""".trimIndent()
const val s8 = """
    |a
    |b
""".trimMargin()
const val s9 = """
    #a
    #b
""".trimMargin("#")
const val sa = "abc"[1]
const val sb = "abc".get(2)
const val sc = "abc".length
const val sd = "a".compareTo("c")
const val se = "abc".compareTo("ab")
const val sf = "abc".equals("abc")
const val sg = "abc" == "abd"
const val sh = "a" < "b"
const val si = "a".plus(1)
const val sj = "a".plus(1.5f)
const val sk = "x" + 'c' + true + 2L + 1u
const val sl = "abc".toString()
const val i1 = 1.inc()
const val i2 = Int.MAX_VALUE.inc()
const val i3 = 1.dec()
const val i4 = 7.floorDiv(-2)
const val i5 = (-7).mod(3)
const val i6 = 7L.floorDiv(2)
const val i7 = 7.mod(3L)
const val i8 = 7L.mod(-3)
const val i9 = 5.toByte().floorDiv(2.toShort())
const val ia = 5.toByte().mod(3.toByte())
const val ib = 5.compareTo(3)
const val ic = 5.compareTo(3.5)
const val id = 5.0.compareTo(-0.0)
const val ie = 1.equals(1)
const val ig = 300.toByte()
const val ih = 70000.toShort()
const val ii = 65.toChar()
const val ij = 1.toByte().and(3.toByte())
const val ik = 1.toByte().or(2.toByte())
const val il = 1.toShort().xor(3.toShort())
const val im = 1.toByte().inv()
const val io = 5.toByte().plus(2.toByte())
const val ip = 5.toShort().unaryMinus()
const val iq = 1.shl(33)
const val ir = (-8).ushr(1)
const val iss = 255.toByte().toString()
const val it = 1.5.toString()
const val iu = 1e10.toString()
const val iv = 1.0f.toString()
const val iw = (-0.0).toString()
const val ix = 3.9.toInt()
const val iy = (-3.9).toLong()
const val iz = 1e20.toInt()
const val f1 = 1.5.inc()
const val f2 = 1.5f.dec()
const val f3 = 7.5.mod(2.0)
const val f4 = (-7.5).mod(2.0)
const val f5 = 7.5f.mod(-2f)
const val f6 = 1.5f.mod(2.0)
const val f7 = 0.1f.toDouble()
const val f8 = 1.toFloat()
const val f9 = 16777217.toFloat()
const val c1 = 'a'.inc()
const val c2 = 'a'.plus(1)
const val c3 = 'c'.minus('a')
const val c4 = 'c'.minus(1)
const val c5 = 'a'.code
const val c6 = Char(65)
const val c7 = 'a'.compareTo('b')
const val c8 = 'a'.toString()
const val c9 = 'a'.toInt()
const val b1 = true.and(false)
const val b2 = true.or(false)
const val b3 = true.xor(true)
const val b4 = true.not()
const val b5 = true.compareTo(false)
const val b6 = true.toString()
const val b7 = true.equals(true)
const val u1 = 1u
const val u2 = 0xFFFFFFFFu
const val u3: UByte = 200u
const val u4 = 5UL
const val u5 = 1u + 2u
const val u6 = 1u - 2u
const val u7 = 0xFFFFFFFFu * 2u
const val u8 = 7u / 2u
const val u9 = 0xFFFFFFFFu % 10u
const val ua = 3.toUByte()
const val ub = (-1).toUInt()
const val uc = (-1).toByte().toUInt()
const val ud = 300.toUByte()
const val ue = 1u.toInt()
const val uf = 0xFFFFFFFFu.toLong()
const val ug = 0xFFFFFFFFu.toByte()
const val uh = 200.toUByte().toInt()
const val ui = 200.toUByte().toUInt()
const val uj = 0xFFFFFFFFu.toUByte()
const val uk = ULong.MAX_VALUE.toString()
const val ul = UInt.MAX_VALUE
const val um = 1u.toUByte().inc()
const val un = 0u.dec()
const val uo = 0xF0u and 0x3Cu
const val up = 0xF0u or 0x3Cu
const val uq = 0xF0u xor 0x3Cu
const val ur = 0u.inv()
const val us = 0x80000000u shr 4
const val ut = 1u shl 31
const val uu = 1u.compareTo(2u)
const val uv = 0xFFFFFFFFu > 1u
const val uw = 1u == 1u
const val ux = 1u != 2u
const val uy = 5u.floorDiv(2u)
const val uz = 5u.mod(3.toUByte())
const val v1 = 200.toUByte() + 100.toUByte()
const val v2 = ULong.MAX_VALUE.toDouble()
const val v3 = ULong.MAX_VALUE.toFloat()
const val v4 = 0xFFFFFFFFu.toFloat()
const val v5 = 1e10.toUInt()
const val v6 = (-5.0).toULong()
const val v7 = 1.5e19.toULong()
const val v8 = Double.NaN.toUInt()
const val v9 = 5L.toULong()
const val va = 0xFFFFFFFFFFFFFFFFuL / 3u
const val vb = 0xFFFFFFFFFFFFFFFFuL % 7uL
const val vc = 200.toUByte().toString()
const val vd = 65535.toUShort().toString()
const val ve = 0xFFFFFFFFu.toString()
const val vf = (-1).toULong().toString()
const val vg = 2.5f.toUInt()
const val vh = 5.toShort().toUShort()
const val vi = 1u.toULong() + 2uL
const val vj = 3.toUByte() * 100.toUByte()
const val vk = 0xFFFFFFFFu.toUShort().toULong()
const val vl = 7.toUByte().rem(3.toUByte())
const val e1 = E.AA.name
const val e2 = E.BB.name + "!"
const val k1 = ::foo.name
const val k2 = O::foo.name
const val k3 = O::p.name
const val k4 = String::length.name
const val n1 = 0.0 / 0.0
const val n2 = 0f / 0f
const val n3 = -(0.0 / 0.0)
const val n4 = Double.NaN
const val n5 = (0.0 / 0.0).toFloat()
const val n6 = (0.0 / 0.0).toString()
@Target(AnnotationTarget.FUNCTION) annotation class A(val s: String, val i: Int, val u: UInt, val d: Double, val f: Float, val c: Char, val b: UByte, val l: ULong)
@A("abc".uppercase(), 7.mod(3), 1u + 2u, 0.0 / 0.0, 0f / 0f, "xyz"[1], 200.toUByte(), ULong.MAX_VALUE - 1uL) fun annotated() {}
@A(E.AA.name, "abc".length, UInt.MAX_VALUE, -(0.0/0.0), -(0f/0f), Char(66), (-1).toUByte(), 5uL) fun annotated2() {}
fun Int.ext() = this
var vv = 7
const val k5 = 42::ext.name
const val k6 = (vv++)::ext.name
const val k7 = vv::ext.name
const val k8 = "abc"::length.name
const val k9 = 42u::toString.name
