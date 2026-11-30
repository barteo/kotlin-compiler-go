package analysis

import "testing"

// TestBuiltinEqualsParameter checks that a call of a built-in type's
// equals, 1.equals(x), takes an Any?, as Any's equals(other: Any?) that
// it overrides, not the argument's type.
func TestBuiltinEqualsParameter(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f(a: Int, b: Int, c: String, d: Long): Boolean = a.equals(b) && c.equals(a) && d.equals(2 * b)
`)
	for _, call := range []string{"a.equals(b)", "c.equals(a)", "d.equals(2 * b)"} {
		c := fact(t, r, at(t, s, "DOT_QUALIFIED_EXPRESSION", call, 0)).Call
		if c == nil {
			t.Errorf("%s: no call", call)
			continue
		}
		if len(c.Parameters) != 1 || c.Parameters[0].Name != "kotlin.Any" || !c.Parameters[0].MarkedNullable {
			t.Errorf("%s: parameters %+v, want kotlin.Any?", call, c.Parameters)
		}
	}
}
