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
