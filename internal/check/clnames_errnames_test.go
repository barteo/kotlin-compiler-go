package check

import (
	"slices"
	"strings"
	"testing"
)

// TestErrorLambdaUninferredNames checks, as kotlinc 2.5.0 reports them,
// the errors of a generic call that a lambda whose result is of the error
// type is passed to for a parameter of a type parameter's type: K2's
// lambda of an unknown return type, which leaves the type parameter
// uninferred, as id { [] } without a listOf (kt85842NoStdlib.kt).
func TestErrorLambdaUninferredNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"a lambda passed for a type parameter", `
fun <T> id(t: T): T = t
fun test() {
    id { undefined() }
    id { undefinedName }
    id { 1; undefined() }
    id { x: Int -> undefined() }
    id(fun() = undefined())
}
`, []string{
			"4:CANNOT_INFER_PARAMETER_TYPE", "4:UNRESOLVED_REFERENCE",
			"5:CANNOT_INFER_PARAMETER_TYPE", "5:UNRESOLVED_REFERENCE",
			"6:CANNOT_INFER_PARAMETER_TYPE", "6:UNRESOLVED_REFERENCE",
			"7:CANNOT_INFER_PARAMETER_TYPE", "7:UNRESOLVED_REFERENCE",
			"8:CANNOT_INFER_PARAMETER_TYPE", "8:UNRESOLVED_REFERENCE",
		}},
		{"nested calls and a second type parameter", `
fun <T> id(t: T): T = t
fun <A, B> pair(a: A, b: B): A = a
fun test() {
    id(id { undefined() })
    pair({ undefined() }, 1)
    id({ undefined() }).toString()
}
`, []string{
			"5:CANNOT_INFER_PARAMETER_TYPE", "5:CANNOT_INFER_PARAMETER_TYPE", "5:UNRESOLVED_REFERENCE",
			"6:CANNOT_INFER_PARAMETER_TYPE", "6:UNRESOLVED_REFERENCE",
			"7:CANNOT_INFER_PARAMETER_TYPE", "7:UNRESOLVED_REFERENCE",
		}},
		// An expected type makes the lambda its mismatch; a lambda stored
		// first, or whose result is another statement's, infers the
		// variable; and a type parameter that is the lambda's result is
		// uninferred as before.
		{"what infers the type parameter", `
fun <T> id(t: T): T = t
fun <T> run2(f: () -> T): T = f()
fun test() {
    val x: String = id { undefined() }
    val f = { undefined() }
    id(f)
    id { undefined(); 1 }
    run2 { undefined() }
    run2<String> { undefined() }
}
`, []string{
			"5:ARGUMENT_TYPE_MISMATCH", "5:UNRESOLVED_REFERENCE",
			"6:UNRESOLVED_REFERENCE",
			"8:UNRESOLVED_REFERENCE",
			"9:CANNOT_INFER_PARAMETER_TYPE", "9:UNRESOLVED_REFERENCE",
			"10:UNRESOLVED_REFERENCE",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := slices.Sorted(slices.Values(tc.want))
			if got := checkErrorNames(t, tc.src); strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}
