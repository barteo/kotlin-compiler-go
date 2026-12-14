package check

import (
	"strings"
	"testing"
)

// TestMisnamedErrorNames checks code from the diagnostics conformance
// tests where kc reported an expected error under another name, against
// kotlinc 2.5.0's names.
func TestMisnamedErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		opts      Options
		want      []string
	}{
		// A property of a type parameter read through a star projection
		// is of K2's captured type, which, as a type parameter's value,
		// takes the default imports' extensions of a name as candidates:
		// none takes it (strictEquals/enabled/inlineValueClasses.kt).
		{"extension call on a captured read", `
class G<T : CharSequence>(val x: T)
fun f(c: G<*>, d: G<out String>, i: G<StringBuilder>) {
    c.x.plus("!")
    d.x.plus("!")
    i.x.plus("!")
}
`, Options{}, []string{"4:NONE_APPLICABLE", "6:UNRESOLVED_REFERENCE"}},
		// K2's declaration checkers' names.
		{"abstract function in a class that isn't abstract", `
class C {
    abstract fun f()
    abstract val p: Int
}
`, Options{}, []string{"3:ABSTRACT_FUNCTION_IN_NON_ABSTRACT_CLASS", "4:ABSTRACT_PROPERTY_IN_NON_ABSTRACT_CLASS"}},
		{"const val with a delegate", `
import kotlin.reflect.KProperty
class D { operator fun getValue(t: Any?, p: KProperty<*>): Int = 1 }
const val x: Int by D()
`, Options{}, []string{"4:CONST_VAL_WITH_DELEGATE"}},
		{"enum entry body that doesn't implement", `
enum class E {
    A { override fun f() = 1 },
    B { };
    abstract fun f(): Int
}
`, Options{}, []string{"4:ABSTRACT_MEMBER_NOT_IMPLEMENTED_BY_ENUM_ENTRY"}},
		{"override of an enum's name", `
enum class E {
    A;
    override val name: String = ""
    override val ordinal: Int = 0
}
`, Options{}, []string{"4:OVERRIDING_FINAL_MEMBER", "5:OVERRIDING_FINAL_MEMBER"}},
		{"extension property initializer", `
val String.a: Int = 1
val String.b: Int = 2
    get() = 3
`, Options{}, []string{"2:EXTENSION_PROPERTY_WITH_BACKING_FIELD", "3:PROPERTY_INITIALIZER_NO_BACKING_FIELD"}},
		// A for loop's iterator: each of hasNext and next it lacks,
		// missing or none applicable (a nullable iterator's members, an
		// extension of another receiver).
		{"for loop iterator operators", `
class It { operator fun hasNext() = false; operator fun next() = 1 }
class C1 { operator fun iterator(): It? = null }
class It2 { operator fun hasNext() = false }
class C2 { operator fun iterator(): It2 = It2() }
class It3
class C3 { operator fun iterator(): It3 = It3() }
interface Doo
operator fun Doo.next() {}
class X
operator fun <T> X.iterator(): Iterable<T> = TODO()
fun f() {
    for (x in C1()) {}
    for (x in C2()) {}
    for (x in C3()) {}
    for (x in X()) {}
}
`, Options{}, []string{"13:HAS_NEXT_FUNCTION_NONE_APPLICABLE", "13:NEXT_NONE_APPLICABLE", "14:NEXT_NONE_APPLICABLE",
			"15:HAS_NEXT_MISSING", "15:NEXT_NONE_APPLICABLE", "16:CANNOT_INFER_PARAMETER_TYPE", "16:ITERATOR_MISSING"}},
		// A local generic class's inner class written bare in a cast,
		// whose arguments K2 doesn't infer.
		{"bare inner class of a local class", `
fun f(y: Any?) {
    class Outer<F> { inner class Inner }
    y as Outer.Inner
}
`, Options{}, []string{"4:NO_TYPE_ARGUMENTS_ON_RHS"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNamesWith(t, tc.src, tc.opts); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
