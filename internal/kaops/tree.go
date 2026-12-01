package kaops

import (
	"github.com/barteo/kotlin-compiler-go/internal/kcabi"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi/wire"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// OpKaTree parses a file's text and returns its tree, for jvm/kc-aa to
// build the file's PSI from instead of parsing it again with
// kotlin-compiler's parser (KcPsiBuilder). kc's parser is a port of
// Kotlin's, so the trees have the same nodes.
//
// OpKaTree: text:String → status:Uint node*
//
// status is treeOK, or treeErrors for a text with syntax errors, whose
// error elements carry messages the tree doesn't: the JVM parses those
// itself. The nodes are in preorder, from the file's: kind (psi/kinds.txt's
// number) and then, for a token, its length in UTF-16 units shifted left
// once and plus one, and for an element, its number of children shifted
// left once. A KDoc comment is a token, its text all of it, as in the
// numbering of kc's node IDs.
const OpKaTree kcabi.Op = 18

const (
	treeOK     = 0
	treeErrors = 1
)

func treeOp(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	text := r.String()
	if err := r.Err(); err != nil {
		return nil, err
	}
	s := psi.Parse("", text)
	var w wire.Writer
	if len(s.Diagnostics()) > 0 {
		w.Uint(treeErrors)
		return w.Message(), nil
	}
	w.Uint(treeOK)
	writeTree(&w, s, s.RootNode())
	return w.Message(), nil
}

// writeTree writes n's subtree in preorder, as OpKaTree lays it out.
func writeTree(w *wire.Writer, s *psi.Snapshot, n psi.NodeRef) {
	w.Uint(uint64(n.NumericKind()))
	if n.IsLeaf() || n.NumericKind() == psi.KindKDOC {
		rg := n.Range()
		start, _ := s.UTF16Offset(rg.Start)
		end, _ := s.UTF16Offset(rg.End)
		w.Uint(uint64(end-start)<<1 | 1)
		return
	}
	children := 0
	for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
		children++
	}
	w.Uint(uint64(children) << 1)
	for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
		writeTree(w, s, c)
	}
}
