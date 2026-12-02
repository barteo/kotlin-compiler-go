package check

import (
	"slices"
	"testing"
)

// TestUnnamedLocals checks unnamed locals, val _ = e: repeated in a
// scope, no redeclaration, and kotlinc's errors and warnings for them.
func TestUnnamedLocals(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"repeated", `
fun g(): String = ""
fun f() {
    val _ = g()
    val _ = g()
    val _: Any = g()
    val x = 1
    val _ = x
}`, nil},
		{"named in backticks", `
fun f() {
    val ` + "`_`" + ` = 1
    val ` + "`_`" + ` = 2
}`, []string{"3:error", "4:error"}},
		{"var and delegate", `
fun g(): Boolean = false
fun f() {
    var _ = g()
    val _ by lazy { 10 }
    val _: Int
}`, []string{"4:error", "5:error", "6:error"}},
		{"implicit ignorable type", `
typealias U = Unit
fun unit() {}
fun alias(): U {}
fun nullable(): Unit? = null
fun f() {
    val _ = Unit
    val _ = unit()
    val _ = alias()
    val _ = nullable()
    val _: Unit = unit()
    val _ = java.lang.Void::class
    for (_ in arrayOf(Unit)) {}
    for (_: Unit in arrayOf(Unit)) {}
    when (val _ = unit()) { Unit -> {} }
    when (val _: Unit = unit()) { Unit -> {} }
    listOf(Unit).forEach { _ -> }
    val (_, _) = Pair(Unit, Unit)
}`, []string{ // sorted as strings
			"13:UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE", "15:UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE",
			"7:UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE", "8:UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE",
			"9:UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkWarnings(t, tc.src); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
	got := checkErrorNames(t, `
fun g(): Boolean = false
fun f() {
    var _ = g()
    val _ by lazy { 10 }
    val _: Int
}`)
	want := []string{"4:UNNAMED_VAR_PROPERTY", "5:UNNAMED_DELEGATED_PROPERTY", "6:MUST_BE_INITIALIZED"}
	if !slices.Equal(got, want) {
		t.Errorf("errors: got %v, want %v", got, want)
	}
}
