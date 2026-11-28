// Errors kc names as kotlinc 2.4.21 does, each line as kotlinc reports
// it: errors kotlinc gives a name of its own, or reports besides another.
package names

import names.Alias.member // ERROR typealias 'Alias' cannot be used as a qualifier

typealias Alias = Holder

object Holder {
    fun member() {}
}

class Counter {
    operator fun inc() {} // ERROR 'operator' modifier is inapplicable
}

fun incDec(c0: Counter) {
    var c = c0
    c++ // ERROR functions inc(), dec() shouldn't return Unit
}

class Fields {
    val x: Int = 1
        get() {
            field = 2 // ERROR reassignment of read-only property via backing field
            return field
        }
}

fun operators(a: Int?) {
    a + 1 // ERROR operator '+' cannot be applied to Int? and Int
    a shl 1 // ERROR only safe
}

val d: dynamic = 1 // ERROR unsupported [dynamic type]

class P<A, B>

fun <K, T> foo(x: (K) -> T): P<K, T> = null!!

@Target(AnnotationTarget.TYPE)
annotation class Anno

fun underscore() {
    foo<Int, @Anno _> { it.toFloat() } // ERROR unsupported [annotations on an underscored type argument]
}

class Outer {
    inner class Inner
    class Nested {
        fun make() = Inner() // ERROR of non-inner class cannot be used as receiver
    }
}

open class S(val a: Any)

object O : S(prop) { // ERROR cannot access 'prop' before the instance has been initialized
    val prop = 1
}

@get:Anno // ERROR '@get:' annotations could be applied only to property declarations
fun annotated() {}

abstract class Abstract {
    var i: Int = 0; abstract get // ERROR modifier 'abstract' is not applicable
}

class Modifiers(in out val p: Int) // ERROR modifier 'out' is incompatible with 'in'
