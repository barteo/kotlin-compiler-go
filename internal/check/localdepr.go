package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// noteLocalClass records the annotations of local class n, which
// syntax.LocalClass keeps rather than its declaration, for
// localClassDepr: a local class is declared before the code that calls
// its constructor.
func (w *optWalker) noteLocalClass(n *syntax.LocalClass) {
	if n.Decl == nil || len(n.Annotations) == 0 {
		return
	}
	if w.localAnns == nil {
		w.localAnns = map[*syntax.ClassDecl][]syntax.Annotation{}
	}
	w.localAnns[n.Decl] = n.Annotations
}

// localClassDepr returns the deprecation of cls if it is a local class,
// @Deprecated(level = ERROR) class Local, whose constructor calls kotlinc
// reports as of any deprecated class (DEPRECATION_ERROR).
func (w *optWalker) localClassDepr(cls *types.ClassSym) depr {
	d, ok := cls.Decl.(*syntax.ClassDecl)
	if !ok {
		return depr{}
	}
	return deprecation(w.localAnns[d])
}
