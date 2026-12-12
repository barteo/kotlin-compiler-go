package lower

import (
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

type cnode struct {
	kind       psi.Kind
	leaf       bool
	start, end int32 // byte offsets
	// tok is the index in tree.toks of the node's first token, or of the
	// first token after it if it has none; etok is one past its last
	// token's, tok if it has none.
	tok, etok int32
	// kids and nkid are the node's children: kidRefs[kids : kids+nkid];
	// slot is the node's own entry there.
	kids, nkid, slot int32
	parent           int32 // index in nodes; -1 for the root
	pre, size        int32 // preorder ID and the size of the subtree
	psiID            psi.NodeID
}

// tree is a file's tree. Its buffers are reused by a Compiler. Nodes are
// in post-order, as they end.
type tree struct {
	src     string
	nodes   []cnode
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
	return nodeID(n.get().pre)
}

// psiID returns the psi node n was built from, or 0 (built from events).
func (n nref) psiID() psi.NodeID {
	if n.t == nil {
		return 0
	}
	return n.get().psiID
}

func (n nref) NumericKind() psi.Kind {
	if n.t == nil {
		return 0
	}
	return n.get().kind
}

func (n nref) Kind() string {
	if n.t == nil {
		return ""
	}
	return n.get().kind.String()
}

func (n nref) Text() string {
	if n.t == nil {
		return ""
	}
	c := n.get()
	return n.t.src[c.start:c.end]
}

func (n nref) Range() psi.Range {
	if n.t == nil {
		return psi.Range{}
	}
	c := n.get()
	return psi.Range{Start: int(c.start), End: int(c.end)}
}

// SubtreeEnd returns the ID after the last of n's subtree.
func (n nref) SubtreeEnd() nodeID {
	if n.t == nil {
		return 0
	}
	c := n.get()
	return nodeID(c.pre + c.size)
}

func (n nref) Parent() nref {
	if n.t == nil {
		return nref{}
	}
	if p := n.get().parent; p >= 0 {
		return nref{n.t, p}
	}
	return nref{}
}

func (n nref) FirstChild() nref {
	if n.t == nil {
		return nref{}
	}
	if c := n.get(); c.nkid > 0 {
		return n.t.kidRefs[c.kids]
	}
	return nref{}
}

func (n nref) NextSibling() nref {
	if n.t == nil {
		return nref{}
	}
	c := n.get()
	if c.parent < 0 {
		return nref{}
	}
	if q := &n.t.nodes[c.parent]; c.slot+1 < q.kids+q.nkid {
		return n.t.kidRefs[c.slot+1]
	}
	return nref{}
}

func (n nref) PreviousSibling() nref {
	if n.t == nil {
		return nref{}
	}
	c := n.get()
	if c.parent < 0 {
		return nref{}
	}
	if c.slot > n.t.nodes[c.parent].kids {
		return n.t.kidRefs[c.slot-1]
	}
	return nref{}
}

// ChildKind returns n's first child of kind k.
func (n nref) ChildKind(k psi.Kind) nref {
	if n.t == nil {
		return nref{}
	}
	c := n.get()
	for _, r := range n.t.kidRefs[c.kids : c.kids+c.nkid] {
		if n.t.nodes[r.i].kind == k {
			return r
		}
	}
	return nref{}
}

func (n nref) IsLeaf() bool { return n.t != nil && n.get().leaf }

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
	return n.t.kidRefs[c.kids : c.kids+c.nkid : c.kids+c.nkid]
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
	t.nodes = append(t.nodes, cnode{kind: k, leaf: true, start: start, end: end, tok: tok, etok: tok + 1, size: 1, psiID: id})
}

// node adds a node whose children are the last n nodes without a parent.
func (t *tree) node(k psi.Kind, n int, start, end, tok, etok int32, id psi.NodeID) {
	i := int32(len(t.nodes))
	off := int32(len(t.kidRefs))
	size := int32(1)
	for _, c := range t.stack[len(t.stack)-n:] {
		kc := &t.nodes[c]
		kc.parent, kc.slot = i, int32(len(t.kidRefs))
		size += kc.size
		t.kidRefs = append(t.kidRefs, nref{t, c})
	}
	t.stack = append(t.stack[:len(t.stack)-n], i)
	t.nodes = append(t.nodes, cnode{kind: k, start: start, end: end, tok: tok, etok: etok, kids: off, nkid: int32(n), size: size, psiID: id})
}

// finish numbers the nodes in preorder. In post-order, the subtree of
// node i is nodes[i-size+1 : i+1], so that the nodes before it in
// preorder are those before that and its ancestors: pre is
// i-size+1+depth+1.
func (t *tree) finish() {
	t.stack = t.stack[:0]
	r := int32(len(t.nodes) - 1)
	t.nodes[r].parent = -1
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
		if c.parent >= 0 {
			depth[i] = depth[c.parent] + 1
		}
		c.pre = i - c.size + 2 + depth[i]
		t.byPre[c.pre] = i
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
	kind       psi.Kind
	start, end int32
	tok, kids  int32 // the first token, and tree.stack's length, at the start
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
			t.node(o.kind, len(t.stack)-int(o.kids), o.start, o.end, o.tok, int32(len(t.toks)), o.id)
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

// fromEvents builds t from the events of a parse of src without errors.
func (t *tree) fromEvents(src string, ev *psimode.Events) {
	t.reset(src)
	for _, k := range ev.Toks {
		t.toks = append(t.toks, k.Start)
	}
	toks := ev.Toks
	srcEnd := int32(len(src))
	for _, o := range ev.Ops {
		if o.Kids < 0 {
			k := toks[o.Tok]
			t.leaf(psi.Kind(o.Kind), k.Start, k.End, o.Tok, 0)
			continue
		}
		start := srcEnd
		if int(o.Tok) < len(toks) {
			start = toks[o.Tok].Start
		}
		etok := o.Tok
		if o.Kids > 0 {
			etok = t.nodes[t.stack[len(t.stack)-1]].etok
		}
		end := start
		if etok > o.Tok {
			end = toks[etok-1].End
		}
		t.node(psi.Kind(o.Kind), int(o.Kids), start, end, o.Tok, etok, 0)
	}
	t.finish()
	if !t.ownsLines {
		t.lines, t.ownsLines = nil, true
	}
	t.lines = append(t.lines[:0], 0)
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			t.lines = append(t.lines, int32(i+1))
		}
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
