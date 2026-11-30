package analysis

import "testing"

// TestBuiltinCallOwners checks that a call of a member the checker builds
// in, b.not(), -a or a * c, is of its receiver's class, as kotlinc's
// kotlin/Boolean.not is, and that one of an extension it builds in,
// n.toString() of a nullable n, is of no class.
func TestBuiltinCallOwners(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f(b: Boolean, a: Int, c: Long, n: Any?) {
    val x = b.not()
    val y = -a
    val z = a * c
    val w = n.toString()
}
`)
	for _, tc := range []struct{ kind, expr, owner string }{
		{"CALL_EXPRESSION", "not()", "kotlin/Boolean"},
		{"PREFIX_EXPRESSION", "-a", "kotlin/Int"},
		{"BINARY_EXPRESSION", "a * c", "kotlin/Int"},
		{"CALL_EXPRESSION", "toString()", ""},
	} {
		c := fact(t, r, at(t, s, tc.kind, tc.expr, 0)).Call
		if c == nil || c.OwnerClassID != tc.owner {
			t.Errorf("%s: call %+v, want owner %q", tc.expr, c, tc.owner)
		}
	}
}
