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
