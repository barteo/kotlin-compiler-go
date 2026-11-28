// Annotation arguments that aren't constants, named as kotlinc 2.4.21
// names them by what they are.
package anns

import kotlin.reflect.KClass

enum class E { X }

annotation class K(val k: KClass<*>)
annotation class En(vararg val e: E)
annotation class Arr(val e: Array<E>)
annotation class I(val i: Int)

val kc = E::class
val en = E.X
val es = arrayOf(E.X)

@K(""::class) // ERROR an annotation argument must be a class literal
fun k1() {}

@K(kc) // ERROR an annotation argument must be a class literal
fun k2() {}

@En(en) // ERROR an enum annotation argument must be an enum constant
fun e1() {}

@En(*es) // ERROR annotation argument must be a compile-time constant
fun e2() {}

@En(e = es) // ERROR annotation argument must be a compile-time constant
fun e3() {}

class C {
    val s = ""

    @I(s) // ERROR only 'const val' can be used in constant expressions
    inner class Inner

    @K(Missing::class) // ERROR annotation argument must be a compile-time constant
    class Nested
}
