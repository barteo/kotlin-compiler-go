package kaops

import (
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/kcabi"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi/wire"
	"github.com/barteo/kotlin-compiler-go/psi"
)

func TestTree(t *testing.T) {
	// A KDoc comment is one token; "é" and "😀" are one and two UTF-16 units.
	text := "package p\n\n/** Says é. */\nfun f(x: Int) = \"😀\" + x\n"
	var w wire.Writer
	w.String(text)
	resp, err := kcabi.Call(OpKaTree, w.Message())
	if err != nil {
		t.Fatal(err)
	}
	r := wire.NewReader(resp)
	if st := r.Uint(); st != treeOK {
		t.Fatalf("status %d", st)
	}
	var kinds []psi.Kind
	units := 0
	var read func()
	read = func() {
		kinds = append(kinds, psi.Kind(r.Uint()))
		v := r.Uint()
		if v&1 != 0 {
			units += int(v >> 1)
			return
		}
		for range v >> 1 {
			read()
		}
	}
	read()
	if err := r.Err(); err != nil || r.Len() != 0 {
		t.Fatalf("reading the tree: %v, %d bytes left", err, r.Len())
	}
	if want := len([]rune(text)) + 1; units != want {
		t.Errorf("the tokens' UTF-16 lengths add up to %d, want %d", units, want)
	}
	s := psi.Parse("", text)
	var want []psi.Kind
	var walk func(n psi.NodeRef)
	walk = func(n psi.NodeRef) {
		want = append(want, n.NumericKind())
		if n.NumericKind() == psi.KindKDOC {
			return
		}
		for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
			walk(c)
		}
	}
	walk(s.RootNode())
	if len(kinds) != len(want) {
		t.Fatalf("%d nodes, want %d", len(kinds), len(want))
	}
	for i := range kinds {
		if kinds[i] != want[i] {
			t.Fatalf("node %d is %v, want %v", i+1, kinds[i], want[i])
		}
	}
	if kinds[0] != psi.KindFILE {
		t.Errorf("the root is %v", kinds[0])
	}
}

func TestTreeWithErrors(t *testing.T) {
	var w wire.Writer
	w.String("fun f( {\n")
	resp, err := kcabi.Call(OpKaTree, w.Message())
	if err != nil {
		t.Fatal(err)
	}
	if st := wire.NewReader(resp).Uint(); st != treeErrors {
		t.Errorf("status %d, want %d", st, treeErrors)
	}
}
