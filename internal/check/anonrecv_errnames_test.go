package check

import (
	"slices"
	"testing"
)

// TestAnonymousFunctionReceiverParam checks that an anonymous function
// with a receiver takes the first parameter of a function type without
// one as its receiver, as K2 does, and that the errors of one that
// doesn't fit are named by where it is.
func TestAnonymousFunctionReceiverParam(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want []string
	}{
		{`fun <K> id(x: K): K = x
class W(val f: (Int) -> Int)
fun take(f: (Int, String) -> Int) = f(1, "ab")
val w = W(fun Int.(): Int = this + 1)
val i: (Int) -> Int = id(fun Int.(): Int = this * 2)
val v: (Int) -> Int = fun Int.(): Int = this * 3
val t = take(fun Int.(s: String): Int = this + s.length)`, nil},
		{`fun runWithA(block: context(String) () -> Unit) {}
fun runWithB(block: context(String) (Int) -> Unit) {}
fun test() {
    runWithA(fun String.() {})
    runWithB(fun String.(i: Int) { length + i })
    runWithA(fun () {})
}`, []string{"6:ARGUMENT_TYPE_MISMATCH"}},
		{`fun take(f: (Any) -> Int) = 1
fun take0(f: () -> Int) = 1
val a = take(fun String.(): Int = length)
val b = take0(fun Int.(): Int = this)
val c: (String) -> Int = fun Int.(): Int = this
fun r(): () -> Int = fun Int.(): Int = this`, []string{"3:ARGUMENT_TYPE_MISMATCH", "4:ARGUMENT_TYPE_MISMATCH", "5:INITIALIZER_TYPE_MISMATCH", "6:RETURN_TYPE_MISMATCH"}},
	} {
		if got := checkErrorNames(t, tc.src); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\ngot  %v\nwant %v", tc.src, got, tc.want)
		}
	}
}
