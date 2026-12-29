package check

import (
	"strings"
	"testing"
)

// TestLocalInnerErrorNames checks the type of an inner class of a local
// class, which has the arguments of the type parameters the local class
// sees around it too, as K2 has it: a C<Long, String, Short>.Inner isn't
// a C<Long, String, Boolean>.Inner (renderingOfGenericInnerTypes.kt).
func TestLocalInnerErrorNames(t *testing.T) {
	src := `class X<T> {
    private fun <S> g() = run {
        class C<R> { inner class Inner { fun takeSame(i: Inner) {} } }
        C<Long>().Inner()
    }
    fun caller() {
        X<Boolean>().g<String>().takeSame(X<Short>().g<String>())
        X<Boolean>().g<String>().takeSame(X<Boolean>().g<Int>())
        X<Boolean>().g<String>().takeSame(X<Boolean>().g<String>())
    }
}
fun <S> h(s: S): S {
    class C<R>(val r: R) { inner class Inner { fun get(): S = s } }
    return C("x").Inner().get()
}
`
	want := []string{"7:ARGUMENT_TYPE_MISMATCH", "8:ARGUMENT_TYPE_MISMATCH"}
	if got := checkErrorNames(t, src); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("errors %v, want %v", got, want)
	}
}

// TestLocalInnerTypeArgs checks WRONG_NUMBER_OF_TYPE_ARGUMENTS of the
// inner classes of a local class that captures a class's type parameters,
// as kotlinc 2.5.0 reports them.
func TestLocalInnerTypeArgs(t *testing.T) {
	src := `class K<T> {
    fun m() {
        class L<X> { inner class GI<Y>; inner class I }
        val a = L.GI<Int, String>::class
        val b: L<Int>.GI<Int, String>? = null
        val c: L<Int>.GI? = null
        val e: L<Int>.I<String>? = null
        val f: L.I? = null
        val g: L<Int>.GI<String>? = null
    }
}
`
	want := []string{"4:WRONG_NUMBER_OF_TYPE_ARGUMENTS", "5:WRONG_NUMBER_OF_TYPE_ARGUMENTS", "6:WRONG_NUMBER_OF_TYPE_ARGUMENTS",
		"7:WRONG_NUMBER_OF_TYPE_ARGUMENTS", "8:WRONG_NUMBER_OF_TYPE_ARGUMENTS"}
	if got := checkErrorNames(t, src); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("errors %v, want %v", got, want)
	}
}
