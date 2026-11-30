package analysis

import "testing"

// TestBuiltinCompanionIDs checks that Int.Companion, whose class the
// checker resolves as kotlin.jvm.internal.IntCompanionObject, is
// kotlin/Int.Companion, as kotlinc names it, whose members are
// Int.MIN_VALUE and Int.MAX_VALUE.
func TestBuiltinCompanionIDs(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f() {
    val a = Int.Companion.MIN_VALUE
    val b = Int.MAX_VALUE
}
`)
	if ty := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "Companion", 0)).Type; ty == nil || ty.ClassID != "kotlin/Int.Companion" {
		t.Errorf("Int.Companion: type %+v, want kotlin/Int.Companion", ty)
	}
	for _, tc := range []string{"MIN_VALUE", "MAX_VALUE"} {
		f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", tc, 0))
		if sym := symbol(t, r, f.Symbol); sym.QualifiedName != "kotlin.Int.Companion."+tc {
			t.Errorf("%s: symbol %+v, want kotlin.Int.Companion.%s", tc, sym, tc)
		}
	}
}
