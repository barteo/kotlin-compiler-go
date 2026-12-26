package check

import (
	"slices"
	"testing"
)

// TestSameCaptureErrorNames checks the arguments read from the same
// stable receiver as the member they are passed to, which K2 captures
// once and kotlinc 2.5.0 accepts, and those of another capture, which it
// rejects.
func TestSameCaptureErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"star, out and in projections", `
class Box<T>(var v: T) { fun get(): T = v; fun set(x: T) { v = x } }
fun <T> Box<T>.roundTrip() = set(get())
fun a(b: Box<*>) { b.set(b.get()); b.roundTrip(); b.let { it.set(it.get()) }; with(b) { set(get()) } }
fun o(b: Box<out Number>) { b.set(b.get()) }
fun i(b: Box<in Int>) { b.set(1); b.set(b.get()) }
fun l(l: MutableList<*>, a: Array<*>) { l.add(l[0]); l[0] = l[1]; a[0] = a[1] }
`, nil},
		{"other captures", `
class Box<T>(var v: T) { fun get(): T = v; fun set(x: T) { v = x } }
fun hb(): Box<*> = Box(1)
fun s(b: Box<*>) { val x = b.get(); b.set(x) }
fun h() { hb().set(hb().get()) }
fun <T> pair(a: Box<T>, b: Box<T>) {}
fun p(b: Box<*>) { pair(b, b) }
fun i(b: Box<in Int>, c: Box<in Int>) { b.set(c.get()) }
`, []string{"4:43:MEMBER_PROJECTED_OUT", "5:20:MEMBER_PROJECTED_OUT", "7:28:ARGUMENT_TYPE_MISMATCH", "8:47:ARGUMENT_TYPE_MISMATCH"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrors(t, tc.src, true)
			if !slices.Equal(got, tc.want) {
				t.Errorf("errors\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}
