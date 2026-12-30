// The warnings kotlinc 2.5.0 reports of the casts below, as
// TestWarningsUncheckedCasts reads them: each line ends with a comment
// naming the warnings it reports, if any. Casts of values smart cast to
// type parameters' types or to primitives and String, and of lambdas,
// anonymous functions and callable references, which are of their own
// function types: the cast doesn't give them their type.
@file:Suppress("UNUSED_PARAMETER", "UNUSED_VARIABLE")
import java.util.function.Supplier
import java.util.function.Function as JF

interface I
open class B
interface Box<T>
fun interface P<T> { fun get(): T }
class K(val p: Int) { fun m(x: Int) = x }
fun i(): Int = 1
fun d0(s: String) = s.length
fun dflt(a: Int, b: Int = 2) = a + b
fun va(vararg xs: Int) = xs.size

// Smart-cast values of type parameters' types, cast to other type parameters.
fun <T, U> a1(x: Any?, y: T): U? {
    if (x is String) return y as U // UNCHECKED_CAST
    return null
}
fun <T, U> a2(x: T): U? {
    if (x != null) return x as U // UNCHECKED_CAST
    return null
}
fun <T : Any, U> a3(x: T?): U {
    x!!
    return x as U // UNCHECKED_CAST
}
fun <T, U> a4(x: Any?): U? {
    x as T // UNCHECKED_CAST
    return x as U // UNCHECKED_CAST
}
fun <T, U : T> a5(x: T): U? {
    if (x is CharSequence) return x as U // UNCHECKED_CAST
    return null
}
fun <T, U> a6(x: T): U? {
    if (x != null) return x as? U // UNCHECKED_CAST
    return null
}
fun <T, U : T> a7(x: T?): U? {
    if (x != null) return x as U // UNCHECKED_CAST
    return null
}
fun <T, U> a8(x: T): U? {
    if (x is I) return x as U // UNCHECKED_CAST
    return null
}
fun <T : I, U : I> a9(x: T): U? {
    if (x is B) return x as U // UNCHECKED_CAST
    return null
}
fun <T, U> a10(x: T, y: U): U? {
    if (x === y) return x as U
    return null
}
fun <T, U> a11(x: T, y: U): U? {
    if (x == y) return x as U // UNCHECKED_CAST
    return null
}
fun <T, U> a12(x: T?): U {
    if (x == null) return x as U // UNCHECKED_CAST
    return x as U // UNCHECKED_CAST
}
fun <T> a13(x: T?): T {
    if (x != null) return x as T
    return x as T // UNCHECKED_CAST
}
fun <T> a14(x: T?): T {
    x!!
    return x as T
}
fun <T> a15(x: Any?): T {
    if (x is String?) return x as T // UNCHECKED_CAST
    return x as T // UNCHECKED_CAST
}
fun <T : Any> a16(x: T?): T {
    if (x is CharSequence) return x as T
    return x!!
}
class G<T> {
    fun <U> m(x: T): U? {
        if (x != null) return x as U // UNCHECKED_CAST
        return null
    }
}
fun <T, U : T> a17(x: T, y: U): U? {
    if (x === y) return x as U // USELESS_CAST
    return null
}
fun <T> a18(x: T?, y: T): T {
    if (x === y) return x as T // USELESS_CAST
    return y
}
fun <T> a19(x: T?, y: T?): T {
    if (x === y) return x as T // UNCHECKED_CAST
    return y!!
}
fun <T> a20(x: T): T {
    val y: Any? = x
    if (y is String) return y as T // UNCHECKED_CAST
    return x
}
inline fun <reified T> a21(x: Any?): T? {
    if (x is String) return x as T
    return null
}

