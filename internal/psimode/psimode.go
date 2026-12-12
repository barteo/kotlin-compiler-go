// Package psimode holds the options of psi's internal parse modes, which
// kc's compiler uses: psi.Parser.ParseOptions takes them. Code outside
// this module can't import the package, so it can't select the modes.
package psimode

// Options selects how psi parses.
type Options struct {
	// Compile makes the tree that lowering needs to build kc's AST, and
	// no more: blocks and lambdas are parsed where they occur, as kotlinc's
	// non-lazy parser does, and the tree has no whitespace or comment
	// leaves and no UTF-16 tables. Nodes have the same kinds and ranges
	// as in Parse's tree.
	Compile bool
}

// Events is a compile-mode parse written as a compact tree, for lowering
// straight to kc's AST without a snapshot (psi.Parser.ParseEvents). It
// has the nodes of the Compile tree, but for node ranges, which are those
// of the node's first and last tokens.
type Events struct {
	// Nodes are the tree's nodes in post-order, the root last. A node's
	// children are Nodes[Kids[n.Kids]], ..., Nodes[Kids[n.Kids+n.NKids-1]].
	Nodes []Node
	Kids  []int32
	// Toks are the start offsets of the tokens but whitespace, comments
	// and empty ones, in source order; a collapsed node is one token.
	Toks []int32
	// Bad is set when the parse made an error element: the tree is then
	// incomplete, and the file is to be parsed by Compile.
	Bad bool
}

// Node is a node of a compact tree. ParseEvents sets every field but Pre
// and PsiID; internal/lower uses the rest.
type Node struct {
	Kind       uint16 // a psi.Kind
	Leaf       bool
	Start, End int32 // byte offsets
	// Tok is the index in Toks of the node's first token, or of the first
	// token after it if it has none; ETok is one past its last token's,
	// Tok if it has none.
	Tok, ETok int32
	// Kids and NKids are the node's children in Events.Kids; Slot is the
	// node's own entry there.
	Kids, NKids, Slot int32
	Parent            int32 // index in Nodes; -1 for the root
	Pre, Size         int32 // preorder number from 1, and the subtree's size
	PsiID             int32 // the psi node, in trees built from a snapshot
}

// Sink receives a compile-mode tree in post-order (psi.Parser.ParseInto):
// each node after its children, which are the last kids items Leaf and
// Node gave that no node has taken yet.
type Sink interface {
	// Leaf is a token but whitespace, comments and empty ones; a
	// collapsed node is one token, even when empty.
	Leaf(kind uint16, start, end int32)
	// Node ends a node of kids children. Its range is that of its first
	// and last tokens; an empty node's is empty, at the start of the
	// token after it or at the end of the source. Node returns false to
	// stop the tree: the parse is then to be written by WriteEvents.
	Node(kind uint16, kids int32, start, end int32) bool
}
