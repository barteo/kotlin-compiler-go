package check

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// checkErrorNames checks src against the standard library and returns its
// errors, one "line:NAME" each, sorted.
func checkErrorNames(t *testing.T, src string) []string {
	t.Helper()
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	jdk, err := classpath.FindJDK()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open(jdk, []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	f, errs := syntax.Parse("t.kt", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range ds {
		if !d.IsWarning() {
			got = append(got, fmt.Sprintf("%d:%s", d.Pos.Line, d.Name))
		}
	}
	sort.Strings(got)
	return got
}

// TestErrorNames checks that errors carry the names kotlinc reports them
// by, where kc once named them otherwise.
func TestErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"supertype initialized in interface", `
interface A
open class C
interface B : A()
interface D : C()
`, []string{"4:NO_CONSTRUCTOR", "4:SUPERTYPE_INITIALIZED_IN_INTERFACE", "5:INTERFACE_WITH_SUPERCLASS", "5:SUPERTYPE_INITIALIZED_IN_INTERFACE"}},
		{"type parameter as an expression", `
fun use(a: Any) {}
fun <T> f() {
    use(T)
    T()
    T = ""
    T.create()
}
`, []string{"4:TYPE_PARAMETER_IS_NOT_AN_EXPRESSION", "5:TYPE_PARAMETER_IS_NOT_AN_EXPRESSION", "6:TYPE_PARAMETER_IS_NOT_AN_EXPRESSION", "6:VARIABLE_EXPECTED",
			"7:TYPE_PARAMETER_ON_LHS_OF_DOT", "7:UNRESOLVED_REFERENCE"}},
		{"protected constructor outside a super call", `
open class A protected constructor(x: Int) {
    public constructor(x: Double) : this(3)
}
open class P private constructor(x: Int) {
    constructor(x: Double) : this(1)
}
class B : A(1) {
    fun f() {
        A(1)
        A(5.0)
        P(1)
    }
}
`, []string{"10:PROTECTED_CONSTRUCTOR_NOT_IN_SUPER_CALL", "12:INVISIBLE_REFERENCE"}},
		{"delegated property operators", `
import kotlin.reflect.KProperty
class D { operator fun getValue(t: Any?, p: KProperty<*>): Int = 1 }
class E { operator fun getValue(t: String, p: KProperty<*>): Int = 1 }
class Box<T> { operator fun getValue(t: Any?, p: KProperty<*>): T = TODO() }
fun <T> box(): Box<T> = Box()
val a: Int by D()
var b: Int by D()
val c: Int by E()
abstract class F {
    abstract val d: Int by TODO()
    abstract val e
}
val g by box()
`, []string{"8:DELEGATE_SPECIAL_FUNCTION_MISSING", "9:DELEGATE_SPECIAL_FUNCTION_NONE_APPLICABLE", "11:ABSTRACT_DELEGATED_PROPERTY", "11:DELEGATE_SPECIAL_FUNCTION_MISSING",
			"12:ABSTRACT_PROPERTY_WITHOUT_TYPE", "14:CANNOT_INFER_PARAMETER_TYPE", "14:DELEGATE_SPECIAL_FUNCTION_NONE_APPLICABLE"}},
		{"single element for a named vararg", `
annotation class Ann(vararg val s: String)
fun foo(vararg s: Int) {}
@Ann(s = "x")
fun test(i: IntArray) {
    foo(s = 1)
    foo(s = i)
}
`, []string{"4:ARGUMENT_TYPE_MISMATCH", "4:ASSIGNING_SINGLE_ELEMENT_TO_VARARG_IN_NAMED_FORM_ANNOTATION_ERROR",
			"6:ARGUMENT_TYPE_MISMATCH", "6:ASSIGNING_SINGLE_ELEMENT_TO_VARARG_IN_NAMED_FORM_FUNCTION_ERROR"}},
		{"callable reference that takes no expected parameters", `
fun foo(b: (Any, Any) -> Unit) {}
fun of(vararg args: Any) {}
fun ofString(vararg args: String) {}
fun main() {
    foo(::of)
    foo(::ofString)
}
`, []string{"7:INAPPLICABLE_CANDIDATE"}},
		{"smart cast of a property read by its name", `
import kotlin.reflect.KProperty
class D { operator fun getValue(t: Any?, p: KProperty<*>): Any = "" }
var top: String? = null
class X {
    var x: String? = null
    fun fn() {
        if (x != null) x.length
        if (top != null) top.length
        val d by D()
        if (d is String) d.length
    }
}
`, []string{"8:SMARTCAST_IMPOSSIBLE", "9:SMARTCAST_IMPOSSIBLE", "11:SMARTCAST_IMPOSSIBLE"}},
		{"value with no invoke called by its name", `
class A(val p: Int)
fun f(i: Int, a: A) {
    i()
    (i)()
    a.p()
    1()
}
`, []string{"4:UNRESOLVED_REFERENCE", "5:UNRESOLVED_REFERENCE", "6:FUNCTION_EXPECTED", "7:FUNCTION_EXPECTED"}},
		// As in K2, run { } in a class is this.run { }: x in its lambda is
		// the lambda's receiver's, and assigning it there doesn't
		// initialize the class's val but reassigns it. A local val is
		// initialized, run being called exactly once.
		{"member val assigned through a lambda's receiver", `
class A {
    val x: Int
    init {
        run { x = 1 }
    }
    fun f() {
        val y: Int
        run { y = 2 }
    }
}
`, []string{"3:MUST_BE_INITIALIZED_OR_BE_ABSTRACT", "5:VAL_REASSIGNMENT"}},
		{"member val assigned through another receiver that is this", `
class A {
    val x: Int
    var v: Int
    init {
        with(this) { x = 1 }
        apply { v = 2 }
        fun A.g() { x = 3 }
        val h: A.() -> Unit = { x = 4 }
    }
}
`, []string{"3:MUST_BE_INITIALIZED_OR_BE_ABSTRACT", "4:MUST_BE_INITIALIZED_OR_BE_ABSTRACT", "6:VAL_REASSIGNMENT", "8:VAL_REASSIGNMENT", "9:VAL_REASSIGNMENT"}},
		{"member val assigned through the class's this in a lambda", `
class A {
    val x: Int
    val y: Int
    val z: Int
    init {
        run { println(z) }
        kotlin.run { x = 1 }
        run { this@A.y = 2 }
        also { z = 3 }
    }
}
`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrorNames(t, tc.src)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %s, want %s", strings.Join(got, " "), strings.Join(tc.want, " "))
			}
		})
	}
}