// Values smart cast to primitives or String, or from platform types.
fun b1(x: Any?) { if (x is Int?) { val c = x as Comparable<Any>? } } // UNCHECKED_CAST
fun b2(x: Any?) { if (x is Int) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b3(x: Any?) { if (x is String) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b4(x: Any?) { if (x is String?) { val c = x as Comparable<Any>? } } // UNCHECKED_CAST
fun b5(x: Any) { if (x is String) { val c = x as Comparable<String> } }
fun b6(x: Any) { if (x is Int) { val c = x as Comparable<Number> } } // UNCHECKED_CAST
fun b7(x: Any) { if (x is CharSequence) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b8(x: Any?) { if (x is Long?) { val c = x as Comparable<Long>? } }
fun b9(x: Any?) { if (x is Long?) { val c = x as Comparable<Int>? } } // UNCHECKED_CAST
fun b10(x: Comparable<*>) { if (x is Int) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b11(x: Any) { if (x is Char) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b12(x: Any) { if (x is Boolean) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b13(x: Any) { if (x is Double) { val c = x as Comparable<Any> } } // UNCHECKED_CAST
fun b14(x: Any?) { if (x is Int) { val c = x as? Comparable<Any> } } // UNCHECKED_CAST
fun b15(x: Any?) { if (x is String) { val c = x as CharSequence } }
fun b16(x: Comparable<Any>) { if (x is Int) { val c = x as Comparable<Any> } }
fun b17(x: Any) { if (x is Comparable<*>) { if (x is Int) { val c = x as Comparable<Int> } } }
fun b18() { val s = System.getProperty("a"); if (s is String) { val c = s as Comparable<Any> } } // UNCHECKED_CAST
fun b19() { val c = System.getProperties().keys.toList() as List<String> } // UNCHECKED_CAST
fun b20() { val c = java.util.ArrayList<Any>() as MutableList<String> } // UNCHECKED_CAST
fun <T> b21(x: Any): T { if (x is Int) return x as T; return x as T } // UNCHECKED_CAST

// Lambdas, anonymous functions and references.
fun c1() = { 1 } as Supplier<Int> // UNCHECKED_CAST
fun c2() = ::c1 as Supplier<Int> // UNCHECKED_CAST
fun c3() = { 1 } as P<Int> // UNCHECKED_CAST
fun c4() = { x: Int -> x } as JF<Int, Int> // UNCHECKED_CAST
fun c5() = String::length as JF<String, Int> // UNCHECKED_CAST
fun c6() = { } as Runnable
fun c7() = { 1 } as Comparable<Int> // UNCHECKED_CAST
fun c8() = { x: Int -> x } as Box<Int> // UNCHECKED_CAST
fun d1() = ::d0 as (Any) -> Int // UNCHECKED_CAST
fun d2() = (fun(s: String) = s.length) as (Any) -> Int // UNCHECKED_CAST
fun d3() = l@{ s: String -> return@l s.length } as (Any) -> Int // UNCHECKED_CAST
fun d4() = { s: String -> s.length } as (Any) -> Int // UNCHECKED_CAST
fun d5() = ::d0 as (String) -> Any
fun d6() = String::length as (Any?) -> Int // UNCHECKED_CAST
fun d7() = (fun(s: String): Int { return s.length }) as (Any) -> Int // UNCHECKED_CAST
fun d8() = l@{ s: String -> if (s.isEmpty()) return@l 0; s.length } as (Any) -> Int // UNCHECKED_CAST
fun d9() = ::d0 as Function1<Any, Int> // UNCHECKED_CAST
fun d10() = ::d0 as kotlin.reflect.KFunction1<Any, Int> // UNCHECKED_CAST
fun d11() = { 1 } as () -> Unit // UNCHECKED_CAST
fun d12() = ::i as () -> Unit // UNCHECKED_CAST
fun d13() = ::dflt as (Int) -> Int // UNCHECKED_CAST
fun d14() = ::va as (Int, Int) -> Int // UNCHECKED_CAST
fun d15() = K(1)::m as (Int) -> Int
fun d16() = ::K as (Int) -> K
fun d17() = K::p as (K) -> Int
fun d18() = K::p as (Any) -> Int // UNCHECKED_CAST
fun d19() = ::i as Function<*>
fun d20() = ::i as kotlin.reflect.KFunction<*>
fun d21() = { x: Int -> x } as (Int) -> Any?
fun d22() = { x: Int -> x } as Any
fun d23() = { x: Int -> x } as Function1<*, *>
fun d24() = P<Int> { 1 } as () -> Int // UNCHECKED_CAST
fun d25() = (fun(): Nothing = throw Exception()) as () -> Int
fun d26() = l@{ x: Int -> if (x > 0) return@l null; "" } as (Int) -> String // UNCHECKED_CAST
fun d27() = { x: Int -> listOf(x) } as (Int) -> List<Any>
fun d28() = Supplier { 1 } as () -> Int // UNCHECKED_CAST
fun d29() = (::i) as () -> Int
fun d30(f: (Int) -> Int) = f as (Any) -> Int // UNCHECKED_CAST
fun d31(f: () -> Int) = f as Supplier<Int> // UNCHECKED_CAST
fun d32() = suspend { 1 } as suspend () -> Any

// Useless casts of lambdas and anonymous functions to their own types.
fun e1() = { it: Int -> it } as (Int) -> Int // USELESS_CAST
fun e2() = { } as () -> Unit // USELESS_CAST
fun e3() = suspend { 1 } as suspend () -> Int // USELESS_CAST
fun e4() = l@{ x: Int -> if (x > 0) return@l null; "" } as (Int) -> String? // USELESS_CAST
fun e5() = ({ x: Int -> x }) as (Int) -> Int // USELESS_CAST
fun e6() = { s: String -> s.length } as String.() -> Int // USELESS_CAST
fun e7() = { s: String, t: Int -> s.length + t } as String.(Int) -> Int // USELESS_CAST
fun e8() = ::i as kotlin.reflect.KFunction0<Int> // USELESS_CAST
fun e9() = K::m as (K, Int) -> Int
fun e10() = K::m as K.(Int) -> Int
fun e11() = (fun(x: Int) = x) as (Int) -> Int // USELESS_CAST
fun e12() = (fun Int.() = this) as Int.() -> Int // USELESS_CAST
fun e13() = (fun Int.() = this) as (Int) -> Int // USELESS_CAST
fun e14() = { x: Int -> } as (Int) -> Unit // USELESS_CAST
fun e15() = l@{ x: Int -> return@l } as (Int) -> Unit // USELESS_CAST
fun e16() = { x: Int -> x } as ((Int) -> Int)?
fun e17() = { x: Int -> x } as? (Int) -> Int // USELESS_CAST
fun e18() = { x: Int -> throw Exception() } as (Int) -> Nothing // USELESS_CAST
fun e19() = { x: Int -> null } as (Int) -> Nothing? // USELESS_CAST
fun e20() = { x: Int -> 1 } as (Int) -> Long // UNCHECKED_CAST
fun e21() = K::p as kotlin.reflect.KProperty1<K, Int> // USELESS_CAST
fun e22() = { x: Int -> if (x > 0) 1 else "" } as (Int) -> Any
fun e23() = { x: Int -> if (x > 0) 1 else 2L } as (Int) -> Comparable<*>

// Values smart cast to null, judged by their declared types.
fun <T, U> f1(x: T?): U? { if (x == null) return x as U; return null } // UNCHECKED_CAST
fun <T> f2(x: T?): T? { if (x == null) return x as T; return null } // UNCHECKED_CAST
fun <T> f3(x: T?): T? { if (x == null) return x as T?; return null }
fun <T> f4(x: Any?): T? { if (x == null) return x as T; return null } // UNCHECKED_CAST
fun <T> f5(x: String?): T? { if (x == null) return x as T; return null } // UNCHECKED_CAST
fun <T> f6(x: String?): T? { if (x == null) return x as T?; return null }
fun <T> f7(x: String?): T? { if (x == null) return x as? T; return null } // UNCHECKED_CAST
fun <T : Any> f8(x: String?): T? { if (x == null) return x as T; return null } // CAST_NEVER_SUCCEEDS
fun <T> f9(x: T): T? { if (x == null) return x as T; return null }
fun <T, U> f10(x: T): U? { if (x == null) return x as U; return null } // UNCHECKED_CAST
fun <T> f11(x: T?): T? { if (x === null) return x as T; return null } // UNCHECKED_CAST
fun <T> f12(x: T?): T? { x ?: return x as T; return null } // UNCHECKED_CAST
