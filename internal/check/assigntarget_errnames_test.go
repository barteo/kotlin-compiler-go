package check

import (
	"slices"
	"testing"
)

// TestFunctionAssignTarget checks a plain assignment to a function's
// name, x.f = v: as K2, the call x.f() it reads as, with its errors, a
// function call expected and a variable expected, and the value checked
// against the call's type; and to a built-in val, s.length = v, a val
// reassigned (testsWithStdLib/pcla/unsafeAssignment.kt).
func TestFunctionAssignTarget(t *testing.T) {
	got := checkErrorNames(t, `class C { fun f() {}; fun g(i: Int) = i }
fun h(s: String?, t: String, c: C?, d: C) {
    t.trim = 1
    c.f = 1
    d.g = 1
    s.length = 2
    t.length = 2
    t.hashCode = 3
}
`)
	want := []string{
		"3:ASSIGNMENT_TYPE_MISMATCH",
		"3:FUNCTION_CALL_EXPECTED",
		"3:VARIABLE_EXPECTED",
		"4:ASSIGNMENT_TYPE_MISMATCH",
		"4:FUNCTION_CALL_EXPECTED",
		"4:UNSAFE_CALL",
		"4:VARIABLE_EXPECTED",
		"5:FUNCTION_CALL_EXPECTED",
		"5:NO_VALUE_FOR_PARAMETER",
		"5:VARIABLE_EXPECTED",
		"6:UNSAFE_CALL",
		"6:VAL_REASSIGNMENT",
		"7:VAL_REASSIGNMENT",
		"8:FUNCTION_CALL_EXPECTED",
		"8:VARIABLE_EXPECTED",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestTypeParamDelegate checks a delegate of a type parameter's type: as
// K2, the library's getValue operators don't apply to it, where a class
// type has none (testsWithStdLib/pcla/unsafeAssignmentExtra.kt).
func TestTypeParamDelegate(t *testing.T) {
	got := checkErrorNames(t, `fun f1(a: Any) { val x by a }
fun <T : Any> f2(a: T) { val x by a }
`)
	want := []string{
		"1:DELEGATE_SPECIAL_FUNCTION_MISSING",
		"2:DELEGATE_SPECIAL_FUNCTION_NONE_APPLICABLE",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
