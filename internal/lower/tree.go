package lower

import (
	"strings"
	"sync"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The tree lowering walks: psi's nodes without whitespace and comments,
// stored so that a node's children are adjacent in one array, which makes
// listing them free. It is built from a psi snapshot (full mode, with
// psi's ranges and node IDs for provenance) or straight from the events
// of a compile-mode parse (psi.Parser.ParseEvents), without a snapshot.
// Node IDs are preorder numbers, as psi's, but counting no trivia.

// nodeID is a node's preorder number, from 1.
type nodeID int32

// cnode is a node: psi writes them (psimode.Events), and treeOf builds
// them from a snapshot.
type cnode = psimode.Node

// tree is a file's tree. Its buffers are reused by a Compiler. Nodes are
// in post-order, as they end.
type tree struct {
	src     string
	nodes   []cnode // in post-order
	kidRefs []nref  // the children of each node, adjacent
	byPre   []int32 // byPre[id] is the index in nodes of preorder ID id
	toks    []int32 // the start offsets of the tokens but trivia
	lines   []int32 // the offsets at which lines start
	diags   []psi.Diagnostic

	stack     []int32    // building: the nodes whose parent hasn't ended
	depth     []int32    // building: the depth of each node
	opens     []openNode // building from a snapshot: the nodes not ended
	ownsLines bool       // lines is the tree's buffer, not a snapshot's
}

// nref is a node of a tree; the zero nref is no node.
type nref struct {
	t *tree
	i int32
}

func (n nref) get() *cnode { return &n.t.nodes[n.i] }

func (n nref) Valid() bool { return n.t != nil }

func (n nref) ID() nodeID {
	if n.t == nil {
		return 0
	}
	return nodeID(n.get().Pre)
}

// psiID returns the psi node n was built from, or 0 (built from events).
func (n nref) psiID() psi.NodeID {
	if n.t == nil {
		return 0
	}
	return psi.NodeID(n.get().PsiID)
}

func (n nref) NumericKind() psi.Kind {
	if n.t == nil {
		return 0
	}
	return psi.Kind(n.get().Kind)
}

func (n nref) Kind() string {
	if n.t == nil {
		return ""
	}
	return psi.Kind(n.get().Kind).String()
}

func (n nref) Text() string {
	if n.t == nil {
		return ""
	}
	c := n.get()
	return n.t.src[c.Start:c.End]
}

func (n nref) Range() psi.Range {
	if n.t == nil {
		return psi.Range{}
	}
	c := n.get()
	return psi.Range{Start: int(c.Start), End: int(c.End)}
}

// SubtreeEnd returns the ID after the last of n's subtree.
func (n nref) SubtreeEnd() nodeID {
	if n.t == nil {
		return 0
	}
	c := n.get()
	return nodeID(c.Pre + c.Size)
}

func (n nref) Parent() nref {
	if n.t == nil {
		return nref{}
	}
	if p := n.get().Parent; p >= 0 {
		return nref{n.t, p}
	}
	return nref{}
}

func (n nref) FirstChild() nref {
	if n.t == nil {
		return nref{}
	}
	if c := n.get(); c.NKids > 0 {
		return n.t.kidRefs[c.Kids]
	}
	return nref{}
}

func (n nref) NextSibling() nref {
	if n.t == nil {
		return nref{}
	}
	c := n.get()
	if c.Parent < 0 {
		return nref{}
	}
	if q := &n.t.nodes[c.Parent]; c.Slot+1 < q.Kids+q.NKids {
		return n.t.kidRefs[c.Slot+1]
	}
	return nref{}
}

func (n nref) PreviousSibling() nref {
	if n.t == nil {
		return nref{}
	}
	c := n.get()
	if c.Parent < 0 {
		return nref{}
	}
	if c.Slot > n.t.nodes[c.Parent].Kids {
		return n.t.kidRefs[c.Slot-1]
	}
	return nref{}
}

// ChildKind returns n's first child of kind k.
func (n nref) ChildKind(k psi.Kind) nref {
	if n.t == nil {
		return nref{}
	}
	c := n.get()
	for _, r := range n.t.kidRefs[c.Kids : c.Kids+c.NKids] {
		if psi.Kind(n.t.nodes[r.i].Kind) == k {
			return r
		}
	}
	return nref{}
}

func (n nref) IsLeaf() bool { return n.t != nil && n.get().Leaf }

// IsTrivia is false: the tree has no whitespace or comments.
func (n nref) IsTrivia() bool { return false }

// ContainingFile returns n's tree.
func (n nref) ContainingFile() *tree { return n.t }

// kids returns n's children.
func (n nref) kids() []nref {
	if n.t == nil {
		return nil
	}
	c := n.get()
	return n.t.kidRefs[c.Kids : c.Kids+c.NKids : c.Kids+c.NKids]
}

// Node returns the node of preorder ID id.
func (t *tree) Node(id nodeID) nref {
	if id <= 0 || int(id) >= len(t.byPre) {
		return nref{}
	}
	return nref{t, t.byPre[id]}
}

// NodeCount returns the number of nodes.
func (t *tree) NodeCount() int { return len(t.byPre) - 1 }

func (t *tree) Source() string { return t.src }

func (t *tree) Diagnostics() []psi.Diagnostic { return t.diags }

// root returns the file node.
func (t *tree) root() nref { return t.Node(1) }

// tokenStart returns the offset of token i, or the end of the source.
func (t *tree) tokenStart(i int32) int {
	if int(i) < len(t.toks) {
		return int(t.toks[i])
	}
	return len(t.src)
}

// ---- building ----

func (t *tree) reset(src string) {
	t.src = src
	t.nodes = t.nodes[:0]
	t.kidRefs = t.kidRefs[:0]
	t.byPre = t.byPre[:0]
	t.toks = t.toks[:0]
	t.diags = nil
	t.stack = t.stack[:0]
}

// leaf adds a leaf.
func (t *tree) leaf(k psi.Kind, start, end, tok int32, id psi.NodeID) {
	t.stack = append(t.stack, int32(len(t.nodes)))
	t.nodes = append(t.nodes, cnode{Kind: uint16(k), Leaf: true, Start: start, End: end, Tok: tok, ETok: tok + 1, Size: 1, PsiID: int32(id)})
}

// node adds a node whose children are the last n nodes without a parent.
func (t *tree) node(k psi.Kind, n int, start, end, tok, etok int32, id psi.NodeID) {
	i := int32(len(t.nodes))
	off := int32(len(t.kidRefs))
	size := int32(1)
	for _, c := range t.stack[len(t.stack)-n:] {
		kc := &t.nodes[c]
		kc.Parent, kc.Slot = i, int32(len(t.kidRefs))
		size += kc.Size
		t.kidRefs = append(t.kidRefs, nref{t, c})
	}
	t.stack = append(t.stack[:len(t.stack)-n], i)
	t.nodes = append(t.nodes, cnode{Kind: uint16(k), Start: start, End: end, Tok: tok, ETok: etok, Kids: off, NKids: int32(n), Size: size, PsiID: int32(id)})
}

// finish numbers the nodes in preorder. In post-order, the subtree of
// node i is nodes[i-size+1 : i+1], so that the nodes before it in
// preorder are those before that and its ancestors: pre is
// i-size+1+depth+1.
func (t *tree) finish() {
	t.stack = t.stack[:0]
	r := int32(len(t.nodes) - 1)
	t.nodes[r].Parent = -1
	if cap(t.byPre) < len(t.nodes)+1 {
		t.byPre = make([]int32, len(t.nodes)+1, cap(t.nodes)+1)
	}
	t.byPre = t.byPre[:len(t.nodes)+1]
	if cap(t.depth) < len(t.nodes) {
		t.depth = make([]int32, len(t.nodes), cap(t.nodes))
	}
	depth := t.depth[:len(t.nodes)]
	depth[r] = 0
	// A node's parent ends after it: in reverse, parents come first.
	for i := r; i >= 0; i-- {
		c := &t.nodes[i]
		if c.Parent >= 0 {
			depth[i] = depth[c.Parent] + 1
		}
		c.Pre = i - c.Size + 2 + depth[i]
		t.byPre[c.Pre] = i
	}
}

// treeOf builds the tree of snapshot s, from a pool: release it once
// lowered.
func treeOf(s *psi.Snapshot) *tree {
	t, _ := treePool.Get().(*tree)
	if t == nil {
		t = &tree{}
	}
	t.reset(s.Source())
	t.lines, t.ownsLines = s.LineStarts(), false
	t.diags = s.Diagnostics()
	t.fromSnapshot(s)
	t.finish()
	return t
}

var treePool sync.Pool

// release returns a tree of treeOf to the pool. Nothing lowering returns
// refers to it.
func (t *tree) release() {
	t.src, t.lines, t.diags = "", nil, nil
	treePool.Put(t)
}

// openNode is a node of a snapshot being added.
type openNode struct {
	Kind       psi.Kind
	Start, End int32
	Tok, Kids  int32 // the first token, and tree.stack's length, at the start
	id, sub    psi.NodeID
}

// fromSnapshot adds the nodes of s but trivia, which are in preorder,
// closing each node at the end of its subtree.
func (t *tree) fromSnapshot(s *psi.Snapshot) {
	opens := t.opens[:0]
	closeTo := func(id psi.NodeID) {
		for len(opens) > 0 && opens[len(opens)-1].sub <= id {
			o := opens[len(opens)-1]
			opens = opens[:len(opens)-1]
			t.node(o.Kind, len(t.stack)-int(o.Kids), o.Start, o.End, o.Tok, int32(len(t.toks)), o.id)
		}
	}
	n := psi.NodeID(s.NodeCount())
	for id := psi.NodeID(1); id <= n; id++ {
		k, leaf, trivia, start, end, sub := s.Raw(id)
		closeTo(id)
		if leaf {
			if !trivia {
				t.toks = append(t.toks, start)
				t.leaf(k, start, end, int32(len(t.toks)-1), id)
			}
			continue
		}
		opens = append(opens, openNode{k, start, end, int32(len(t.toks)), int32(len(t.stack)), id, sub})
	}
	closeTo(n + 1)
	t.opens = opens
}

// fromEvents makes t the tree psi wrote to ev, for a parse of src
// without errors. t shares ev's nodes.
func (t *tree) fromEvents(src string, ev *psimode.Events) {
	t.reset(src)
	t.nodes, t.toks = ev.Nodes, ev.Toks
	for _, k := range ev.Kids {
		t.kidRefs = append(t.kidRefs, nref{t, k})
	}
	t.finish()
	if !t.ownsLines {
		t.lines, t.ownsLines = nil, true
	}
	t.lines = lineStarts(src, t.lines)
}

// lineStarts sets lines to the offsets at which src's lines start.
func lineStarts(src string, lines []int32) []int32 {
	lines = append(lines[:0], 0)
	for i := 0; ; {
		j := strings.IndexByte(src[i:], '\n')
		if j < 0 {
			return lines
		}
		i += j + 1
		lines = append(lines, int32(i))
	}
}

// walkNodes calls fn for n and, while fn returns true, its subtree, in
// preorder.
func walkNodes(n nref, fn func(nref) bool) {
	if !fn(n) {
		return
	}
	for _, c := range n.kids() {
		walkNodes(c, fn)
	}
}
