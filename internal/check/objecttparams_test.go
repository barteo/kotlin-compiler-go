package check

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// TestObjectTypeParamBounds checks the bounds of an object expression's
// type parameters, an error that kc's parser doesn't keep but the psi
// lowering does: kotlinc checks their bounds as a function's, and the
// object's code doesn't see them.
func TestObjectTypeParamBounds(t *testing.T) {
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	jdk, err := classpath.FindJDK()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open(jdk, []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	src := `class F
class Box<X : Number>
fun <R> g() {
    val a = object<T : F> {}
    val b = object<T : R, K : Comparable<K>> { fun f(t: T) {} }
    val c = object<T : T> {}
    val d = object<T : Box<String>> {}
}
`
	f, _, errs := lower.File(psi.Parse("t.kt", src))
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, Options{Warnings: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range ds {
		got = append(got, fmt.Sprintf("%d:%s", d.Pos.Line, d.Name))
	}
	for _, want := range []string{"4:FINAL_UPPER_BOUND", "5:UNRESOLVED_REFERENCE", "6:CYCLIC_GENERIC_UPPER_BOUND", "7:FINAL_UPPER_BOUND", "7:UPPER_BOUND_VIOLATED"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
}
