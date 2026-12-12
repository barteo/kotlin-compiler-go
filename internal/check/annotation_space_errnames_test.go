package check

import (
	"slices"
	"testing"
)

// TestAnnotationArgsAfterSpace checks that an annotation's arguments are
// taken after a space or a newline, as kotlinc takes them, and that the
// arguments an annotation has no parameter for are still resolved.
func TestAnnotationArgsAfterSpace(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want []string
	}{
		{`annotation class A(val s: String)
@A ("x") fun f() {}
fun g(x: Int) {
    @A ("y") val y = x
    val z = @A ("q") y
}`, []string{"5:WRONG_ANNOTATION_TARGET"}},
		{`annotation class A(val s: String)
@A
("x") fun f() {}`, nil},
		{`annotation class A(val s: String)
@A (1) fun f() {}`, []string{"2:ARGUMENT_TYPE_MISMATCH"}},
		{`annotation class B
fun f() {
    @B (first, second) val x = 1
}`, []string{"3:TOO_MANY_ARGUMENTS", "3:TOO_MANY_ARGUMENTS", "3:UNRESOLVED_REFERENCE", "3:UNRESOLVED_REFERENCE"}},
		{`annotation class C(val s: String)
@C(s = "", t = missing) fun f() {}`, []string{"2:NAMED_PARAMETER_NOT_FOUND", "2:UNRESOLVED_REFERENCE"}},
	} {
		if got := checkErrorNames(t, tc.src); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\ngot  %v\nwant %v", tc.src, got, tc.want)
		}
	}
}
