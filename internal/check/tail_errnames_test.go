package check

import (
	"slices"
	"testing"
)

// TestTailErrorNames checks errors kc once reported where kotlinc 2.5.0
// reports none, or reported under another name.
func TestTailErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"constructors whose parameter types only erase alike", `
class M(a: () -> Unit) {
    constructor(b: () -> String) : this(a = {})
}
`, []string{"2:CONFLICTING_JVM_DECLARATIONS", "3:CONFLICTING_JVM_DECLARATIONS"}},
		{"constructors with the same parameter types", `
class M(a: () -> Unit) {
    constructor(c: Int) : this(a = {})
    constructor(d: Int) : this(a = {})
}
`, []string{"3:CONFLICTING_OVERLOADS", "4:CONFLICTING_OVERLOADS"}},
		{"function named as a class with a private constructor", `
fun En() = 239
enum class En {
    ENTRY,
    SUBCLASS { };
    fun ENTRY() = 42
}
fun Cl(s: String) = 1
class Cl private constructor(s: String)
`, []string{"3:CONFLICTING_OVERLOADS", "9:CONFLICTING_OVERLOADS"}},
		{"constructors in an object and an enum entry", `
object A {
    constructor()
}
enum class B {
    X() {
        constructor()
    }
}
`, []string{"3:CONSTRUCTOR_IN_OBJECT", "7:CONSTRUCTOR_IN_OBJECT"}},
		{"when branch of type Nothing? covers null", `
enum class E { A, B }
fun nullableNothing(): Nothing? = null
fun withNullableNothing(e: E?) = when (e) {
    E.A -> 5
    E.B -> 6
    nullableNothing() -> null
}
fun withWrongNullableNothingCheck(e: E?) = when (e) {
    E.A -> 3
    E.B -> 4
    !is Nothing? -> null
}
`, []string{"9:NO_ELSE_IN_WHEN"}},
		{"enum statics in an entry's body", `
enum class E(val p: E?) {
    Foo(null),
    Quux(Foo) {
        init {
            values()
            valueOf("Foo")
            entries
        }
    };
}
`, nil},
		{"delegated members that differ in type parameters", `
interface A { fun a(arg: Int) }
interface B { fun <T> a(arg: Int) }
class AB(val a: A, val b: B) : A by a, B by b {}
interface A2 { fun a(arg: Int) }
class C(val a: A, val a2: A2) : A by a, A2 by a2
`, []string{"6:MANY_IMPL_MEMBER_NOT_IMPLEMENTED"}},
		{"candidates without the convention's modifier", `
import kotlin.reflect.KProperty
class A
infix operator fun A.plus(a: Any) {}
operator fun A.plus(a: Int) {}
class B {
    infix fun m(a: Any) {}
    fun m(a: Int) {}
    fun n(a: Int) {}
}
fun t(y: A, b: B) {
    y plus 1
    y + 1
    b m 1
    b n 1
}
class StringDelegate(val s: String) {
    operator fun getValue(a: Any?, p: KProperty<*>): Int = 42
}
fun String.provideDelegate(a: Any?, p: KProperty<*>) = StringDelegate(this)
operator fun String.getValue(a: Any?, p: KProperty<*>) = this
val test1: String by "OK"
val test2: Int by "OK"
val test3 by "OK"
class X {
    val component1 = { "UwU" }
}
operator fun X.component1(): String = "Not UwU"
fun resolveToExtension() {
    val (uwu) = X()
}
class Y {
    val component1 = { "UwU" }
}
fun noExtension() {
    val (uwu) = Y()
}
`, []string{"15:INFIX_MODIFIER_REQUIRED", "23:DELEGATE_SPECIAL_FUNCTION_RETURN_TYPE_MISMATCH", "36:NOT_FUNCTION_AS_OPERATOR"}},
		{"getValue of the wrong type", `
import kotlin.reflect.KProperty
operator fun String.getValue(a: Any?, p: KProperty<*>) = this
val test2: Int by "OK"
class C { val m: Int by "OK" }
fun f() { val l: Int by "OK" }
val v: Int = "OK"
`, []string{"4:DELEGATE_SPECIAL_FUNCTION_RETURN_TYPE_MISMATCH", "5:DELEGATE_SPECIAL_FUNCTION_RETURN_TYPE_MISMATCH",
			"6:DELEGATE_SPECIAL_FUNCTION_RETURN_TYPE_MISMATCH", "7:INITIALIZER_TYPE_MISMATCH"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNames(t, tc.src); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
