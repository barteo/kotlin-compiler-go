package analysis

import "testing"

// TestUnnamedLocalFacts checks that each of two unnamed locals, val _ =
// e, declares a local of its initializer's type, and that the
// initializer's call is resolved: a repeated one is no redeclaration.
func TestUnnamedLocalFacts(t *testing.T) {
	r, s := analyzed(t, Config{NoJDK: true}, `fun g(): Int = 1
fun h(): String = ""

fun f() {
    val _ = g()
    val _ = h()
}
`)
	if ds := r.Diagnostics(); len(ds) != 0 {
		t.Fatalf("diagnostics: %v", ds)
	}
	for i, want := range []string{"kotlin/Int", "kotlin/String"} {
		f := fact(t, r, at(t, s, "PROPERTY", []string{"val _ = g()", "val _ = h()"}[i], 0))
		if f.Role != "declaration" || f.Symbol == 0 {
			t.Fatalf("val _ #%d: fact %+v, want a declaration", i, f)
		}
		if sym := symbol(t, r, f.Symbol); sym.Kind != "local" || sym.Type.ClassID != want {
			t.Errorf("val _ #%d: symbol %+v, want a local of type %s", i, sym, want)
		}
	}
	for _, name := range []string{"g()", "h()"} {
		f := fact(t, r, at(t, s, "CALL_EXPRESSION", name, 0))
		if f.Call == nil {
			t.Errorf("%s: fact %+v, want a call", name, f)
		}
	}
}
