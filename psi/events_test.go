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
		if d := sameInto(&cp, path, src, &ev); d != "" {
			t.Errorf("%s: ParseInto: %s", path, d)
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
		if d := sameInto(&p, "F.kt", src, &ev); d != "" {
			t.Error("ParseInto: ", d)
		}
	})
}

// recSink records what ParseInto gives it as the nodes of a compact tree,
// with only Kind, Leaf, Start, End and NKids set; it stops at stop nodes.
type recSink struct {
	nodes []psimode.Node
	stop  int
}

func (r *recSink) Leaf(k uint16, s, e int32) {
	r.nodes = append(r.nodes, psimode.Node{Kind: k, Leaf: true, Start: s, End: e})
}

func (r *recSink) Node(k uint16, kids, s, e int32) bool {
	r.nodes = append(r.nodes, psimode.Node{Kind: k, Start: s, End: e, NKids: kids})
	return len(r.nodes) != r.stop
}

// sameInto describes how ParseInto's post-order differs from ev, written
// by ParseEvents for the same source, and checks that WriteEvents, after
// ParseInto stops halfway, writes ev.
func sameInto(p *Parser, path, src string, ev *psimode.Events) string {
	var r recSink
	_, ok := p.ParseInto(path, src, &r)
	if ok == ev.Bad {
		return fmt.Sprintf("ok is %v, Bad %v", ok, ev.Bad)
	}
	if ok {
		if len(r.nodes) != len(ev.Nodes) {
			return fmt.Sprintf("%d nodes, want %d", len(r.nodes), len(ev.Nodes))
		}
		for i, n := range ev.Nodes {
			g := r.nodes[i]
			if g.Kind != n.Kind || g.Leaf != n.Leaf || g.Start != n.Start || g.End != n.End || (!n.Leaf && g.NKids != n.NKids) {
				return fmt.Sprintf("node %d is %s %v [%d,%d) %d kids, want %s %v [%d,%d) %d kids", i,
					Kind(g.Kind), g.Leaf, g.Start, g.End, g.NKids, Kind(n.Kind), n.Leaf, n.Start, n.End, n.NKids)
			}
		}
	}
	r = recSink{stop: len(r.nodes) / 2}
	p.ParseInto(path, src, &r)
	var ev2 psimode.Events
	p.WriteEvents(src, &ev2)
	if ev2.Bad != ev.Bad || len(ev2.Nodes) != len(ev.Nodes) || len(ev2.Toks) != len(ev.Toks) {
		return "WriteEvents differs from ParseEvents"
	}
	for i := range ev.Nodes {
		if ev.Nodes[i] != ev2.Nodes[i] {
			return fmt.Sprintf("WriteEvents: node %d differs", i)
		}
	}
	return ""
}

// sameEvents describes how ev differs from the compact tree of compile
// tree s, built by a post-order walk.
func sameEvents(s *Snapshot, ev *psimode.Events) string {
	if hasDiags := len(s.Diagnostics()) > 0; ev.Bad != hasDiags {
		return fmt.Sprintf("Bad is %v, diagnostics %v", ev.Bad, s.Diagnostics())
	}
	if ev.Bad {
		return ""
	}
	var nodes []psimode.Node
	var kids, toks, ends []int32
	var walk func(n NodeRef) int32
	walk = func(n NodeRef) int32 {
		i := int32(len(nodes))
		tok := int32(len(toks))
		if n.IsLeaf() {
			r := n.Range()
			toks, ends = append(toks, int32(r.Start)), append(ends, int32(r.End))
			nodes = append(nodes, psimode.Node{Kind: uint16(n.NumericKind()), Leaf: true, Start: int32(r.Start), End: int32(r.End), Tok: tok, ETok: tok + 1, Size: 1})
			return i
		}
		var cs []int32
		for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
			cs = append(cs, walk(c))
		}
		i = int32(len(nodes))
		nd := psimode.Node{Kind: uint16(n.NumericKind()), Tok: tok, ETok: int32(len(toks)), Kids: int32(len(kids)), NKids: int32(len(cs)), Size: 1}
		for _, c := range cs {
			nodes[c].Parent, nodes[c].Slot = i, int32(len(kids))
			nd.Size += nodes[c].Size
			kids = append(kids, c)
		}
		nodes = append(nodes, nd)
		return i
	}
	walk(s.Node(1))
	for i := range nodes {
		if n := &nodes[i]; !n.Leaf {
			n.Start = int32(len(s.Source()))
			if int(n.Tok) < len(toks) {
				n.Start = toks[n.Tok]
			}
			n.End = n.Start
			if n.ETok > n.Tok {
				n.End = ends[n.ETok-1]
			}
		}
	}
	if len(nodes) != len(ev.Nodes) || len(kids) != len(ev.Kids) || len(toks) != len(ev.Toks) {
		return fmt.Sprintf("%d nodes, %d kids and %d tokens, want %d, %d and %d", len(ev.Nodes), len(ev.Kids), len(ev.Toks), len(nodes), len(kids), len(toks))
	}
	for i, n := range nodes {
		if ev.Nodes[i] != n {
			return fmt.Sprintf("node %d is %+v, want %+v (%s)", i, ev.Nodes[i], n, Kind(n.Kind))
		}
	}
	for i := range kids {
		if ev.Kids[i] != kids[i] {
			return fmt.Sprintf("kid %d is %d, want %d", i, ev.Kids[i], kids[i])
		}
	}
	for i := range toks {
		if ev.Toks[i] != toks[i] {
			return fmt.Sprintf("token %d starts at %d, want %d", i, ev.Toks[i], toks[i])
		}
	}
	return ""
}
