package check

import (
	"slices"
	"strings"
	"testing"
)

// TestUnstableSmartCastErrorNames checks the errors of uses that only a
// smart cast K2 records but doesn't apply would make valid, as kotlinc
// 2.5.0 reports them: SMARTCAST_IMPOSSIBLE, at the start of the value,
// for a property that isn't stable passed, returned, called or operated
// on, also through another such property, and
// SMARTCAST_IMPOSSIBLE_ON_IMPLICIT_INVOKE_RECEIVER for one invoked. An
// assignment ends such a smart cast, and records none.
func TestUnstableSmartCastErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"argument", `
class Box(var item: String?)
fun expectString(it: String) {}
fun myRun(block: () -> Unit) {}
fun Box.test(b: Box) {
    val other = Box("")
    myRun {
        if (item != null) {
            expectString(item)
            other.item = null
            expectString(item)
            this.item = null
            expectString(item)
        }
    }
    if (b.item != null) expectString(b.item)
    b.item = "xyz"
    expectString(b.item)
}
`, []string{
			"9:26:SMARTCAST_IMPOSSIBLE", "11:26:SMARTCAST_IMPOSSIBLE", "13:26:ARGUMENT_TYPE_MISMATCH",
			"16:38:SMARTCAST_IMPOSSIBLE", "18:18:ARGUMENT_TYPE_MISMATCH",
		}},
		{"return and receiver", `
class Mutable(var y: String?) {
    fun foo(): String {
        if (y != null) return y
        return ""
    }
}
data class Data(val x: Int?)
class C(var x: Int?)
fun test(pair: Pair<String?, Data>, b: C) {
    if (pair.second.x != null) pair.second.x.inc()
    if (b.x != null) b.x.inc()
}
`, []string{"4:31:SMARTCAST_IMPOSSIBLE", "11:32:SMARTCAST_IMPOSSIBLE", "12:22:SMARTCAST_IMPOSSIBLE"}},
		{"operators", `
class C(var n: Int?)
fun test(c: C) {
    if (c.n != null) c.n * 2
    if (c.n != null) c.n < 2
}
`, []string{"4:22:SMARTCAST_IMPOSSIBLE", "5:22:SMARTCAST_IMPOSSIBLE"}},
		{"implicit invoke", `
class KlassA(arg: (() -> Unit)?) {
    var func: (() -> Unit)? = arg
    init {
        if (func != null) {
            func()
        }
        func = {}
        func()
    }
}
interface SomeInterface {
    val interfaceMethod: (() -> Int)?
}
fun someFun(someInterface: SomeInterface) {
    if (someInterface.interfaceMethod != null) {
        someInterface.interfaceMethod()
    }
}
`, []string{
			"6:13:SMARTCAST_IMPOSSIBLE_ON_IMPLICIT_INVOKE_RECEIVER", "9:9:UNSAFE_IMPLICIT_INVOKE_CALL",
			"17:23:SMARTCAST_IMPOSSIBLE_ON_IMPLICIT_INVOKE_RECEIVER",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkErrors(t, tc.src, true), " ")
			if want := strings.Join(slices.Sorted(slices.Values(tc.want)), " "); got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

// TestInPlaceLambdaAliases checks that, as in K2, a local assigned a
// stable value in a lambda called exactly or at least once holds its
// value after the call, and a smart cast of either is one of the other,
// but not after a lambda that may not run or may run at any time, one
// that may return before the assignment, or of its own parameter.
func TestInPlaceLambdaAliases(t *testing.T) {
	src := `
import kotlin.contracts.*
class C(val x: Int)
@OptIn(ExperimentalContracts::class)
inline fun atMost(f: () -> Unit) { contract { callsInPlace(f, InvocationKind.AT_MOST_ONCE) }; f() }
@OptIn(ExperimentalContracts::class)
inline fun atLeast(f: () -> Unit) { contract { callsInPlace(f, InvocationKind.AT_LEAST_ONCE) }; f() }
fun later(f: () -> Unit) {}
fun t1(a: Any?) { var d: Any? = null; run { d = a }; if (d is C) a.x }
fun t2(a: Any?) { val d: Any?; run { d = a }; if (a is C) d.x }
fun t3(a: Any?) { var d: Any? = null; atLeast { d = a }; if (d is C) a.x }
fun t4(a: Any?, b: Any?) { var d: Any? = null; if (b == a.also { d = b }) { if (d is C) b.x } }
fun t5(a: Any?) { var d: Any? = null; atMost { d = a }; if (d is C) a.x }
fun t6(a: Any?) { var d: Any? = null; later { d = a }; if (d is C) a.x }
fun t7(a: Any?) { var d: Any? = null; listOf(1).forEach { d = a }; if (d is C) a.x }
fun t8(a: Any?) { var d: Any? = null; a.let { d = it }; if (d is C) a.x }
fun t9(a: Any?, b: Boolean) { var d: Any? = null; run { if (b) return@run; d = a }; if (d is C) a.x }
fun t10(a: Any?) { var d: Any? = null; run { d = a; d = null }; if (d is C) a.x }
fun t11(a: Any?) { var d: Any? = null; run { d = a }; d = null; if (d is C) a.x }
`
	want := []string{
		"13:71:UNRESOLVED_REFERENCE", "14:70:UNRESOLVED_REFERENCE", "15:82:UNRESOLVED_REFERENCE",
		"16:71:UNRESOLVED_REFERENCE", "17:99:UNRESOLVED_REFERENCE", "18:79:UNRESOLVED_REFERENCE",
		"19:79:UNRESOLVED_REFERENCE",
	}
	got := strings.Join(checkErrors(t, src, true), " ")
	if want := strings.Join(slices.Sorted(slices.Values(want)), " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestAssignedEntryWhen checks that, as in K2's flow, a when over a local
// assigned an enum entry, or declared with one and no type, needn't cover
// the other entries, nor null, also through a val that holds its value,
// but needs them after another value is assigned, after branches that
// assign different entries, of a Boolean constant, and of a local whose
// type is given.
func TestAssignedEntryWhen(t *testing.T) {
	src := `
enum class MyEnum { A, B, C }
sealed interface S { object A : S; object B : S; object C : S }
fun w1(i: MyEnum): Int {
    var x: MyEnum = i
    x = MyEnum.B
    return when (x) {
        MyEnum.B -> 2
    }
}
fun w2(i: MyEnum): Int {
    var x: MyEnum = i
    x = MyEnum.B
    return when (x) {
        MyEnum.A -> 2
        MyEnum.C -> 2
    }
}
fun w3(i: MyEnum): Int {
    val x: MyEnum = MyEnum.B
    return when (x) {
        MyEnum.B -> 2
    }
}
fun w4(i: S): Int {
    var x: S = i
    x = S.B
    return when (x) {
        S.B -> 2
    }
}
fun w5(i: MyEnum, b: Boolean): Int {
    var x: MyEnum = i
    if (b) x = MyEnum.B else x = MyEnum.C
    return when (x) {
        MyEnum.B -> 2
        MyEnum.C -> 2
    }
}
fun w6(i: MyEnum): Int {
    var x = MyEnum.B
    return when (x) {
        MyEnum.B -> 2
    }
}
fun u1(c: Boolean): Int {
    var b = c
    b = true
    return when (b) { true -> 1 }
}
fun u2(): Int {
    val x = MyEnum.B
    return when (x) { MyEnum.B -> 2 }
}
fun u3(): Int {
    var x: MyEnum = MyEnum.B
    return when (x) { MyEnum.B -> 2 }
}
fun u4(i: MyEnum): Int {
    var x = i
    x = MyEnum.B
    val y = x
    return when (y) { MyEnum.B -> 2 }
}
fun u5(i: MyEnum): Int {
    var x = i
    x = MyEnum.B
    x = i
    return when (x) { MyEnum.B -> 2 }
}
fun u6(i: MyEnum?): Int {
    var x = i
    x = MyEnum.B
    return when (x) { MyEnum.B -> 2 }
}
fun u7(i: MyEnum): Int {
    var x = i
    x = MyEnum.B
    run { }
    return when (x) { MyEnum.B -> 2 }
}
fun u8(x: MyEnum): Int {
    if (x == MyEnum.A) return 1
    val y = x
    return when (y) { MyEnum.B -> 2; MyEnum.C -> 3 }
}
`
	want := []string{"14:12:NO_ELSE_IN_WHEN", "21:12:NO_ELSE_IN_WHEN", "35:12:NO_ELSE_IN_WHEN", "49:12:NO_ELSE_IN_WHEN", "57:12:NO_ELSE_IN_WHEN", "69:12:NO_ELSE_IN_WHEN"}
	got := strings.Join(checkErrors(t, src, true), " ")
	if want := strings.Join(slices.Sorted(slices.Values(want)), " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestIdentitySmartCastTypeParams checks the smart casts that x === y
// (and !==, and == of a String) gives a value of a type parameter's type,
// or gives a value from one, as kotlinc 2.5.0 does: unless both sides'
// types are marked nullable, x is also of y's type, nullable if y's is
// marked so and x may be null.
func TestIdentitySmartCastTypeParams(t *testing.T) {
	src := `
fun <T, U> f1(x: T, y: U) { if (x === y) { val u: U = x } }
fun <T, U> f2(x: T?, y: U) { if (x === y) { val u: U = x } }
fun <T, U> f3(x: T, y: U?) { if (x === y) { val u: U? = x } }
fun <T, U> f4(x: T, y: U?) { if (x === y) { val u: U = x } }
fun <T, U> f5(x: T?, y: U?) { if (x === y) { val u: U? = x } }
fun <T : Any, U : Any> f6(x: T, y: U) { if (x === y) { val u: U = x } }
fun <T : Any, U> f7(x: T, y: U) { if (x === y) { val u: U = x } }
fun <T, U : Any> f8(x: T, y: U) { if (x === y) { val u: U = x } }
fun <T> f9(x: Any?, y: T) { if (x === y) { val u: T = x } }
fun <T> f10(x: Any, y: T) { if (x === y) { val u: T = x } }
fun <T> f11(x: T, y: String?) { if (x === y) { val u: String? = x } }
fun <T> f12(x: T, y: String) { if (x === y) { val u: String = x } }
fun f13(x: Any?, y: String?) { if (x === y) { val u: String? = x } }
fun <T, U> g1(x: T, y: U) { if (x == y) { val u: U = x } }
fun <T> g2(x: T, y: String) { if (y == x) { val u: String = x } }
fun <T> g3(x: T, y: String?) { if (y == x) { val u: String? = x } }
fun <T> g4(x: Any?, y: T) { if (x !== y) else { val u: T = x } }
fun <T, U> h4(x: T, y: U?) { if (x === y) { val t: T = x; val u: U? = x } }
fun <T> h11(x: T, y: String?) { if (x === y) { val t: T = x; val u: String? = x; x?.length } }
fun <T> h12(x: T, y: String) { if (x === y) { val t: T = x; val u: String = x; x.length } }
fun <T : Any> h15(x: T, y: String?) { if (x === y) { val t: T = x; x.length } }
fun <T, U> h16(x: T?, y: U) { if (x === y) { val t: T? = x; val u: U = x } }
`
	want := []string{"5:56:INITIALIZER_TYPE_MISMATCH", "6:58:INITIALIZER_TYPE_MISMATCH", "14:64:INITIALIZER_TYPE_MISMATCH", "15:54:INITIALIZER_TYPE_MISMATCH"}
	got := strings.Join(checkErrors(t, src, true), " ")
	if want := strings.Join(slices.Sorted(slices.Values(want)), " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
