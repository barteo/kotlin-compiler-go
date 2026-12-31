// A Java source sees the member classes that a Kotlin class inherits
// through a supertype whatever its type arguments are, as javac does:
// function types, suspend ones and ones with a receiver, arrays, the
// program's typealiases and the standard library's classes. An inner
// class takes its outer class's type arguments from the supertype (of a
// function type, Unit or Pair, kotlinc 2.5.0 fails to resolve it: "cannot
// access class ' kotlin.Unit'").

open class Base<T> {
    inner class Inner {
        fun take(t: T) {}
    }
    open class Nested {
        fun n() = 1
    }
}

typealias Handler = (String) -> Unit
typealias Boxed<V> = List<V>

open class KF : Base<(Int) -> String>()
open class KS : Base<suspend () -> Unit>()
open class KE : Base<String.() -> Int>()
open class KA : Base<Array<String>>()
open class KI : Base<IntArray>()
open class KT : Base<Handler>()
open class KB : Base<Boxed<Long>>()
open class KU : Base<Unit>()
open class KP : Base<Pair<String, Int>>()
open class KR : Base<Result<String>>()

fun nested(f: JF, s: JS, e: JE, a: JA, i: JI, t: JT, b: JB, u: JU, p: JP, r: JR) =
    f.make().n() + s.make().n() + e.make().n() + a.make().n() + i.make().n() +
        t.make().n() + b.make().n() + u.make().n() + p.make().n() + r.make().n()

fun inner(a: JA, i: JI, b: JB, r: JR) {
    a.inner().take(arrayOf("a"))
    a.inner().take(arrayOf(1)) // ERROR type mismatch
    i.inner().take(intArrayOf(1))
    i.inner().take(longArrayOf(1)) // ERROR type mismatch
    b.inner().take(listOf(1L))
    b.inner().take("") // ERROR type mismatch
    r.inner().take(Result.success(""))
    r.inner().take(1) // ERROR type mismatch
}
