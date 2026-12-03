package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// tailrecOnVirtual reports tailrec member function d of class cls if it
// may be overridden (FirTailrecFunctionChecker's
// TAILREC_ON_VIRTUAL_MEMBER_ERROR): an open or abstract function, with a
// body or not, at its tailrec modifier.
func (c *Checker) tailrecOnVirtual(d *syntax.FunDecl, cls *types.ClassSym) {
	if !d.Tailrec || cls == nil || d.Sym == nil || d.Sym.Final || cls.Final && cls.Entries == nil {
		return
	}
	c.errorf(d.PosOf("tailrec", d.P), "TAILREC_ON_VIRTUAL_MEMBER_ERROR", "tailrec is prohibited on open and abstract members")
}
