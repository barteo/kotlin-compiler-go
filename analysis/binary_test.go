package analysis

import "testing"

// TestBuiltinBinaryCalls checks that a binary operator the checker builds
// in on primitive numbers is a call of its operator function, as kotlinc
// resolves it: a * b of an Int and a Long is Int.times(other: Long).
func TestBuiltinBinaryCalls(t *testing.T) {
	r, s := analyzed(t, Config{}, `fun f(a: Int, b: Long, c: Double) {
    val x = a * b
    val y = a < 2
    val z = c - a
}
`)
	for _, tc := range []struct{ expr, name, param, ret string }{
		{"a * b", "kotlin.Int.times", "kotlin.Long", "kotlin.Long"},
		{"a < 2", "kotlin.Int.compareTo", "kotlin.Int", "kotlin.Int"},
		{"c - a", "kotlin.Double.minus", "kotlin.Int", "kotlin.Double"},
	} {
		c := fact(t, r, at(t, s, "BINARY_EXPRESSION", tc.expr, 0)).Call
		switch {
		case c == nil:
			t.Errorf("%s: no call", tc.expr)
		case c.Name != tc.name || len(c.Parameters) != 1 || c.Parameters[0].Name != tc.param ||
			c.DeclaredReturnType == nil || c.DeclaredReturnType.Name != tc.ret || !c.Operator:
			t.Errorf("%s: call %s(%+v): %+v, want %s(%s): %s", tc.expr, c.Name, c.Parameters, c.DeclaredReturnType, tc.name, tc.param, tc.ret)
		}
	}
}
