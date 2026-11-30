package analysis

import "testing"

// TestMappedCollectionSignatures checks that a call of a Java method that
// implements a member of a Kotlin collection has the member's declared
// types, as K2's JvmMappedScope gives it: a LinkedHashMap's and a
// MutableMap's get(key: K): V?, a list's get(index: Int): E, not the
// Java method's platform types.
func TestMappedCollectionSignatures(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f(m: MutableMap<String, String>, h: java.util.LinkedHashMap<String, String>, l: MutableList<String>) {
    m.get("a")
    h.get("b")
    l.get(0)
    h.containsKey("c")
}
`)
	for _, c := range []struct {
		call, param, ret string
		nullable         bool
	}{
		{`m.get("a")`, "K", "V", true},
		{`h.get("b")`, "K", "V", true},
		{`l.get(0)`, "kotlin.Int", "E", false},
		{`h.containsKey("c")`, "K", "kotlin.Boolean", false},
	} {
		n := at(t, s, "DOT_QUALIFIED_EXPRESSION", c.call, 0)
		call := fact(t, r, n).Call
		if call == nil {
			t.Errorf("%s: no call", c.call)
			continue
		}
		if len(call.Parameters) != 1 || call.Parameters[0].Name != c.param || call.Parameters[0].Platform {
			t.Errorf("%s: parameters %+v, want %s", c.call, call.Parameters, c.param)
		}
		rt := call.DeclaredReturnType
		if rt == nil || rt.Name != c.ret || rt.Platform || rt.MarkedNullable != c.nullable {
			t.Errorf("%s: declared return type %+v, want %s marked nullable=%v", c.call, rt, c.ret, c.nullable)
		}
	}
}
