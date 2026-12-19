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
		// The arguments past an annotation's parameters are still
		// checked as constants, an array of them too (kt25876.kt); a
		// class literal of a class that doesn't resolve is only that.
		{"constness of arguments past the parameters", `
annotation class Anno(val value: String)
val nc = 1
fun foo() = 1
@Anno("", sit-amet, nc, "dolor", ipsum::class) fun f1() {}
@Anno("", foo()) fun f2() {}
@Anno("", intArrayOf(nc, 2)) fun f3() {}
@Anno("", [nc]) fun f4() {}
`, Options{}, []string{"5:ANNOTATION_ARGUMENT_MUST_BE_CONST", "5:NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION",
			"5:TOO_MANY_ARGUMENTS", "5:TOO_MANY_ARGUMENTS", "5:TOO_MANY_ARGUMENTS", "5:TOO_MANY_ARGUMENTS",
			"5:UNRESOLVED_REFERENCE", "5:UNRESOLVED_REFERENCE", "5:UNRESOLVED_REFERENCE",
			"6:ANNOTATION_ARGUMENT_MUST_BE_CONST", "6:TOO_MANY_ARGUMENTS",
			"7:NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION", "7:NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION", "7:TOO_MANY_ARGUMENTS",
			"8:NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION", "8:NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION", "8:TOO_MANY_ARGUMENTS"}},
		// A positional argument past a Java annotation's elements is
		// only TOO_MANY_ARGUMENTS (AmbigiousAnnotationConstructor.kt).
		{"positional arguments past a Java annotation's elements", `
import java.lang.annotation.Retention
import java.lang.annotation.RetentionPolicy
@Retention(RetentionPolicy.RUNTIME, 1) annotation class A
`, Options{}, []string{"4:TOO_MANY_ARGUMENTS"}},
		// A companion isn't in scope in its own header's annotations,
		// but its outer class's other statics are
		// (annotationArgumentOnCompanionResolvesToInner.kt).
		{"a companion's members in its supertypes' annotations", `
@Target(AnnotationTarget.CLASS, AnnotationTarget.TYPE)
annotation class Anno(val value: Int)
abstract class Super(c: Int)
interface I
class C {
    object N { const val n = 1 }
    @Anno(inner)
    companion object : @Anno(inner) Super(1), @Anno(N.n) I {
        const val inner = 1
    }
}
`, Options{}, []string{"8:UNRESOLVED_REFERENCE", "9:UNRESOLVED_REFERENCE"}},
		// An inner typealias, an error, sees its class's instance members
		// in the annotations of the type it stands for too
		// (annotationArgumentScopeForNestedTypeAlias.kt).
		{"annotations of an inner typealias's type", `
@Target(AnnotationTarget.TYPE, AnnotationTarget.TYPEALIAS)
annotation class Anno(val value: Int)
const val CONST = 1
class C {
    val CONST = "str"
    typealias A = @Anno(CONST) String
    inner typealias B = @Anno(CONST) String
}
`, Options{}, []string{"8:ARGUMENT_TYPE_MISMATCH", "8:NON_CONST_VAL_USED_IN_CONSTANT_EXPRESSION", "8:WRONG_MODIFIER_TARGET"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNamesWith(t, tc.src, tc.opts); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
