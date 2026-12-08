// A Java class that Kotlin maps to a built-in type, written as the Java
// class, is that Java class, as in K2: its own members and supertypes,
// which aren't the Kotlin type nor a subtype or supertype of it
// (kt334, PackageQualified). java.lang.Object is Any all the same.
import java.lang.Comparable as JComparable

fun <T> sub(t: T) {}

fun a1(c: JComparable<*>) { sub<kotlin.Comparable<*>>(c) } // ERROR type mismatch: inferred type is java.lang.Comparable<*> but kotlin.Comparable<*> was expected
fun a2(c: Comparable<String>) { sub<java.lang.Comparable<String>>(c) } // ERROR inferred type is kotlin.Comparable<String> but java.lang.Comparable<String> was expected
fun a3(s: String) { sub<java.lang.Comparable<String>>(s) } // ERROR type mismatch
fun a4(c: java.lang.CharSequence) { sub<CharSequence>(c) } // ERROR type mismatch
fun a5(c: java.lang.CharSequence) = c.length() + c.charAt(0).code
fun a6(c: java.lang.CharSequence) = c.length // ERROR function invocation 'length()' expected
fun a7(n: java.lang.Number) = n.intValue()
fun a8(i: Int) { sub<java.lang.Number>(i) } // ERROR type mismatch
fun a9(t: java.lang.Throwable) { sub<Throwable>(t) } // ERROR type mismatch
fun a10(o: java.lang.Object) { sub<Any>(o) }

fun b1(l: java.util.List<Int>) { sub<List<Int>>(l) } // ERROR inferred type is java.util.List<Int> but kotlin.collections.List<Int> was expected
fun b2(l: List<Int>) { sub<java.util.List<Int>>(l) } // ERROR type mismatch
fun b3(l: ArrayList<Int>) { sub<java.util.List<Int>>(l) } // ERROR type mismatch
fun b4(l: java.util.List<Int>) {
    for (x in l) {}
    sub<Collection<Int>>(l)
    sub<Iterable<Int>>(l)
    sub(l.get(0) + l[0] + l.size)
}
fun b5(l: java.util.List<Int>) = l.size() // ERROR expression 'size' of type Int cannot be invoked as a function
fun b6(m: java.util.Map<String, Int>) { sub<Map<String, Int>>(m) } // ERROR type mismatch
fun b7(e: java.util.Map.Entry<String, Int>) = e.key.length + e.value
fun b8(l: java.util.List<String>): List<String> = l as List<String>

class C1 : java.lang.Comparable<C1> {
    override fun compareTo(other: C1) = 0
}
fun c1(x: C1) { sub<kotlin.Comparable<C1>>(x) } // ERROR type mismatch
typealias JL = java.util.List<Int>
fun c2(x: JL) { sub<List<Int>>(x) } // ERROR type mismatch

@JvmInline
value class V(val x: Int) : java.lang.Cloneable // ERROR value class cannot be 'Cloneable'

// Compared as the Kotlin classes, as kotlinc compares them.
fun eq(x: java.lang.CharSequence, y: java.lang.Comparable<String>) {
    if (x == "a") {}
    if (y == 1) {}
    if (x == 1) {} // ERROR operator '==' cannot be applied to CharSequence and Int
}
