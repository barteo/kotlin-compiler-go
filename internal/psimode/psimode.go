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

// Events is a parse in post-order, for lowering straight to kc's AST
// without building a tree (psi.Parser.ParseEvents). It has the nodes of
// the Compile tree, but no node ranges: a node's position is that of its
// first token.
type Events struct {
	// Ops are the tree's leaves and node ends in post-order: the
	// children of a node are the Kids ops' subtrees just before its own.
	Ops []Op
	// Toks are the tokens but whitespace, comments and empty ones, in
	// source order; a leaf of a collapsed node is one token of the node's
	// kind.
	Toks []Tok
	// Bad is set when the parse made an error element: the events are
	// then incomplete, and the file is to be parsed by Compile.
	Bad bool
}

// Op is a leaf, with Kids -1, or the end of a node with Kids children.
// Tok indexes Events.Toks: the leaf's token, or a node's first token
// (len(Toks) for an empty node at the end of the source).
type Op struct {
	Kind uint16 // a psi.Kind
	Kids int32
	Tok  int32
}

// Tok is a token of Events.Toks.
type Tok struct {
	Kind       uint16 // a psi.Kind
	Start, End int32  // byte offsets
}
