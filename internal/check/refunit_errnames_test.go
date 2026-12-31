package check

import (
	"strings"
	"testing"
)

// TestRefUnitCoercionErrorNames checks the callable references that K2
// doesn't coerce to an expected Unit result, as kotlinc 2.5.0 reports
// them: outside a call's arguments, those of a function whose declared
// result is a type parameter that is one still, b::invoke of a () -> T,
// whose function type is then a mismatch of the expected one. A call's
// argument is coerced, as is a reference whose result is another type,
// or a type parameter inferred as Unit.
func TestRefUnitCoercionErrorNames(t *testing.T) {
	src := `
class C<T>(val v: T) {
    fun get(): T = v
    fun nul(): T? = null
    fun dnn(): T & Any = v!!
    fun <U> own(): U = null!!
    fun lst(): List<T> = null!!
    fun arg(i: Int): T = v
}
fun take(f: () -> Unit) {}
fun <T> id(): T = null!!
fun <T> test(b: () -> T, c: C<T>, s: C<String>, u: () -> String) {
    val r1: () -> Unit = b::invoke
    val r2: () -> Unit = c::get
    val r3: () -> Unit = c::nul
    val r4: () -> Unit = c::dnn
    val r5: (Int) -> Unit = c::arg
    val r6: () -> Unit = c::own
    val r7: () -> Unit = c::lst
    val r8: () -> Unit = s::get
    val r9: () -> Unit = u::invoke
    val r10: () -> Unit = ::id
    take(b::invoke)
    take(c::get)
    var r11: () -> Unit = {}
    r11 = b::invoke
}
fun <T> result(b: () -> T): () -> Unit = b::invoke
fun <T : Unit> unitBound(b: () -> T) { val r: () -> Unit = b::invoke }
val <T> C<T>.prop: () -> Unit get() = this::get
`
	want := []string{
		"13:INITIALIZER_TYPE_MISMATCH", "14:INITIALIZER_TYPE_MISMATCH", "15:INITIALIZER_TYPE_MISMATCH",
		"16:INITIALIZER_TYPE_MISMATCH", "17:INITIALIZER_TYPE_MISMATCH", "26:ASSIGNMENT_TYPE_MISMATCH",
		"28:RETURN_TYPE_MISMATCH", "30:RETURN_TYPE_MISMATCH",
	}
	if got := checkErrorNames(t, src); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
