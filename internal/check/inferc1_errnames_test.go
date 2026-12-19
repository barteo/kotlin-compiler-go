package check

import (
	"slices"
	"testing"
)

// TestInferenceMisnamedErrorNames checks, against kotlinc 2.5.0's names,
// errors of calls kc infers (tests/inference), which kc reported under
// other names.
func TestInferenceMisnamedErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		// An error type as a variable's type argument is a contradiction
		// of the call's system: K2 reports the argument, and the variable
		// if nothing else infers it. Not an error type as the argument
		// itself, nor against a proper type or within another type
		// argument (commonSuperTypeOfErrorTypes.kt,
		// reportingImprovements/ErrorTypeAsGenericParameter.kt).
		{"error type as a type argument for a variable", `
class Foo<T>
class Bar<S>
fun <T> consume(x: Foo<out T>, y: Foo<out T>) {}
fun <T> c0(x: T) {}
fun <T> c1(x: List<T?>) {}
fun <T> c2(x: Foo<Bar<T>>) {}
fun <T> c3(x: Map<String, T>) {}
fun f(x: Foo<out Bar<Int>>) {}
fun test(fe: Foo<ErrorType>, fb: Foo<Bar<Int>>, e: ErrorType, l: List<ErrorType>, m: Map<ErrorType, String>) {
    consume(fb, fe)
    consume(fe, fe)
    c0(e)
    c1(l)
    c2(fe)
    c3(m)
    f(fe)
}
`, []string{"10:UNRESOLVED_REFERENCE", "10:UNRESOLVED_REFERENCE", "10:UNRESOLVED_REFERENCE", "10:UNRESOLVED_REFERENCE",
			"11:ARGUMENT_TYPE_MISMATCH", "12:ARGUMENT_TYPE_MISMATCH", "12:ARGUMENT_TYPE_MISMATCH", "12:CANNOT_INFER_PARAMETER_TYPE",
			"13:CANNOT_INFER_PARAMETER_TYPE", "14:ARGUMENT_TYPE_MISMATCH", "14:CANNOT_INFER_PARAMETER_TYPE",
			"15:CANNOT_INFER_PARAMETER_TYPE"}},
		// A star projection within a type argument isn't captured for a
		// variable it is equal to: the argument mismatches and the
		// variable is uninferred; not out of an in position, nor for an
		// out projection (constraints/
		// constraintFromVariantTypeWithNestedProjection.kt).
		{"star projection within a type argument for a variable", `
class Out<out T>
class In<in T>
class Inv<T>
fun <R> choose1(c: Out<Out<R>>) {}
fun <R> choose2(c: In<In<R>>) {}
fun <R> choose3(c: Inv<Inv<R>>) {}
fun <R> choose4(c: Out<Inv<R>>) {}
fun <R> choose5(c: Inv<Inv<R>>, r: R) {}
fun f(o: Out<Out<*>>, i: In<In<*>>, inv: Inv<Inv<*>>, oi: Out<Inv<*>>) {
    choose1(o)
    choose2(i)
    choose3(inv)
    choose4(oi)
    choose5(inv, 1)
}
`, []string{"12:CANNOT_INFER_PARAMETER_TYPE", "13:ARGUMENT_TYPE_MISMATCH", "13:CANNOT_INFER_PARAMETER_TYPE",
			"14:ARGUMENT_TYPE_MISMATCH", "14:CANNOT_INFER_PARAMETER_TYPE", "15:ARGUMENT_TYPE_MISMATCH"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrorNames(t, tc.src)
			if !slices.Equal(got, tc.want) {
				t.Errorf("errors\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}
