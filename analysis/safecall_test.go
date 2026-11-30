package analysis

import "testing"

// TestSafeCallReturnType checks that a safe call's return type is its
// function's, as kotlinc's call's: x?.asSequence() returns a
// Sequence<Char>, not the Sequence<Char>? the safe call's value is, and
// x?.toIntOrNull() an Int?.
func TestSafeCallReturnType(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f(x: String?) {
    val a = x?.asSequence()
    val b = x?.toIntOrNull()
}
`)
	for _, tc := range []struct {
		call     string
		nullable bool
	}{{"asSequence()", false}, {"toIntOrNull()", true}} {
		c := fact(t, r, at(t, s, "CALL_EXPRESSION", tc.call, 0)).Call
		if c == nil || c.ReturnType == nil || c.ReturnType.Nullable != tc.nullable {
			t.Errorf("%s: return type %+v, want nullable %v", tc.call, c, tc.nullable)
		}
	}
}
