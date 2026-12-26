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
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrors(t, tc.src, true)
			if !slices.Equal(got, tc.want) {
				t.Errorf("errors\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}
