package check

import (
	"slices"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
)

// TestWrappedLHSErrorNames checks the errors of assignments whose targets
// are wrapped in parentheses, labels or annotations with
// ForbidParenthesizedLhsInAssignments, as kotlinc 2.5 reports them: x = v
// and x++ are WRAPPED_LHS_IN_ASSIGNMENT_ERROR, whatever else the line
// has, and x += v only calls x.plusAssign(v), unresolved where the value
// has none.
func TestWrappedLHSErrorNames(t *testing.T) {
	opts := Options{Features: langfeat.Set(0).With(langfeat.ForbidParenthesizedLhsInAssignments, true)}
	src := `
@Target(AnnotationTarget.EXPRESSION) @Retention(AnnotationRetention.SOURCE) annotation class A

class B { var a: Int = 0 }

fun test(list: MutableList<MutableList<Int>>, m: MutableMap<Int, Int>, b: B?) {
    var x = ""
    var i = 1
    (x) = ""
    (x) += ""
    (i)++
    l@ i = 2
    @A i = 3
    (i as Int) = 4
    B().apply { (a) = 1 }
    (list[0]) += 20
    (m[1]) = 3
    i = 5
    i += 1
    (b?.a) = 6
}
`
	got := checkErrorNamesWith(t, src, opts)
	want := []string{
		"10:UNRESOLVED_REFERENCE",
		"11:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"12:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"13:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"14:VARIABLE_EXPECTED",
		"14:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"15:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"17:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"20:VARIABLE_EXPECTED",
		"20:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
		"9:WRAPPED_LHS_IN_ASSIGNMENT_ERROR",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// Without the feature, the same targets are only warned of. A
	// parenthesized safe call is no variable either way.
	want = []string{"14:VARIABLE_EXPECTED", "20:VARIABLE_EXPECTED"}
	if got := checkErrorNamesWith(t, src, Options{}); !slices.Equal(got, want) {
		t.Errorf("without the feature: got %q, want %q", got, want)
	}
}
