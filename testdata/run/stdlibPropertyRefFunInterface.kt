// Property references converted to fun interfaces: as kotlinc's, each
// object is a FunctionAdapter whose delegate is the KProperty, so two
// objects that refer to the same property, with equal receivers, are equal.
package prf

import kotlin.jvm.internal.FunctionAdapter

fun interface Measure { fun of(s: String): Int }
fun interface Read { fun get(): Int }
fun interface Of<A, R> { fun get(a: A): R }
fun interface Peek { fun of(s: String?): Int }
fun interface Unwrap { fun of(h: Holder): Id }

class Box(var n: Int)
data class Key(val k: Int) { val twice get() = k * 2 }
@JvmInline value class Id(val x: Int)
class Holder(val id: Id, val names: List<String>)

var counter = 5
val String.doubled: Int get() = length * 2
val String?.len: Int get() = this?.length ?: -1

class Owner {
    val p = 9
    fun read() = Read(::p)
}

fun same(name: String, a: Any, b: Any) {
    println("$name: ${a == b} ${a.hashCode() == b.hashCode()}")
}

fun main() {
    val a = Measure(String::length)
    same("unbound member", a, Measure(String::length))
    println(a.of("four"))
    same("unbound extension", Measure(String::doubled), Measure(String::doubled))
    println(Measure(String::doubled).of("abc"))
    println(Measure(String::length) == Measure(String::doubled))

    val box = Box(3)
    same("bound var", Read(box::n), Read(box::n))
    println(Read(box::n) == Read(Box(3)::n))
    box.n = 4
    println(Read(box::n).get())

    val k1 = Key(1)
    same("bound equal receivers", Read(k1::twice), Read(Key(1)::twice))
    println(Read(k1::twice) == Read(Key(2)::twice))

    same("top-level var", Read(::counter), Read(::counter))
    counter++
    println(Read(::counter).get())

    same("generic", Of<Box, Int>(Box::n), Of<Box, Int>(Box::n))
    println(Of<Box, Int>(Box::n).get(Box(11)))
    println(Of(Holder::names).get(Holder(Id(1), listOf("x", "y"))))

    same("nullable receiver", Peek(String?::len), Peek(String?::len))
    println(Peek(String?::len).of(null))

    same("value class", Unwrap(Holder::id), Unwrap(Holder::id))
    println(Unwrap(Holder::id).of(Holder(Id(7), listOf())))

    val o = Owner()
    same("this", o.read(), o.read())
    println(o.read() == Owner().read())
    println(o.read().get())

    println(a is FunctionAdapter)
    println((a as FunctionAdapter).functionDelegate)
    println((Read(box::n) as FunctionAdapter).functionDelegate)
}
