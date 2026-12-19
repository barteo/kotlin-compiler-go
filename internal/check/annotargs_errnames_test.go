package check

import (
	"strings"
	"testing"
)

// TestAnnotationArgumentErrorNames checks the names kotlinc 2.5.0 gives
// errors in annotation arguments, constants, type references and
// qualifiers, and the names in class headers, where kc named them
// otherwise in the diagnostics conformance tests.
func TestAnnotationArgumentErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		opts      Options
		want      []string
	}{
		// import Obj.* is an error, but K2 imports the object's members
		// all the same, those it inherits too
		// (requiredAnnotationWithStarFakeOverrideAsImportedArgument.kt);
		// a supertype's private member isn't one of them.
		{"star import of an object's inherited members", `
package p
import p.MyObject.*
interface MyInterface<T> {
    val foo: T? get() = null
    fun ff(): Int = 1
}
abstract class Base { val bp = 1; private val priv = 2 }
object MyObject : Base(), MyInterface<Int>
annotation class Ann(val x: Int)
@Target(foo)
annotation class A
@Ann(foo) fun f() {}
fun g() = foo!! + ff() + bp + priv
`, Options{}, []string{"11:AMBIGUOUS_ANNOTATION_ARGUMENT", "11:ANNOTATION_ARGUMENT_MUST_BE_CONST", "11:ARGUMENT_TYPE_MISMATCH",
			"13:ANNOTATION_ARGUMENT_MUST_BE_CONST", "13:ARGUMENT_TYPE_MISMATCH", "14:UNRESOLVED_REFERENCE", "3:CANNOT_ALL_UNDER_IMPORT_FROM_SINGLETON"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNamesWith(t, tc.src, tc.opts); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
