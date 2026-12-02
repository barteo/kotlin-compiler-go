package e

// With IntrinsicConstEvaluation, as kotlinc 2.5 reports them: what the
// evaluation of a call throws isn't constant, nor a call of a function it
// doesn't evaluate, nor a val's value.

annotation class A(val s: String)

val i = 1
const val a = 1 / 0 // ERROR const 'val' initializer should be a constant value
const val b = 1u / 0u // ERROR const 'val' initializer should be a constant value
const val c = "abc"[5] // ERROR const 'val' initializer should be a constant value
const val d = Char(70000) // ERROR const 'val' initializer should be a constant value
const val e = "".trimMargin(" ") // ERROR const 'val' initializer should be a constant value
const val f = Char(i) // ERROR only 'const val' can be used in constant expressions
const val g = 5.mod(0) // ERROR const 'val' initializer should be a constant value
const val h = "x".repeat(2) // ERROR const 'val' initializer should be a constant value
const val j = "abc".substring(1) // ERROR const 'val' initializer should be a constant value
const val k = 1.0.toUInt() + i.toUInt() // ERROR only 'const val' can be used in constant expressions
const val l = 7.floorDiv(0L) // ERROR const 'val' initializer should be a constant value
const val m = "abc".get(-1) // ERROR const 'val' initializer should be a constant value
const val n = 'a'.uppercaseChar() // ERROR const 'val' initializer should be a constant value

@A("abc".substring(1)) // ERROR annotation argument must be a compile-time constant
fun f1() {}

@A("abc".uppercase() + "x".trimMargin("")) // ERROR annotation argument must be a compile-time constant
fun f2() {}

// x::m.name: of a member m, x must be a constant, as of an extension it needn't.
class K(val p: Int) { fun m() {} }
val kv = K(1)
var sv = "x"
const val o = K(1)::p.name // ERROR const 'val' initializer should be a constant value
const val p = kv::m.name // ERROR const 'val' initializer should be a constant value
const val q = sv::length.name // ERROR const 'val' initializer should be a constant value
const val r = sv.length::toString.name // ERROR const 'val' initializer should be a constant value
