package check

import (
	"slices"
	"testing"
)

// TestCallableReferenceErrorNames checks, as kotlinc 2.5.0 names them,
// the errors of callable references whose right side no function takes
// with the left side's receiver: extensions of other receivers, a left
// side with the wrong number of type arguments, nested SAM interfaces,
// and companion blocks' members passed for a function type with a
// receiver.
func TestCallableReferenceErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		opts      Options
		want      []string
	}{
		{"extensions of other receivers", `
class C<A> { companion object }
class G<A> { companion object }
class NG { companion object }
fun C.Companion.extFoo() { }
fun G.Companion.foo() { }
fun NG.Companion.foo() { }
fun test() {
    C<*>?::extFoo
    G<*>::foo
    C<*>::toString
}
`, Options{}, []string{"10:NONE_APPLICABLE", "9:UNRESOLVED_REFERENCE_WRONG_RECEIVER"}},
		{"a left side with the wrong number of type arguments", `
class G<A> { companion object { fun bar() { } } }
class NG { companion object { fun bar() { } } }
fun G.Companion.foo() { }
fun NG.Companion.foo() { }
fun test() {
    NG<Int>::foo
    G<Int, Int>::foo
    NG<Int>::bar
}
`, Options{}, []string{"7:NONE_APPLICABLE", "7:WRONG_NUMBER_OF_TYPE_ARGUMENTS", "8:NONE_APPLICABLE", "8:WRONG_NUMBER_OF_TYPE_ARGUMENTS", "9:UNRESOLVED_REFERENCE", "9:WRONG_NUMBER_OF_TYPE_ARGUMENTS"}},
		{"a nested fun interface's constructor", `
class K<T> {
    fun interface I {
        fun foo()
    }
}
fun test() {
    val a = K.I::class
    val b = K<Any>::I
}
`, Options{}, nil},
		{"a companion block's members for a function type with a receiver", `
import kotlin.reflect.*
fun <T> accept(t: T) { }
class C {
    fun baz(x: Int) {}
    companion {
        fun foo() {}
        fun bar(s: String) = s
        val readonly = 1
    }
}
fun test() {
    accept<(C) -> Unit>(C::foo)
    accept<(C, String) -> String>(C::bar)
    accept<(C, Int) -> Unit>(C::baz)
    accept<(C) -> Int>(C::readonly)
    accept<KProperty1<C, Int>>(C::readonly)
    accept<() -> Unit>(C::foo)
    accept<(String) -> String>(C::bar)
    accept<KProperty0<Int>>(C::readonly)
}
`, companionOptions, []string{"13:INAPPLICABLE_CANDIDATE", "14:INAPPLICABLE_CANDIDATE", "16:INAPPLICABLE_CANDIDATE", "17:INAPPLICABLE_CANDIDATE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrorNamesWith(t, tc.src, tc.opts)
			if !slices.Equal(got, tc.want) {
				t.Errorf("errors\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}
