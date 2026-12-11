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
