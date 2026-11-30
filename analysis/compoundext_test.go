package analysis

import "testing"

// TestNullableCompoundExtension checks that n += 1 on an Int? n with an
// operator extension Int?.plus is n = n.plus(1), as kotlinc resolves it,
// for a member extension too.
func TestNullableCompoundExtension(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `class T {
    fun f() {
        var n: Int? = 0
        n += 1
    }
    fun g() {
        var n: Int? = 0
        n -= 2
    }
    private operator fun Int?.plus(other: Int) = 1
    private operator fun Int?.minus(other: Int): Int? = null
}
`)
	for _, tc := range []struct{ expr, name string }{{"n += 1", "plus"}, {"n -= 2", "minus"}} {
		c := fact(t, r, at(t, s, "BINARY_EXPRESSION", tc.expr, 0)).Call
		if c == nil || c.Name != "T."+tc.name || !c.Extension {
			t.Errorf("%s: call %+v, want the extension %s", tc.expr, c, tc.name)
		}
	}
}
