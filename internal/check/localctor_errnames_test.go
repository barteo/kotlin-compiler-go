package check

import (
	"slices"
	"testing"
)

// TestLocalClassCtorGivesWay checks that a local class none of whose
// constructors takes a call gives way to a class further out that does,
// as K2 goes on to the next level of scope (KT-66453).
func TestLocalClassCtorGivesWay(t *testing.T) {
	got := checkErrorNames(t, `class X(x: String) {
    companion object { operator fun invoke() {} }
}
class Z(s: String)
fun test() {
    class X(y: Int)
    X("")
    X(1)
    X()
    class Z(i: Int)
    Z("")
    Z(true)
}`)
	if want := []string{"12:ARGUMENT_TYPE_MISMATCH"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
