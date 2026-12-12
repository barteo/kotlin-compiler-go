package check

import (
	"strings"
	"testing"
)

// TestStrayErrorNames checks code that kotlinc 2.5.0 compiles, or
// rejects only for the errors listed, where kc reported errors kotlinc
// doesn't (bench/results/diagnostics-stray.tsv).
func TestStrayErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"smart-cast property of function type invoked", `
class A(val x: (String.() -> Unit)?, val y: ((String) -> Int)?, val z: (() -> Unit)?)
fun test(a: A) {
    if (a.x != null) a.x("")
    if (a.y != null) a.y("")
    if (a.z != null) a.z()
    a.z()
}
`, []string{"7:UNSAFE_IMPLICIT_INVOKE_CALL"}},
		{"local extension levels", `
fun test() {
    fun Int.foo(): Int = 1
    if (true) {
        fun Long.foo(): String = "2"
        val x: Int = 2.foo()
        val y: String = 2L.foo()
    }
}
`, nil},
		{"closest corresponding supertype", `
interface X<T>
interface A : X<String>
interface B : A, X<Int>
fun foo(x: B) {
    val y: X<Int> = x
}
`, []string{"4:INCONSISTENT_TYPE_PARAMETER_VALUES"}},
		{"or with a right side that ends false", `
fun t1(foo: Any?) {
    foo == null || foo !is String && throw Exception()
    val k: String? = foo
}
fun t2(foo: Any?) {
    foo == null || foo !is String? && throw Exception()
    val k: String? = foo
}
fun t3(foo: Any?) {
    foo is String && foo.length > 0 || return
    val k: String = foo
}
`, nil},
		{"literal false still smart-casts", `
interface A { fun foo() }
fun t(x: Any) {
    if (x is A && false) x.foo()
    if (false && x is A) x.foo()
}
`, []string{"5:UNRESOLVED_REFERENCE"}},
		{"InlineOnly type parameter bounds", `
@Suppress("INVISIBLE_REFERENCE")
@kotlin.internal.InlineOnly
inline fun <C, R> C.ifEmpty2(f: () -> R): R where C : Collection<*>, C : R = if (isEmpty()) f() else this
fun <A, B> g() where A : B, A : Comparable<A> {}
`, []string{"5:BOUNDS_NOT_ALLOWED_IF_BOUNDED_BY_TYPE_PARAMETER"}},
		{"star import of a package of packages", `
import java.*
import nope.*
`, []string{"3:UNRESOLVED_IMPORT"}},
		{"same capture through a Java method", `
import java.util.concurrent.atomic.AtomicReference
fun f(r: AtomicReference<*>, s: AtomicReference<*>) {
    r.set(r.get())
    r.set(s.get())
}
`, []string{"5:ARGUMENT_TYPE_MISMATCH"}},
		{"Object's own members of a class that names Object", `
class A : Object() {
    protected override fun clone(): Any = this
    fun f() = notifyAll()
}
interface I : Object
class B
fun g(a: A, i: I, b: B) { a.notify(); i.wait(); b.notify() }
`, []string{"6:INTERFACE_WITH_SUPERCLASS", "8:UNRESOLVED_REFERENCE"}},
		{"explicit receiver invoking an implicit receiver's extension property", `
class A
class B
class C
val A.foo: B.() -> Unit get() = {}
class D {
    val B.bar: C.() -> Unit get() = {}
}
fun test(a: A, b: B, c: C, d: D) {
    with(a) { b.foo() }
    with(d) { with(b) { c.bar() } }
    with(d) { with(b) { with(c) { bar() } } }
    with(b) { a.foo() }
}
`, []string{"13:NO_VALUE_FOR_PARAMETER"}},
		{"import of an enum's entries", `
import MyEnum.entries
enum class MyEnum { A }
val entries = "local str"
fun test() {
    val l: List<MyEnum> = entries
    val s: String = entries
}
`, []string{"7:INITIALIZER_TYPE_MISMATCH"}},
		{"callable reference whose member's result misses the expected type", `
fun expectString(f: () -> String) {}
fun foo(): String = ""
class A {
    fun foo(): Int = 0
    fun test() { expectString(::foo) }
}
fun A.bar(): String = ""
class B { fun bar(): Int = 0 }
fun B.bar(): String = ""
val r: (B) -> String = B::bar
val s: (B) -> Int = B::bar
`, nil},
		{"inner class constructors of implicit receivers and companions", `
open class Outer<E> { inner class Inner<F> }
class A {
    companion object : Outer<String>()
    fun foo() { val y: Outer<String>.Inner<Char> = Inner<Char>() }
}
class B { inner class Inner }
fun B.main() { val r = ::Inner }
fun Int.main() { ::Inner }
class C {
    inner class Inner
    companion object { fun Inner(x: String) {} }
}
fun foo() {
    C.Inner("")
    C.Inner()
}
`, []string{"16:NO_VALUE_FOR_PARAMETER", "9:UNRESOLVED_REFERENCE"}},
		{"references of String's constructor and the written receiver's extension", `
interface IA
interface IB : IA
fun IA.extFun(x: IB) {}
fun IB.extFun(x: IA) {}
val sRef = ::String
val s: String = sRef()
val e: IB.(IB) -> Unit = IA::extFun
val f: IB.(IB) -> Unit = IB::extFun
`, []string{"9:OVERLOAD_RESOLUTION_AMBIGUITY"}},
		{"smart cast in the arguments after a lambda argument that assigns the var", `
fun foo(x: Int, y: Any?, z: Int) {}
fun bar(x: Int, y: Any?, z: Int) {}
fun bar(x: Int, y: Any?, z: Long) {}
fun <T> gen(x: Int, y: Any?, z: T) {}
fun t1(x0: String?) { var x = x0; if (x != null) foo(x.length, { x = null }, x.length) }
fun t2(x0: String?) { var x = x0; if (x != null) bar(x.length, { x = null }, x.length) }
fun t3(x0: String?) { var x = x0; if (x != null) gen(x.length, { x = null }, x.length) }
fun t4(x0: String?) { var x = x0; if (x != null) foo(x.length, run { x = null }, x.length) }
`, []string{"9:SMARTCAST_IMPOSSIBLE"}},
		{"property delegated to an object expression with operators", `
import kotlin.reflect.KProperty
class Holder {
    var delegated by object {
        operator fun getValue(thisRef: Any?, desc: KProperty<*>) = "test"
        operator fun setValue(thisRef: Any?, desc: KProperty<*>, value: String) {}
    }
}
val top by object { operator fun getValue(thisRef: Any?, desc: KProperty<*>): Int = 4 }
`, nil},
		{"lambda result fitting a marked and an unmarked overload", `
@file:OptIn(kotlin.experimental.ExperimentalTypeInference::class)
interface A
interface B
interface C : A, B
@OverloadResolutionByLambdaReturnType
fun foo(f: () -> A): Int = 1
fun foo(f: () -> B): String = "s"
@OverloadResolutionByLambdaReturnType
fun bar(f: () -> A): Int = 1
@OverloadResolutionByLambdaReturnType
fun bar(f: () -> B): String = "s"
fun test(c: C) {
    val x: String = foo { c }
    bar { c }
}
`, []string{"15:OVERLOAD_RESOLUTION_AMBIGUITY"}},
		{"protected member of the dispatch receiver in an extension of its superclass", `
open class K<S>(val tag: S) { protected fun kb(): S = tag }
class KSub : K<String>("sub") {
    fun K<Int>.use(): String = kb()
    fun K<Int>.kb(x: Int): Int = x
    fun K<Int>.use2(): String = kb()
}
`, nil},
		{"is check of a projected subject's subclass", `
sealed class SG<T> {
    class O1<T>(val p1: Int) : SG<T>()
    class O2<T>(val p2: Int) : SG<T>()
}
open class Base<T>
class Sub<T> : Base<T>()
class Pair2<A, B> : Base<A>()
class Fixed : Base<String>()
interface Src<out T>
class SrcImpl<T> : Src<T>
fun t(i2: SG<out CharSequence>, i3: SG<in String>, b: Base<out Number>, s: Src<Number>, s2: Src<out Number>) {
    if (i2 is SG.O2<CharSequence>) println(i2.p2)
    if (i2 is SG.O2<in CharSequence>) println(i2.p2)
    if (i2 is SG.O2<out CharSequence>) println(i2.p2)
    if (i2 is SG.O2<String>) println(i2.p2)
    if (i3 is SG.O1<String>) println(i3.p1)
    if (i3 is SG.O1<Any>) println(i3.p1)
    if (b is Sub<Number>) println(b)
    if (b is Sub<Int>) println(b)
    if (b is Pair2<Number, String>) println(b)
    if (s is SrcImpl<Number>) println(s)
    if (s is SrcImpl<Int>) println(s)
    if (s2 is SrcImpl<Number>) println(s2)
}
`, []string{"16:CANNOT_CHECK_FOR_ERASED", "18:CANNOT_CHECK_FOR_ERASED", "20:CANNOT_CHECK_FOR_ERASED", "21:CANNOT_CHECK_FOR_ERASED", "23:CANNOT_CHECK_FOR_ERASED"}},
		{"is check of a projected subject's own class", `
open class Base<T>
class Sub<T> : Base<T>()
fun f(list: MutableList<out Any?>, b: Base<out Number>, a: Any, c: Collection<out Number>) {
    if (list is ArrayList<Any?>) println(1)
    if (list is MutableList<Any?>) println(2)
    if (b is Base<Number>) println(3)
    if (b is Sub<Number>) println(4)
    if (a is Base<out Number>) { if (a is Sub<Number>) println(5) }
    if (c is MutableList<Number>) println(6)
    if (c is ArrayList<Number>) println(7)
}
`, []string{"6:CANNOT_CHECK_FOR_ERASED", "7:CANNOT_CHECK_FOR_ERASED", "9:CANNOT_CHECK_FOR_ERASED"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkErrorNames(t, tc.src), " ")
			if want := strings.Join(tc.want, " "); got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}
