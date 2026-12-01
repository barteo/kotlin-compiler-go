package analysis

import (
	"context"
	"testing"

	"github.com/barteo/kotlin-compiler-go/psi"
)

// TestNameBasedDestructuringFacts checks that each entry of a name-based
// destructuring declaration declares its local, and that the property an
// entry renames, (val a = x), is a reference to it, as kotlinc resolves
// the entry's initializer. A renamed _ declares its local too.
func TestNameBasedDestructuringFacts(t *testing.T) {
	s := psi.Parse("a.kt", `class P(val x: Int, val y: String)

fun f(p: P) {
    (val a = x, var y, val _ = y) = p
}
`)
	r, err := AnalyzeArena(context.Background(), Config{NoJDK: true}, []*psi.Snapshot{s})
	if err != nil {
		t.Fatal(err)
	}
	// Language version 2.4 has no name-based destructuring, but checks
	// it all the same.
	for _, d := range r.Diagnostics() {
		if d.Name != "UNSUPPORTED_FEATURE" {
			t.Errorf("diagnostic %+v", d)
		}
	}
	f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "x", 0))
	if f.Role != "reference" {
		t.Fatalf("x: role %q, want reference", f.Role)
	}
	if sym := symbol(t, r, f.Symbol); sym.QualifiedName != "P.x" {
		t.Errorf("x: symbol %+v, want P.x", sym)
	}
	if f.Type == nil || f.Type.ClassID != "kotlin/Int" {
		t.Errorf("x: type %+v, want kotlin/Int", f.Type)
	}
	for _, name := range []string{"val a = x", "var y", "val _ = y"} {
		f := fact(t, r, at(t, s, "DESTRUCTURING_DECLARATION_ENTRY", name, 0))
		if f.Role != "declaration" || f.Symbol == 0 {
			t.Errorf("%s: fact %+v, want a declaration", name, f)
		}
	}
	f = fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "y", 0))
	if sym := symbol(t, r, f.Symbol); sym.QualifiedName != "P.y" {
		t.Errorf("_ = y: symbol %+v, want P.y", sym)
	}
}
