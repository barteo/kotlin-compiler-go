package psi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
)

// TestFusedEvents checks that ParseEvents writes the compile tree of
// every test file in post-order: the same leaves and nodes, child counts
// and first tokens, and Bad just when the tree has diagnostics.
func TestFusedEvents(t *testing.T) {
	var files []string
	for _, root := range []string{"../testdata", "testdata/src"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && (strings.HasSuffix(path, ".kt") || strings.HasSuffix(path, ".kts")) {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var cp, ep Parser
	var ev psimode.Events
	bad := 0
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		s, _ := cp.parseMode(path, src, modeCompile)
		ep.ParseEvents(path, src, &ev)
		if ev.Bad {
			bad++
		}
		if d := sameEvents(s, &ev); d != "" {
			t.Errorf("%s: %s", path, d)
		}
	}
	t.Logf("%d files, %d bad", len(files), bad)
}

func FuzzFusedEvents(f *testing.F) {
	f.Add("fun f() { val x = 1 /* c */ + g { it } }\n")
	f.Add("class A(val b: Int) { fun c() = when (b) { 1 -> \"$b\" else -> 2 } }\n")
	f.Fuzz(func(t *testing.T, src string) {
		var p Parser
		var ev psimode.Events
		cs, _ := p.parseMode("F.kt", src, modeCompile)
		p.ParseEvents("F.kt", src, &ev)
		if d := sameEvents(cs, &ev); d != "" {
			t.Error(d)
		}
	})
}

// sameEvents describes how ev differs from a post-order walk of compile
// tree s.
func sameEvents(s *Snapshot, ev *psimode.Events) string {
	if hasDiags := len(s.Diagnostics()) > 0; ev.Bad != hasDiags {
		return fmt.Sprintf("Bad is %v, diagnostics %v", ev.Bad, s.Diagnostics())
	}
	if ev.Bad {
		return ""
	}
	var want []psimode.Op
	var toks []psimode.Tok
	var walk func(n NodeRef)
	walk = func(n NodeRef) {
		if n.IsLeaf() {
			r := n.Range()
			want = append(want, psimode.Op{Kind: uint16(n.NumericKind()), Kids: -1, Tok: int32(len(toks))})
			toks = append(toks, psimode.Tok{Kind: uint16(n.NumericKind()), Start: int32(r.Start), End: int32(r.End)})
			return
		}
		first := int32(len(toks))
		kids := int32(0)
		for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
			walk(c)
			kids++
		}
		want = append(want, psimode.Op{Kind: uint16(n.NumericKind()), Kids: kids, Tok: first})
	}
	walk(s.Node(1))
	if len(want) != len(ev.Ops) || len(toks) != len(ev.Toks) {
		return fmt.Sprintf("%d ops and %d tokens, want %d and %d", len(ev.Ops), len(ev.Toks), len(want), len(toks))
	}
	for i, o := range want {
		if ev.Ops[i] != o {
			return fmt.Sprintf("op %d is %v, want %v (%s)", i, ev.Ops[i], o, Kind(o.Kind))
		}
	}
	for i, tk := range toks {
		if ev.Toks[i] != tk {
			return fmt.Sprintf("token %d is %v, want %v", i, ev.Toks[i], tk)
		}
	}
	return ""
}
