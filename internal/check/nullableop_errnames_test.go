package check

import (
	"slices"
	"testing"
)

// TestNullableOperatorExtensions checks that operator extensions of
// nullable receivers are found where kotlinc finds them: x[i]++ on an
// element of type Int? calls Int?.inc(), and f() on a nullable function
// type calls an invoke extension of it, not UNSAFE_IMPLICIT_INVOKE_CALL.
func TestNullableOperatorExtensions(t *testing.T) {
	src := `
operator fun <T> MutableList<T>?.set(t: Int, w: Any?) {}
operator fun <T> List<T>?.get(t: Int): T? = this?.get(t)
operator fun Int?.inc(): Int = 1
operator fun (() -> Unit)?.invoke() {}

fun f(l: MutableList<Int>?, q: (() -> Unit)?, ll: MutableList<MutableList<Int>>?, r: (() -> Int)?) {
    l[0]++
    q()
    ll[0][0]++
    r()
}
`
	got := checkErrorNamesWith(t, src, Options{})
	want := []string{"11:UNSAFE_IMPLICIT_INVOKE_CALL"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
