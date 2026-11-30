package analysis

import "testing"

// TestFactoryCallNames checks that a call of a standard library factory
// the checker creates its class for, mutableListOf(), is named as the
// function in its package, kotlin.collections.mutableListOf, not in the
// package of the class it creates.
func TestFactoryCallNames(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f() {
    val a = mutableListOf<String>()
    val b = kotlin.collections.hashMapOf<String, Int>()
    val c = mutableSetOf<Int>()
}
`)
	for _, tc := range []struct{ kind, expr, name string }{
		{"CALL_EXPRESSION", "mutableListOf<String>()", "kotlin.collections.mutableListOf"},
		{"DOT_QUALIFIED_EXPRESSION", "kotlin.collections.hashMapOf<String, Int>()", "kotlin.collections.hashMapOf"},
		{"CALL_EXPRESSION", "mutableSetOf<Int>()", "kotlin.collections.mutableSetOf"},
	} {
		if c := fact(t, r, at(t, s, tc.kind, tc.expr, 0)).Call; c == nil || c.Name != tc.name {
			t.Errorf("%s: call %+v, want %s", tc.expr, c, tc.name)
		}
	}
}
