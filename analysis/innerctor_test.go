package analysis

import (
	"strings"
	"testing"
)

// TestInnerConstructorReceiver checks that an inner class's constructor
// called by its name has the implicit receiver of its outer class's
// instance, the class around the call, as kotlinc dispatches it, and a
// nested class's has none.
func TestInnerConstructorReceiver(t *testing.T) {
	r, s := analyzed(t, Config{}, `class A {
    inner class B {
        val c = C()
        val n = N()
    }
    inner class C
    class N
}
`)
	a := at(t, s, "CLASS", strings.TrimSuffix(s.Source(), "\n"), 0)
	if c := fact(t, r, at(t, s, "CALL_EXPRESSION", "C()", 0)); c.Call == nil || c.Call.ImplicitReceiver == nil || c.Call.ImplicitReceiver.Node != a.ID() {
		t.Errorf("C(): call %+v, want the implicit receiver of A", c.Call)
	}
	if n := fact(t, r, at(t, s, "CALL_EXPRESSION", "N()", 0)); n.Call == nil || n.Call.ImplicitReceiver != nil {
		t.Errorf("N(): call %+v, want no implicit receiver", n.Call)
	}
}
