package check

import (
	"slices"
	"testing"
)

// TestIntersectionErrorNames checks the uses that only K2's intersection
// types make valid, and the errors kotlinc 2.5.0 still reports of them.
func TestIntersectionErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		// x of T after x is String and x is A is a String & A & T: each
		// one's members, and still a T.
		{"a type parameter's value checked twice", `
interface A { fun a() = "a" }
fun <T> f(x: T): List<T> {
    if (x is CharSequence && x is A) {
        x.length
        x.a()
        return listOf(x)
    }
    if (x is A && x is String) {
        val n: Int = x.length
        val s: String = x
        val t: T = x
        val i: Int = x
    }
    return emptyList()
}
`, []string{"13:22:INITIALIZER_TYPE_MISMATCH"}},
		// b.get() of a Box<String> cast to Box<Int> is a String & Int.
		{"a member's result through two instances of its class", `
class Box<T>(val v: T) { fun get(): T = v }
@Suppress("UNCHECKED_CAST")
fun f(b: Box<String>) {
    b as Box<Int>
    val i: Int = b.get()
    val s: String = b.get()
    val l: Long = b.get()
    val p: Int = b.v
}
`, []string{"8:21:INITIALIZER_TYPE_MISMATCH"}},
		// A Java member's result through Class<T> & Class<B> is a
		// flexible (T & B)!, still a T (smartcastBetweenClassAndTypeParameter.kt).
		{"a Java member's result through two instances", `
open class A
class B : A()
fun <T : A> create(c: Class<T>): T {
    val obj = when (c) {
        B::class.java -> B()
        else -> throw Exception()
    }
    val r = c.cast(obj)
    return r
}
`, nil},
		// T of fun <T : Foo> f(...): T? for a Bar? is a Foo & Bar: a
		// lambda taking a T sees both's members.
		{"a variable fixed from above and its bound", `
interface Foo { fun foo() = "foo" }
interface Bar { fun bar() = "bar" }
fun <T : Foo> build(init: T.() -> Unit): T? = null
fun <T : Foo> withIt(f: (T) -> Unit): T? = null
fun <T : Foo> foo(): T? = null
fun <T> id(x: T): T = x
fun f() {
    val b: Bar? = build { foo() + bar() }
    val c: Bar? = withIt { it.foo() + it.bar() }
    val d: Bar? = id(foo())
    val e: Bar? = withIt { val s: Int = it }
}
`, []string{"12:41:INITIALIZER_TYPE_MISMATCH"}},
		// A delegate's operators are called on its own type: getValue of
		// a ReadOnlyProperty<Problem, CharSequence & Int> returns an Int
		// (typeParameters/kt42472.kt).
		{"a delegate of an intersection's type argument", `
import kotlin.reflect.KProperty
fun interface ReadOnlyProperty<in T, out V> {
    operator fun getValue(thisRef: T, property: KProperty<*>): V
}
class Problem {
    val variable: Int by delegate()
    fun <T : CharSequence> delegate() = null as ReadOnlyProperty<Problem, T>
}
`, nil},
		// Two unrelated classes after an interface: A & B & C.
		{"an intersection with two unrelated classes", `
interface A
open class B { fun b() = 1 }
open class C { fun c() = 2 }
fun f(x: Any) {
    if (x is A && x is B && x is C) {
        x.b() + x.c()
        val a: A = x
    }
}
`, nil},
		// A nullable value identical to one that isn't null isn't null:
		// a of a === b is a Box<Int> & Box<String>, its get() both.
		{"identity with a value that isn't null", `
class Box<T>(val v: T) { fun get(): T = v }
fun f(a: Box<Int>?, b: Box<String>) {
    if (a === b) { val s: String = a.get(); val i: Int = a.get() }
    if (b == a) { a.get() }
}
fun g(a: Box<Int>?, b: Box<String>?) { if (a === b) a.get() }
`, []string{"7:55:UNSAFE_CALL"}},
		// A function type is a component too: x() of a () -> Int after x
		// is A, and a.a() after a is Function1<*, *> too. A CharSequence
		// component's get, its JVM charAt, is still an index. The erased
		// check and the impossible one are K2's errors.
		{"an intersection with a function type or a CharSequence", `
interface A { fun a() = 1 }
fun f(x: () -> Int, y: (Int) -> Int, z: Any, s: CharSequence): Int {
    if (x is A) x() + x.a()
    if (y is A) y(1) + y.a()
    if (z is Function0<*> && z is A) z()
    if (z is A && z is Function1<*, *>) z.a()
    if (z is CharSequence && z is A) z[0] + z.a()
    if (s is A) s[0] + s.a()
    if (z is (Int) -> String) z(1)
    return 0
}
fun <T : A> g(x: T) = if (x is Function0<*>) x() to x.a() else null
fun h(a: Array<String>) = a is A
`, []string{"10:14:CANNOT_CHECK_FOR_ERASED", "14:29:IMPOSSIBLE_IS_CHECK_ERROR"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrors(t, tc.src, true)
			if !slices.Equal(got, tc.want) {
				t.Errorf("errors\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}
