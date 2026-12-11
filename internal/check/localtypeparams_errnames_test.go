package check

import (
	"strings"
	"testing"
)

// TestLocalTypeParamsErrorNames checks the errors of the reads of a local
// variable that declares type parameters, as kotlinc 2.5.0 reports them:
// nothing infers them, so each read, called or not, is
// CANNOT_INFER_PARAMETER_TYPE for each of them.
func TestLocalTypeParamsErrorNames(t *testing.T) {
	src := `
fun main() {
    val <T> passIt = { t: T -> t }
    passIt(1)
    val <T, U> v = 1
    v.inc()
    val <T> g = { 1 }
    g()
}
`
	want := []string{
		"3:27:UNRESOLVED_REFERENCE", "3:9:LOCAL_VARIABLE_WITH_TYPE_PARAMETERS",
		"4:5:CANNOT_INFER_PARAMETER_TYPE",
		"5:9:LOCAL_VARIABLE_WITH_TYPE_PARAMETERS",
		"6:5:CANNOT_INFER_PARAMETER_TYPE", "6:5:CANNOT_INFER_PARAMETER_TYPE",
		"7:9:LOCAL_VARIABLE_WITH_TYPE_PARAMETERS",
		"8:5:CANNOT_INFER_PARAMETER_TYPE",
	}
	if got := checkErrors(t, src, true); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), strings.Join(want, " "))
	}
}
