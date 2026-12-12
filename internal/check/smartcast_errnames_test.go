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
