package check

import (
	"slices"
	"testing"
)

// TestSuppressInAnnotationArgs checks that the arguments of the
// program's annotations with SOURCE retention are checked as code, as
// kotlinc checks them, and that an annotated expression's @Suppress in
// an annotation's argument suppresses that expression's warnings only.
func TestSuppressInAnnotationArgs(t *testing.T) {
	got := checkWarnings(t, `@Deprecated("", level = DeprecationLevel.WARNING)
const val A_LOT = 1_000_000
@Retention(AnnotationRetention.SOURCE)
@Repeatable
annotation class VarargAnno(vararg val vs: Int)
@VarargAnno(A_LOT)
@VarargAnno(@Suppress("DEPRECATION") A_LOT)
@VarargAnno(@Suppress("DEPRECATION") A_LOT, A_LOT)
@VarargAnno(A_LOT + @Suppress("DEPRECATION") A_LOT)
@VarargAnno((@Suppress("DEPRECATION") A_LOT) + (@Suppress("DEPRECATION") A_LOT))
fun f() {}`)
	if want := []string{"6:DEPRECATION", "8:DEPRECATION", "9:DEPRECATION"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestAmbiguousAssignOpWritesNothing checks that x += v, ambiguous
// between plusAssign and plus, doesn't count as an assignment of x, as
// in K2: x can still be a val.
func TestAmbiguousAssignOpWritesNothing(t *testing.T) {
	got := checkWarningsWith(t, `class C
operator fun C.plus(a: Any): C = this
operator fun C.plusAssign(a: Any) {}
fun f() {
    var c1 = C()
    c1 += ""
}`, Options{Warnings: true, ExtraWarnings: true})
	if want := []string{"5:CAN_BE_VAL", "6:error"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestUselessJvmExposeBoxed checks USELESS_JVM_EXPOSE_BOXED as kotlinc
// reports it: not on the accessors of an extension property of a value
// class, but on a named constructor's, which @JvmName can't rename, and
// on a local function's.
func TestUselessJvmExposeBoxed(t *testing.T) {
	got := checkWarnings(t, `@file:OptIn(ExperimentalStdlibApi::class)
@JvmInline value class IC(val i: Int)
@get:JvmExposeBoxed val IC.p: Int
    get() = i
class Foo
@JvmExposeBoxed("foo") constructor()
@JvmExposeBoxed("bar")
fun named() {}
fun withLocal() {
    @JvmExposeBoxed
    fun local() {}
}`)
	want := []string{"10:USELESS_JVM_EXPOSE_BOXED", "10:error", "6:USELESS_JVM_EXPOSE_BOXED", "6:error", "7:JVM_EXPOSE_BOXED_CAN_BE_REPLACED_WITH_JVM_NAME"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
